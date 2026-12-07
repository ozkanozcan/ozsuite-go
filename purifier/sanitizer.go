package purifier

import (
	"html"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/microcosm-cc/bluemonday"
)

// Sanitizer is a compiled [Profile]. It is immutable and safe for concurrent
// use by multiple goroutines. Create it with [Profile.Build] or get one from a
// [Purifier].
type Sanitizer struct {
	policy    *bluemonday.Policy
	mode      Mode
	tags      map[string]struct{}
	classes   map[string]map[string]struct{}
	idPrefix  string
	maxLength int
	rel       *relRules
}

// blockedTag reports tags that no profile can allow.
func blockedTag(tag string) bool {
	switch tag {
	case "applet", "base", "embed", "frame", "frameset", "iframe", "link", "math", "meta", "noembed",
		"noframes", "noscript", "object", "plaintext", "portal", "script", "style", "svg", "template", "xmp":
		return true
	}

	return false
}

// skippedContentTags are removed together with their content when they are not
// allowed, because their content is code, foreign markup or raw text rather
// than prose. Void elements (embed, frame) are not listed: they have no
// content, and listing them would swallow the text that follows.
func skippedContentTags() []string {
	return []string{
		"applet", "frameset", "iframe", "math", "noembed", "noframes", "noscript", "object", "script", "style",
		"svg", "template", "xmp", "title",
	}
}

var attributeName = regexp.MustCompile(`^[a-z][a-z0-9:_.-]*$`)

// attributeAllowed reports attributes that a profile may list. Event handlers,
// srcdoc and rel are never allowed, and neither are the attributes that hold a
// URL the underlying sanitizer does not check.
func attributeAllowed(name string) bool {
	if !attributeName.MatchString(name) || strings.HasPrefix(name, "on") {
		return false
	}
	switch name {
	case "srcdoc", "rel", "target", "formaction", "action", "poster", "background", "srcset", "ping", "data",
		"xlink:href", "longdesc", "usemap", "manifest", "codebase", "classid", "profile", "dynsrc", "lowsrc":
		return false
	}

	return true
}

// urlAttributeAllowed limits href, src and cite to the tags whose URLs the
// underlying sanitizer validates against the scheme list.
func urlAttributeAllowed(tag, attribute string) bool {
	switch attribute {
	case "href":
		return tag == "a" || tag == "area"
	case "src":
		switch tag {
		case "img", "audio", "video", "source", "track":
			return true
		}

		return false
	case "cite":
		switch tag {
		case "blockquote", "del", "ins", "q":
			return true
		}

		return false
	}

	return true
}

// styleValueSafe rejects the values that can run code or load resources.
func styleValueSafe(value string) bool {
	lowered := strings.ToLower(value)
	for _, needle := range []string{
		"url(", "expression", "javascript:", "vbscript:", "@import", "behavior", "-moz-binding", "/*", "\\", "<", ">",
	} {
		if strings.Contains(lowered, needle) {
			return false
		}
	}

	return true
}

