// Package redirects turns 404 responses into redirects.
//
// It matches the path of a request that answered 404 against a set of rules
// (an exact path or a pattern with {name} parameters and * wildcards to a new
// path or URL, with a 301, 302, 303, 307, 308 or 410
// status), and can record the URLs that no rule handled. It is the Go
// counterpart of the PHP package spatie/laravel-missing-page-redirector and of
// the OzSuite 404-to-301 package, and uses only the standard library. For
// Laravel Go see the adapter module laravelgo/redirects. It is a community
// package.
//
//	src, _ := redirects.NewMemorySource(redirects.Rule{From: "/old", To: "/new"})
//	r, _ := redirects.New(redirects.Config{}, src)
//	http.ListenAndServe(":8080", r.Middleware(mux))
package redirects

import (
	"context"
	"fmt"
	"log/slog"
	"net"
	"net/http"
)

// DefaultIgnorePatterns returns the patterns used when Config.IgnorePatterns
// is nil: static assets and well-known files that browsers and crawlers ask
// for on their own.
func DefaultIgnorePatterns() []string {
	return []string{
		"*.css", "*.js", "*.ico", "*.png", "*.jpg", "*.jpeg", "*.gif", "*.svg", "*.webp", "*.avif",
		"*.woff", "*.woff2", "*.ttf", "*.map",
		"/favicon*", "/robots.txt", "/sitemap*", "/.well-known/*",
	}
}

// Config holds the settings of a Redirector.
type Config struct {
	// Disabled makes the Redirector pass every request through unchanged.
	Disabled bool
	// IgnorePatterns are fnmatch-style globs (see GlobMatch). Matching paths
	// are neither redirected nor recorded. Nil means DefaultIgnorePatterns; a
	// non-nil empty slice means no patterns.
	IgnorePatterns []string
	// DefaultCode is the status code of rules that name none. Zero means 301.
	DefaultCode int
	// RedirectStatusCodes are the response statuses that trigger a rule
	// lookup, like the redirect_status_codes option of the PHP package. Each
	// must be 400 to 599. Nil or empty means only 404.
	RedirectStatusCodes []int
	// RedirectAllErrors triggers the lookup for every status of 400 and above
	// and overrides RedirectStatusCodes.
	RedirectAllErrors bool
	// LogMissing logs every 404 that no rule handled as a slog warning.
	LogMissing bool
	// LogChannel is attached to that log record as the "channel" attribute.
	LogChannel string
}

// Redirect is the answer for a request: where to go and with which status.
type Redirect struct {
	// Location is the Location header value. It is empty for CodeGone.
	Location string
	// Code is the status code.
	Code int
}

// Option customizes a Redirector.
type Option func(*Redirector)

// DefaultRedirectStatusCodes returns the statuses used when
// Config.RedirectStatusCodes is empty: only 404.
func DefaultRedirectStatusCodes() []int { return []int{http.StatusNotFound} }

// WithRecorder records the URLs that no rule handled.
func WithRecorder(rec Recorder) Option { return func(r *Redirector) { r.recorder = rec } }

// WithLogger sets the logger used for warnings and errors. The default is
// slog.Default.
func WithLogger(l *slog.Logger) Option { return func(r *Redirector) { r.logger = l } }

// Redirector decides whether a 404 becomes a redirect. Create it with New. It
// is safe for concurrent use when its Source and Recorder are.
type Redirector struct {
	cfg      Config
	src      Source
	recorder Recorder
	logger   *slog.Logger
	statuses map[int]bool
}

