// Package logviewer adds a log viewer page to a Laravel Go application.
//
// It is a thin adapter over the framework-independent core module
// github.com/ozkanozcan/ozsuite-go/logviewer: it reads the LOGVIEWER_* settings
// from the environment, builds the [Viewer], registers it as a service and
// registers the routes: an HTML page listing the log files and their parsed
// entries (level, date, environment, message, stack), with search, a level
// filter and paging, plus download, clean and delete actions. It is a
// community package, not an official Laravel package, and the Laravel Go
// counterpart of rap2hpoutre/laravel-log-viewer.
//
// Logs hold secrets. The routes are therefore off outside the local and
// testing environments, and when you switch them on there Register refuses to
// start unless you give them a middleware (see [Config.Middleware] and
// [Authorize]). Laravel Go writes logs to stderr by default; set LOG_CHANNEL
// to "daily" (or "stderr,daily") so that it also writes the
// storage/logs/laravel-YYYY-MM-DD.log files this package reads.
//
// Install it in bootstrap/app.go:
//
//	Packages: []laravel.Package{logviewer.New(func(cfg *logviewer.Config) {
//		cfg.Middleware = []web.Middleware{auth.Authenticate{}}
//	})},
package logviewer

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"path"
	"slices"
	"strings"
	"sync/atomic"
	"time"

	core "github.com/ozkanozcan/ozsuite-go/logviewer"
	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/routing"
	"go.laravel.com/web"
)

// Types and values of the core module, re-exported so applications import one package.
type (
	// Viewer lists, reads and manages the log files of one directory.
	Viewer = core.Viewer
	// File describes one log file.
	File = core.File
	// Entry is one parsed log entry.
	Entry = core.Entry
	// Log is a file read and parsed.
	Log = core.Log
	// Page is the data of the HTML page; see Config.Render.
	Page = core.Page
	// Query narrows and pages entries.
	Query = core.Query
	// Result is one page of entries.
	Result = core.Result
	// Node is a folder in the tree of log files.
	Node = core.Node
)

// Errors of the core module, for errors.Is.
var (
	// ErrInvalidConfig wraps every configuration error.
	ErrInvalidConfig = core.ErrInvalidConfig
	// ErrInvalidPath means a file name that is empty, absolute or leaves the log directory.
	ErrInvalidPath = core.ErrInvalidPath
	// ErrNotFound means no such log file.
	ErrNotFound = core.ErrNotFound
	// ErrFileTooLarge means the file is over the size limit.
	ErrFileTooLarge = core.ErrFileTooLarge
	// ErrUnguarded means the routes were enabled outside the local and testing
	// environments without a middleware.
	ErrUnguarded = errors.New("logviewer: the log viewer is enabled without a middleware")
)

// Constructors and helpers of the core module.
var (
	// ParseEntries reads a log and returns its entries, oldest first.
	ParseEntries = core.ParseEntries
	// Select filters entries by level and text and returns one page.
	Select = core.Select
	// RenderPage writes the HTML page.
	RenderPage = core.RenderPage
	// Levels returns the known level names.
	Levels = core.Levels
	// NormalizeLevel maps a level as written in a log to one of Levels.
	NormalizeLevel = core.NormalizeLevel
)

// DefaultPath is the URL path the viewer is served at.
const DefaultPath = "/log-viewer"

// DefaultPerPage is the number of entries per page.
const DefaultPerPage = 50

