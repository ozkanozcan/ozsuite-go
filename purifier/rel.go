package purifier

import (
	"slices"
	"strings"
	"unicode/utf8"
)

// relRules are the per-link rel rules of a compiled profile: a value for
// external links only and author tokens that are kept. They are nil when the
// profile uses neither, and the sanitizer then relies on bluemonday's
// RequireNoFollowOnLinks and RequireNoReferrerOnLinks as before.
type relRules struct {
	// external are the tokens only external links get.
	external []string
	// all are the profile's tokens for every link that has an href.
	all []string
	// hosts are the normalized internal hosts.
	hosts map[string]struct{}
	// keep are the author rel tokens that survive.
	keep map[string]struct{}
}

// newRelRules returns the rules for p, or nil when p needs none.
func newRelRules(p Profile) *relRules {
	if p.externalRel == "" && len(p.keepRel) == 0 {
		return nil
	}

	rules := &relRules{
		external: relTokens(p.externalRel),
		hosts:    make(map[string]struct{}, len(p.internalHosts)),
		keep:     make(map[string]struct{}, len(p.keepRel)),
	}
	for _, host := range p.internalHosts {
		rules.hosts[host] = struct{}{}
	}
	for _, token := range p.keepRel {
		rules.keep[token] = struct{}{}
	}

	if p.noFollow {
		rules.all = append(rules.all, "nofollow")
	}
	// Without an external value the profile's "every link" rel stays what it
	// always was. With one it is replaced: no implicit noreferrer.
	if p.externalRel == "" && (!p.keepReferrer || p.target != TargetStrip) {
		rules.all = append(rules.all, "noreferrer")
	}

	return rules
}

// isASCIISpace reports the whitespace that separates rel tokens.
func isASCIISpace(r rune) bool {
	return r == ' ' || r == '\t' || r == '\n' || r == '\f' || r == '\r'
}

// asciiLower lowercases ASCII letters only. strings.ToLower would also map
// characters such as the Kelvin sign to ASCII letters.
func asciiLower(s string) string {
	for i := 0; i < len(s); i++ {
		if s[i] >= 'A' && s[i] <= 'Z' {
			b := []byte(s)
			for j := i; j < len(b); j++ {
				if b[j] >= 'A' && b[j] <= 'Z' {
					b[j] += 'a' - 'A'
				}
			}

			return string(b)
		}
	}

	return s
}

// relTokens splits value at ASCII whitespace and lowercases the parts.
func relTokens(value string) []string {
	fields := strings.FieldsFunc(value, isASCIISpace)
	for i, field := range fields {
		fields[i] = asciiLower(field)
	}

	return fields
}

// linkAttributes is what the rewriter learned about one link while reading its
// attributes. The first occurrence of an attribute wins, like in a browser.
type linkAttributes struct {
	href, target, rel          string
	hasHref, hasTarget, hasRel bool
}

func (l *linkAttributes) note(key, value string) {
	switch key {
	case "href":
		if !l.hasHref {
			l.href, l.hasHref = value, true
		}
	case "target":
		if !l.hasTarget {
			l.target, l.hasTarget = value, true
		}
	case "rel":
		if !l.hasRel {
			l.rel, l.hasRel = value, true
		}
	}
}

// value returns the final rel value of a link, "" for no attribute. The
// profile's own tokens come first, then noopener for a link that opens a new
// tab (whatever its href), then the author's tokens that are on the allow list.
func (r *relRules) value(l linkAttributes) string {
	var rel []string
	if l.hasHref {
		if len(r.external) > 0 && r.isExternal(l.href) {
			rel = append(rel, r.external...)
		}
		rel = append(rel, r.all...)
	}
	if l.hasTarget && strings.EqualFold(strings.TrimSpace(l.target), "_blank") {
		rel = append(rel, "noopener")
	}
	if l.hasRel && len(r.keep) > 0 {
		for _, token := range relTokens(l.rel) {
			if _, ok := r.keep[token]; ok {
				rel = append(rel, token)
			}
		}
	}

	seen := make(map[string]struct{}, len(rel))
	kept := rel[:0]
	for _, token := range rel {
		token = asciiLower(token)
		if _, dup := seen[token]; !dup {
			seen[token] = struct{}{}
			kept = append(kept, token)
		}
	}

	return strings.Join(kept, " ")
}

