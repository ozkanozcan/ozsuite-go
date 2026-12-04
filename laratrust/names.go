package laratrust

import (
	"fmt"
	"strings"
)

// Names turns the role or permission names given to a check into a list. A
// string is split at "|" ("admin|editor"); a []string, a []any of strings or a
// fmt.Stringer list is taken as it is; nil is an empty list. Anything else
// panics: it is a programming mistake, like passing the wrong type to a typed
// API.
func Names(value any) []string {
	switch v := value.(type) {
	case nil:
		return nil
	case string:
		return strings.Split(v, "|")
	case []string:
		return append([]string(nil), v...)
	case []any:
		out := make([]string, 0, len(v))
		for _, item := range v {
			out = append(out, fmt.Sprint(item))
		}
		return out
	case fmt.Stringer:
		return []string{v.String()}
	}
	panic(fmt.Sprintf("laratrust: names must be a string or a []string, got %T", value))
}

// WildcardMatches matches name against pattern, where * matches any run of
// characters (like Laravel's Str::is). Case sensitive.
func WildcardMatches(pattern, name string) bool {
	if !strings.Contains(pattern, "*") {
		return pattern == name
	}
	parts := strings.Split(pattern, "*")
	rest, ok := strings.CutPrefix(name, parts[0])
	if !ok {
		return false
	}
	last := parts[len(parts)-1]
	for _, part := range parts[1 : len(parts)-1] {
		i := strings.Index(rest, part)
		if i < 0 {
			return false
		}
		rest = rest[i+len(part):]
	}
	if len(parts) == 1 {
		return rest == ""
	}
	return len(rest) >= len(last) && strings.HasSuffix(rest, last)
}
