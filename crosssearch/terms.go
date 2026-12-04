package crosssearch

import (
	"strings"
	"unicode"
)

// ParseTerms splits input into search terms. Terms are separated by white
// space; a term in double quotes may hold spaces, and a doubled quote inside
// it is a quote character:
//
//	ParseTerms(`laravel "full text" php`) // [laravel, full text, php]
//
// Empty terms are dropped. The PHP package splits with str_getcsv on spaces
// only, and drops a term "0"; this keeps it.
func ParseTerms(input string) []string {
	var terms []string
	var cur strings.Builder
	runes := []rune(input)
	started, quoted := false, false
	flush := func() {
		if cur.Len() > 0 {
			terms = append(terms, cur.String())
		}
		cur.Reset()
		started, quoted = false, false
	}
	for i := 0; i < len(runes); i++ {
		r := runes[i]
		switch {
		case quoted:
			if r == '"' {
				if i+1 < len(runes) && runes[i+1] == '"' {
					cur.WriteRune('"')
					i++
				} else {
					quoted = false
				}
			} else {
				cur.WriteRune(r)
			}
		case unicode.IsSpace(r):
			flush()
		case r == '"' && !started:
			started, quoted = true, true
		default:
			started = true
			cur.WriteRune(r)
		}
	}
	flush()
	return terms
}

// dropFirstRune returns s without its first character.
func dropFirstRune(s string) string {
	for i := range s {
		if i > 0 {
			return s[i:]
		}
	}
	return ""
}

// escapeLike escapes the characters LIKE treats as wildcards with !.
func escapeLike(s string) string {
	return strings.NewReplacer("!", "!!", "%", "!%", "_", "!_").Replace(s)
}