// New returns a Redirector that reads rules from src. It returns an error
// wrapping ErrInvalidConfig when src is nil, DefaultCode is not a valid status
// code or an ignore pattern is empty.
func New(cfg Config, src Source, opts ...Option) (*Redirector, error) {
	if src == nil {
		return nil, fmt.Errorf("%w: the source is nil", ErrInvalidConfig)
	}
	if cfg.DefaultCode == 0 {
		cfg.DefaultCode = DefaultCode
	}
	if !IsValidCode(cfg.DefaultCode) {
		return nil, fmt.Errorf("%w: default code %d, use 301, 302, 303, 307, 308 or 410", ErrInvalidConfig, cfg.DefaultCode)
	}
	if cfg.IgnorePatterns == nil {
		cfg.IgnorePatterns = DefaultIgnorePatterns()
	}
	for _, p := range cfg.IgnorePatterns {
		if p == "" {
			return nil, fmt.Errorf("%w: an ignore pattern is empty", ErrInvalidConfig)
		}
	}

	if len(cfg.RedirectStatusCodes) == 0 {
		cfg.RedirectStatusCodes = DefaultRedirectStatusCodes()
	}
	statuses := map[int]bool{}
	for _, c := range cfg.RedirectStatusCodes {
		if c < 400 || c > 599 {
			return nil, fmt.Errorf("%w: redirect status code %d, use 400 to 599", ErrInvalidConfig, c)
		}
		statuses[c] = true
	}

	r := &Redirector{cfg: cfg, src: src, statuses: statuses}
	for _, opt := range opts {
		opt(r)
	}
	if r.logger == nil {
		r.logger = slog.Default()
	}

	return r, nil
}

// Config returns the settings in use, with defaults filled in.
func (r *Redirector) Config() Config { return r.cfg }

// ShouldRedirect reports whether a response with this status triggers a rule
// lookup: it is in Config.RedirectStatusCodes (404 by default) or
// Config.RedirectAllErrors is set and the status is 400 or above.
func (r *Redirector) ShouldRedirect(status int) bool {
	if r.cfg.Disabled {
		return false
	}
	if r.cfg.RedirectAllErrors {
		return status >= 400
	}

	return r.statuses[status]
}

// IsIgnored reports whether path matches an ignore pattern.
func (r *Redirector) IsIgnored(path string) bool {
	for _, p := range r.cfg.IgnorePatterns {
		if GlobMatch(p, path) {
			return true
		}
	}

	return false
}

// Resolve decides what to do with a request whose response status triggers a
// lookup (404 by default, see ShouldRedirect; Resolve does not check it). It returns the
// redirect and true when an active rule matches; the parameters of a pattern
// rule are substituted into its target with ExpandTarget. Otherwise it records and/or
// logs the miss and returns false, and the caller keeps its 404.
//
// Only GET and HEAD requests are handled. The path is normalized with
// NormalizePath and the query string is ignored. A failing Source or Recorder
// is logged and never changes the outcome. A rule with an unsafe target or an
// invalid code, or whose expanded target is unsafe, is refused.
func (r *Redirector) Resolve(ctx context.Context, miss Miss) (Redirect, bool) {
	if r.cfg.Disabled || (miss.Method != "" && miss.Method != http.MethodGet && miss.Method != http.MethodHead) {
		return Redirect{}, false
	}
	path := NormalizePath(miss.Path)
	if r.IsIgnored(path) {
		return Redirect{}, false
	}

	rule, found, err := r.src.Find(ctx, path)
	if err != nil {
		r.logger.ErrorContext(ctx, "redirects: the rule lookup failed", "url", path, "error", err)

		return Redirect{}, false
	}
	if !found {
		r.recordMissing(ctx, path, miss)

		return Redirect{}, false
	}

	code := rule.Code
	if code == 0 {
		code = r.cfg.DefaultCode
	}
	safe := IsSafeTarget(rule.To)
	if rule.To == "" {
		safe = code == CodeGone
	}
	if !IsValidCode(code) || !safe {
		r.logger.WarnContext(ctx, "redirects: refusing to redirect to an unsafe target or code", "from", rule.From)

		return Redirect{}, false
	}
	out := Redirect{Code: code}
	if code != CodeGone {
		target, err := r.expand(rule, path)
		if err != nil {
			r.logger.WarnContext(ctx, "redirects: refusing to redirect, the target cannot be built", "from", rule.From, "url", path, "error", err)

			return Redirect{}, false
		}
		out.Location = Location(target)
	}

	if hc, ok := r.src.(HitCounter); ok {
		if err := hc.Hit(ctx, rule); err != nil {
			r.logger.ErrorContext(ctx, "redirects: failed to count the redirect hit", "from", rule.From, "error", err)
		}
	}

	return out, true
}