func newSanitizer(p Profile) (*Sanitizer, error) {
	if p.maxLength < 0 {
		return nil, configError("max length %d is negative", p.maxLength)
	}
	if p.mode > ModeEscape {
		return nil, configError("unknown mode %d", p.mode)
	}
	if p.target > TargetBlank {
		return nil, configError("unknown target %d", p.target)
	}

	s := &Sanitizer{
		mode:      p.mode,
		tags:      map[string]struct{}{},
		classes:   map[string]map[string]struct{}{},
		idPrefix:  p.idPrefix,
		maxLength: p.maxLength,
	}

	tags := make([]string, 0, len(p.tags))
	for _, tag := range p.tags {
		if !blockedTag(tag) && attributeName.MatchString(tag) {
			tags = append(tags, tag)
			s.tags[tag] = struct{}{}
		}
	}

	policy := bluemonday.NewPolicy()
	policy.AllowElements(tags...)
	policy.SkipElementsContent(skippedContentTags()...)
	policy.RequireParseableURLs(true)
	policy.AllowRelativeURLs(!p.denyRelative)

	var schemes []string
	for _, scheme := range p.urlSchemes {
		if scheme != "javascript" && scheme != "vbscript" {
			schemes = append(schemes, scheme)
		}
	}
	if len(schemes) > 0 {
		policy.AllowURLSchemes(schemes...)
	}
	if p.keepComments {
		policy.AllowComments()
	}
	// Per-link rel rules replace bluemonday's rel handling; they are applied
	// to the sanitized output in rewriteTag, see rel.go.
	if _, ok := s.tags["a"]; ok {
		s.rel = newRelRules(p)
	}
	switch {
	case s.rel != nil:
		if len(s.rel.keep) > 0 {
			// The value is only read by rewriteTag, which replaces it with
			// the allowed tokens; it never reaches the output as written.
			policy.AllowAttrs("rel").OnElements("a")
		}
	default:
		if p.noFollow {
			policy.RequireNoFollowOnLinks(true)
		}
		if !p.keepReferrer || p.target != TargetStrip {
			policy.RequireNoReferrerOnLinks(true)
		}
	}

	// Class lists: a tag's own list wins over the list for every tag.
	attributesByName := map[string][]string{}
	var restricted, styled []string
	for _, tag := range tags {
		list, own := p.classes[tag]
		if !own {
			list, own = p.classes[AnyTag]
		}
		if own {
			set := make(map[string]struct{}, len(list))
			for _, class := range list {
				set[class] = struct{}{}
			}
			s.classes[tag] = set
			restricted = append(restricted, tag)
		}

		for _, attribute := range slices.Concat(p.attributes[AnyTag], p.attributes[tag]) {
			switch {
			case attribute == "class":
				if !own {
					attributesByName["class"] = append(attributesByName["class"], tag)
				}
			case attribute == "style":
				if len(p.styleProperties) > 0 {
					styled = append(styled, tag)
				}
			case attributeAllowed(attribute) && urlAttributeAllowed(tag, attribute):
				attributesByName[attribute] = append(attributesByName[attribute], tag)
			}
		}
	}
	for attribute, onTags := range attributesByName {
		slices.Sort(onTags)
		policy.AllowAttrs(attribute).OnElements(slices.Compact(onTags)...)
	}
	if len(restricted) > 0 {
		policy.AllowAttrs("class").OnElements(restricted...)
	}
	if len(styled) > 0 {
		slices.Sort(styled)
		policy.AllowStyles(p.styleProperties...).MatchingHandler(styleValueSafe).OnElements(slices.Compact(styled)...)
	}

	if _, ok := s.tags["a"]; ok {
		switch p.target {
		case TargetKeep:
			policy.AllowAttrs("target").Matching(regexp.MustCompile(`^_(?:blank|self)$`)).OnElements("a")
		case TargetBlank:
			policy.AddTargetBlankToFullyQualifiedLinks(true)
		}
	}

	s.policy = policy
	return s, nil
}

// Clean returns html with everything the profile does not allow removed (or
// escaped, in [ModeEscape]). It never fails: markup that cannot be made safe is
// removed. The result is HTML meant to be written into an HTML text or element
// context; do not place it inside an attribute value, a script or a style.
func (s *Sanitizer) Clean(html string) string {
	prepared := html
	if s.mode == ModeEscape {
		prepared = escapeDisallowedTags(html, s.allowedTag)
	}

	cleaned := s.run(prepared)
	if s.maxLength > 0 && utf8.RuneCountInString(cleaned) > s.maxLength {
		return s.truncate(cleaned)
	}

	return cleaned
}

// CleanBytes is Clean for a byte slice. The input is not modified.
func (s *Sanitizer) CleanBytes(html []byte) []byte {
	return []byte(s.Clean(string(html)))
}

func (s *Sanitizer) allowedTag(tag string) bool {
	_, ok := s.tags[tag]

	return ok
}

func (s *Sanitizer) run(markup string) string {
	return s.normalize(s.policy.Sanitize(markup))
}

