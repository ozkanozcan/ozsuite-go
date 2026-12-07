package purifier

import (
	"slices"
	"strings"
)

// AnyTag is the tag key for attributes and classes that apply to every
// allowed tag.
const AnyTag = "*"

// Profile is one set of rules: which tags, attributes, classes and URL schemes
// survive cleaning. It is plain data. Build one from a preset ([Standard],
// [Strict], [Comment], [RichText], [Text], [Empty]) and adjust it with the
// chained methods, each of which returns a modified copy and leaves the
// receiver alone. The zero value is the same as [Empty].
//
// Some things are never allowed, whatever the profile says: the tags script,
// style, iframe, object, embed, svg, math, template and similar containers,
// on* event attributes, srcdoc, rel (it is set by the profile; only the tokens
// listed with [Profile.KeepRel] are taken from the input), URL attributes the sanitizer does not check (action,
// formaction, poster, srcset and similar), and the javascript: and vbscript:
// URL schemes. data: URLs are removed unless "data" is added with
// [Profile.URLSchemes], which applies to links as well as images.
type Profile struct {
	tags            []string
	attributes      map[string][]string
	classes         map[string][]string
	urlSchemes      []string
	styleProperties []string
	noFollow        bool
	keepReferrer    bool
	externalRel     string
	internalHosts   []string
	keepRel         []string
	target          Target
	mode            Mode
	denyRelative    bool
	keepComments    bool
	idPrefix        string
	maxLength       int
}

// Empty returns a profile that allows nothing: every tag is removed and only
// text stays. Links still get rel="noreferrer" when other tags are added.
func Empty() Profile { return Profile{} }

// Text returns the plain text profile: all markup is removed and only the text
// content stays.
func Text() Profile { return Empty() }

// Strict returns the inline formatting profile: b, strong, i, em, u, br and p
// without attributes, links or images.
func Strict() Profile {
	return Empty().Tags("b", "strong", "i", "em", "u", "br", "p")
}

// Standard returns the general purpose profile: headings, paragraphs, lists,
// tables, links and images with the usual attributes, http, https, mailto and
// tel URLs, no styles and no classes.
func Standard() Profile {
	return Empty().
		Tags(
			"a", "abbr", "b", "blockquote", "br", "caption", "cite", "code", "dd", "del", "div", "dl", "dt",
			"em", "h1", "h2", "h3", "h4", "h5", "h6", "hr", "i", "img", "ins", "li", "mark", "ol", "p", "pre",
			"q", "s", "small", "span", "strong", "sub", "sup", "table", "tbody", "td", "tfoot", "th", "thead",
			"tr", "u", "ul",
		).
		Attributes("a", "href", "title").
		Attributes("img", "src", "alt", "title", "width", "height").
		Attributes("td", "colspan", "rowspan").
		Attributes("th", "colspan", "rowspan", "scope").
		Attributes("abbr", "title").
		URLSchemes("http", "https", "mailto", "tel")
}

// Comment returns the profile for untrusted user comments: basic formatting,
// quotes, code, lists and links. Links get rel="noreferrer nofollow", relative
// URLs are removed, nothing else is allowed.
func Comment() Profile {
	return Empty().
		Tags("a", "b", "blockquote", "br", "code", "em", "i", "li", "ol", "p", "pre", "s", "strong", "u", "ul").
		Attributes("a", "href", "title").
		URLSchemes("http", "https", "mailto").
		AllowRelativeURLs(false).
		NoFollow(true)
}

// RichText returns the profile for WYSIWYG editors such as TinyMCE, Quill or
// Trix: everything in [Standard] plus figures, definition and details
// elements, class, lang, dir and title on every tag, a safe subset of inline
// style properties, target on links (_blank or _self only, with
// rel="noreferrer noopener") and table layout attributes.
func RichText() Profile {
	return Standard().
		AddTags(
			"address", "article", "aside", "col", "colgroup", "details", "dfn", "figcaption", "figure", "footer",
			"header", "kbd", "nav", "samp", "section", "summary", "var", "wbr",
		).
		AddAttributes(AnyTag, "class", "lang", "dir", "title", "style").
		AddAttributes("a", "hreflang").
		AddAttributes("img", "loading").
		AddAttributes("ol", "start", "type").
		AddAttributes("li", "value").
		AddAttributes("td", "align", "valign", "width", "height").
		AddAttributes("th", "align", "valign", "width", "height").
		AddAttributes("table", "border", "cellpadding", "cellspacing", "width").
		AddAttributes("col", "span", "width").
		AddAttributes("colgroup", "span", "width").
		AddAttributes("details", "open").
		StyleProperties(
			"background-color", "border", "border-collapse", "border-color", "border-style", "border-width",
			"color", "direction", "font-family", "font-size", "font-style", "font-weight", "height",
			"line-height", "list-style-type", "margin", "margin-bottom", "margin-left", "margin-right",
			"margin-top", "padding", "padding-bottom", "padding-left", "padding-right", "padding-top",
			"text-align", "text-decoration", "text-indent", "vertical-align", "width",
		).
		Target(TargetKeep)
}

