package redirects

import (
	"strings"
	"unicode"
	"unicode/utf8"
)

const (
	// MaxLength is the longest From, To, stored referer and stored user agent, in characters.
	MaxLength = 255
	// MaxNoteLength is the longest Rule.Note, in characters.
	MaxNoteLength = 255
	// MaxChain is how many hops a redirect chain may have before FindLoop calls it a loop.
	MaxChain = 10
	// DefaultCode is the status code of a rule that names none.
	DefaultCode = 301
	// CodeGone is the status code of a rule that answers "410 Gone" instead of redirecting.
	CodeGone = 410
)

// Rule maps one old path to a new location.
type Rule struct {
	// From is the request path to match. It must start with "/" and has no
	// query string or fragment. Matching is exact and case sensitive unless it
	// uses the pattern syntax: "{name}", "{name?}", "{name*}" and "*", see
	// ParsePattern. Exact rules win over patterns.
	From string
	// To is the destination: a path or an http(s) URL. A path without a
	// leading "/" is rooted. It may use "{name}" placeholders for the
	// parameters of From, see ExpandTarget. It may be empty only when Code is CodeGone.
	To string
	// Code is the status code: 301, 302, 303, 307, 308 or 410. Zero means
	// Config.DefaultCode.
	Code int
	// Disabled switches the rule off without removing it.
	Disabled bool
	// Note is a free text for administrators, at most MaxNoteLength characters.
	Note string
}

// Validate checks the rule, see ValidateRule. A zero Code is valid.
func (r Rule) Validate() error {
	code := r.Code
	if code == 0 {
		code = DefaultCode
	}
	if err := ValidateRule(r.From, r.To, code); err != nil {
		return err
	}
	if utf8.RuneCountInString(r.Note) > MaxNoteLength {
		return wrap(ErrTooLong, "note may not be longer than %d characters", MaxNoteLength)
	}

	return nil
}

// IsValidCode reports whether code is a status code a rule may use: 301, 302,
// 303, 307, 308 or 410.
func IsValidCode(code int) bool {
	switch code {
	case 301, 302, 303, 307, 308, CodeGone:
		return true
	}

	return false
}

// ValidateRule checks a rule before it is stored.
//
//   - from must be a path starting with "/", without query string, fragment or
//     control characters, at most MaxLength characters (ErrInvalidSource, ErrTooLong).
//   - to must be a path or an http(s) URL without control characters or
//     surrounding whitespace, at most MaxLength characters (ErrUnsafeTarget,
//     ErrTooLong). It may be empty only for CodeGone.
//   - to must not point at the from path (ErrCircular): the lookup ignores the
//     query string, so "/a" to "/a?x=1" would loop.
//   - from may use the pattern syntax of ParsePattern ("{name}", "{name?}",
//     "{name*}", "*") and to may use "{name}" for its parameters
//     (ErrInvalidPattern, ErrDuplicateParam, ErrUnknownParam). A placeholder
//     may not sit where it could decide the scheme or host (ErrUnsafeTarget).
//   - code must satisfy IsValidCode (ErrInvalidCode).
//
// External targets are allowed on purpose: rules are written by the site's
// administrators and moving a page to another domain is a normal redirect.
func ValidateRule(from, to string, code int) error {
	if err := ValidateSource(from); err != nil {
		return err
	}
	pat, err := ParsePattern(from)
	if err != nil {
		return err
	}
	if code == CodeGone && to == "" {
		return nil
	}
	if err := ValidateTarget(to); err != nil {
		return err
	}
	if err := validateTemplate(to, pat.params); err != nil {
		return err
	}
	if IsCircular(from, to) {
		return wrap(ErrCircular, "from and to are identical [%s]", from)
	}
	if !IsValidCode(code) {
		return wrap(ErrInvalidCode, "%d (allowed: 301, 302, 303, 307, 308, 410)", code)
	}

	return nil
}

// ValidateSource checks a From path, see ValidateRule.
func ValidateSource(from string) error {
	switch {
	case from == "":
		return wrap(ErrMissingField, "from")
	case utf8.RuneCountInString(from) > MaxLength:
		return wrap(ErrTooLong, "from may not be longer than %d characters", MaxLength)
	case !strings.HasPrefix(from, "/"):
		return wrap(ErrInvalidSource, "%q must start with /", from)
	case strings.ContainsAny(strings.ReplaceAll(from, "?}", "}"), "?#"): // "{name?}" is an optional parameter
		return wrap(ErrInvalidSource, "%q must not contain a query string or fragment, requests are matched by path only", from)
	case strings.IndexFunc(from, unicode.IsControl) >= 0:
		return wrap(ErrInvalidSource, "%q must not contain control characters", from)
	}

	return nil
}

// ValidateTarget checks a To value, see ValidateRule.
func ValidateTarget(to string) error {
	switch {
	case to == "":
		return wrap(ErrMissingField, "to")
	case utf8.RuneCountInString(to) > MaxLength:
		return wrap(ErrTooLong, "to may not be longer than %d characters", MaxLength)
	case !IsSafeTarget(to):
		return wrap(ErrUnsafeTarget, "%q: use a path starting with / or an http(s) URL", to)
	}

	return nil
}

// IsSafeTarget reports whether to is safe in a Location header: no control
// characters or backslashes, no surrounding whitespace (browsers strip it
// before reading the scheme) and either a path or an http(s) URL.
func IsSafeTarget(to string) bool {
	if to == "" || to != strings.TrimSpace(to) || strings.IndexFunc(to, func(r rune) bool { return unicode.IsControl(r) || r == '\\' }) >= 0 {
		return false
	}
	s, ok := scheme(to)

	return !ok || strings.EqualFold(s, "http") || strings.EqualFold(s, "https")
}

// scheme returns the text before the first ":" when no "/", "?" or "#" comes first.
func scheme(url string) (string, bool) {
	i := strings.IndexAny(url, ":/?#")
	if i < 0 || url[i] != ':' {
		return "", false
	}

	return url[:i], true
}

// Location returns the Location header value for a stored To. Paths and
// http(s) URLs are used as they are; a target without a leading "/" such as
// "new-page" is rooted ("/new-page").
func Location(to string) string {
	if strings.HasPrefix(to, "/") {
		return to
	}
	if _, ok := scheme(to); ok {
		return to
	}

	return "/" + to
}

// IsCircular reports whether the rule would redirect a path to itself, with
// trailing slash, query string and fragment ignored.
func IsCircular(from, to string) bool {
	p, ok := TargetPath(to)

	return ok && p == NormalizeRulePath(from)
}

// NormalizeRulePath returns a path the way rules are compared for loop
// detection: query string and fragment removed, one leading slash, no trailing
// slash except for the root. The letter case is kept.
func NormalizeRulePath(path string) string {
	if i := strings.IndexAny(path, "?#"); i >= 0 {
		path = path[:i]
	}

	return "/" + strings.Trim(path, "/")
}

// TargetPath returns the local path a target points at, normalized like
// NormalizeRulePath. It reports false for absolute and protocol-relative URLs,
// whose host is not known here.
func TargetPath(to string) (string, bool) {
	if _, ok := scheme(to); ok || strings.HasPrefix(to, "//") {
		return "", false
	}

	return NormalizeRulePath(to), true
}

// NormalizePath returns a request path as the rules see it: exactly one leading "/".
func NormalizePath(path string) string {
	return "/" + strings.TrimLeft(path, "/")
}

// truncate returns the first max characters of s without cutting a character in half.
func truncate(s string, max int) string {
	if utf8.RuneCountInString(s) <= max {
		return s
	}

	return string([]rune(s)[:max])
}
