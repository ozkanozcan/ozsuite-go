package redirects

import (
	"strings"
)

// GlobMatch reports whether text matches the glob pattern, as PHP's
// fnmatch() does without flags: "*" matches any run of characters (including
// "/"), "?" one character, "[abc]", "[a-z]" and "[!abc]" a character class and
// "\" escapes. The comparison ignores letter case, so "*.css" also ignores
// STYLE.CSS.
func GlobMatch(pattern, text string) bool {
	return globMatch([]rune(strings.ToLower(pattern)), []rune(strings.ToLower(text)))
}

func globMatch(pattern, text []rune) bool {
	p, t := 0, 0
	starP, starT := -1, 0

	for t < len(text) {
		next := -1
		switch {
		case p < len(pattern) && pattern[p] == '*':
			starP, starT = p, t
			p++

			continue
		case p < len(pattern) && pattern[p] == '?':
			next = p + 1
		case p < len(pattern) && pattern[p] == '[':
			next = globClass(pattern, p, text[t])
		case p+1 < len(pattern) && pattern[p] == '\\':
			if pattern[p+1] == text[t] {
				next = p + 2
			}
		case p < len(pattern):
			if pattern[p] == text[t] {
				next = p + 1
			}
		}

		switch {
		case next >= 0:
			p = next
			t++
		case starP >= 0:
			p = starP + 1
			starT++
			t = starT
		default:
			return false
		}
	}

	for ; p < len(pattern); p++ {
		if pattern[p] != '*' {
			return false
		}
	}

	return true
}

// globClass matches a "[...]" class starting at start against c and returns
// the index just after the class when c matches, or -1. An unterminated class
// never matches.
func globClass(pattern []rune, start int, c rune) int {
	i := start + 1
	negate := i < len(pattern) && (pattern[i] == '!' || pattern[i] == '^')
	if negate {
		i++
	}
	first := i
	matched := false

	for {
		if i >= len(pattern) {
			return -1
		}
		cur := pattern[i]
		if cur == ']' && i > first {
			if matched != negate {
				return i + 1
			}

			return -1
		}

		low := cur
		if cur == '\\' && i+1 < len(pattern) {
			i++
			low = pattern[i]
		}

		if i+2 < len(pattern) && pattern[i+1] == '-' && pattern[i+2] != ']' {
			if low <= c && c <= pattern[i+2] {
				matched = true
			}
			i += 3
		} else {
			if low == c {
				matched = true
			}
			i++
		}
	}
}
