// Package xssprotection sanitizes untrusted request input against
// cross-site scripting. It is the framework-free core of the Laravel Go
// counterpart of the PHP package protonemedia/laravel-xss-protection, and it
// does not depend on any web framework.
//
// The PHP package cleans input with voku/anti-xss. This package cleans it
// with the purifier module (github.com/ozkanozcan/ozsuite-go/purifier), an
// allow-list sanitizer: markup the profile allows (<b>, <p>, ...) passes, and
// scripts, event handlers, javascript: links and unknown tags are removed.
// On top of that it removes invisible control characters and Blade echo
// statements, as the PHP package does.
//
//	p, err := xssprotection.New()
//	if err != nil {
//		return err
//	}
//	out, found := p.CleanString("hey <script>alert(1)</script>")
//	// out == "hey ", found == true
//
//	value, found := p.Value("comment", "hey <script>alert(1)</script>")
//	// value == nil: by default malicious input is replaced completely
//
// A [Protector] is immutable and safe for concurrent use.
//
// A value counts as malicious when cleaning changed more than the way text is
// escaped: "Tom & Jerry" and "1 < 2" are fine, "<img onerror=x()>" and
// "<script>" are not. Cleaning is for HTML contexts; it is not a substitute
// for output encoding.
package xssprotection

import (
	"errors"
	"fmt"
	"regexp"
	"slices"
	"sort"
	"strings"

	"github.com/ozkanozcan/ozsuite-go/purifier"
)

// ErrInvalidConfig wraps every configuration error of [New].
var ErrInvalidConfig = errors.New("xssprotection: invalid configuration")

// DefaultBladeEchoTags are the Blade echo delimiters the PHP package removes
// by default: {!! !!}, {{ }} and {{{ }}}.
func DefaultBladeEchoTags() [][2]string {
	return [][2]string{{"{!!", "!!}"}, {"{{", "}}"}, {"{{{", "}}}"}}
}

// Protector cleans input values. Create it with [New].
type Protector struct {
	sanitizer   *purifier.Sanitizer
	profile     string
	blade       []*regexp.Regexp
	allowBlade  bool
	replaceAll  bool
	skipKeys    [][]string
	skipKeyFunc []func(key string, value any) bool
}

type settings struct {
	purifier    *purifier.Purifier
	profile     string
	evilTags    []string
	evilAttrs   []string
	allowBlade  bool
	bladeTags   [][2]string
	replaceAll  bool
	skipKeys    []string
	skipKeyFunc []func(key string, value any) bool
}

// Option changes how [New] builds a Protector.
type Option func(*settings)

// WithPurifier uses an existing purifier and its profiles. It cannot be
// combined with [WithEvilTags] or [WithEvilAttributes], which need to change
// the profile before it is compiled.
func WithPurifier(p *purifier.Purifier) Option {
	return func(s *settings) { s.purifier = p }
}

// WithProfile names the purifier profile that cleans the input. The default is
// the purifier's default profile. Use "strict" or "text" for fields that
// should not carry any markup.
func WithProfile(name string) Option {
	return func(s *settings) { s.profile = name }
}

// WithEvilTags disallows more tags, on top of what the profile already
// removes. It is the counterpart of the anti_xss.evil.tags setting of the PHP
// package.
func WithEvilTags(tags ...string) Option {
	return func(s *settings) { s.evilTags = append(s.evilTags, tags...) }
}

// WithEvilAttributes disallows more attributes on every tag. It is the
// counterpart of the anti_xss.evil.attributes setting of the PHP package.
func WithEvilAttributes(attributes ...string) Option {
	return func(s *settings) { s.evilAttrs = append(s.evilAttrs, attributes...) }
}

// WithBladeEchoes allows Blade echo statements in the input when allow is
// true. The default is false: statements such as {{ $name }} are removed.
func WithBladeEchoes(allow bool) Option {
	return func(s *settings) { s.allowBlade = allow }
}

// WithBladeEchoTags replaces the echo delimiters that are removed, each pair
// being an opening and a closing delimiter. The default is
// [DefaultBladeEchoTags].
func WithBladeEchoTags(pairs ...[2]string) Option {
	return func(s *settings) { s.bladeTags = pairs }
}

// WithCompletelyReplace chooses what happens to a malicious value. When true
// (the default) the value becomes nil. When false only the malicious part is
// removed, so "hey <script>alert(1)</script>" becomes "hey ".
func WithCompletelyReplace(replace bool) Option {
	return func(s *settings) { s.replaceAll = replace }
}

// WithSkipKeys lists input keys that are never cleaned. A key is a dot path
// such as "nested.allowed" or "items.0.html"; a segment may be "*" to match
// any key or list index at that level.
func WithSkipKeys(keys ...string) Option {
	return func(s *settings) { s.skipKeys = append(s.skipKeys, keys...) }
}

