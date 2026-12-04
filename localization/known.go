package localization

// Known returns the locale of the built-in table (the 297 entries of the PHP
// package's example configuration) for code, such as "tr" or "pt-BR".
func Known(code string) (Locale, bool) {
	for _, l := range known {
		if l.Code == code {
			return l, true
		}
	}
	return Locale{}, false
}

// Pick returns the built-in locales for the codes, in the order given. A code
// that the table does not have is returned in missing, so a typo in
// configuration can be reported.
func Pick(codes ...string) (locales []Locale, missing []string) {
	for _, code := range codes {
		if l, ok := Known(code); ok {
			locales = append(locales, l)
		} else {
			missing = append(missing, code)
		}
	}
	return locales, missing
}

// KnownCodes lists the codes of the built-in table.
func KnownCodes() []string {
	codes := make([]string, len(known))
	for i, l := range known {
		codes[i] = l.Code
	}
	return codes
}
