package revisionable

import "strings"

// FormatValue formats value with the formatter that formats holds for key,
// like the PHP package's FieldFormatter. formats maps a column to
// "method:argument". A column without a formatter, a format without a colon
// and an unknown method return the value unchanged.
//
//	string:<strong>%s</strong>   %s is replaced by the value
//	boolean:No|Yes               false and true labels (default No, Yes)
//	options:search.On the search|network.In networks
//	                             label by value, "undefined" when unknown
//	datetime:m/d/Y g:i A         PHP date format, nil for an empty value
//	isEmpty:Nothing|%s           first label when the value is NULL or empty
//
// The datetime formats understand d D j l N S w z F m M n t L Y y a A g G h H
// i s u v e T P p O Z c r U, and a backslash escapes a character. A value that
// is not a date is returned unchanged.
func FormatValue(key string, value *string, formats map[string]string) *string {
	format, ok := formats[key]
	if !ok {
		return value
	}
	method, argument, found := strings.Cut(format, ":")
	if !found {
		return value
	}
	switch method {
	case "isEmpty":
		return Str(isEmpty(value, argument))
	case "boolean":
		return Str(boolean(truthy(value), argument))
	case "string":
		return Str(sprintf(argument, value))
	case "datetime":
		return datetime(value, argument)
	case "options":
		return Str(options(value, argument))
	}
	return value
}

// truthy is PHP's truthiness of a stored value: empty and "0" are false.
func truthy(value *string) bool {
	return value != nil && *value != "" && *value != "0"
}

// sprintf replaces %s (and %1$s) by value and %% by %.
func sprintf(format string, value *string) string {
	text := ""
	if value != nil {
		text = *value
	}
	var out strings.Builder
	rest := format
	for {
		i := strings.IndexByte(rest, '%')
		if i < 0 {
			break
		}
		out.WriteString(rest[:i])
		rest = rest[i+1:]
		switch {
		case strings.HasPrefix(rest, "%"):
			out.WriteByte('%')
			rest = rest[1:]
		case strings.HasPrefix(rest, "s"):
			out.WriteString(text)
			rest = rest[1:]
		case strings.HasPrefix(rest, "1$s"):
			out.WriteString(text)
			rest = rest[3:]
		default:
			out.WriteByte('%')
		}
	}
	out.WriteString(rest)
	return out.String()
}

func boolean(value bool, options string) string {
	no, yes := "No", "Yes"
	if parts := strings.Split(options, "|"); len(parts) == 2 {
		no, yes = parts[0], parts[1]
	}
	if value {
		return yes
	}
	return no
}

func isEmpty(value *string, options string) string {
	set := value != nil && *value != ""
	return sprintf(boolean(set, options), value)
}

func datetime(value *string, format string) *string {
	if value == nil || *value == "" || *value == "0" {
		return nil
	}
	if t, ok := parsePHPTime(*value); ok {
		return Str(t.format(format))
	}
	return value
}

func options(value *string, format string) string {
	labels := map[string]string{}
	for _, option := range strings.Split(format, "|") {
		parts := strings.Split(option, ".")
		if len(parts) >= 2 {
			labels[parts[0]] = parts[1]
		}
	}
	if value != nil {
		if label, ok := labels[*value]; ok {
			return label
		}
	}
	return "undefined"
}