// names lowercases, trims, drops empty entries and removes duplicates, keeping
// the result sorted so profiles compare and print the same way every time.
func names(items []string) []string {
	out := make([]string, 0, len(items))
	for _, item := range items {
		if item = strings.ToLower(strings.TrimSpace(item)); item != "" {
			out = append(out, item)
		}
	}
	slices.Sort(out)

	return slices.Compact(out)
}

func (p Profile) clone() Profile {
	p.tags = slices.Clone(p.tags)
	p.urlSchemes = slices.Clone(p.urlSchemes)
	p.styleProperties = slices.Clone(p.styleProperties)
	p.internalHosts = slices.Clone(p.internalHosts)
	p.keepRel = slices.Clone(p.keepRel)
	p.attributes = cloneLists(p.attributes)
	p.classes = cloneLists(p.classes)

	return p
}

func cloneLists(in map[string][]string) map[string][]string {
	out := make(map[string][]string, len(in))
	for key, list := range in {
		out[key] = slices.Clone(list)
	}

	return out
}

// Tags replaces the allowed tags. Names are case-insensitive.
func (p Profile) Tags(tags ...string) Profile {
	p = p.clone()
	p.tags = names(tags)

	return p
}

// AddTags allows more tags.
func (p Profile) AddTags(tags ...string) Profile {
	p = p.clone()
	p.tags = names(append(p.tags, tags...))

	return p
}

// RemoveTags disallows tags.
func (p Profile) RemoveTags(tags ...string) Profile {
	p = p.clone()
	drop := names(tags)
	p.tags = slices.DeleteFunc(p.tags, func(tag string) bool { return slices.Contains(drop, tag) })

	return p
}

// Attributes replaces the attributes allowed on tag. Use [AnyTag] for
// attributes allowed on every tag. No attributes removes the entry.
//
// class is restricted by [Profile.Classes] when the tag has a class list and
// allows any class otherwise. style needs [Profile.StyleProperties] and is
// dropped without it. href, src and cite are only honoured on the tags whose
// URLs the sanitizer checks (a and area, img and media tags, quote and edit
// tags). target is controlled by [Profile.Target], not by this list.
func (p Profile) Attributes(tag string, attributes ...string) Profile {
	p = p.clone()
	tag = strings.ToLower(strings.TrimSpace(tag))
	if list := names(attributes); len(list) > 0 {
		p.attributes[tag] = list
	} else {
		delete(p.attributes, tag)
	}

	return p
}

// AddAttributes allows more attributes on tag (or on every tag with [AnyTag]).
func (p Profile) AddAttributes(tag string, attributes ...string) Profile {
	p = p.clone()
	tag = strings.ToLower(strings.TrimSpace(tag))
	if list := names(append(p.attributes[tag], attributes...)); len(list) > 0 {
		p.attributes[tag] = list
	}

	return p
}

// Classes restricts the class attribute of tag (or of every tag with
// [AnyTag]) to these class names, which also allows the attribute on that tag.
// Other classes are removed one by one; an element left without classes loses
// the attribute. A tag's own list wins over the [AnyTag] list. No classes
// removes the entry.
func (p Profile) Classes(tag string, classes ...string) Profile {
	p = p.clone()
	tag = strings.ToLower(strings.TrimSpace(tag))
	list := make([]string, 0, len(classes))
	for _, class := range classes {
		if class = strings.TrimSpace(class); class != "" && !strings.ContainsAny(class, " \t\r\n\f") {
			list = append(list, class)
		}
	}
	slices.Sort(list)
	if list = slices.Compact(list); len(list) > 0 {
		p.classes[tag] = list
	} else {
		delete(p.classes, tag)
	}

	return p
}

// URLSchemes replaces the URL schemes allowed in href, src and cite, without
// the colon: "http", "https". javascript and vbscript are ignored if listed.
func (p Profile) URLSchemes(schemes ...string) Profile {
	p = p.clone()
	p.urlSchemes = names(schemes)

	return p
}

// StyleProperties sets the CSS properties an inline style attribute may keep.
// Other properties are dropped. A value that contains url(, expression,
// javascript:, @import, behavior, a comment or an escape is dropped too. Without
// properties the style attribute is always removed.
func (p Profile) StyleProperties(properties ...string) Profile {
	p = p.clone()
	p.styleProperties = names(properties)

	return p
}

// NoFollow adds nofollow to the rel value of every link.
func (p Profile) NoFollow(on bool) Profile {
	p.noFollow = on

	return p
}

// NoReferrer adds noreferrer to the rel value of every link. It is on by
// default; links with target="_blank" also get noopener. The profile's rel is
// always set by the profile, never taken from the input. A profile that keeps
// target="_blank" always sends noreferrer, whatever this setting says, so a
// new tab never gets a handle on the opener.
func (p Profile) NoReferrer(on bool) Profile {
	p.keepReferrer = !on

	return p
}

