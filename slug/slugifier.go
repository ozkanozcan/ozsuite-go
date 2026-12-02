package slug

import (
	"strings"
	"unicode"
	"unicode/utf8"
)

// Slugifier turns text into slugs with a fixed set of Options. It is
// immutable and safe for concurrent use.
type Slugifier struct {
	opts Options
}

// New returns a Slugifier for opts. Invalid options (a negative MaxLength or
// FirstSuffix, an unknown Locale) return an error wrapping ErrInvalidOptions.
// The options are copied.
func New(opts Options) (*Slugifier, error) {
	if err := opts.validate(); err != nil {
		return nil, err
	}
	return &Slugifier{opts: opts.clone()}, nil
}

// Options returns a copy of the options in use.
func (s *Slugifier) Options() Options { return s.opts.clone() }

var defaultSlugifier = &Slugifier{}

// Slugify turns text into a slug with the default options: ASCII, lowercase,
// "-" separator. The result is empty when the text holds nothing a slug can
// be built from.
func Slugify(text string) string { return defaultSlugifier.Slugify(text) }

// Slugify builds a slug: replacements, transliteration, lowercase, separator,
// then the maximum length. The result can be empty when the text holds
// nothing a slug can be built from. Uniqueness is separate, see Unique.
func (s *Slugifier) Slugify(text string) string {
	sep := s.opts.separator()

	var slug string
	if s.opts.Method != nil {
		slug = s.opts.Method(text, sep)
	} else {
		slug = s.engine(text, sep)
	}

	if s.opts.MaxLength > 0 {
		slug = s.Truncate(slug, s.opts.MaxLength)
	}
	return slug
}

// SlugifyParts builds one slug from several values joined with a space,
// skipping empty ones. This is how several source fields become one slug.
func (s *Slugifier) SlugifyParts(parts ...string) string {
	joined := make([]string, 0, len(parts))
	for _, p := range parts {
		if p = strings.TrimSpace(p); p != "" {
			joined = append(joined, p)
		}
	}
	return s.Slugify(strings.Join(joined, " "))
}

// IsReserved reports whether slug is one of the reserved slugs, compared
// without regard to case.
func (s *Slugifier) IsReserved(slug string) bool { return s.opts.isReserved(slug) }

// IsValid reports whether slug already has the shape Slugify produces: one or
// more words joined by exactly one separator, no leading or trailing
// separator, and only characters the options allow (ASCII letters and digits,
// or letters and digits of any script with KeepUnicode; lowercase unless
// KeepCase). It does not check MaxLength or reserved words.
func (s *Slugifier) IsValid(slug string) bool {
	if slug == "" {
		return false
	}
	sep := s.opts.separator()
	for _, word := range strings.Split(slug, sep) {
		if word == "" {
			return false
		}
		for i, r := range word {
			if !s.keep(r, i > 0) {
				return false
			}
			if !s.opts.KeepCase && unicode.IsUpper(r) {
				return false
			}
		}
	}
	return true
}

// Truncate cuts slug to at most max characters (runes). Unless
// Options.BreakWords is set, a partly cut last word is dropped, except when
// the first word alone is longer than max, which is then cut hard. Trailing
// separators are removed.
func (s *Slugifier) Truncate(slug string, max int) string {
	if max <= 0 || utf8.RuneCountInString(slug) <= max {
		return slug
	}

	sep := s.opts.separator()
	end := 0
	for i := 0; i < max; i++ {
		_, size := utf8.DecodeRuneInString(slug[end:])
		end += size
	}
	cut := slug[:end]

	if !s.opts.BreakWords && !strings.HasPrefix(slug[end:], sep) {
		if pos := strings.LastIndex(cut, sep); pos >= 0 {
			cut = cut[:pos]
		}
	}
	for strings.HasSuffix(cut, sep) {
		cut = strings.TrimSuffix(cut, sep)
	}
	return cut
}

// keep reports whether r may be part of a word.
func (s *Slugifier) keep(r rune, inWord bool) bool {
	if !s.opts.KeepUnicode {
		return r < unicode.MaxASCII && (r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9')
	}
	return unicode.IsLetter(r) || unicode.IsNumber(r) || (inWord && unicode.IsMark(r))
}

func (s *Slugifier) engine(text, sep string) string {
	for _, rep := range s.opts.Replace {
		if rep.From != "" {
			text = strings.ReplaceAll(text, rep.From, rep.To)
		}
	}
	if !s.opts.KeepUnicode {
		text = Transliterate(text, s.opts.Locale)
	}

	var (
		words []string
		word  strings.Builder
	)
	flush := func() {
		if word.Len() > 0 {
			words = append(words, word.String())
			word.Reset()
		}
	}
	for _, r := range text {
		if s.keep(r, word.Len() > 0) {
			s.writeCased(&word, r)
		} else {
			flush()
		}
	}
	flush()
	return strings.Join(words, sep)
}

func (s *Slugifier) writeCased(b *strings.Builder, r rune) {
	if s.opts.KeepCase {
		b.WriteRune(r)
		return
	}
	if s.opts.KeepUnicode && s.opts.Locale == LocaleTurkish {
		switch r {
		case 'I':
			b.WriteRune('ı')
			return
		case 'İ':
			b.WriteRune('i')
			return
		}
	}
	if r < unicode.MaxASCII {
		if r >= 'A' && r <= 'Z' {
			r += 'a' - 'A'
		}
		b.WriteRune(r)
		return
	}
	if lowered := unicode.ToLower(r); lowered != 0x0307 { // never leave a bare combining dot
		b.WriteRune(lowered)
	}
}
