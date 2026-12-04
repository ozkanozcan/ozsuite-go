package bouncer

import (
	"strings"
	"unicode"
)

// Humanize turns "edit_posts" or "edit-posts" into "Edit posts"; a pound sign
// gets a space before it.
func Humanize(value string) string {
	value = snake(strings.ReplaceAll(value, " ", "_"))
	var sb strings.Builder
	prevSep := false
	for _, r := range value {
		if r == '-' || r == '_' {
			if !prevSep {
				sb.WriteByte(' ')
			}
			prevSep = true
			continue
		}
		sb.WriteRune(r)
		prevSep = false
	}
	spaced := []rune(sb.String())
	var out []rune
	for i := 0; i < len(spaced); i++ {
		r := spaced[i]
		if r == '#' {
			if len(out) > 0 && out[len(out)-1] != ' ' {
				out = append(out, ' ')
			}
			out = append(out, '#')
			for i+1 < len(spaced) && spaced[i+1] == '#' {
				i++
			}
			continue
		}
		out = append(out, r)
	}
	if len(out) == 0 {
		return ""
	}
	out[0] = unicode.ToUpper(out[0])
	return string(out)
}

func snake(value string) string {
	var sb strings.Builder
	for i, r := range value {
		if unicode.IsUpper(r) {
			if i > 0 {
				sb.WriteByte('_')
			}
			sb.WriteRune(unicode.ToLower(r))
			continue
		}
		sb.WriteRune(r)
	}
	return sb.String()
}

var irregular = [][2]string{{"person", "people"}, {"man", "men"}, {"woman", "women"}, {"child", "children"},
	{"foot", "feet"}, {"tooth", "teeth"}, {"mouse", "mice"}, {"goose", "geese"}}

var uncountable = map[string]bool{"sheep": true, "fish": true, "deer": true, "series": true, "species": true,
	"equipment": true, "information": true, "news": true}

// Pluralize returns the English plural of a word: enough rules for model names.
func Pluralize(word string) string {
	if word == "" {
		return ""
	}
	lower := strings.ToLower(word)
	if uncountable[lower] {
		return word
	}
	for _, p := range irregular {
		if strings.HasSuffix(lower, p[0]) {
			cut := len(word) - len(p[0])
			rep := p[1]
			if unicode.IsUpper([]rune(word[cut:])[0]) {
				rep = strings.ToUpper(rep[:1]) + rep[1:]
			}
			return word[:cut] + rep
		}
	}
	switch {
	case strings.HasSuffix(lower, "y") && len(lower) > 1 && !strings.ContainsRune("aeiou", rune(lower[len(lower)-2])):
		return word[:len(word)-1] + "ies"
	case hasAnySuffix(lower, "s", "x", "z", "ch", "sh"):
		return word + "es"
	case strings.HasSuffix(lower, "fe"):
		return word[:len(word)-2] + "ves"
	case strings.HasSuffix(lower, "f") && !strings.HasSuffix(lower, "ff"):
		return word[:len(word)-1] + "ves"
	}
	return word + "s"
}

func hasAnySuffix(s string, suffixes ...string) bool {
	for _, x := range suffixes {
		if strings.HasSuffix(s, x) {
			return true
		}
	}
	return false
}

func basename(kind string) string {
	if i := strings.LastIndexAny(kind, `\/`); i >= 0 {
		return kind[i+1:]
	}
	return kind
}

// AbilityTitle is the title Bouncer gives a new ability.
func AbilityTitle(a Ability) string {
	wild := a.EntityType != nil && *a.EntityType == Wildcard
	switch {
	case a.Name == "*" && wild:
		if a.OnlyOwned {
			return "Manage everything owned"
		}
		return "All abilities"
	case a.Name == "*" && a.EntityType == nil:
		return "All simple abilities"
	case a.EntityType == nil:
		return Humanize(a.Name)
	}
	kind := *a.EntityType
	verb := a.Name
	if verb == "*" {
		verb = "manage"
	}
	switch {
	case a.OnlyOwned && a.Name != "*" && wild:
		return Humanize(a.Name + " everything owned")
	case !wild && a.EntityID == nil:
		return Humanize(verb + " " + Pluralize(basename(kind)))
	case !wild && a.EntityID != nil:
		return Humanize(verb + " " + basename(kind) + " #" + itoa(*a.EntityID))
	case a.Name != "*" && wild && a.EntityID == nil:
		return Humanize(a.Name + " everything")
	}
	return ""
}

// RoleTitle is the title Bouncer gives a new role.
func RoleTitle(name string) string { return Humanize(name) }