// WithSkipKeyFunc adds a function that skips a key when it returns true. It
// sees the key and the value, like skipKeyWhen of the PHP package.
func WithSkipKeyFunc(skip func(key string, value any) bool) Option {
	return func(s *settings) {
		if skip != nil {
			s.skipKeyFunc = append(s.skipKeyFunc, skip)
		}
	}
}

// New builds a Protector. The defaults match the PHP package: the purifier's
// default profile, Blade echoes removed, malicious input replaced completely.
// It returns an error matching [ErrInvalidConfig] for an unknown profile or an
// empty Blade delimiter.
func New(opts ...Option) (*Protector, error) {
	cfg := settings{replaceAll: true, bladeTags: DefaultBladeEchoTags()}
	for _, opt := range opts {
		if opt != nil {
			opt(&cfg)
		}
	}

	pur := cfg.purifier
	if pur == nil {
		var popts []purifier.Option
		if len(cfg.evilTags) > 0 || len(cfg.evilAttrs) > 0 {
			popts = append(popts, purifier.WithProfileTransform(evilTransform(cfg.evilTags, cfg.evilAttrs)))
		}
		built, err := purifier.New(popts...)
		if err != nil {
			return nil, fmt.Errorf("%w: %w", ErrInvalidConfig, err)
		}
		pur = built
	} else if len(cfg.evilTags) > 0 || len(cfg.evilAttrs) > 0 {
		return nil, fmt.Errorf("%w: WithEvilTags and WithEvilAttributes cannot be used with WithPurifier", ErrInvalidConfig)
	}

	name := cfg.profile
	if name == "" {
		name = pur.DefaultProfileName()
	}
	sanitizer, err := pur.Sanitizer(name)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrInvalidConfig, err)
	}

	p := &Protector{
		sanitizer:   sanitizer,
		profile:     name,
		allowBlade:  cfg.allowBlade,
		replaceAll:  cfg.replaceAll,
		skipKeyFunc: cfg.skipKeyFunc,
	}
	for _, key := range cfg.skipKeys {
		if key = strings.TrimSpace(key); key != "" {
			p.skipKeys = append(p.skipKeys, strings.Split(key, "."))
		}
	}
	if !cfg.allowBlade {
		if p.blade, err = bladePatterns(cfg.bladeTags); err != nil {
			return nil, err
		}
	}

	return p, nil
}

// MustNew is like [New] and panics on error. Use it only with options that are
// known to be valid.
func MustNew(opts ...Option) *Protector {
	p, err := New(opts...)
	if err != nil {
		panic(err)
	}

	return p
}

// Profile returns the name of the purifier profile in use.
func (p *Protector) Profile() string { return p.profile }

// CompletelyReplaces reports whether malicious values become nil.
func (p *Protector) CompletelyReplaces() bool { return p.replaceAll }

// AllowsBladeEchoes reports whether Blade echo statements are left alone.
func (p *Protector) AllowsBladeEchoes() bool { return p.allowBlade }

// Skips reports whether key is skipped by the configured skip keys and skip
// functions. value is handed to the functions.
func (p *Protector) Skips(key string, value any) bool {
	if p.skipsKey(key) {
		return true
	}
	for _, skip := range p.skipKeyFunc {
		if skip(key, value) {
			return true
		}
	}

	return false
}

func (p *Protector) skipsKey(key string) bool {
	for _, pattern := range p.skipKeys {
		if matchSegments(pattern, strings.Split(key, ".")) {
			return true
		}
	}

	return false
}

// KeyMatches reports whether the dot path key matches pattern. A pattern
// segment may be "*" to match any key or list index at that level:
// "rows.*.html" matches "rows.0.html". It is how skip keys are matched.
func KeyMatches(pattern, key string) bool {
	return matchSegments(strings.Split(pattern, "."), strings.Split(key, "."))
}

func matchSegments(pattern, parts []string) bool {
	if len(pattern) != len(parts) {
		return false
	}
	for i, segment := range pattern {
		if segment != "*" && segment != parts[i] {
			return false
		}
	}

	return true
}

// CleanString cleans one string. It returns the cleaned text and whether the
// input was malicious. The cleaned text is always returned, even when
// [Protector.CompletelyReplaces] is true; that setting only applies to
// [Protector.Value] and [Protector.CleanMap]. When the input is not malicious
// the original string is returned untouched.
//
// Text that the purifier would only re-escape ("Tom & Jerry", "1 < 2") is not
// malicious and keeps its original form. Text from which markup was removed
// is returned as the purifier writes it, with its text escaped for HTML.
func (p *Protector) CleanString(s string) (string, bool) {
	out := s
	// Every step can build something the others look for from the pieces a
	// removal leaves ("<\x00script>" becomes "<script>", "{{<b>x</b>}}" is not
	// an echo until the tag is gone), so repeat until nothing changes. Each
	// pass only shrinks the text or turns it into escaped text, so this ends
	// after a pass or two; the limit is a safeguard.
	for range maxPasses {
		next := p.pass(out)
		if next == out {
			break
		}
		out = next
	}
	if out == s {
		return s, false
	}

	return out, true
}

