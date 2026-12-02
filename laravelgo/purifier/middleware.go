package purifier

import (
	"errors"
	"strings"

	"go.laravel.com/web"
)

// ErrNoFields means a [CleanInput] middleware lists no fields. Cleaning every
// input value would change passwords and tokens, so the fields must be named.
var ErrNoFields = errors.New("purifier: CleanInput needs at least one field")

// CleanInput is a middleware that cleans chosen request input fields before
// the handler reads them. It covers query and body fields, and works on the
// "dot" keys that Laravel Go uses for nested input:
//
//	route.Post("/posts", posts.Store).Middleware(purifier.CleanInput{
//		Fields:  []string{"body", "comments.*.text"},
//		Profile: "rich-text",
//	})
//
// It uses the request's Transform, so it does not force the body to load and
// is safe on any route. Only string values are cleaned. To clean with several
// profiles, add one middleware per profile.
//
// If you want every field of a form struct cleaned after validation instead,
// tag the struct and call [CleanStruct].
type CleanInput struct {
	// Fields are the input keys to clean. A segment may be "*" to match any
	// key or list index at that level: "comments.*.text".
	Fields []string
	// Profile names the profile. Empty means the default profile.
	Profile string
}

// Handle implements web.Middleware. It answers with a server error when
// Fields is empty or the profile does not exist, which are mistakes in the
// application, not in the request.
func (m CleanInput) Handle(r *web.Request, next web.Next) *web.Response {
	if len(m.Fields) == 0 {
		return web.Fail(ErrNoFields)
	}
	sanitizer, err := From(r).Sanitizer(m.Profile)
	if err != nil {
		return web.Fail(err)
	}

	patterns := make([][]string, len(m.Fields))
	for i, field := range m.Fields {
		patterns[i] = strings.Split(field, ".")
	}

	r.Transform(func(key string, value any) any {
		text, ok := value.(string)
		if !ok || !matchesAny(patterns, key) {
			return value
		}

		return sanitizer.Clean(text)
	})

	return next(r)
}

func matchesAny(patterns [][]string, key string) bool {
	parts := strings.Split(key, ".")
	for _, pattern := range patterns {
		if matches(pattern, parts) {
			return true
		}
	}

	return false
}

func matches(pattern, parts []string) bool {
	if len(pattern) != len(parts) {
		return false
	}
	for i, segment := range pattern {
		if segment != "*" && segment != parts[i] {
			return false
		}
	}

	return true
}
