package localization

import "strings"

// Locale describes one supported locale, like an entry of the supportedLocales
// array of the PHP package.
type Locale struct {
	// Code is the locale key, such as "en" or "pt-BR". It is the value
	// compared with the first URL segment (see Config.Mapping for aliases).
	Code string
	// Name is the English name, such as "Spanish".
	Name string
	// Native is the name in the language itself, such as "español".
	Native string
	// Script is the ISO 15924 script code, such as "Latn" or "Arab".
	Script string
	// Regional is the platform locale, such as "es_ES". It also takes part in
	// language negotiation.
	Regional string
	// Lang is the language tag used when negotiating with Accept-Language.
	// Empty means Code.
	Lang string
	// Dir overrides the text direction ("ltr" or "rtl"). Empty derives it from Script.
	Dir string
}

// Direction returns "rtl" or "ltr". An explicit Dir wins; otherwise the
// scripts Arab, Hebr, Mong, Tfng and Thaa are right to left.
func (l Locale) Direction() string {
	if l.Dir != "" {
		return l.Dir
	}
	switch l.Script {
	case "Arab", "Hebr", "Mong", "Tfng", "Thaa":
		return "rtl"
	default:
		return "ltr"
	}
}

// Tag returns the language tag for hreflang attributes and Accept-Language
// matching: Lang, or Code.
func (l Locale) Tag() string {
	if l.Lang != "" {
		return l.Lang
	}
	return l.Code
}

// canonicalize imitates intl's Locale::canonicalize for the common shapes:
// "en-gb", "en_GB" and "EN-gb" become "en_GB", "zh-hans-cn" becomes
// "zh_Hans_CN". Other input is returned with "-" replaced by "_".
func canonicalize(tag string) string {
	tag = strings.TrimSpace(strings.ReplaceAll(tag, "-", "_"))
	if tag == "" || tag == "*" {
		return tag
	}
	parts := strings.Split(tag, "_")
	for i, p := range parts {
		switch {
		case i == 0:
			parts[i] = strings.ToLower(p)
		case len(p) == 4:
			parts[i] = strings.ToUpper(p[:1]) + strings.ToLower(p[1:])
		case len(p) == 2 || len(p) == 3:
			parts[i] = strings.ToUpper(p)
		}
	}
	return strings.Join(parts, "_")
}