// Config is the package's settings. Register reads them from the environment,
// then the configure functions change them.
type Config struct {
	// Enabled switches the routes on (LOGVIEWER_ENABLED). The default is true
	// when APP_ENV is local or testing and false otherwise.
	Enabled bool
	// Path is the URL path of the page (LOGVIEWER_PATH, default "/log-viewer").
	// The actions live below it: /download, /clean, /delete and /delete-all.
	Path string
	// Dir is the directory with the log files (LOGVIEWER_STORAGE_PATH, default
	// storage/logs of the application).
	Dir string
	// Pattern selects the log files by name (LOGVIEWER_PATTERN, default
	// "*.log"). Several patterns are comma-separated.
	Pattern string
	// MaxFileSize is the largest file that is displayed, in bytes
	// (LOGVIEWER_MAX_FILE_SIZE, default 50 MiB). A larger file can still be
	// downloaded. A negative value means no limit.
	MaxFileSize int64
	// PerPage is the number of entries per page (LOGVIEWER_PER_PAGE, default 50).
	PerPage int
	// AllowDownload shows and serves the download action (LOGVIEWER_ALLOW_DOWNLOAD, default true).
	AllowDownload bool
	// AllowClean shows and serves the action that empties a file
	// (LOGVIEWER_ALLOW_CLEAN, default false).
	AllowClean bool
	// AllowDelete shows and serves the actions that delete one file or all
	// files (LOGVIEWER_ALLOW_DELETE, default false).
	AllowDelete bool
	// Title is the page title (LOGVIEWER_TITLE, default "Log viewer").
	Title string

	// Middleware guards every route of the viewer. It runs after the web
	// middleware stack (session, CSRF), so the session and the user are
	// available. Use an authentication middleware and/or [Authorize].
	Middleware []web.Middleware
	// AllowUnguarded lets the routes run in production-like environments
	// without Middleware. Do not set it unless something else in front of the
	// application (a VPN, a proxy with a login) protects the path.
	AllowUnguarded bool
	// Render replaces the built-in HTML page. It gets the request and the
	// finished page data. Nil uses [RenderPage].
	Render func(r *web.Request, page Page) *web.Response
}

// Package installs the log viewer in a Laravel Go application. Create it with [New].
type Package struct {
	configure []func(*Config)
	state     atomic.Pointer[state]
}

type state struct {
	viewer *core.Viewer
	cfg    Config
	daily  bool
}

// New returns the package. Each configure function changes the settings that
// Register read from the environment, before the viewer is built.
func New(configure ...func(*Config)) *Package {
	return &Package{configure: configure}
}

// Register reads the LOGVIEWER_* settings, applies the configure functions,
// builds the [Viewer], registers the package as a service and, when enabled,
// the routes. It returns an error, which stops the application from starting,
// when a setting is invalid or when the routes are enabled outside the local
// and testing environments without a middleware ([ErrUnguarded]). It is safe
// to call more than once.
func (p *Package) Register(app *laravel.Registrar) error {
	cfg, err := configFromEnv(app.Env(), app.Config())
	if err != nil {
		return err
	}
	for _, change := range p.configure {
		change(&cfg)
	}
	if err := cfg.normalize(); err != nil {
		return err
	}
	if cfg.Enabled && !cfg.AllowUnguarded && len(cfg.Middleware) == 0 && !isDevelopment(app.Config()) {
		return fmt.Errorf("%w: set Config.Middleware (for example an authentication middleware), or LOGVIEWER_ENABLED=false", ErrUnguarded)
	}

	viewer, err := core.New(core.Config{Dir: cfg.Dir, Pattern: cfg.Pattern, MaxFileSize: cfg.MaxFileSize})
	if err != nil {
		return err
	}
	st := &state{viewer: viewer, cfg: cfg, daily: dailyEnabled(app.Config())}
	p.state.Store(st)

	app.Services(p)
	if cfg.Enabled {
		app.Web(st.routes)
	}

	return nil
}

// Viewer returns the Viewer built by Register, or nil before that.
func (p *Package) Viewer() *Viewer {
	if st := p.state.Load(); st != nil {
		return st.viewer
	}

	return nil
}

// Config returns the settings in use, or the zero Config before Register.
func (p *Package) Config() Config {
	if st := p.state.Load(); st != nil {
		return st.cfg
	}

	return Config{}
}

// From returns the Viewer of the application that ctx carries. Like
// laravel.ServicesOf it panics when the application did not install the package.
func From(ctx context.Context) *Viewer {
	return laravel.ServicesOf[*Package](ctx).Viewer()
}

// Authorize returns a middleware that lets a request through when allow returns
// true and answers 403 otherwise. Use it to restrict the viewer to some users:
//
//	cfg.Middleware = []web.Middleware{auth.Authenticate{}, logviewer.Authorize(isAdmin)}
func Authorize(allow func(r *web.Request) bool) web.Middleware {
	return web.MiddlewareFunc(func(r *web.Request, next web.Next) *web.Response {
		if allow == nil || !allow(r) {
			return web.Abort(http.StatusForbidden)
		}

		return next(r)
	})
}

func isDevelopment(cfg *config.Config) bool {
	return cfg.App.Env == config.Local || cfg.App.Env == config.Testing
}

func dailyEnabled(cfg *config.Config) bool {
	for _, ch := range cfg.Log.Channels {
		if ch.Name == "daily" {
			return true
		}
	}

	return false
}

