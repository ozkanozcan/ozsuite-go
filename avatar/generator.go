package avatar

import (
	"strings"
	"unicode"
	"unicode/utf8"
)

// Generator turns a name into the initials drawn on the avatar. Implement it
// to replace the default rules (the generator option of laravolt/avatar).
type Generator interface {
	Make(name string, length int, uppercase, ascii, rtl bool) string
}

// DefaultGenerator follows the rules of laravolt/avatar: an email address
// becomes its local part with dots read as spaces; one word gives its first
// length characters, several words give the first character of each; ascii
// transliterates first; uppercase and rtl apply last. Whitespace is trimmed
// and runs of whitespace count as one separator.
type DefaultGenerator struct{}

// Make builds at most length initials from name.
func (DefaultGenerator) Make(name string, length int, uppercase, ascii, rtl bool) string {
	text := name

	if isEmail(strings.TrimSpace(name)) {
		local, _, _ := strings.Cut(strings.TrimSpace(name), "@")
		text = strings.ReplaceAll(local, ".", " ")
	}

	if ascii {
		text = ASCII(text)
	}

	words := strings.Fields(text)

	var initials []rune

	switch len(words) {
	case 0:
	case 1:
		initials = []rune(words[0])
	default:
		for _, word := range words {
			r, _ := utf8.DecodeRuneInString(word)
			initials = append(initials, r)
		}
	}

	if length < 0 {
		length = 0
	}

	if len(initials) > length {
		initials = initials[:length]
	}

	out := string(initials)

	if uppercase {
		out = strings.ToUpper(out)
	}

	if rtl {
		r := []rune(out)
		for i, j := 0, len(r)-1; i < j; i, j = i+1, j-1 {
			r[i], r[j] = r[j], r[i]
		}

		out = string(r)
	}

	return out
}

// isEmail is a pragmatic check for local@domain.tld, close to what PHP's
// FILTER_VALIDATE_EMAIL accepts.
func isEmail(text string) bool {
	local, domain, ok := strings.Cut(text, "@")
	if !ok || local == "" || len(local) > 64 || strings.HasPrefix(local, ".") || strings.HasSuffix(local, ".") ||
		strings.Contains(local, "..") {
		return false
	}

	for _, r := range local {
		if r > unicode.MaxASCII || !(unicode.IsLetter(r) || unicode.IsDigit(r) || strings.ContainsRune("!#$%&'*+/=?^_`{|}~.-", r)) {
			return false
		}
	}

	labels := strings.Split(domain, ".")
	if len(labels) < 2 {
		return false
	}

	for _, label := range labels {
		if label == "" || len(label) > 63 || strings.HasPrefix(label, "-") || strings.HasSuffix(label, "-") {
			return false
		}

		for _, r := range label {
			if r > unicode.MaxASCII || !(unicode.IsLetter(r) || unicode.IsDigit(r) || r == '-') {
				return false
			}
		}
	}

	return true
}