// escapeDisallowedTags turns every tag the profile does not allow into visible
// text by escaping its "<".
//
// This only ever makes markup safer, because the result still goes through the
// sanitizer; the scan just has to find disallowed tag starts, and it skips
// over the allowed tags (and the quoted attribute values inside them) so those
// stay intact.
func escapeDisallowedTags(input string, allowed func(string) bool) string {
	var out strings.Builder
	out.Grow(len(input) + 16)
	copied, index := 0, 0

	for index < len(input) {
		if input[index] != '<' {
			index++

			continue
		}

		nameStart := index + 1
		if nameStart < len(input) && input[nameStart] == '/' {
			nameStart++
		}
		nameEnd := nameStart
		for nameEnd < len(input) && (isASCIILetter(input[nameEnd]) || isASCIIDigit(input[nameEnd]) || input[nameEnd] == '-') {
			nameEnd++
		}

		if nameEnd == nameStart || !isASCIILetter(input[nameStart]) {
			// Not a tag start ("<3", "<!--", "<!doctype"): the parser handles it.
			index++

			continue
		}

		if allowed(strings.ToLower(input[nameStart:nameEnd])) {
			index = tagEnd(input, nameEnd)

			continue
		}

		out.WriteString(input[copied:index])
		out.WriteString("&lt;")
		index++
		copied = index
	}

	out.WriteString(input[copied:])

	return out.String()
}

func isASCIILetter(b byte) bool { return b >= 'a' && b <= 'z' || b >= 'A' && b <= 'Z' }
func isASCIIDigit(b byte) bool  { return b >= '0' && b <= '9' }

// tagEnd returns the index after the ">" that closes a tag whose name ends at
// from, skipping quoted values that follow "=".
func tagEnd(input string, from int) int {
	index := from

	for index < len(input) {
		switch input[index] {
		case '>':
			return index + 1
		case '=':
			index++
			for index < len(input) && isSpace(input[index]) {
				index++
			}
			if index < len(input) && (input[index] == '"' || input[index] == '\'') {
				quote := input[index]
				index++
				for index < len(input) && input[index] != quote {
					index++
				}
				index++
			}
		default:
			index++
		}
	}

	return len(input)
}

func isSpace(b byte) bool {
	return b == ' ' || b == '\t' || b == '\n' || b == '\r' || b == '\f'
}

// truncate cuts already cleaned markup to the limit and cleans it again, which
// closes the tags the cut left open and drops a tag or entity that was cut in
// half. The cut moves back until the closing tags fit as well.
func (s *Sanitizer) truncate(cleaned string) string {
	limit := s.maxLength
	cut := limit

	for {
		head := prefixRunes(cleaned, cut)
		result := s.run(head)
		length := utf8.RuneCountInString(result)

		if length <= limit {
			return result
		}
		if cut == 0 {
			return ""
		}

		cut = min(max(cut-(length-limit), 0), cut-1)
	}
}

// prefixRunes returns the first n characters of text, without a trailing
// partial tag or entity.
func prefixRunes(text string, n int) string {
	end := len(text)
	count := 0
	for index := range text {
		if count == n {
			end = index

			break
		}
		count++
	}

	head := text[:end]
	if open := strings.LastIndexByte(head, '<'); open >= 0 && !strings.Contains(head[open:], ">") {
		head = head[:open]
	}
	if amp := strings.LastIndexByte(head, '&'); amp >= 0 && !strings.Contains(head[amp:], ";") && len(head)-amp <= 10 {
		head = head[:amp]
	}

	return head
}

// normalize balances the tags in the output of the underlying sanitizer, which
// only filters tokens: an unclosed tag is closed at the end (or where its
// parent closes) and a stray end tag is dropped, so the result is always
// well nested. It also filters class tokens and prefixes ids. That output is
// canonical: every attribute value is quoted and escaped, so a ">" never
// appears inside a tag and a "<" always starts one.
func (s *Sanitizer) normalize(markup string) string {
	var out strings.Builder
	out.Grow(len(markup) + 16)
	// hidden marks an element whose start tag was left out, so its end tag is
	// left out too.
	type element struct {
		name   string
		hidden bool
	}
	var stack []element
	open := map[string]int{}

	for markup != "" {
		lt := strings.IndexByte(markup, '<')
		if lt < 0 {
			out.WriteString(markup)

			break
		}
		out.WriteString(markup[:lt])
		markup = markup[lt:]

		if strings.HasPrefix(markup, "<!--") {
			end := strings.Index(markup, "-->")
			if end < 0 {
				out.WriteString(markup)

				break
			}
			out.WriteString(markup[:end+3])
			markup = markup[end+3:]

			continue
		}

		gt := strings.IndexByte(markup, '>')
		if gt < 0 {
			// Cannot happen in canonical output; never pass an unterminated tag on.
			break
		}
		tag := markup[:gt+1]
		markup = markup[gt+1:]

		if strings.HasPrefix(tag, "</") {
			name := strings.ToLower(strings.TrimSpace(tag[2 : len(tag)-1]))
			if open[name] == 0 {
				continue
			}
			for {
				top := stack[len(stack)-1]
				stack = stack[:len(stack)-1]
				open[top.name]--
				if !top.hidden {
					out.WriteString("</" + top.name + ">")
				}
				if top.name == name {
					break
				}
			}

			continue
		}

		name := tagName(tag)
		if name == "" {
			continue
		}
		rewritten, hidden := s.rewriteTag(name, tag)
		if !hidden {
			out.WriteString(rewritten)
		}
		if !voidTag(name) && !strings.HasSuffix(tag, "/>") {
			stack = append(stack, element{name, hidden})
			open[name]++
		}
	}

	for i := len(stack) - 1; i >= 0; i-- {
		if !stack[i].hidden {
			out.WriteString("</" + stack[i].name + ">")
		}
	}

	return out.String()
}

