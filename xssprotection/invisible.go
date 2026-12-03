package xssprotection

import "regexp"

var (
	// URL encoded control characters: %00 to %08, %0b, %0c, %0e, %0f and
	// %10 to %1f. This is the url_encoded mode of voku's
	// remove_invisible_characters, which the PHP package uses.
	urlEncodedControl = regexp.MustCompile(`%0[0-8bcef]|%1[0-9a-f]`)
	// Control characters except tab, line feed and carriage return.
	controlChars = regexp.MustCompile("[\x00-\x08\x0B\x0C\x0E-\x1F\x7F]+")
)

// removeInvisible removes control characters, raw and URL encoded, from s.
func removeInvisible(s string) string {
	if !needsInvisibleCheck(s) {
		return s
	}
	// Repeat until stable, so that "%%0b0b" cannot rebuild an encoded control
	// character from the pieces that are left.
	for {
		next := controlChars.ReplaceAllString(urlEncodedControl.ReplaceAllString(s, ""), "")
		if next == s {
			return s
		}
		s = next
	}
}

func needsInvisibleCheck(s string) bool {
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c == '%' || c == 0x7F || (c < 0x20 && c != '\t' && c != '\n' && c != '\r') {
			return true
		}
	}

	return false
}
