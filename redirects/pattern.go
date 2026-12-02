package redirects

import (
	"net/url"
	"sort"
	"strings"
)

// Pattern syntax of Rule.From (all of it is optional; a From without "{" and
// "*" is an exact path):
//
//   - "{name}" is a whole path segment: it matches exactly one non-empty
//     segment and captures it.
//   - "{name?}" is optional and must be the last segment: "/old/{id?}" matches
//     "/old", "/old/" and "/old/5".
//   - "{name*}" is a named catch-all and must be the last segment: it matches
//     the rest of the path (one or more characters, "/" included).
//   - "*" matches any run of characters, "/" included, like the "*" of GlobMatch
//     and of the Rust crate's glob_match. Unlike GlobMatch, rule matching is
//     case sensitive.
//
// To may use "{name}" for every parameter of From; each value is URL-escaped.

// MaxPatternStars is how many "*" wildcards a From may hold; it bounds the
// matching time.
const MaxPatternStars = 3

type tokenKind int

const (
	tokLiteral tokenKind = iota
	tokStar
	tokParam
	tokOptional
	tokCatchAll
)

type token struct {
	kind tokenKind
	text string // literal text, or the parameter name
}

// Pattern is a compiled Rule.From. Create it with ParsePattern. It is
// immutable and safe for concurrent use.
type Pattern struct {
	source   string
	tokens   []token
	params   []string
	literals int
	stars    int
	catchAll bool
	optional bool
}

// IsPattern reports whether from uses pattern syntax: it contains "{" or "*".
func IsPattern(from string) bool { return strings.ContainsAny(from, "{*") }

// ParsePattern compiles a From path. It does not check the other rules of
// ValidateSource. It returns an error wrapping ErrInvalidPattern for malformed
// braces, a misplaced optional or catch-all parameter or a bad name, and
// ErrDuplicateParam for a name used twice.
func ParsePattern(from string) (*Pattern, error) {
	if !strings.HasPrefix(from, "/") {
		return nil, wrap(ErrInvalidPattern, "%q must start with /", from)
	}
	p := &Pattern{source: from}
	segs := strings.Split(from, "/")[1:]
	seen := map[string]bool{}

	for i, seg := range segs {
		last := i == len(segs)-1
		if strings.ContainsAny(seg, "{}") {
			name, kind, err := parseParamSegment(from, seg)
			if err != nil {
				return nil, err
			}
			if seen[name] {
				return nil, wrap(ErrDuplicateParam, "{%s} is used twice in %q", name, from)
			}
			seen[name] = true
			if kind != tokParam && !last {
				return nil, wrap(ErrInvalidPattern, "%q: {%s} must be the last segment", from, name)
			}
			p.params = append(p.params, name)
			switch kind {
			case tokOptional:
				p.optional = true
			case tokCatchAll:
				p.catchAll = true
				p.addLiteral("/")
			default:
				p.addLiteral("/")
			}
			p.tokens = append(p.tokens, token{kind: kind, text: name})

			continue
		}

		p.addLiteral("/")
		if !strings.Contains(seg, "*") {
			p.addLiteral(seg)
			if seg != "" {
				p.literals++
			}

			continue
		}
		for j, part := range strings.Split(seg, "*") {
			if j > 0 && (len(p.tokens) == 0 || p.tokens[len(p.tokens)-1].kind != tokStar) {
				p.tokens = append(p.tokens, token{kind: tokStar})
				p.stars++
			}
			p.addLiteral(part)
		}
	}

	if p.stars > MaxPatternStars {
		return nil, wrap(ErrInvalidPattern, "%q has more than %d \"*\" wildcards", from, MaxPatternStars)
	}

	return p, nil
}

func (p *Pattern) addLiteral(s string) {
	if s == "" {
		return
	}
	if n := len(p.tokens); n > 0 && p.tokens[n-1].kind == tokLiteral {
		p.tokens[n-1].text += s

		return
	}
	p.tokens = append(p.tokens, token{kind: tokLiteral, text: s})
}

func parseParamSegment(from, seg string) (string, tokenKind, error) {
	if !strings.HasPrefix(seg, "{") || !strings.HasSuffix(seg, "}") || strings.Count(seg, "{") != 1 || strings.Count(seg, "}") != 1 {
		return "", 0, wrap(ErrInvalidPattern, "%q: segment %q must be exactly {name}, {name?} or {name*}", from, seg)
	}
	name, kind := seg[1:len(seg)-1], tokParam
	switch {
	case strings.HasSuffix(name, "?"):
		name, kind = strings.TrimSuffix(name, "?"), tokOptional
	case strings.HasSuffix(name, "*"):
		name, kind = strings.TrimSuffix(name, "*"), tokCatchAll
	}
	if !validParamName(name) {
		return "", 0, wrap(ErrInvalidPattern, "%q: %q is not a valid parameter name (letters, digits and _, not starting with a digit)", from, name)
	}

	return name, kind, nil
}