func configFromEnv(env *config.Env, cfg *config.Config) (Config, error) {
	c := Config{
		Enabled:       env.Bool("LOGVIEWER_ENABLED", isDevelopment(cfg)),
		Path:          env.String("LOGVIEWER_PATH", DefaultPath),
		Dir:           env.String("LOGVIEWER_STORAGE_PATH", cfg.App.StoragePath("logs")),
		Pattern:       env.String("LOGVIEWER_PATTERN", core.DefaultPattern),
		MaxFileSize:   int64(env.Int("LOGVIEWER_MAX_FILE_SIZE", int(core.DefaultMaxFileSize))),
		PerPage:       env.Int("LOGVIEWER_PER_PAGE", DefaultPerPage),
		AllowDownload: env.Bool("LOGVIEWER_ALLOW_DOWNLOAD", true),
		AllowClean:    env.Bool("LOGVIEWER_ALLOW_CLEAN", false),
		AllowDelete:   env.Bool("LOGVIEWER_ALLOW_DELETE", false),
		Title:         env.String("LOGVIEWER_TITLE", "Log viewer"),
	}

	return c, nil
}

func (c *Config) normalize() error {
	p := strings.TrimSpace(c.Path)
	if p == "" {
		p = DefaultPath
	}
	if !strings.HasPrefix(p, "/") {
		p = "/" + p
	}
	p = strings.TrimRight(path.Clean(p), "/")
	if p == "" || strings.ContainsAny(p, "{}?#\\ ") {
		return fmt.Errorf("%w: LOGVIEWER_PATH %q must be a plain URL path such as /log-viewer", ErrInvalidConfig, c.Path)
	}
	c.Path = p
	if c.PerPage <= 0 {
		return fmt.Errorf("%w: LOGVIEWER_PER_PAGE must be at least 1", ErrInvalidConfig)
	}
	if c.PerPage > 1000 {
		c.PerPage = 1000
	}
	if strings.TrimSpace(c.Title) == "" {
		c.Title = "Log viewer"
	}

	return nil
}

func (s *state) routes(route *routing.Router, _ *config.Config) {
	r := route.Prefix(s.cfg.Path).Middleware(s.cfg.Middleware...)
	r.Get("", s.index)
	if s.cfg.AllowDownload {
		r.Get("/download", s.download)
	}
	if s.cfg.AllowClean {
		r.Post("/clean", s.clean)
	}
	if s.cfg.AllowDelete {
		r.Post("/delete", s.delete)
		r.Post("/delete-all", s.deleteAll)
	}
}

var notices = map[string]string{
	"cleaned":     "The log file was emptied.",
	"deleted":     "The log file was deleted.",
	"deleted-all": "All log files were deleted.",
}

const dailyHint = "No log files were found. Laravel Go logs to stderr by default: set LOG_CHANNEL=daily (or stderr,daily) in your .env file to write storage/logs/laravel-YYYY-MM-DD.log files."

func (s *state) index(r *web.Request) *web.Response {
	q := r.URL.Query()
	files, err := s.viewer.Files()
	if err != nil {
		return web.Fail(err)
	}

	name := q.Get("file")
	if name == "" {
		name = defaultFile(files)
	}
	query := Query{Level: strings.ToLower(q.Get("level")), Search: q.Get("q"), Page: atoi(q.Get("page")), PerPage: s.cfg.PerPage}

	page := Page{
		Title: s.cfg.Title, BasePath: s.cfg.Path, Files: files, Query: query, MaxFileSize: s.viewer.MaxFileSize(),
		Notice:        notices[q.Get("status")],
		AllowDownload: s.cfg.AllowDownload, AllowClean: s.cfg.AllowClean, AllowDelete: s.cfg.AllowDelete,
	}
	if r.HasSession() {
		page.CSRFToken = r.Session().Token()
	}
	if len(files) == 0 {
		page.Hint = "No log files were found."
		if !s.daily {
			page.Hint = dailyHint
		}
	}

	var log *Log
	if name != "" {
		log, err = s.viewer.Read(name)
		switch {
		case errors.Is(err, ErrInvalidPath), errors.Is(err, ErrNotFound):
			return web.Abort(http.StatusNotFound)
		case errors.Is(err, ErrFileTooLarge):
			page.TooLarge = true
		case err != nil:
			return web.Fail(err)
		}
		file := log.File
		page.Current = &file
		if !page.TooLarge {
			page.Plain = log.Plain
			page.Result = Select(log.Entries, query)
			page.Query.Page = page.Result.Page
		}
	}

	if r.WantsJSON() {
		return web.JSON(toJSON(page))
	}
	if s.cfg.Render != nil {
		return s.cfg.Render(r, page)
	}
	var buf bytes.Buffer
	if err := RenderPage(&buf, page); err != nil {
		return web.Fail(err)
	}

	return web.HTML(buf.String()).WithHeader("Cache-Control", "no-store").WithHeader("X-Robots-Tag", "noindex, nofollow")
}