// ExternalLinkRel sets the rel value for external links only, such as
// "noopener". Internal links get none from the profile. An empty value (the
// default) turns the feature off.
//
// A link is internal when its href is relative (/a, a/b, ../x, ?q, #top or
// empty), when it is a mailto: or tel: link, or when it is an absolute http,
// https, ftp, ws or wss URL, or //host/path, whose host is listed with
// [Profile.InternalHosts]. Every other link is external: other hosts,
// look-alikes such as example.com.evil.test, schemes without a host and any
// href that cannot be classified with certainty. A link without an href, or
// whose href the profile removed, gets no external value.
//
// While it is set, the profile's rel for every link is replaced: NoReferrer
// (including its default) is not applied. [Profile.NoFollow] still adds
// nofollow to every link, and a link that ends up with target="_blank" always
// gets noopener, internal or not.
func (p Profile) ExternalLinkRel(rel string) Profile {
	p.externalRel = strings.Join(relTokens(rel), " ")

	return p
}

// InternalHosts sets the hosts that count as internal for
// [Profile.ExternalLinkRel], such as "example.com" and "www.example.com". It
// replaces the list. An entry may also be a URL. Hosts are compared exactly,
// without case, port, user info or a trailing dot; there are no wildcards, so
// list www.example.com as well as example.com. Internationalized names are
// compared as written, so list the form your links use (or both forms).
// Entries that are not a usable host are ignored. Without ExternalLinkRel the
// list has no effect.
func (p Profile) InternalHosts(hosts ...string) Profile {
	p.internalHosts = normalizeHostEntries(hosts)

	return p
}

// KeepRel keeps these tokens of an author's rel attribute on links, such as
// "nofollow", "ugc" and "sponsored". It replaces the list; an empty list (the
// default) removes every author rel.
//
// The author's value is split at ASCII whitespace and compared without case.
// Tokens that are not listed are dropped, and so is anything that is not
// separated by ASCII whitespace ("a,b" is one token). Kept tokens are written
// in lowercase after the profile's own value, without duplicates; when nothing
// is left and the profile adds nothing, no rel attribute is written. rel is
// only kept on a, and nothing else about a link is let through: tags,
// attributes and URL schemes are still checked by the profile, and
// target="_blank" still gets noopener. List only tokens you trust authors
// with; "opener" is the one that weakens a link.
func (p Profile) KeepRel(tokens ...string) Profile {
	var list []string
	for _, token := range tokens {
		list = append(list, relTokens(token)...)
	}
	slices.Sort(list)
	p.keepRel = slices.Compact(list)

	return p
}

// Target sets how the target attribute of links is treated.
func (p Profile) Target(target Target) Profile {
	p.target = target

	return p
}

// Mode sets whether disallowed markup is stripped or escaped.
func (p Profile) Mode(mode Mode) Profile {
	p.mode = mode

	return p
}

// AllowRelativeURLs keeps (true, the default) or removes (false) relative URLs
// such as /docs or ../image.png.
func (p Profile) AllowRelativeURLs(allow bool) Profile {
	p.denyRelative = !allow

	return p
}

// KeepComments keeps HTML comments (true) or removes them (false, the
// default).
func (p Profile) KeepComments(keep bool) Profile {
	p.keepComments = keep

	return p
}

// IDPrefix prefixes every id attribute, which protects the page from DOM
// clobbering. An id that already has the prefix is left alone, so cleaning
// twice gives the same result. It only has an effect when id is an allowed
// attribute.
func (p Profile) IDPrefix(prefix string) Profile {
	p.idPrefix = prefix

	return p
}

// MaxLength cuts the result to at most n characters of markup. The cut is made
// before the last open tag or entity, the tags that were open are closed
// again, and the result never exceeds the limit. Zero means no limit;
// [Profile.Build] rejects a negative limit.
func (p Profile) MaxLength(n int) Profile {
	p.maxLength = n

	return p
}

// AllowedTags returns the allowed tags, sorted.
func (p Profile) AllowedTags() []string { return slices.Clone(p.tags) }

// AllowedAttributes returns the attributes allowed on tag, not counting the
// [AnyTag] attributes, sorted.
func (p Profile) AllowedAttributes(tag string) []string {
	return slices.Clone(p.attributes[strings.ToLower(strings.TrimSpace(tag))])
}

// AllowedURLSchemes returns the allowed URL schemes, sorted.
func (p Profile) AllowedURLSchemes() []string { return slices.Clone(p.urlSchemes) }

// Limit returns the length limit, zero when there is none.
func (p Profile) Limit() int { return p.maxLength }

// CurrentMode returns the mode.
func (p Profile) CurrentMode() Mode { return p.mode }

// Build compiles the profile into a [Sanitizer]. The sanitizer is immutable
// and safe for concurrent use; build it once and reuse it. It returns an error
// matching [ErrInvalidConfig] for a negative length limit.
func (p Profile) Build() (*Sanitizer, error) {
	return newSanitizer(p.clone())
}
