package agent

import (
	"sort"
	"strconv"
	"strings"
)

// ParseAcceptLanguage returns the languages of an Accept-Language header value,
// lower-cased and sorted by quality value, highest first. Languages with the
// same quality keep their order in the header, and a language that appears
// twice keeps its first position with its last quality, as the PHP package
// does. Empty parts are skipped and an invalid quality counts as 0.
func ParseAcceptLanguage(header string) []string {
	if strings.TrimSpace(header) == "" {
		return nil
	}

	type entry struct {
		lang string
		q    float64
	}
	var list []entry
	index := map[string]int{}

	for _, piece := range strings.Split(header, ",") {
		parts := strings.Split(piece, ";")
		lang := strings.ToLower(strings.TrimSpace(parts[0]))
		if lang == "" {
			continue
		}
		q := 1.0
		if len(parts) > 1 && strings.TrimSpace(parts[1]) != "" {
			v := strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(parts[1]), "q="))
			f, err := strconv.ParseFloat(v, 64)
			if err != nil {
				f = 0
			}
			q = f
		}
		if i, ok := index[lang]; ok {
			list[i].q = q

			continue
		}
		index[lang] = len(list)
		list = append(list, entry{lang, q})
	}

	sort.SliceStable(list, func(i, j int) bool { return list[i].q > list[j].q })
	out := make([]string, len(list))
	for i, e := range list {
		out[i] = e.lang
	}

	return out
}
