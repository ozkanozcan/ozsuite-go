package modelfilter

import (
	"strings"
	"unicode"
)

// Studly converts "my_awesome-key" to "MyAwesomeKey": the first letter of every
// word is uppercased and "-", "_" and spaces split words (Laravel's Str::studly).
func Studly(value string) string {
	var sb strings.Builder
	for _, word := range strings.FieldsFunc(value, func(r rune) bool { return r == '-' || r == '_' || r == ' ' }) {
		sb.WriteString(upperFirst(word))
	}
	return sb.String()
}

// Camel converts "my_awesome_key" to "myAwesomeKey": [Studly] with a lowercase
// first letter (Laravel's Str::camel).
func Camel(value string) string { return lowerFirst(Studly(value)) }

// Snake converts "UserProfileFilter" to "user_profile_filter" (Laravel's
// Str::snake). Acronyms stay together: "APIUser" is "api_user".
func Snake(value string) string {
	runes := []rune(value)
	var sb strings.Builder
	for i, r := range runes {
		if r == '-' || r == ' ' {
			sb.WriteRune('_')
			continue
		}
		if !unicode.IsUpper(r) {
			sb.WriteRune(r)
			continue
		}
		if i > 0 {
			prev := runes[i-1]
			boundary := false
			switch {
			case prev == '_' || prev == '-' || prev == ' ':
			case unicode.IsLower(prev) || unicode.IsDigit(prev):
				boundary = true
			default:
				boundary = i+1 < len(runes) && unicode.IsLower(runes[i+1])
			}
			if boundary {
				sb.WriteRune('_')
			}
		}
		sb.WriteRune(unicode.ToLower(r))
	}
	return sb.String()
}

func upperFirst(word string) string {
	runes := []rune(word)
	if len(runes) == 0 {
		return ""
	}
	runes[0] = unicode.ToUpper(runes[0])
	return string(runes)
}

func lowerFirst(word string) string {
	runes := []rune(word)
	if len(runes) == 0 {
		return ""
	}
	runes[0] = unicode.ToLower(runes[0])
	return string(runes)
}

// FilterMethodName returns the method name an input key maps to. With dropID a
// trailing "_id" is removed ("company_id" is "company"), every "." is removed,
// and with camelCased the result is camel cased ("first_name" is "firstName").
// It is ModelFilter::getFilterMethod of the PHP package.
func FilterMethodName(key string, dropID, camelCased bool) string {
	if dropID {
		key = strings.TrimSuffix(key, "_id")
	}
	key = strings.ReplaceAll(key, ".", "")
	if camelCased {
		return Camel(key)
	}
	return key
}
