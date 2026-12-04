package agent

import (
	"regexp"
	"regexp/syntax"
	"strings"
	"sync"
)

// versionToken is Mobile Detect's VER: the characters of a version number.
const versionToken = `([\w._\+]+)`

// subject is a user agent and its lower-cased form, computed once per call.
type subject struct {
	ua    string
	lower string
}

func newSubject(ua string) subject { return subject{ua: ua, lower: asciiLower(ua)} }

// asciiLower lower-cases ASCII letters only, so byte offsets stay the same.
func asciiLower(s string) string {
	for i := 0; i < len(s); i++ {
		if c := s[i]; c >= 'A' && c <= 'Z' {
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

// alt is one alternative of a rule. RE2 runs a big alternation on a long
// user agent slowly, so every alternative is its own regular expression and a
// cheap substring check of its longest required literal runs first. When the
// alternative is only a literal, no regular expression is needed.
type alt struct {
	lit string
	re  *regexp.Regexp // nil when the alternative is exactly lit
}

func (a alt) match(s subject) bool {
	if a.lit != "" && !strings.Contains(s.lower, a.lit) {
		return false
	}
	if a.re == nil {
		return true
	}

	return a.re.MatchString(s.ua)
}

// find returns the start and end of the leftmost match, or nil.
func (a alt) find(s subject) []int {
	if a.lit != "" && !strings.Contains(s.lower, a.lit) {
		return nil
	}
	if a.re == nil {
		if i := strings.Index(s.lower, a.lit); i >= 0 {
			return []int{i, i + len(a.lit)}
		}

		return nil
	}

	return a.re.FindStringIndex(s.ua)
}

// compileAlts splits a pattern at its top-level "|" and compiles each part.
func compileAlts(pattern string) []alt {
	var alts []alt
	for _, part := range splitAlternatives(pattern) {
		alts = append(alts, compileAlt(part))
	}

	return alts
}

func compileAlt(part string) alt {
	const flags = `(?is)`
	re := regexp.MustCompile(flags + part)
	tree, err := syntax.Parse(flags+part, syntax.Perl)
	if err != nil {
		return alt{re: re}
	}
	if tree.Op == syntax.OpLiteral {
		return alt{lit: asciiLower(string(tree.Rune))}
	}

	return alt{lit: asciiLower(requiredLiteral(tree)), re: re}
}

// requiredLiteral returns the longest literal every match must contain, or "".
func requiredLiteral(re *syntax.Regexp) string {
	switch re.Op {
	case syntax.OpLiteral:
		return string(re.Rune)
	case syntax.OpCapture, syntax.OpPlus:
		return requiredLiteral(re.Sub[0])
	case syntax.OpRepeat:
		if re.Min >= 1 {
			return requiredLiteral(re.Sub[0])
		}
	case syntax.OpConcat:
		best := ""
		for _, sub := range re.Sub {
			if l := requiredLiteral(sub); len(l) > len(best) {
				best = l
			}
		}

		return best
	}

	return ""
}

// splitAlternatives splits a pattern at the "|" outside groups and classes.
func splitAlternatives(p string) []string {
	var parts []string
	depth, start := 0, 0
	inClass := false
	for i := 0; i < len(p); i++ {
		switch c := p[i]; {
		case c == '\\':
			i++
		case inClass:
			if c == ']' {
				inClass = false
			}
		case c == '[':
			inClass = true
			// A leading "]" or "^]" is a literal inside the class.
			if i+1 < len(p) && p[i+1] == '^' {
				i++
			}
			if i+1 < len(p) && p[i+1] == ']' {
				i++
			}
		case c == '(':
			depth++
		case c == ')':
			depth--
		case c == '|' && depth == 0:
			parts = append(parts, p[start:i])
			start = i + 1
		}
	}

	return append(parts, p[start:])
}

// matcher matches when any alternative does and no veto alternative does.
type matcher struct {
	alts []alt
	not  []alt
}

func (m matcher) match(s subject) bool {
	for _, a := range m.alts {
		if a.match(s) {
			for _, n := range m.not {
				if n.match(s) {
					return false
				}
			}

			return true
		}
	}

	return false
}

// rule is one named detection rule: it matches when any matcher does.
type rule struct {
	key      string
	matchers []matcher
}

func (r rule) match(s subject) bool {
	for _, m := range r.matchers {
		if m.match(s) {
			return true
		}
	}

	return false
}

// entry is one detection rule of the tables. Entries with the same key are
// merged into one rule, as jenssegers/agent's mergeRules does. A rule with
// except set does not match when except also matches.
type entry struct {
	key     string
	pattern string
	except  string
}

// mergeRules merges entry lists into ordered rules.
func mergeRules(lists ...[]entry) []rule {
	var order []string
	plain := map[string][]alt{}
	extra := map[string][]matcher{}
	seen := map[string]bool{}

	for _, list := range lists {
		for _, e := range list {
			if !seen[e.key] {
				seen[e.key] = true
				order = append(order, e.key)
			}
			if e.except != "" {
				extra[e.key] = append(extra[e.key], matcher{alts: compileAlts(e.pattern), not: compileAlts(e.except)})

				continue
			}
			plain[e.key] = append(plain[e.key], compileAlts(e.pattern)...)
		}
	}

	rules := make([]rule, 0, len(order))
	for _, key := range order {
		r := rule{key: key}
		if p := plain[key]; len(p) > 0 {
			r.matchers = append(r.matchers, matcher{alts: p})
		}
		r.matchers = append(r.matchers, extra[key]...)
		rules = append(rules, r)
	}

	return rules
}

var (
	rulesOnce sync.Once

	mobileRules    []rule // phone, tablet, operating system and mobile browser rules
	tabletRules    []rule
	browserRules   []rule // jenssegers/agent getBrowsers
	platformRules  []rule // jenssegers/agent getPlatforms
	deviceRules    []rule // desktop, phone, tablet and utility rules
	extendedByName map[string]rule
	versionRules   map[string][]*regexp.Regexp
)

func initRules() {
	rulesOnce.Do(func() {
		mobileRules = append(mobileRules, mergeRules(phoneDevices)...)
		mobileRules = append(mobileRules, mergeRules(tabletDevices)...)
		mobileRules = append(mobileRules, mergeRules(operatingSystems)...)
		mobileRules = append(mobileRules, mergeRules(browsers)...)

		tabletRules = mergeRules(tabletDevices)
		browserRules = mergeRules(additionalBrowsers, browsers)
		platformRules = mergeRules(operatingSystems, additionalOperatingSystems)
		deviceRules = mergeRules(desktopDevices, phoneDevices, tabletDevices, utilities)

		extendedByName = map[string]rule{}
		for _, r := range mergeRules(desktopDevices, phoneDevices, tabletDevices, operatingSystems,
			additionalOperatingSystems, browsers, additionalBrowsers, utilities) {
			extendedByName[strings.ToLower(r.key)] = r
		}

		versionRules = map[string][]*regexp.Regexp{}
		for _, p := range properties {
			for _, pattern := range p.patterns {
				re := regexp.MustCompile(`(?is)` + strings.ReplaceAll(pattern, "[VER]", versionToken))
				versionRules[p.key] = append(versionRules[p.key], re)
			}
		}
	})
}

func matchAny(rules []rule, s subject) bool {
	for _, r := range rules {
		if r.match(s) {
			return true
		}
	}

	return false
}

// firstKey returns the key of the first rule that matches, or "".
func firstKey(rules []rule, s subject) string {
	for _, r := range rules {
		if r.match(s) {
			return r.key
		}
	}

	return ""
}
