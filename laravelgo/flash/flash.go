// Package flash adds flash notifications to Laravel Go applications.
//
// It is a thin adapter over the framework-independent core module
// github.com/ozkanozcan/ozsuite-go/flash: it reads the settings from the
// environment, keeps the messages in the request's session under the
// flash_notification key, and adds the template functions flashMessage,
// flashMessageWith and flashMessages to every view. It is a community package,
// not an official Laravel package, and the counterpart of the PHP package
// laracasts/flash.
//
// Install it in bootstrap/app.go:
//
//	Packages: []laravel.Package{flash.New()},
//
// Flash in a handler, show the messages in a view:
//
//	func Store(r *web.Request) *web.Response {
//		flash.For(r).Success("Welcome Aboard!")
//
//		return web.Redirect("/")
//	}
//
//	{{flashMessage}}
//
// The session is flash data: the messages are available for the rest of the
// request and for the whole next one, and the framework removes them after
// that. Routes need the web middleware group, which starts the session.
package flash

import (
	"context"
	"fmt"
	"html/template"
	"sync"
	"sync/atomic"

	core "github.com/ozkanozcan/ozsuite-go/flash"
	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/session"
	"go.laravel.com/web"
)

// Types of the core module, re-exported so applications import one package.
type (
	// Message is one flash notification.
	Message = core.Message
	// Level is the level of a message, the alert-{level} class.
	Level = core.Level
	// Notifier collects the flash messages of a request.
	Notifier = core.Notifier
	// Store keeps flashed messages until the next request.
	Store = core.Store
	// MemoryStore is a Store in memory, for tests.
	MemoryStore = core.MemoryStore
	// Style is the CSS framework version of the markup.
	Style = core.Style
	// HTMLOptions say how messages are rendered.
	HTMLOptions = core.HTMLOptions
)

// Levels and styles.
const (
	// LevelInfo is the default level.
	LevelInfo = core.LevelInfo
	// LevelSuccess is what Success flashes.
	LevelSuccess = core.LevelSuccess
	// LevelWarning is what Warning flashes.
	LevelWarning = core.LevelWarning
	// LevelDanger is what Error flashes.
	LevelDanger = core.LevelDanger
	// StyleBootstrap3 is the markup of the PHP package (FLASH_STYLE=bootstrap3).
	StyleBootstrap3 = core.StyleBootstrap3
	// StyleBootstrap5 is the markup for Bootstrap 4 and 5 (FLASH_STYLE=bootstrap5).
	StyleBootstrap5 = core.StyleBootstrap5
	// SessionKey is the session key of the messages.
	SessionKey = core.SessionKey
	// DefaultOverlayTitle is the title of an overlay given none.
	DefaultOverlayTitle = core.DefaultOverlayTitle
)

// ErrUnknownStyle means FLASH_STYLE is not a known style.
var ErrUnknownStyle = core.ErrUnknownStyle

// NewMessage returns an info message.
func NewMessage(text string) Message { return core.NewMessage(text) }

// NewOverlay returns an overlay message with a title.
func NewOverlay(text, title string) Message { return core.NewOverlay(text, title) }

// NewNotifier returns a notifier over any store, for code outside a request.
// In a handler use [For].
func NewNotifier(store Store) *Notifier { return core.New(store) }

// NewMemoryStore returns an empty in-memory store.
func NewMemoryStore() *MemoryStore { return core.NewMemoryStore() }

// DefaultHTMLOptions returns the options the PHP views print: Bootstrap 3 and
// the flash-modal class.
func DefaultHTMLOptions() HTMLOptions { return core.DefaultHTMLOptions() }

// Render renders messages one after the other as the bundled views do.
func Render(messages []Message, opts HTMLOptions) string { return core.Render(messages, opts) }

// Config is the package's settings, read from the environment by Register.
type Config struct {
	// Style is the markup flavor, "bootstrap3" or "bootstrap5" (FLASH_STYLE).
	Style string
	// ModalClass is the extra class of the overlay modal (FLASH_MODAL_CLASS).
	ModalClass string
}

// HTMLOptions returns the rendering options of the configuration. It returns
// an error wrapping [ErrUnknownStyle] when Style is not a known style.
func (c Config) HTMLOptions() (HTMLOptions, error) {
	style, err := core.ParseStyle(c.Style)
	if err != nil {
		return HTMLOptions{}, err
	}

	return HTMLOptions{Style: style, ModalClass: c.ModalClass}, nil
}

// Package installs flash notifications in a Laravel Go application. Create it
// with [New].
type Package struct {
	configure []func(*Config)
	manager   atomic.Pointer[Manager]
}

// New returns the package. Each configure function changes the settings that
// Register read from the environment.
func New(configure ...func(*Config)) *Package {
	return &Package{configure: configure}
}

// Register reads the FLASH_* settings, applies the configure functions and
// registers the package as a service, a web middleware and the view functions
// flashMessage, flashMessageWith and flashMessages. It returns an error, which
// stops the application from starting, when a setting is invalid. It is safe
// to call more than once.
func (p *Package) Register(app *laravel.Registrar) error {
	cfg := configFromEnv(app.Env())
	for _, change := range p.configure {
		change(&cfg)
	}

	opts, err := cfg.HTMLOptions()
	if err != nil {
		return fmt.Errorf("%w (check FLASH_STYLE in your .env file)", err)
	}

	p.manager.Store(&Manager{cfg: cfg, opts: opts})

	app.Services(p)
	app.Middleware(func(m *laravel.Middleware) { m.Web.Append(web.MiddlewareFunc(attach)) })
	app.ViewFuncs(p.viewFuncs)

	return nil
}

