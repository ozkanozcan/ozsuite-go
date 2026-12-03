package xssprotection

import (
	"fmt"
	"regexp"
	"sort"
	"strings"
)

type bladePattern struct {
	source string
	re     *regexp.Regexp
}

// bladePatterns builds one pattern per delimiter pair, like the BladeEchoes
// cleaner of the PHP package: an optional "@" escape, the opening delimiter,
// the shortest content, the closing delimiter and an optional line break. The
// longest patterns go first, so "{{{ x }}}" is matched before "{{ x }}".
func bladePatterns(pairs [][2]string) ([]*regexp.Regexp, error) {
	patterns := make([]bladePattern, 0, len(pairs))
	for _, pair := range pairs {
		if pair[0] == "" || pair[1] == "" {
			return nil, fmt.Errorf("%w: a Blade echo delimiter is empty", ErrInvalidConfig)
		}
		source := fmt.Sprintf(`(?s)(@)?%s\s*(.+?)\s*%s(\r?\n)?`, regexp.QuoteMeta(pair[0]), regexp.QuoteMeta(pair[1]))
		re, err := regexp.Compile(source)
		if err != nil {
			return nil, fmt.Errorf("%w: %w", ErrInvalidConfig, err)
		}
		patterns = append(patterns, bladePattern{source: pair[0] + pair[1], re: re})
	}
	sort.SliceStable(patterns, func(i, j int) bool { return len(patterns[i].source) > len(patterns[j].source) })

	out := make([]*regexp.Regexp, len(patterns))
	for i, pattern := range patterns {
		out[i] = pattern.re
	}

	return out, nil
}

// removeEchoes removes the first kind of echo statement it finds, in every
// place where that exact statement occurs, like the PHP package does.
func (p *Protector) removeEchoes(s string) string {
	for _, re := range p.blade {
		if match := re.FindString(s); match != "" {
			return strings.ReplaceAll(s, match, "")
		}
	}

	return s
}
