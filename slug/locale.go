package slug

import (
	"fmt"
	"strings"
)

// Locale selects language-specific transliteration rules.
type Locale string

// Locales. The zero value behaves as LocaleDefault.
const (
	// LocaleDefault uses language-neutral rules. It is already correct for
	// Turkish letters and for Russian Cyrillic.
	LocaleDefault Locale = "default"
	// LocaleTurkish handles the dotted and dotless i explicitly, and with
	// Options.KeepUnicode lowercases I to the dotless i and the dotted I to i.
	LocaleTurkish Locale = "tr"
	// LocaleGerman turns the umlauts into digraphs: ae, oe, ue.
	LocaleGerman Locale = "de"
	// LocaleDanish (also Norwegian) turns ae, oe, aa letters into digraphs.
	LocaleDanish Locale = "da"
	// LocaleUkrainian transliterates Cyrillic g as h and i-kratkoye as y.
	LocaleUkrainian Locale = "uk"
)

// ParseLocale parses a locale name or language code. It accepts tr, tr-TR,
// tr_TR, turkish, de, da, nb, nn, no, uk, default and a few neutral codes such
// as en and ru, ignoring case. The empty string is LocaleDefault. Anything
// else returns an error wrapping ErrUnknownLocale.
func ParseLocale(value string) (Locale, error) {
	lowered := strings.ToLower(strings.TrimSpace(value))
	code, _, _ := strings.Cut(strings.NewReplacer("_", "-").Replace(lowered), "-")

	switch code {
	case "", "default", "auto", "none", "en", "ru", "fr", "es", "it", "pt", "pl", "sv":
		return LocaleDefault, nil
	case "tr", "turkish":
		return LocaleTurkish, nil
	case "de", "german":
		return LocaleGerman, nil
	case "da", "nb", "nn", "no", "danish", "norwegian":
		return LocaleDanish, nil
	case "uk", "ukrainian":
		return LocaleUkrainian, nil
	}

	return "", fmt.Errorf("%w %q: use default, tr, de, da (also nb, nn, no) or uk", ErrUnknownLocale, value)
}

// valid reports whether l is one of the declared locales or empty.
func (l Locale) valid() bool {
	switch l {
	case "", LocaleDefault, LocaleTurkish, LocaleGerman, LocaleDanish, LocaleUkrainian:
		return true
	}
	return false
}
