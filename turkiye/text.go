package turkiye

import (
	"strings"
	"unicode"
)

// UpperTR uppercases s with the Turkish rules: i becomes İ and ı becomes I.
func UpperTR(s string) string {
	var b strings.Builder
	b.Grow(len(s))
	for _, r := range s {
		b.WriteRune(upperRune(r))
	}
	return b.String()
}

// LowerTR lowercases s with the Turkish rules: İ becomes i and I becomes ı.
func LowerTR(s string) string {
	var b strings.Builder
	b.Grow(len(s))
	for _, r := range s {
		b.WriteRune(lowerRune(r))
	}
	return b.String()
}

func upperRune(r rune) rune {
	switch r {
	case 'i':
		return 'İ'
	case 'ı':
		return 'I'
	}
	return unicode.ToUpper(r)
}

func lowerRune(r rune) rune {
	switch r {
	case 'İ':
		return 'i'
	case 'I':
		return 'ı'
	}
	return unicode.ToLower(r)
}

func isWordBreak(r rune) bool {
	if unicode.IsSpace(r) {
		return true
	}
	switch r {
	case '-', '/', '(', ')', '.', ',', ':', ';', '_':
		return true
	}
	return false
}

// TitleCaseTR puts the first letter of every word in uppercase and the rest in
// lowercase, with the Turkish rules: "ÇANKAYA MAHALLESİ" becomes "Çankaya
// Mahallesi". Words are split at whitespace, - / . , ( ) : ; and _. An
// apostrophe does not start a new word.
func TitleCaseTR(s string) string {
	var b strings.Builder
	b.Grow(len(s))
	atStart := true
	for _, r := range s {
		switch {
		case isWordBreak(r):
			b.WriteRune(r)
			atStart = true
		case unicode.IsLetter(r):
			if atStart {
				b.WriteRune(upperRune(r))
			} else {
				b.WriteRune(lowerRune(r))
			}
			atStart = false
		default:
			b.WriteRune(r)
			atStart = false
		}
	}
	return b.String()
}

func asciiRune(r rune) (rune, bool) {
	switch r {
	case 'ç', 'Ç':
		return 'c', true
	case 'ğ', 'Ğ':
		return 'g', true
	case 'ı', 'İ', 'î', 'Î':
		return 'i', true
	case 'ö', 'Ö':
		return 'o', true
	case 'ş', 'Ş':
		return 's', true
	case 'ü', 'Ü', 'û', 'Û':
		return 'u', true
	case 'â', 'Â':
		return 'a', true
	}
	return r, false
}

// ASCIIFold lowercases s with the Turkish rules and replaces Turkish letters
// with their ASCII look-alikes (ş to s, ı to i, ...). Other characters are kept.
func ASCIIFold(s string) string {
	var b strings.Builder
	b.Grow(len(s))
	for _, r := range s {
		r = lowerRune(r)
		if a, ok := asciiRune(r); ok {
			r = a
		}
		b.WriteRune(r)
	}
	return b.String()
}

func isASCIIAlnum(r rune) bool {
	return (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9')
}

// ASCIISlug returns a URL slug: ASCII, lowercase, words joined with "-".
// "Şanlıurfa" becomes "sanliurfa" and "19 Mayıs" becomes "19-mayis".
func ASCIISlug(s string) string {
	var b strings.Builder
	pendingDash := false
	for _, r := range ASCIIFold(s) {
		if isASCIIAlnum(r) {
			if pendingDash && b.Len() > 0 {
				b.WriteByte('-')
			}
			pendingDash = false
			b.WriteRune(r)
		} else {
			pendingDash = true
		}
	}
	return b.String()
}

// SearchKey is the key two names are compared by when looked up: lowercase,
// Turkish letters folded to ASCII, everything that is not an ASCII letter or
// digit removed. "İSTANBUL", "Istanbul" and "istanbul" share one key, and so do
// "Afyon Karahisar" and "Afyonkarahisar".
func SearchKey(s string) string {
	var b strings.Builder
	for _, r := range ASCIIFold(s) {
		if isASCIIAlnum(r) {
			b.WriteRune(r)
		}
	}
	return b.String()
}

const alphabet = "abcçdefgğhıijklmnoöprsştuüvyz"

// collationRank orders digits first, then the Turkish alphabet, then others by
// code point.
func collationRank(r rune) (int, int) {
	r = lowerRune(r)
	if r >= '0' && r <= '9' {
		return 0, int(r)
	}
	for i, a := range []rune(alphabet) {
		if a == r {
			return 1, i
		}
	}
	return 2, int(r)
}

// CompareTR compares a and b in Turkish alphabetical order (c < ç, ı < i,
// s < ş, u < ü). Digits sort before letters. It returns -1, 0 or +1.
func CompareTR(a, b string) int {
	ra, rb := []rune(a), []rune(b)
	for i := 0; i < len(ra) && i < len(rb); i++ {
		ga, na := collationRank(ra[i])
		gb, nb := collationRank(rb[i])
		switch {
		case ga != gb:
			return cmpInt(ga, gb)
		case na != nb:
			return cmpInt(na, nb)
		}
	}
	return cmpInt(len(ra), len(rb))
}

func cmpInt(a, b int) int {
	switch {
	case a < b:
		return -1
	case a > b:
		return 1
	}
	return 0
}
