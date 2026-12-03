package xssprotection

import (
	"bytes"
	"maps"
	"mime"
	"mime/multipart"
	"net/http"
	"slices"
	"sort"
	"sync"

	laravel "go.laravel.com"
	"go.laravel.com/event"
	"go.laravel.com/web"
)

// MaliciousInputMessage is the message of the 403 response that terminates a
// request.
const MaliciousInputMessage = "Malicious input found."

// UploadsNotAllowedMessage is the message of the 403 response for a request
// that uploads a file while [Config.AllowFileUploads] is false.
const UploadsNotAllowedMessage = "File uploads are not allowed."

// CleanInput is a middleware that sanitizes request input: query parameters
// and body fields (JSON, forms), at any depth. It is the counterpart of the
// XssCleanInput middleware of the PHP package.
//
//	route.Post("/account", accounts.Store).Middleware(xssprotection.CleanInput{})
//
// What counts as malicious, and what happens to it, comes from the package
// settings: see [Config]. By default a malicious value becomes nil. With
// Terminate the request is answered with status 403, and with DispatchEvent a
// [MaliciousInputFound] event is dispatched.
//
// The middleware uses the request's Transform, so the body is not read early
// unless Terminate or DispatchEvent is on: those need the result before the
// handler runs, so the middleware parses the input itself. Put the middleware
// on routes or in the web and API stacks (XSS_PROTECTION_GLOBAL does), not
// in the global stack, which runs before the route's limits apply.
//
// Values that are not strings (null, booleans, numbers) are left alone.
// Uploaded files are not part of the input; see [Config.AllowFileUploads].
type CleanInput struct {
	// Except lists input keys, as dot paths with "*" wildcards, that this
	// middleware does not clean, on top of [Config.SkipKeys].
	Except []string
}

// Handle implements web.Middleware.
func (m CleanInput) Handle(r *web.Request, next web.Next) *web.Response {
	s := laravel.ServicesOf[*Package](r).state.Load()
	if s == nil {
		return web.Fail(errNotRegistered)
	}
	cfg := s.cfg

	if cfg.skips(r) {
		return next(r)
	}

	found := &findings{originals: map[string]any{}}

	if !cfg.AllowFileUploads {
		for _, upload := range uploadsIn(r, cfg.UploadPeekBytes) {
			found.addFile(upload.field, upload.filename)
		}
	}

	r.Transform(func(key string, value any) any {
		if _, ok := value.(string); !ok || m.skips(key) || cfg.skipsKey(key, value, r) {
			return value
		}
		out, malicious := s.protector.Value(key, value)
		if malicious {
			found.add(key, value)
		}

		return out
	})

	if cfg.Terminate || cfg.DispatchEvent {
		// The result is needed now, so read the input now: the body and
		// the query string.
		if err := r.ParseInput(); err != nil {
			return web.Fail(err)
		}
		if err := r.QueryInto(&struct{}{}); err != nil {
			return web.Fail(err)
		}
	}

	keys, originals := found.snapshot()
	if len(keys) == 0 {
		return next(r)
	}

	if cfg.DispatchEvent {
		err := event.Dispatch(r, MaliciousInputFound{SanitizedKeys: keys, Original: originals, Request: r})
		if err != nil {
			r.Report(err)
		}
	}
	if cfg.Terminate {
		return web.Abortf(http.StatusForbidden, MaliciousInputMessage)
	}
	if !cfg.AllowFileUploads && found.uploaded() {
		return web.Abortf(http.StatusForbidden, UploadsNotAllowedMessage)
	}

	return next(r)
}

func (m CleanInput) skips(key string) bool {
	return slices.ContainsFunc(m.Except, func(pattern string) bool { return KeyMatches(pattern, key) })
}

// skips reports whether the settings skip the whole request.
func (c Config) skips(r *web.Request) bool {
	if len(c.SkipPaths) > 0 && r.Is(c.SkipPaths...) {
		return true
	}
	if len(c.SkipRoutes) > 0 && r.RouteIs(c.SkipRoutes...) {
		return true
	}

	return slices.ContainsFunc(c.skipWhen, func(skip func(*web.Request) bool) bool { return skip(r) })
}

func (c Config) skipsKey(key string, value any, r *web.Request) bool {
	return slices.ContainsFunc(c.skipKeyWhen, func(skip func(string, any, *web.Request) bool) bool { return skip(key, value, r) })
}

// findings collects the malicious keys of one request. The Transform
// function may run from the router or from the handler, on the request's
// goroutine, but a mutex keeps it safe if a handler reads input in parallel.
type findings struct {
	mu        sync.Mutex
	keys      []string
	originals map[string]any
	files     bool
}

func (f *findings) add(key string, original any) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if _, seen := f.originals[key]; !seen {
		f.keys = append(f.keys, key)
	}
	f.originals[key] = original
}

func (f *findings) addFile(key, filename string) {
	f.add(key, filename)
	f.mu.Lock()
	f.files = true
	f.mu.Unlock()
}

func (f *findings) snapshot() ([]string, map[string]any) {
	f.mu.Lock()
	defer f.mu.Unlock()
	keys := slices.Clone(f.keys)
	sort.Strings(keys)

	return keys, maps.Clone(f.originals)
}

func (f *findings) uploaded() bool {
	f.mu.Lock()
	defer f.mu.Unlock()

	return f.files
}

type upload struct{ field, filename string }

// uploadsIn lists the files a multipart request uploads, by reading the first
// limit bytes of its body. The framework keeps uploads out of the input, so
// this is how the middleware sees them. Files that start after the first limit
// bytes are not seen.
func uploadsIn(r *web.Request, limit int) []upload {
	mediaType, params, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || mediaType != "multipart/form-data" || params["boundary"] == "" {
		return nil
	}
	body, err := r.PeekBody(limit)
	if err != nil && len(body) == 0 {
		return nil
	}

	var files []upload
	reader := multipart.NewReader(bytes.NewReader(body), params["boundary"])
	for {
		part, err := reader.NextPart()
		if err != nil {
			return files
		}
		if name := part.FileName(); name != "" {
			files = append(files, upload{field: part.FormName(), filename: name})
		}
	}
}
