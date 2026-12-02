package slug

import (
	"fmt"
	"strings"
)

// Options configure a Slugifier. The zero value is a valid, useful
// configuration: ASCII lowercase slugs with a "-" separator, no length limit,
// words kept whole when cutting, and the first unique suffix 2. Fields are
// named so that their zero value is the common choice.
type Options struct {
	// Separator goes between words and before the unique suffix. Empty means
	// "-".
	Separator string
	// MaxLength is the longest slug in characters (runes), before the unique
	// suffix. Zero means no limit.
	MaxLength int
	// BreakWords lets MaxLength cut in the middle of a word. By default a
	// partly cut last word is dropped: "my source string" at 12 is
	// "my-source". A first word longer than MaxLength is always cut hard.
	BreakWords bool
	// KeepCase keeps the letter case of the input instead of lowercasing.
	KeepCase bool
	// KeepUnicode keeps letters and digits of any script instead of
	// transliterating to ASCII.
	KeepUnicode bool
	// Locale selects the transliteration rules. Empty means LocaleDefault.
	Locale Locale
	// Reserved lists slugs that may never be used as they are, compared
	// without regard to case. A reserved slug is treated as taken and gets a
	// suffix.
	Reserved []string
	// Replace lists literal replacements applied, in order, before
	// transliteration, for example {From: "&", To: " and "}.
	Replace []Replacement
	// FirstSuffix is the first number tried when a slug is taken. Zero means
	// 2, giving "post-2".
	FirstSuffix int
	// SuffixSeparator is used before the unique suffix instead of Separator.
	SuffixSeparator string
	// Method replaces the built-in slug engine. It receives the text and the
	// separator and returns the slug; MaxLength still applies to its result.
	Method func(text, separator string) string
	// Suffix replaces the numeric unique suffix. It returns the text placed
	// after the suffix separator. If the resulting slug is taken, the unique
	// helpers return ErrSuffixTaken.
	Suffix func(SuffixContext) string
}

// Replacement is one literal text replacement, see Options.Replace.
type Replacement struct {
	// From is the text to find. An empty From is ignored.
	From string
	// To is the replacement text.
	To string
}

// SuffixContext is what a custom Options.Suffix function receives.
type SuffixContext struct {
	// Base is the slug that is taken.
	Base string
	// Separator is the suffix separator.
	Separator string
	// Similar holds the existing slugs equal to Base or starting with Base
	// and Separator. It is nil when the exists-based helpers are used, which
	// do not load existing slugs.
	Similar []string
	// FirstSuffix is the configured first suffix.
	FirstSuffix int
}

func (o Options) separator() string {
	if o.Separator == "" {
		return "-"
	}
	return o.Separator
}

func (o Options) suffixSeparator() string {
	if o.SuffixSeparator == "" {
		return o.separator()
	}
	return o.SuffixSeparator
}

func (o Options) firstSuffix() int {
	if o.FirstSuffix == 0 {
		return 2
	}
	return o.FirstSuffix
}

func (o Options) validate() error {
	switch {
	case o.MaxLength < 0:
		return fmt.Errorf("%w: MaxLength is negative", ErrInvalidOptions)
	case o.FirstSuffix < 0:
		return fmt.Errorf("%w: FirstSuffix is negative", ErrInvalidOptions)
	case !o.Locale.valid():
		return fmt.Errorf("%w: %w %q", ErrInvalidOptions, ErrUnknownLocale, string(o.Locale))
	}
	return nil
}

// clone copies the slices so later changes to the caller's options cannot
// affect a Slugifier.
func (o Options) clone() Options {
	o.Reserved = append([]string(nil), o.Reserved...)
	o.Replace = append([]Replacement(nil), o.Replace...)
	return o
}

func (o Options) isReserved(slug string) bool {
	for _, r := range o.Reserved {
		if r != "" && strings.EqualFold(r, slug) {
			return true
		}
	}
	return false
}