func validParamName(name string) bool {
	if name == "" {
		return false
	}
	for i, r := range name {
		switch {
		case r == '_', r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z':
		case r >= '0' && r <= '9' && i > 0:
		default:
			return false
		}
	}

	return true
}

// String returns the source of the pattern.
func (p *Pattern) String() string { return p.source }

// Params returns the parameter names in order of appearance.
func (p *Pattern) Params() []string { return append([]string(nil), p.params...) }

// Match reports whether path matches the pattern and returns the captured
// parameters. An optional parameter that is absent is captured as "".
func (p *Pattern) Match(path string) (map[string]string, bool) {
	m := &matcher{p: p, path: path, failed: map[[2]int]bool{}, vals: make([]string, len(p.tokens))}
	if !m.run(0, 0) {
		return nil, false
	}
	out := make(map[string]string, len(p.params))
	for i, t := range p.tokens {
		if t.kind >= tokParam {
			out[t.text] = m.vals[i]
		}
	}

	return out, true
}

type matcher struct {
	p      *Pattern
	path   string
	failed map[[2]int]bool
	vals   []string
}

func (m *matcher) run(ti, pos int) bool {
	if ti == len(m.p.tokens) {
		return pos == len(m.path)
	}
	key := [2]int{ti, pos}
	if m.failed[key] {
		return false
	}
	if m.step(ti, pos) {
		return true
	}
	m.failed[key] = true

	return false
}

func (m *matcher) step(ti, pos int) bool {
	tok := m.p.tokens[ti]
	rest := m.path[pos:]

	switch tok.kind {
	case tokLiteral:
		return strings.HasPrefix(rest, tok.text) && m.run(ti+1, pos+len(tok.text))
	case tokStar:
		if ti+1 < len(m.p.tokens) && m.p.tokens[ti+1].kind == tokLiteral {
			lit := m.p.tokens[ti+1].text
			for off := 0; off <= len(rest); {
				i := strings.Index(rest[off:], lit)
				if i < 0 {
					return false
				}
				if m.run(ti+1, pos+off+i) {
					return true
				}
				off += i + 1
			}

			return false
		}
		for end := pos; end <= len(m.path); end++ {
			if m.run(ti+1, end) {
				return true
			}
		}

		return false
	case tokParam:
		end := len(m.path)
		if i := strings.IndexByte(rest, '/'); i >= 0 {
			end = pos + i
		}
		if end == pos {
			return false
		}
		m.vals[ti] = m.path[pos:end]

		return m.run(ti+1, end)
	case tokOptional:
		switch {
		case rest == "":
			m.vals[ti] = ""
		case rest[0] == '/' && !strings.Contains(rest[1:], "/"):
			m.vals[ti] = rest[1:]
		default:
			return false
		}

		return m.run(ti+1, len(m.path))
	case tokCatchAll:
		if rest == "" {
			return false
		}
		m.vals[ti] = rest

		return m.run(ti+1, len(m.path))
	}

	return false
}

// moreSpecific reports whether a should be tried before b: more literal
// segments first, then fewer "*" wildcards, no catch-all before a catch-all,
// required before optional, longer source first, then alphabetical.
func (a *Pattern) moreSpecific(b *Pattern) bool {
	switch {
	case a.literals != b.literals:
		return a.literals > b.literals
	case a.stars != b.stars:
		return a.stars < b.stars
	case a.catchAll != b.catchAll:
		return !a.catchAll
	case a.optional != b.optional:
		return !a.optional
	case len(a.source) != len(b.source):
		return len(a.source) > len(b.source)
	}

	return a.source < b.source
}

// SortPatterns orders patterns from the most to the least specific, the order
// MemorySource tries them in. The order is deterministic.
func SortPatterns(patterns []*Pattern) {
	sort.SliceStable(patterns, func(i, j int) bool { return patterns[i].moreSpecific(patterns[j]) })
}

// piece is a part of a target template: literal text or a placeholder.
type piece struct {
	text    string
	isParam bool
	query   bool // the placeholder sits in the query string
	at      int  // byte offset in the template
}

