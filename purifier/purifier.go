// Package purifier sanitizes HTML: named profiles that say which tags,
// attributes, classes, style properties and URL schemes survive, safe links,
// and helpers to clean strings, slices, maps, decoded JSON and tagged struct
// fields. It is the Go counterpart of the PHP packages mews/purifier and
// stevebauman/purify and does not depend on any web framework.
//
// The sanitizing itself is done by github.com/microcosm-cc/bluemonday (an
// allow-list sanitizer on top of the golang.org/x/net/html tokenizer). This
// package adds the profile model, the presets and the helpers around it.
//
//	p, err := purifier.New(
//		purifier.WithProfile("blog", purifier.RichText().Classes("code", "language-go")),
//	)
//	if err != nil {
//		return err
//	}
//	safe := p.Clean(`<p onclick="x()">Hi</p><script>x()</script>`) // <p>Hi</p>
//	post, err := p.CleanWith(body, "blog")
//
// A [Purifier] and the [Sanitizer] values it holds are immutable and safe for
// concurrent use. There is no package-level state: build one Purifier at start
// up and share it.
//
// Cleaning never fails. The output is HTML for an HTML text or element
// context; it is not safe inside an attribute value, a script or a style
// element, and it is not a substitute for output encoding of plain text.
package purifier

import (
	"html"
	"slices"
	"strings"
)

// Names of the profiles that [New] registers.
const (
	// DefaultProfile is the general purpose profile and the one Clean uses
	// unless [WithDefaultProfile] picks another.
	DefaultProfile = "default"
	// StrictProfile is [Strict].
	StrictProfile = "strict"
	// CommentProfile is [Comment].
	CommentProfile = "comment"
	// RichTextProfile is [RichText].
	RichTextProfile = "rich-text"
	// TextProfile is [Text].
	TextProfile = "text"
)

// Purifier is a set of named, compiled profiles and the entry point for
// cleaning. Create it with [New]. It is immutable and safe for concurrent use.
type Purifier struct {
	sanitizers map[string]*Sanitizer
	names      []string
	def        string
	plain      *Sanitizer
}

// Option changes how [New] builds a Purifier.
type Option func(*settings)

type settings struct {
	profiles   map[string]Profile
	order      []string
	transforms []func(Profile) Profile
	def        string
}

// WithProfile registers a profile under name, or replaces the preset with that
// name. Names are case-sensitive and must not be empty.
func WithProfile(name string, profile Profile) Option {
	return func(s *settings) {
		if _, ok := s.profiles[name]; !ok {
			s.order = append(s.order, name)
		}
		s.profiles[name] = profile
	}
}

// WithDefaultProfile picks the profile that Clean uses. New fails with
// [ErrUnknownProfile] when no profile has this name.
func WithDefaultProfile(name string) Option {
	return func(s *settings) { s.def = name }
}

// WithProfileTransform applies change to every profile, the presets and the
// ones added with [WithProfile], before they are compiled. Handy for settings
// that should hold everywhere, such as nofollow or a length limit. Transforms
// run in the order they were given.
func WithProfileTransform(change func(Profile) Profile) Option {
	return func(s *settings) { s.transforms = append(s.transforms, change) }
}

// New builds a Purifier with the presets "default" ([Standard]), "strict",
// "comment", "rich-text" and "text", plus any profiles added with
// [WithProfile]. It returns an error matching [ErrInvalidConfig] for an empty
// profile name or an invalid profile, and one matching [ErrUnknownProfile] when
// the default profile is not registered.
func New(opts ...Option) (*Purifier, error) {
	cfg := &settings{
		profiles: map[string]Profile{
			DefaultProfile:  Standard(),
			StrictProfile:   Strict(),
			CommentProfile:  Comment(),
			RichTextProfile: RichText(),
			TextProfile:     Text(),
		},
		order: []string{DefaultProfile, StrictProfile, CommentProfile, RichTextProfile, TextProfile},
		def:   DefaultProfile,
	}
	for _, opt := range opts {
		if opt != nil {
			opt(cfg)
		}
	}

	p := &Purifier{sanitizers: make(map[string]*Sanitizer, len(cfg.profiles)), def: cfg.def}
	for _, name := range cfg.order {
		if strings.TrimSpace(name) == "" {
			return nil, configError("profile name is empty")
		}
		profile := cfg.profiles[name]
		for _, change := range cfg.transforms {
			if change != nil {
				profile = change(profile)
			}
		}
		sanitizer, err := profile.Build()
		if err != nil {
			return nil, err
		}
		p.sanitizers[name] = sanitizer
		p.names = append(p.names, name)
	}
	slices.Sort(p.names)

	plain, err := Text().Build()
	if err != nil {
		return nil, err
	}
	p.plain = plain

	if _, ok := p.sanitizers[p.def]; !ok {
		return nil, &ProfileError{Name: p.def}
	}

	return p, nil
}

