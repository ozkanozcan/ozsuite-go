package localization

import (
	"sort"
	"strconv"
	"strings"
)

type match struct {
	tag string
	q   float64
}

// Negotiate picks the supported locale for an Accept-Language header, the way
// the PHP package's LanguageNegotiator does. Header values are tried by
// quality, then by their less specific forms ("pt-BR" also offers "pt"). A tag
// matches a locale by code, by Regional or by Lang. "*" answers the first
// supported locale. remoteHost (the REMOTE_HOST of CGI) may carry a country
// code TLD that names a locale. Nothing matching returns the default locale.
func (l *Localization) Negotiate(acceptLanguage, remoteHost string) string {
	matches := acceptedLanguages(acceptLanguage)
	for _, m := range matches {
		key := m.tag
		if _, ok := l.byCode[key]; ok {
			return key
		}
		if mapped, ok := l.cfg.Mapping[key]; ok {
			key = mapped
			if _, ok := l.byCode[key]; ok {
				return key
			}
		}
		canon := canonicalize(key)
		for _, loc := range l.locales {
			lang := canonicalize(loc.Tag())
			regional := ""
			if loc.Regional != "" {
				regional = canonicalize(loc.Regional)
			}
			if (regional != "" && regional == canon) || lang == canon {
				return loc.Code
			}
		}
	}
	for _, m := range matches {
		if m.tag == "*" {
			return l.locales[0].Code
		}
	}
	if remoteHost != "" {
		parts := strings.Split(remoteHost, ".")
		lang := strings.ToLower(parts[len(parts)-1])
		if _, ok := l.byCode[lang]; ok {
			return lang
		}
	}
	return l.cfg.DefaultLocale
}

// acceptedLanguages parses an Accept-Language header into tags ordered by
// quality, highest first. An entry without q is ranked by its position, so the
// first listed wins; "*/*" and "x*" forms rank last. Less specific forms of a
// tag are added just below it.
func acceptedLanguages(header string) []match {
	if strings.TrimSpace(header) == "" {
		return nil
	}
	var explicit []match
	index := map[string]int{}
	var generic []match
	gindex := map[string]int{}

	for _, option := range strings.Split(header, ",") {
		fields := strings.Split(option, ";")
		tag := strings.TrimSpace(fields[0])
		if tag == "" {
			continue
		}
		var q float64
		hasQ := false
		if len(fields) > 1 {
			raw := strings.TrimPrefix(strings.TrimSpace(fields[1]), "q=")
			q, _ = strconv.ParseFloat(raw, 64)
			hasQ = true
		} else if tag == "*/*" {
			q, hasQ = 0.01, true
		} else if strings.HasSuffix(tag, "*") {
			q, hasQ = 0.02, true
		}
		if !hasQ {
			q = float64(1000 - len(explicit))
		}
		if i, ok := index[tag]; ok {
			explicit[i].q = q
		} else {
			index[tag] = len(explicit)
			explicit = append(explicit, match{tag, q})
		}

		parts := strings.Split(tag, "-")
		for len(parts) > 1 {
			parts = parts[:len(parts)-1]
			q -= 0.001
			op := strings.Join(parts, "-")
			if i, ok := gindex[op]; ok {
				if generic[i].q > q {
					generic[i].q = q
				}
			} else {
				gindex[op] = len(generic)
				generic = append(generic, match{op, q})
			}
		}
	}

	// array_merge($generic, $explicit): generic keys first, explicit values win.
	merged := make([]match, 0, len(generic)+len(explicit))
	pos := map[string]int{}
	for _, m := range generic {
		pos[m.tag] = len(merged)
		merged = append(merged, m)
	}
	for _, m := range explicit {
		if i, ok := pos[m.tag]; ok {
			merged[i].q = m.q
			continue
		}
		pos[m.tag] = len(merged)
		merged = append(merged, m)
	}
	sort.SliceStable(merged, func(i, j int) bool { return merged[i].q > merged[j].q })
	return merged
}