// maxPasses limits the passes of [Protector.CleanString].
const maxPasses = 16

// pass removes invisible characters and Blade echoes, then lets the purifier
// clean the rest. The purifier's output replaces the text only when it
// removed markup, not when it merely escaped or normalized it.
func (p *Protector) pass(s string) string {
	s = removeInvisible(s)
	if !p.allowBlade {
		s = p.removeEchoes(s)
	}
	if strings.IndexByte(s, '<') >= 0 {
		if cleaned := p.sanitizer.Clean(s); !sameStructure(s, cleaned) {
			return cleaned
		}
	}

	return s
}

// Value decides what happens to one input value, given its key (a dot path).
// Skipped keys and values that are not strings (nil, booleans, numbers, lists,
// maps) come back unchanged with found false; lists and maps are not entered,
// use [Protector.CleanMap] or call Value for each leaf. A malicious string
// comes back as nil, or as its cleaned text when the Protector does not
// replace completely, with found true.
func (p *Protector) Value(key string, value any) (out any, found bool) {
	text, ok := value.(string)
	if !ok || p.Skips(key, value) {
		return value, false
	}

	cleaned, malicious := p.CleanString(text)
	if !malicious {
		return value, false
	}
	if p.replaceAll {
		return nil, true
	}

	return cleaned, true
}

// Result lists what [Protector.CleanMap] found.
type Result struct {
	// Keys are the dot paths of the malicious values, sorted.
	Keys []string
	// Original holds the value each of those keys had before cleaning.
	Original map[string]any
}

// Found reports whether any malicious value was found.
func (r Result) Found() bool { return len(r.Keys) > 0 }

// CleanMap cleans decoded input, such as JSON or a parsed form, and returns a
// cleaned copy (maps and lists are copied, the input is not changed) with a
// [Result]. Values of types other than string, map[string]any, []any,
// map[string]string and []string are kept.
func (p *Protector) CleanMap(input map[string]any) (map[string]any, Result) {
	res := Result{Original: map[string]any{}}
	out := p.walkMap(input, "", &res)
	sort.Strings(res.Keys)

	return out, res
}

func (p *Protector) walkMap(in map[string]any, prefix string, res *Result) map[string]any {
	if in == nil {
		return nil
	}
	out := make(map[string]any, len(in))
	for key, value := range in {
		out[key] = p.walk(value, prefix+key, res)
	}

	return out
}

func (p *Protector) walk(value any, key string, res *Result) any {
	switch v := value.(type) {
	case map[string]any:
		return p.walkMap(v, key+".", res)
	case map[string]string:
		out := make(map[string]string, len(v))
		for k, item := range v {
			out[k] = p.walkText(item, key+"."+k, res)
		}

		return out
	case []any:
		out := make([]any, len(v))
		for i, item := range v {
			out[i] = p.walk(item, key+"."+itoa(i), res)
		}

		return out
	case []string:
		out := make([]string, len(v))
		for i, item := range v {
			out[i] = p.walkText(item, key+"."+itoa(i), res)
		}

		return out
	}

	cleaned, found := p.Value(key, value)
	if found {
		res.Keys = append(res.Keys, key)
		res.Original[key] = value
	}

	return cleaned
}

// walkText cleans a string inside a typed container, which cannot hold nil:
// a completely replaced value becomes an empty string there.
func (p *Protector) walkText(text, key string, res *Result) string {
	cleaned, found := p.Value(key, text)
	if !found {
		return text
	}
	res.Keys = append(res.Keys, key)
	res.Original[key] = text
	if s, ok := cleaned.(string); ok {
		return s
	}

	return ""
}

func itoa(i int) string {
	const digits = "0123456789"
	if i == 0 {
		return "0"
	}
	var buf [20]byte
	pos := len(buf)
	for i > 0 {
		pos--
		buf[pos] = digits[i%10]
		i /= 10
	}

	return string(buf[pos:])
}

// evilTransform removes the tags and attributes that the settings list from
// every profile.
func evilTransform(tags, attrs []string) func(purifier.Profile) purifier.Profile {
	drop := map[string]bool{}
	for _, attr := range attrs {
		drop[strings.ToLower(strings.TrimSpace(attr))] = true
	}

	return func(profile purifier.Profile) purifier.Profile {
		if len(tags) > 0 {
			profile = profile.RemoveTags(tags...)
		}
		if len(drop) == 0 {
			return profile
		}
		for _, tag := range append(profile.AllowedTags(), purifier.AnyTag) {
			current := profile.AllowedAttributes(tag)
			kept := slices.DeleteFunc(slices.Clone(current), func(a string) bool { return drop[a] })
			if len(kept) != len(current) {
				profile = profile.Attributes(tag, kept...)
			}
			if drop["class"] {
				profile = profile.Classes(tag)
			}
		}
		if drop["style"] {
			profile = profile.StyleProperties()
		}

		return profile
	}
}