// defaultFile picks the newest top-level file, else the first file.
func defaultFile(files []File) string {
	if i := slices.IndexFunc(files, func(f File) bool { return f.Folder == "" }); i >= 0 {
		return files[i].Path
	}
	if len(files) > 0 {
		return files[0].Path
	}

	return ""
}

func atoi(s string) int {
	n := 0
	for _, c := range s {
		if c < '0' || c > '9' || n > 1e8 {
			return 0
		}
		n = n*10 + int(c-'0')
	}

	return n
}

func (s *state) download(r *web.Request) *web.Response {
	real, err := s.viewer.Resolve(r.URL.Query().Get("file"))
	if err != nil {
		return notFound(err)
	}

	return web.Download(real, path.Base(real)).WithHeader("Cache-Control", "no-store")
}

type actionInput struct {
	File string `json:"file"`
}

func (s *state) clean(r *web.Request) *web.Response {
	in, err := r.Bind[actionInput]()
	if err != nil {
		return web.Fail(err)
	}
	if err := s.viewer.Clean(in.File); err != nil {
		return notFound(err)
	}

	return s.back(in.File, "cleaned")
}

func (s *state) delete(r *web.Request) *web.Response {
	in, err := r.Bind[actionInput]()
	if err != nil {
		return web.Fail(err)
	}
	if err := s.viewer.Delete(in.File); err != nil {
		return notFound(err)
	}

	return s.back("", "deleted")
}

func (s *state) deleteAll(r *web.Request) *web.Response {
	if _, err := s.viewer.DeleteAll(""); err != nil {
		return web.Fail(err)
	}

	return s.back("", "deleted-all")
}

func (s *state) back(file, status string) *web.Response {
	q := url.Values{"status": {status}}
	if file != "" {
		q.Set("file", file)
	}

	return web.Redirect(s.cfg.Path + "?" + q.Encode()).WithStatus(http.StatusSeeOther)
}

func notFound(err error) *web.Response {
	if errors.Is(err, ErrInvalidPath) || errors.Is(err, ErrNotFound) {
		return web.Abort(http.StatusNotFound)
	}

	return web.Fail(err)
}

type jsonFile struct {
	Path     string    `json:"path"`
	Name     string    `json:"name"`
	Folder   string    `json:"folder"`
	Size     int64     `json:"size"`
	Modified time.Time `json:"modified"`
}

type jsonEntry struct {
	Line    int    `json:"line"`
	Date    string `json:"date"`
	Env     string `json:"context"`
	Level   string `json:"level"`
	Class   string `json:"level_class"`
	Message string `json:"text"`
	InFile  string `json:"in_file,omitempty"`
	Extra   string `json:"extra,omitempty"`
	Stack   string `json:"stack"`
}

type jsonPage struct {
	Files       []jsonFile     `json:"files"`
	CurrentFile string         `json:"current_file"`
	TooLarge    bool           `json:"too_large"`
	Logs        []jsonEntry    `json:"logs"`
	Total       int            `json:"total"`
	Page        int            `json:"page"`
	Pages       int            `json:"pages"`
	Counts      map[string]int `json:"counts"`
}

func toJSON(p Page) jsonPage {
	out := jsonPage{Files: []jsonFile{}, Logs: []jsonEntry{}, Total: p.Result.Total, Page: p.Result.Page, Pages: p.Result.Pages, Counts: p.Result.Counts, TooLarge: p.TooLarge}
	for _, f := range p.Files {
		out.Files = append(out.Files, jsonFile{Path: f.Path, Name: f.Name, Folder: f.Folder, Size: f.Size, Modified: f.ModTime})
	}
	if p.Current != nil {
		out.CurrentFile = p.Current.Path
	}
	for _, e := range p.Result.Entries {
		out.Logs = append(out.Logs, jsonEntry{Line: e.Line, Date: e.Date, Env: e.Env, Level: e.Level, Class: e.LevelClass(), Message: e.Message, InFile: e.InFile, Extra: e.Extra, Stack: e.Stack})
	}

	return out
}
