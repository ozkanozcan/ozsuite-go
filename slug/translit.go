package slug

import (
	"strings"
	"unicode"
)

// Transliterate converts text to ASCII using the rules of locale. Characters
// without an ASCII form become a space, except combining marks, which are
// dropped. Apostrophes and quote-like marks are dropped so "don't" becomes
// "dont" and not "don t".
//
// The case of letters is kept: transliteration is meant to run before
// lowercasing, because lowercasing first would turn the dotted capital I into
// i plus a combining dot.
//
// Covered: Latin letters with diacritics (Latin-1, Latin Extended-A and the
// Vietnamese range), Turkish, German and Danish rules, Cyrillic (Russian,
// Ukrainian, Belarusian, Serbian, Macedonian) and modern Greek. Scripts
// without tables here (Arabic, Hebrew, CJK, ...) are not transliterated; use
// Options.Replace, Options.Method or Options.KeepUnicode for them.
func Transliterate(text string, locale Locale) string {
	var b strings.Builder
	b.Grow(len(text))
	for _, r := range text {
		writeASCII(&b, r, locale)
	}
	return b.String()
}

func writeASCII(b *strings.Builder, r rune, locale Locale) {
	if r < unicode.MaxASCII {
		if r != '\'' && r != '`' {
			b.WriteRune(r)
		}
		return
	}

	switch r {
	case '’', '‘', 'ʼ', 'ʻ', '´':
		return
	}
	if r >= 0x0300 && r <= 0x036F { // combining diacritical marks
		return
	}

	if s, ok := localeSpecial(r, locale); ok {
		b.WriteString(s)
		return
	}
	if s, ok := cyrillic(r, locale); ok {
		b.WriteString(s)
		return
	}
	if s, ok := greek(r); ok {
		b.WriteString(s)
		return
	}
	if s, ok := latin(r); ok {
		b.WriteString(s)
		return
	}
	b.WriteByte(' ')
}

// localeSpecial holds letters whose ASCII form depends on the language.
func localeSpecial(r rune, locale Locale) (string, bool) {
	switch locale {
	case LocaleTurkish:
		switch r {
		case 'ç', 'Ç', 'ğ', 'Ğ', 'ö', 'Ö', 'ş', 'Ş', 'ü', 'Ü', 'â', 'Â', 'î', 'Î', 'û', 'Û':
			return latinBase(r), true
		case 'ı':
			return "i", true
		case 'İ':
			return "I", true
		}
	case LocaleGerman:
		switch r {
		case 'ä':
			return "ae", true
		case 'Ä':
			return "Ae", true
		case 'ö':
			return "oe", true
		case 'Ö':
			return "Oe", true
		case 'ü':
			return "ue", true
		case 'Ü':
			return "Ue", true
		case 'ß':
			return "ss", true
		case 'ẞ':
			return "SS", true
		}
	case LocaleDanish:
		switch r {
		case 'æ', 'ä':
			return "ae", true
		case 'Æ', 'Ä':
			return "Ae", true
		case 'ø', 'ö':
			return "oe", true
		case 'Ø', 'Ö':
			return "Oe", true
		case 'å':
			return "aa", true
		case 'Å':
			return "Aa", true
		}
	}
	return "", false
}

// latinBase returns the plain ASCII letter of an accented Latin letter.
func latinBase(r rune) string {
	s, _ := latin(r)
	return s
}

// latinLatin1 holds U+00C0 to U+00FF, latinExtA holds U+0100 to U+017F. A
// "|" separates entries and a lone space entry stands for a space.
var (
	latinLatin1 = strings.Split("A|A|A|A|A|A|AE|C|E|E|E|E|I|I|I|I|D|N|O|O|O|O|O| |O|U|U|U|U|Y|Th|ss|"+
		"a|a|a|a|a|a|ae|c|e|e|e|e|i|i|i|i|d|n|o|o|o|o|o| |o|u|u|u|u|y|th|y", "|")
	latinExtA = strings.Split("A|a|A|a|A|a|C|c|C|c|C|c|C|c|D|d|"+
		"D|d|E|e|E|e|E|e|E|e|E|e|G|g|G|g|"+
		"G|g|G|g|H|h|H|h|I|i|I|i|I|i|I|i|"+
		"I|i|IJ|ij|J|j|K|k|k|L|l|L|l|L|l|"+
		"L|l|L|l|N|n|N|n|N|n|n|Ng|ng|O|o|O|o|"+
		"O|o|OE|oe|R|r|R|r|R|r|S|s|S|s|S|s|"+
		"S|s|T|t|T|t|T|t|U|u|U|u|U|u|U|u|"+
		"U|u|U|u|W|w|Y|y|Y|Z|z|Z|z|Z|z|s", "|")
)

// latin handles Latin letters with diacritics.
func latin(r rune) (string, bool) {
	switch {
	case r >= 0xC0 && r <= 0xFF:
		return latinLatin1[r-0xC0], true
	case r >= 0x100 && r <= 0x17F:
		return latinExtA[r-0x100], true
	case r == 0x1A0:
		return "O", true
	case r == 0x1A1:
		return "o", true
	case r == 0x1AF:
		return "U", true
	case r == 0x1B0:
		return "u", true
	case r >= 0x1EA0 && r <= 0x1EF9: // Vietnamese
		return vietnamese(r), true
	case r == 0x1E9E:
		return "SS", true
	}
	return "", false
}

