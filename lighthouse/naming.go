package lighthouse

import (
	"strings"
	"unicode"
)

// Studly converts blog_post or blogPost to BlogPost, as Laravel's Str::studly does.
func Studly(value string) string {
	var b strings.Builder
	upper := true
	for _, r := range value {
		if r == '_' || r == '-' || r == ' ' {
			upper = true
			continue
		}
		if upper {
			b.WriteRune(unicode.ToUpper(r))
			upper = false
		} else {
			b.WriteRune(r)
		}
	}
	return b.String()
}

// Snake converts BlogPost or blogPost to blog_post, as Laravel's Str::snake does.
func Snake(value string) string {
	runes := []rune(value)
	var b strings.Builder
	for i, r := range runes {
		switch {
		case unicode.IsUpper(r):
			prevLower := i > 0 && (unicode.IsLower(runes[i-1]) || unicode.IsDigit(runes[i-1]))
			nextLower := i+1 < len(runes) && unicode.IsLower(runes[i+1])
			prevUpper := i > 0 && unicode.IsUpper(runes[i-1])
			if i > 0 && (prevLower || (prevUpper && nextLower)) && !strings.HasSuffix(b.String(), "_") {
				b.WriteByte('_')
			}
			b.WriteRune(unicode.ToLower(r))
		case r == '-' || r == ' ':
			b.WriteByte('_')
		default:
			b.WriteRune(r)
		}
	}
	return b.String()
}

var (
	uncountable = map[string]bool{
		"data": true, "equipment": true, "information": true, "media": true,
		"metadata": true, "news": true, "series": true, "species": true,
	}
	irregularPlural = [][2]string{
		{"person", "people"}, {"man", "men"}, {"woman", "women"}, {"child", "children"},
		{"mouse", "mice"}, {"goose", "geese"}, {"foot", "feet"}, {"tooth", "teeth"},
	}
)

// Plural returns the English plural of a lowercase word with the regular rules Laravel's pluralizer
// applies most often.
func Plural(word string) string {
	if uncountable[word] {
		return word
	}
	for _, pair := range irregularPlural {
		if word == pair[0] {
			return pair[1]
		}
		if strings.HasSuffix(word, "_"+pair[0]) {
			return strings.TrimSuffix(word, pair[0]) + pair[1]
		}
	}
	if len(word) > 1 && strings.HasSuffix(word, "y") && !strings.ContainsRune("aeiou", rune(word[len(word)-2])) {
		return word[:len(word)-1] + "ies"
	}
	for _, suffix := range []string{"s", "x", "z", "ch", "sh"} {
		if strings.HasSuffix(word, suffix) {
			return word + "es"
		}
	}
	return word + "s"
}

// Singular returns the English singular of a lowercase plural word, undoing Plural for regular words.
func Singular(word string) string {
	for _, pair := range irregularPlural[:4] {
		if word == pair[1] {
			return pair[0]
		}
	}
	switch {
	case strings.HasSuffix(word, "ies"):
		return strings.TrimSuffix(word, "ies") + "y"
	case strings.HasSuffix(word, "sses"), strings.HasSuffix(word, "xes"), strings.HasSuffix(word, "zes"),
		strings.HasSuffix(word, "ches"), strings.HasSuffix(word, "shes"):
		return word[:len(word)-2]
	case strings.HasSuffix(word, "ss"):
		return word
	case strings.HasSuffix(word, "s"):
		return word[:len(word)-1]
	}
	return word
}

// TableFor returns the table Laravel would use for a model class: BlogPost to blog_posts.
func TableFor(typeName string) string {
	snake := Snake(typeName)
	if i := strings.LastIndexByte(snake, '_'); i >= 0 {
		return snake[:i+1] + Plural(snake[i+1:])
	}
	return Plural(snake)
}

// enumValueName turns a column into an enum value name: created_at to CREATED_AT.
func enumValueName(column string) string {
	upper := strings.ToUpper(Snake(column))
	var b strings.Builder
	for _, r := range upper {
		if (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '_' {
			b.WriteRune(r)
		}
	}
	out := b.String()
	if out != "" && out[0] >= '0' && out[0] <= '9' {
		out = "_" + out
	}
	return out
}

// classBasename returns the last segment of a PHP-style class name such as App\Models\User.
func classBasename(class string) string {
	if i := strings.LastIndexAny(class, `\/:`); i >= 0 {
		return class[i+1:]
	}
	return class
}