// isExternal reports whether href leaves the site.
//
// Internal are relative references, mailto: and tel: links, and http, https,
// ftp, ws and wss URLs (or //host) whose host is listed. Everything else is
// external: other hosts, look-alikes, schemes without a host, and anything
// that cannot be classified with certainty. The error side is always
// "external", which only ever adds a rel value.
//
// The href is read the way a browser's URL parser reads it (WHATWG URL), not
// the way net/url does: leading and trailing C0 controls and spaces and every
// tab and newline are removed, a backslash counts as a slash for the schemes
// above, extra slashes before the host are skipped and the host ends at the
// first slash, backslash, question mark or hash.
func (r *relRules) isExternal(href string) bool {
	href = strings.TrimFunc(href, func(c rune) bool { return c <= 0x20 })
	href = strings.Map(func(c rune) rune {
		if c == '\t' || c == '\n' || c == '\r' {
			return -1
		}

		return c
	}, href)

	scheme, rest, ok := splitScheme(href)
	if !ok {
		if hasTwoSlashes(href) {
			return r.hostIsExternal(href)
		}

		return false
	}

	switch scheme {
	case "mailto", "tel":
		// A real mailto: or tel: URL has no authority.
		return strings.HasPrefix(rest, "//")
	case "http", "https", "ftp", "ws", "wss":
		// With one slash or none, the meaning depends on the page the link is
		// on, so it is not certain.
		if hasTwoSlashes(rest) {
			return r.hostIsExternal(rest)
		}
	}

	return true
}

func isSlash(b byte) bool { return b == '/' || b == '\\' }

func hasTwoSlashes(s string) bool { return len(s) >= 2 && isSlash(s[0]) && isSlash(s[1]) }

// splitScheme splits "scheme:rest". It reports false when href does not start
// with a scheme, in which case it is a relative reference.
func splitScheme(href string) (scheme, rest string, ok bool) {
	for i := 0; i < len(href); i++ {
		c := href[i]
		switch {
		case isASCIILetter(c):
		case i > 0 && (isASCIIDigit(c) || c == '+' || c == '-' || c == '.'):
		case i > 0 && c == ':':
			return asciiLower(href[:i]), href[i+1:], true
		default:
			return "", "", false
		}
	}

	return "", "", false
}

// hostIsExternal reads the authority after the slashes of s and reports
// whether its host is not listed.
func (r *relRules) hostIsExternal(s string) bool {
	host, ok := hostOfAuthority(s)
	if !ok {
		return true
	}
	_, internal := r.hosts[host]

	return !internal
}

// hostOfAuthority returns the normalized host of s, which starts at the
// slashes (or the host) of a URL. It fails for IPv6 literals, a bad port, an
// empty or forbidden host.
func hostOfAuthority(s string) (string, bool) {
	s = strings.TrimLeft(s, `/\`)
	if end := strings.IndexAny(s, `/\?#`); end >= 0 {
		s = s[:end]
	}
	if at := strings.LastIndexByte(s, '@'); at >= 0 {
		s = s[at+1:]
	}
	if strings.HasPrefix(s, "[") {
		return "", false
	}
	if colon := strings.IndexByte(s, ':'); colon >= 0 {
		if !validPort(s[colon+1:]) {
			return "", false
		}
		s = s[:colon]
	}

	return normalizeHost(s)
}

func validPort(port string) bool {
	if len(port) > 5 {
		port = strings.TrimLeft(port, "0")
	}
	if len(port) > 5 {
		return false
	}
	n := 0
	for i := 0; i < len(port); i++ {
		if !isASCIIDigit(port[i]) {
			return false
		}
		n = n*10 + int(port[i]-'0')
	}

	return n <= 65535
}

// normalizeHost percent-decodes, lowercases (ASCII only) and strips trailing
// dots. A host that a browser would refuse fails. Internationalized names are
// compared as written: they are never mapped to their punycode form, so only
// the same spelling matches.
func normalizeHost(host string) (string, bool) {
	var decoded strings.Builder
	for i := 0; i < len(host); i++ {
		if host[i] == '%' && i+2 < len(host) && isHex(host[i+1]) && isHex(host[i+2]) {
			decoded.WriteByte(unhex(host[i+1])<<4 | unhex(host[i+2]))
			i += 2

			continue
		}
		decoded.WriteByte(host[i])
	}

	out := decoded.String()
	if !utf8.ValidString(out) {
		return "", false
	}
	for _, c := range out {
		if c <= 0x20 || c == 0x7f || strings.ContainsRune(`#%/:<>?@[\]^|`, c) {
			return "", false
		}
	}

	out = strings.TrimRight(asciiLower(out), ".")

	return out, out != ""
}

func isHex(b byte) bool { return isASCIIDigit(b) || b >= 'a' && b <= 'f' || b >= 'A' && b <= 'F' }

func unhex(b byte) byte {
	switch {
	case b >= 'a':
		return b - 'a' + 10
	case b >= 'A':
		return b - 'A' + 10
	}

	return b - '0'
}

// normalizeHostEntries normalizes the host list of a profile. An entry is a
// host or a URL; entries that are not a usable host are dropped.
func normalizeHostEntries(entries []string) []string {
	out := make([]string, 0, len(entries))
	for _, entry := range entries {
		entry = strings.TrimSpace(entry)
		if i := strings.Index(entry, "://"); i >= 0 {
			entry = entry[i+3:]
		}
		if host, ok := hostOfAuthority(entry); ok {
			out = append(out, host)
		}
	}

	slices.Sort(out)

	return slices.Compact(out)
}