// MustNew is like [New] and panics on error. Use it only with options that are
// known to be valid, such as the built-in presets.
func MustNew(opts ...Option) *Purifier {
	p, err := New(opts...)
	if err != nil {
		panic(err)
	}

	return p
}

// Profiles returns the registered profile names, sorted.
func (p *Purifier) Profiles() []string { return slices.Clone(p.names) }

// DefaultProfileName returns the name of the profile that Clean uses.
func (p *Purifier) DefaultProfileName() string { return p.def }

// Has reports whether a profile is registered under name.
func (p *Purifier) Has(name string) bool {
	_, ok := p.sanitizers[name]

	return ok
}

// Sanitizer returns the compiled profile called name, or a *ProfileError
// (matching [ErrUnknownProfile]) when there is none. An empty name means the
// default profile.
func (p *Purifier) Sanitizer(name string) (*Sanitizer, error) {
	if name == "" {
		name = p.def
	}
	if sanitizer, ok := p.sanitizers[name]; ok {
		return sanitizer, nil
	}

	return nil, &ProfileError{Name: name}
}

// Clean cleans html with the default profile.
func (p *Purifier) Clean(html string) string {
	return p.sanitizers[p.def].Clean(html)
}

// CleanWith cleans html with the profile called name. An unknown name returns
// a *ProfileError (matching [ErrUnknownProfile]) and never falls back to
// another profile.
func (p *Purifier) CleanWith(html, name string) (string, error) {
	sanitizer, err := p.Sanitizer(name)
	if err != nil {
		return "", err
	}

	return sanitizer.Clean(html), nil
}

// CleanBytes cleans html with the default profile. The input is not modified.
func (p *Purifier) CleanBytes(html []byte) []byte {
	return p.sanitizers[p.def].CleanBytes(html)
}

// CleanBytesWith is [Purifier.CleanBytes] with a named profile.
func (p *Purifier) CleanBytesWith(html []byte, name string) ([]byte, error) {
	sanitizer, err := p.Sanitizer(name)
	if err != nil {
		return nil, err
	}

	return sanitizer.CleanBytes(html), nil
}

// CleanInPlace cleans *html with the default profile and stores the result. A
// nil pointer is ignored.
func (p *Purifier) CleanInPlace(html *string) {
	if html != nil {
		*html = p.Clean(*html)
	}
}

// ContainsMarkup reports whether text contains HTML markup: a tag, a comment,
// a doctype or a processing instruction that a browser would parse as such.
// Entities and characters such as "<" or "&" that are plain text do not count,
// so "Tom & Jerry" and "1 < 2" are not markup while "<b>x</b>" is. It is
// independent of the registered profiles, so a length limit or a mode set on
// every profile does not change the answer.
func (p *Purifier) ContainsMarkup(text string) bool {
	return plainText(html.UnescapeString(p.plain.Clean(text))) != plainText(html.UnescapeString(text))
}

// plainText applies the normalizations the HTML tokenizer makes to text, so
// that comparing before and after cleaning only sees real differences.
func plainText(s string) string {
	s = strings.ToValidUTF8(s, "\uFFFD")
	s = strings.ReplaceAll(s, "\x00", "\uFFFD")
	s = strings.ReplaceAll(s, "\r\n", "\n")

	return strings.ReplaceAll(s, "\r", "\n")
}