// parseTemplate splits to into literals and "{name}" placeholders.
func parseTemplate(to string) ([]piece, error) {
	var (
		out   []piece
		start int
		query bool
	)
	for i := 0; i < len(to); i++ {
		switch to[i] {
		case '?':
			query = true
		case '#':
			query = false
		case '}':
			return nil, wrap(ErrInvalidPattern, "%q: unmatched } at position %d", to, i)
		case '{':
			end := strings.IndexByte(to[i:], '}')
			if end < 0 {
				return nil, wrap(ErrInvalidPattern, "%q: unclosed { at position %d", to, i)
			}
			name := to[i+1 : i+end]
			if !validParamName(name) {
				return nil, wrap(ErrInvalidPattern, "%q: %q is not a valid placeholder, use {name}", to, "{"+name+"}")
			}
			if i > start {
				out = append(out, piece{text: to[start:i], at: start})
			}
			out = append(out, piece{text: name, isParam: true, query: query, at: i})
			i += end
			start = i + 1
		}
	}
	if start < len(to) {
		out = append(out, piece{text: to[start:], at: start})
	}

	return out, nil
}

// authorityEnd returns the offset where the path of an absolute or
// protocol-relative URL starts, or 0 for a plain path.
func authorityEnd(to string) int {
	rest, base := to, 0
	if _, ok := scheme(to); ok {
		i := strings.Index(to, "://")
		if i < 0 {
			return len(to)
		}
		rest, base = to[i+3:], i+3
	} else if strings.HasPrefix(to, "//") {
		rest, base = to[2:], 2
	} else {
		return 0
	}
	if i := strings.IndexAny(rest, "/?#"); i >= 0 {
		return base + i
	}

	return len(to)
}

// validateTemplate checks the placeholders of to against the parameter names
// of From. A target without placeholders is always valid here.
func validateTemplate(to string, params []string) error {
	pieces, err := parseTemplate(to)
	if err != nil {
		return err
	}
	known := map[string]bool{}
	for _, n := range params {
		known[n] = true
	}
	end := authorityEnd(to)
	for _, pc := range pieces {
		if !pc.isParam {
			continue
		}
		if !known[pc.text] {
			return wrap(ErrUnknownParam, "{%s} in %q is not a parameter of from", pc.text, to)
		}
		if pc.at == 0 || pc.at < end || (end == 0 && !strings.HasPrefix(to, "/")) {
			return wrap(ErrUnsafeTarget, "%q: a placeholder may not decide the scheme or host, put it after a path starting with /", to)
		}
	}

	return nil
}

// ExpandTarget replaces the "{name}" placeholders of the target template to
// with params. Every value is URL-escaped (path segment escaping, query
// escaping after "?"), a "/" inside a catch-all value is kept as a separator
// with empty, "." and ".." segments refused, so a value can never change the
// scheme or host of the target. It returns an error wrapping ErrUnknownParam
// for a placeholder without a value, ErrInvalidPattern for malformed braces
// and ErrUnsafeTarget when a value or the result is unsafe. A target without
// braces is returned as it is.
func ExpandTarget(to string, params map[string]string) (string, error) {
	if !strings.ContainsAny(to, "{}") {
		return to, nil
	}
	pieces, err := parseTemplate(to)
	if err != nil {
		return "", err
	}
	end := authorityEnd(to)
	var b strings.Builder
	for _, pc := range pieces {
		if !pc.isParam {
			b.WriteString(pc.text)

			continue
		}
		v, ok := params[pc.text]
		if !ok {
			return "", wrap(ErrUnknownParam, "{%s} in %q has no value", pc.text, to)
		}
		if pc.at == 0 || pc.at < end || (end == 0 && !strings.HasPrefix(to, "/")) {
			return "", wrap(ErrUnsafeTarget, "%q: a placeholder may not decide the scheme or host", to)
		}
		esc, ok := escapeValue(v, pc.query)
		if !ok {
			return "", wrap(ErrUnsafeTarget, "the value %q of {%s} is not allowed in a redirect target", v, pc.text)
		}
		b.WriteString(esc)
	}

	out := b.String()
	if !IsSafeTarget(out) || (strings.HasPrefix(out, "//") && !strings.HasPrefix(to, "//")) {
		return "", wrap(ErrUnsafeTarget, "%q expands to an unsafe target", out)
	}

	return out, nil
}

func escapeValue(v string, query bool) (string, bool) {
	if query {
		return url.QueryEscape(v), true
	}
	segs := strings.Split(v, "/")
	out := segs[:0]
	for _, s := range segs {
		switch s {
		case "":
			continue
		case ".", "..":
			return "", false
		}
		out = append(out, url.PathEscape(s))
	}

	return strings.Join(out, "/"), true
}