// Manager returns the manager built by Register, or nil before that.
func (p *Package) Manager() *Manager { return p.manager.Load() }

// From returns the manager of the application that ctx carries. Like
// laravel.ServicesOf it panics when the application did not install the
// package.
func From(ctx context.Context) *Manager {
	return laravel.ServicesOf[*Package](ctx).Manager()
}

func configFromEnv(env *config.Env) Config {
	return Config{
		Style:      env.String("FLASH_STYLE", string(core.StyleBootstrap3)),
		ModalClass: env.String("FLASH_MODAL_CLASS", core.DefaultModalClass),
	}
}

// Manager holds the settings of an installed package.
type Manager struct {
	cfg  Config
	opts HTMLOptions
}

// Config returns the settings in use.
func (m *Manager) Config() Config { return m.cfg }

// HTMLOptions returns the rendering options the settings give.
func (m *Manager) HTMLOptions() HTMLOptions { return m.opts }

// SessionStore keeps flash messages in a session under [SessionKey],
// LaravelSessionStore. It is a [Store].
type SessionStore struct {
	session *session.Session

	mu     sync.Mutex
	queued bool
}

// NewSessionStore returns a store over a session. The session ages the flash
// data itself, so the messages last for the rest of the request and the whole
// next one.
//
// Queued reports only what this store flashed. Use [For] in handlers, which
// shares one store and one notifier for the whole request.
func NewSessionStore(s *session.Session) *SessionStore {
	return &SessionStore{session: s}
}

// Flash implements [Store].
func (s *SessionStore) Flash(messages []Message) {
	s.mu.Lock()
	s.queued = true
	s.mu.Unlock()

	s.session.Flash(SessionKey, messages)
}

// Queued implements [Store].
func (s *SessionStore) Queued() []Message {
	s.mu.Lock()
	queued := s.queued
	s.mu.Unlock()

	if !queued {
		return nil
	}

	return s.Pending()
}

// Pending implements [Store].
func (s *SessionStore) Pending() []Message {
	messages, _ := s.session.Value[[]Message](SessionKey)

	return messages
}

// Forget implements [Store].
func (s *SessionStore) Forget() {
	s.mu.Lock()
	s.queued = false
	s.mu.Unlock()

	s.session.Forget(SessionKey)
}

// requestState is what the middleware shares with the handler and the views of
// one request.
type requestState struct {
	store    *SessionStore
	notifier *Notifier
}

type stateKey struct{}

// attach is the web middleware that gives the request one store and one
// notifier, so every call to [For] in the request adds to the same list.
func attach(r *web.Request, next web.Next) *web.Response {
	if !r.HasSession() {
		return next(r)
	}

	store := NewSessionStore(r.Session())
	state := &requestState{store: store, notifier: core.New(store)}

	return next(r.WithContext(context.WithValue(r.Context(), stateKey{}, state)))
}

func stateFrom(ctx context.Context) *requestState {
	state, _ := ctx.Value(stateKey{}).(*requestState)

	return state
}

// For returns the notifier of the request, the flash() helper:
//
//	flash.For(r).Success("Welcome Aboard!")
//	flash.For(r).Error("Sorry! Please try again.").Important()
//
// Every call in a request returns the same notifier. Like r.Session it panics
// on a route without a session; only routes in the web group have one.
func For(r *web.Request) *Notifier {
	if state := stateFrom(r.Context()); state != nil {
		return state.notifier
	}

	// The package is not installed: the notifier cannot know what this request
	// flashed before, so it starts empty.
	return core.New(NewSessionStore(r.Session()))
}

// Pending returns the messages to show now: the ones the previous request
// flashed, or the ones this request flashed. Use it to render them yourself.
// Reading does not remove them; the framework drops them after the next
// request. Like [For] it panics on a route without a session.
func Pending(r *web.Request) []Message {
	if state := stateFrom(r.Context()); state != nil {
		return state.store.Pending()
	}

	return NewSessionStore(r.Session()).Pending()
}

// viewFuncs returns the template functions. Laravel also calls it at startup
// with an empty context to learn the names, so the functions read their
// context only when a view calls them.
func (p *Package) viewFuncs(ctx context.Context) template.FuncMap {
	render := func(opts HTMLOptions) template.HTML {
		state := stateFrom(ctx)
		if state == nil {
			return ""
		}

		html := core.Render(state.store.Pending(), opts)
		// The PHP view forgets the messages after printing them, so a message
		// that was shown is not shown again.
		state.store.Forget()

		return template.HTML(html) //nolint:gosec // escaped by the core renderer
	}

	return template.FuncMap{
		"flashMessage": func() template.HTML {
			m := p.Manager()
			if m == nil {
				return ""
			}

			return render(m.opts)
		},
		"flashMessageWith": func(style string) (template.HTML, error) {
			m := p.Manager()
			if m == nil {
				return "", nil
			}

			parsed, err := core.ParseStyle(style)
			if err != nil {
				return "", err
			}
			opts := m.opts
			opts.Style = parsed

			return render(opts), nil
		},
		"flashMessages": func() []Message {
			state := stateFrom(ctx)
			if state == nil {
				return nil
			}

			return state.store.Pending()
		},
	}
}