// vietnamese maps Latin Extended Additional (U+1EA0 to U+1EF9) to its base
// letter. Even code points are capitals.
func vietnamese(r rune) string {
	var letter byte
	switch {
	case r <= 0x1EB7:
		letter = 'a'
	case r <= 0x1EC7:
		letter = 'e'
	case r <= 0x1ECB:
		letter = 'i'
	case r <= 0x1EE3:
		letter = 'o'
	case r <= 0x1EF1:
		letter = 'u'
	default:
		letter = 'y'
	}
	if r%2 == 0 {
		letter -= 'a' - 'A'
	}
	return string(letter)
}

// greekLetters maps lowercase Greek letters (with the tonos and dialytika
// forms) to Latin. ISO 843 style, with the vowels as pronounced today.
func greekLetter(r rune) (string, bool) {
	switch r {
	case 'α', 'ά':
		return "a", true
	case 'β':
		return "b", true
	case 'γ':
		return "g", true
	case 'δ':
		return "d", true
	case 'ε', 'έ':
		return "e", true
	case 'ζ':
		return "z", true
	case 'η', 'ή':
		return "i", true
	case 'θ':
		return "th", true
	case 'ι', 'ί', 'ϊ', 'ΐ':
		return "i", true
	case 'κ':
		return "k", true
	case 'λ':
		return "l", true
	case 'μ':
		return "m", true
	case 'ν':
		return "n", true
	case 'ξ':
		return "x", true
	case 'ο', 'ό', 'ω', 'ώ':
		return "o", true
	case 'π':
		return "p", true
	case 'ρ':
		return "r", true
	case 'σ', 'ς':
		return "s", true
	case 'τ':
		return "t", true
	case 'υ', 'ύ', 'ϋ', 'ΰ':
		return "y", true
	case 'φ':
		return "f", true
	case 'χ':
		return "ch", true
	case 'ψ':
		return "ps", true
	}
	return "", false
}

// greek transliterates modern Greek, keeping the case of the letter.
func greek(r rune) (string, bool) {
	if r < 0x0386 || r > 0x03CE {
		return "", false
	}
	lower := unicode.ToLower(r)
	s, ok := greekLetter(lower)
	if !ok {
		return "", false
	}
	if lower != r {
		s = titleFirst(s)
	}
	return s, true
}

// cyrillicLetters maps lowercase Cyrillic letters to Latin. The soft and
// hard signs map to nothing, so "Ольга" is "Olga" and not "Ol'ga".
func cyrillicLetter(r rune, locale Locale) (string, bool) {
	if locale == LocaleUkrainian {
		switch r {
		case 'г':
			return "h", true
		case 'и', 'й':
			return "y", true
		}
	}
	switch r {
	case 'а':
		return "a", true
	case 'б':
		return "b", true
	case 'в':
		return "v", true
	case 'г', 'ґ':
		return "g", true
	case 'д':
		return "d", true
	case 'ђ':
		return "dj", true
	case 'ѓ':
		return "gj", true
	case 'е', 'э':
		return "e", true
	case 'ё':
		return "yo", true
	case 'є':
		return "ye", true
	case 'ж':
		return "zh", true
	case 'з':
		return "z", true
	case 'ѕ', 'џ':
		return "dz", true
	case 'и', 'і':
		return "i", true
	case 'ї':
		return "yi", true
	case 'й', 'ы':
		return "y", true
	case 'ј':
		return "j", true
	case 'к':
		return "k", true
	case 'л':
		return "l", true
	case 'љ':
		return "lj", true
	case 'м':
		return "m", true
	case 'н':
		return "n", true
	case 'њ':
		return "nj", true
	case 'о':
		return "o", true
	case 'п':
		return "p", true
	case 'р':
		return "r", true
	case 'с':
		return "s", true
	case 'т':
		return "t", true
	case 'ћ':
		return "c", true
	case 'ќ':
		return "kj", true
	case 'у', 'ў':
		return "u", true
	case 'ф':
		return "f", true
	case 'х':
		return "kh", true
	case 'ц':
		return "ts", true
	case 'ч':
		return "ch", true
	case 'ш':
		return "sh", true
	case 'щ':
		return "shch", true
	case 'ъ', 'ь':
		return "", true
	case 'ю':
		return "yu", true
	case 'я':
		return "ya", true
	}
	return "", false
}

// cyrillic transliterates Cyrillic, keeping the case of the letter.
func cyrillic(r rune, locale Locale) (string, bool) {
	if r < 0x0400 || r > 0x04FF {
		return "", false
	}
	lower := unicode.ToLower(r)
	s, ok := cyrillicLetter(lower, locale)
	if !ok {
		return "", false
	}
	if lower != r {
		s = titleFirst(s)
	}
	return s, true
}

func titleFirst(s string) string {
	if s == "" {
		return s
	}
	return strings.ToUpper(s[:1]) + s[1:]
}