// expand builds the target of rule for path, substituting pattern parameters.
func (r *Redirector) expand(rule Rule, path string) (string, error) {
	params := map[string]string{}
	if IsPattern(rule.From) {
		pat, err := ParsePattern(rule.From)
		if err != nil {
			return "", err
		}
		var ok bool
		if params, ok = pat.Match(path); !ok {
			return "", wrap(ErrInvalidPattern, "the source returned a rule that does not match %q", path)
		}
	}

	return ExpandTarget(rule.To, params)
}

func (r *Redirector) recordMissing(ctx context.Context, path string, miss Miss) {
	if r.recorder != nil {
		miss.Path = path
		if err := r.recorder.Record(ctx, miss); err != nil {
			r.logger.ErrorContext(ctx, "redirects: failed to record the missing url", "url", path, "error", err)
		}
	}
	if r.cfg.LogMissing {
		if miss.Status == 0 {
			miss.Status = http.StatusNotFound
		}
		r.logger.WarnContext(ctx, "404 not found", "channel", r.cfg.LogChannel, "url", path, "referer", miss.Referer, "status", miss.Status)
	}
}

// MissFromRequest builds the Miss of an HTTP request.
func MissFromRequest(req *http.Request) Miss {
	ip, _, err := net.SplitHostPort(req.RemoteAddr)
	if err != nil {
		ip = req.RemoteAddr
	}

	return Miss{
		Path:      req.URL.Path,
		Method:    req.Method,
		Referer:   req.Referer(),
		UserAgent: req.UserAgent(),
		IP:        ip,
	}
}

// Middleware wraps next. When next answers 404 (or another status of
// Config.RedirectStatusCodes) to a GET or HEAD request and an
// active rule matches, the response becomes the rule's redirect (or a bare 410)
// and next's body is discarded; otherwise the miss is recorded or logged and
// the response passes through untouched. Any other status passes through.
//
// The decision is taken when next writes its status, so streaming responses
// are not buffered. The query string of the request is not carried over.
func (r *Redirector) Middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		if r.cfg.Disabled {
			next.ServeHTTP(w, req)

			return
		}
		next.ServeHTTP(&interceptor{ResponseWriter: w, req: req, r: r}, req)
	})
}

// interceptor watches for the 404 status of the wrapped handler.
type interceptor struct {
	http.ResponseWriter
	req     *http.Request
	r       *Redirector
	wrote   bool
	discard bool
}

func (i *interceptor) WriteHeader(code int) {
	if i.wrote {
		return
	}
	if code >= 100 && code < 200 && code != http.StatusSwitchingProtocols {
		i.ResponseWriter.WriteHeader(code)

		return
	}
	i.wrote = true

	if i.r.ShouldRedirect(code) {
		miss := MissFromRequest(i.req)
		miss.Status = code
		if red, ok := i.r.Resolve(i.req.Context(), miss); ok {
			h := i.Header()
			for _, k := range []string{"Content-Type", "Content-Length", "Content-Encoding", "Etag", "Last-Modified", "Cache-Control"} {
				h.Del(k)
			}
			i.discard = true
			if red.Code == CodeGone {
				h.Set("Content-Type", "text/plain; charset=utf-8")
				i.ResponseWriter.WriteHeader(CodeGone)
				if i.req.Method != http.MethodHead {
					_, _ = i.ResponseWriter.Write([]byte("Gone\n"))
				}

				return
			}
			http.Redirect(i.ResponseWriter, i.req, red.Location, red.Code)

			return
		}
	}
	i.ResponseWriter.WriteHeader(code)
}

func (i *interceptor) Write(b []byte) (int, error) {
	if !i.wrote {
		i.WriteHeader(http.StatusOK)
	}
	if i.discard {
		return len(b), nil
	}

	return i.ResponseWriter.Write(b)
}

// Flush implements http.Flusher; it does nothing for a discarded body.
func (i *interceptor) Flush() {
	if !i.discard {
		_ = http.NewResponseController(i.ResponseWriter).Flush()
	}
}

// Unwrap lets http.ResponseController reach the underlying writer.
func (i *interceptor) Unwrap() http.ResponseWriter { return i.ResponseWriter }