// tagName returns the lowercase name of a start tag, or "" when it is not one.
func tagName(tag string) string {
	if len(tag) < 3 || !isASCIILetter(tag[1]) {
		return ""
	}
	end := 1
	for end < len(tag) && !isSpace(tag[end]) && tag[end] != '>' && tag[end] != '/' {
		end++
	}

	return strings.ToLower(tag[1:end])
}

func voidTag(name string) bool {
	switch name {
	case "area", "base", "br", "col", "embed", "hr", "img", "input", "link", "meta", "source", "track", "wbr":
		return true
	}

	return false
}

// rewriteTag rewrites one start tag such as `<p class="a b" id="x">`. It
// reports hidden for a link that has no attribute but a kept rel: the
// underlying sanitizer drops a link without attributes, and kept rel tokens
// must not make one survive.
func (s *Sanitizer) rewriteTag(name, tag string) (rewritten string, hidden bool) {
	nameEnd := 1 + len(name)
	allowedClasses, restricted := s.classes[name]

	link := s.rel != nil && (name == "a" || name == "area")
	var attrs linkAttributes
	tail := ""
	others := 0

	var out strings.Builder
	out.WriteString(tag[:nameEnd])
	rest := tag[nameEnd:]

	for len(rest) > 0 {
		skip := 0
		for skip < len(rest) && isSpace(rest[skip]) {
			skip++
		}
		space := rest[:skip]
		rest = rest[skip:]
		if rest == "" || rest[0] == '>' || rest[0] == '/' {
			tail = rest

			break
		}

		keyEnd := 0
		for keyEnd < len(rest) && !isSpace(rest[keyEnd]) && rest[keyEnd] != '=' && rest[keyEnd] != '>' && rest[keyEnd] != '/' {
			keyEnd++
		}
		key := rest[:keyEnd]
		rest = rest[keyEnd:]

		if !strings.HasPrefix(rest, `="`) {
			if link {
				attrs.note(key, "")
				if key == "rel" {
					continue
				}
				others++
			}
			out.WriteString(space + key)

			continue
		}
		valueEnd := strings.IndexByte(rest[2:], '"')
		if valueEnd < 0 {
			out.WriteString(space + key + rest)

			return out.String(), false
		}
		value := rest[2 : 2+valueEnd]
		rest = rest[2+valueEnd+1:]
		if link {
			attrs.note(key, html.UnescapeString(value))
			if key != "rel" {
				others++
			}
		}

		switch {
		case link && key == "rel":
			// Written once, after the other attributes, from the rules.
		case key == "class" && restricted:
			var kept []string
			for _, class := range strings.Fields(html.UnescapeString(value)) {
				if _, ok := allowedClasses[class]; ok {
					kept = append(kept, class)
				}
			}
			if len(kept) > 0 {
				out.WriteString(space + `class="` + html.EscapeString(strings.Join(kept, " ")) + `"`)
			}
		case key == "id" && s.idPrefix != "":
			id := html.UnescapeString(value)
			if !strings.HasPrefix(id, s.idPrefix) {
				id = s.idPrefix + id
			}
			out.WriteString(space + `id="` + html.EscapeString(id) + `"`)
		default:
			out.WriteString(space + key + `="` + value + `"`)
		}
	}

	if link {
		if name == "a" && others == 0 {
			return "", true
		}
		if rel := s.rel.value(attrs); rel != "" {
			out.WriteString(` rel="` + html.EscapeString(rel) + `"`)
		}
	}
	out.WriteString(tail)

	return out.String(), false
}
