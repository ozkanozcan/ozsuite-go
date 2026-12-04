package columnsortable

import (
	"strings"
)

// Link is a sortable table header link (@sortablelink in Blade). Build it with
// [NewLink] and the chained setters; it is not changed by [Link.Render].
type Link struct {
	column     string
	title      string
	hasTitle   bool
	htmlTitle  bool
	query      Query
	attributes []attribute
}

type attribute struct{ name, value string }

// NewLink returns a link that sorts by column, or by relation.column.
func NewLink(column string) *Link { return &Link{column: column} }

func (l *Link) clone() *Link {
	c := *l
	c.attributes = append([]attribute(nil), l.attributes...)

	return &c
}

// Title sets the link text: formatted by FormattingFunction and escaped.
// Without it the column name is used.
func (l *Link) Title(title string) *Link {
	c := l.clone()
	c.title, c.hasTitle, c.htmlTitle = title, true, false

	return c
}

// HTMLTitle sets markup as the link text, written unescaped and unformatted
// (Htmlable in PHP). Make sure it is safe.
func (l *Link) HTMLTitle(markup string) *Link {
	c := l.clone()
	c.title, c.hasTitle, c.htmlTitle = markup, true, true

	return c
}

// Query sets the default query parameters of the link (the 3rd @sortablelink
// parameter). A direction of asc or desc fixes the direction instead of
// toggling it. A null value drops a key when OverrideQueryString is on.
func (l *Link) Query(q Query) *Link {
	c := l.clone()
	c.query = q

	return c
}

// QueryParam adds one default query parameter.
func (l *Link) QueryParam(key string, value any) *Link {
	c := l.clone()
	c.query = c.query.Set(key, value)

	return c
}

// Attribute adds an anchor attribute (the 4th @sortablelink parameter). A class
// is added to the configured classes and href replaces the target URL: the
// sort query string is appended to it.
func (l *Link) Attribute(name, value string) *Link {
	c := l.clone()
	c.attributes = append(c.attributes, attribute{name, value})

	return c
}

// Href links to href instead of the current page.
func (l *Link) Href(href string) *Link { return l.Attribute("href", href) }

// Render returns the anchor markup followed or wrapped by the icon.
//
// With InjectTitleAs the formatted title is merged into req first, so this and
// every later link of the request carries it. The error wraps
// [ErrMalformedSort] when the column has more than one relation separator.
func (l *Link) Render(req *RequestState, opts Options) (string, error) {
	sortColumn, err := columnOf(l.column, opts)
	if err != nil {
		return "", err
	}

	title, isHTML := l.formattedTitle(sortColumn, opts)
	if opts.InjectTitleAs != "" {
		req.Merge(opts.InjectTitleAs, title)
	}

	icon, direction := determineDirection(req, sortColumn, l.column, opts)
	query := l.query
	direction = fixedDirection(direction, &query)

	attrs := append([]attribute(nil), l.attributes...)
	class := anchorClass(req, l.column, &attrs, opts)
	url := buildURL(buildQuery(req, query, l.column, direction, opts), attrs, req)

	var b strings.Builder
	b.WriteString("<a")
	if len(class) > 0 {
		b.WriteString(` class="` + escape(strings.Join(class, " ")) + `"`)
	}
	b.WriteString(` href="` + escape(url) + `"`)
	b.WriteString(attributeString(attrs))
	b.WriteString(">")
	if isHTML {
		b.WriteString(title)
	} else {
		b.WriteString(escape(title))
	}
	b.WriteString(trailingTag(icon, opts))

	return b.String(), nil
}

// URL returns the URL the link points to, without the anchor tag
// (@sortableurl). It is not HTML-escaped. Only the column, the query
// parameters and href matter.
func (l *Link) URL(req *RequestState, opts Options) (string, error) {
	sortColumn, err := columnOf(l.column, opts)
	if err != nil {
		return "", err
	}

	_, direction := determineDirection(req, sortColumn, l.column, opts)
	query := l.query
	direction = fixedDirection(direction, &query)

	var attrs []attribute
	for _, a := range l.attributes {
		if a.name == "href" {
			attrs = append(attrs, a)
		}
	}

	return buildURL(buildQuery(req, query, l.column, direction, opts), attrs, req), nil
}

func (l *Link) formattedTitle(sortColumn string, opts Options) (title string, isHTML bool) {
	format := func(s string) string {
		if opts.FormattingFunction == nil {
			return s
		}

		return opts.FormattingFunction(s)
	}

	switch {
	case l.hasTitle && l.htmlTitle:
		return l.title, true
	case l.hasTitle && !opts.FormatCustomTitles:
		return l.title, false
	case l.hasTitle:
		return format(l.title), false
	}

	return format(sortColumn), false
}

// columnOf returns the column part of a sort parameter.
func columnOf(parameter string, opts Options) (string, error) {
	_, column, has, err := splitSort(parameter, opts.URIRelationColumnSeparator)
	if err != nil {
		return "", err
	}
	if has {
		return column, nil
	}

	return parameter, nil
}

func determineDirection(req *RequestState, sortColumn, parameter string, opts Options) (string, Direction) {
	if sort, ok := req.Sort(); ok && sort == parameter {
		raw, _ := req.Direction()
		if current, valid := ParseDirectionExact(raw); valid {
			suffix := opts.AscSuffix
			if current == Desc {
				suffix = opts.DescSuffix
			}

			return opts.IconFor(sortColumn) + suffix, current.Reverse()
		}
	}

	next := opts.DefaultDirectionUnsorted
	if next == "" {
		next = Asc
	}

	return opts.SortableIcon, next
}

// fixedDirection: a direction of asc or desc in the link's query parameters
// fixes the direction. Any other value is ignored. The key is removed so it
// never reaches the query string twice.
func fixedDirection(direction Direction, query *Query) Direction {
	if raw, ok := query.GetString("direction"); ok {
		if fixed, valid := ParseDirectionExact(raw); valid {
			direction = fixed
		}
	}
	*query = query.Remove("direction")

	return direction
}

func trailingTag(icon string, opts Options) string {
	if !opts.EnableIcons {
		return "</a>"
	}

	tag := `<i class="` + escape(icon) + `"></i>`
	if opts.ClickableIcon {
		return opts.IconTextSeparator + tag + "</a>"
	}

	return "</a>" + opts.IconTextSeparator + tag
}

func anchorClass(req *RequestState, parameter string, attrs *[]attribute, opts Options) []string {
	var class []string
	_, hasSort := req.Sort()
	current, _ := req.Sort()
	active := hasSort && req.Params().Has("sort") && current == parameter

	if opts.AnchorClass != "" {
		class = append(class, opts.AnchorClass)
	}
	if opts.ActiveAnchorClass != "" && active {
		class = append(class, opts.ActiveAnchorClass)
	}
	if opts.DirectionAnchorClassPrefix != "" && active {
		suffix := opts.DescSuffix
		if direction, _ := req.Direction(); direction == "asc" {
			suffix = opts.AscSuffix
		}
		class = append(class, opts.DirectionAnchorClassPrefix+suffix)
	}

	for i, a := range *attrs {
		if a.name == "class" {
			for _, part := range strings.Split(a.value, " ") {
				if part != "" {
					class = append(class, part)
				}
			}
			*attrs = append(append([]attribute(nil), (*attrs)[:i]...), (*attrs)[i+1:]...)

			break
		}
	}

	return class
}

// buildQuery returns the current query string without sort, direction and
// page, plus the link's parameters, plus the new sort.
func buildQuery(req *RequestState, query Query, parameter string, direction Direction, opts Options) string {
	var persisted Query
	for _, key := range req.Params().Except("sort", "direction", "page").Keys() {
		if v, _ := req.Params().Get(key); !v.Blank() {
			persisted = persisted.Set(key, v)
		}
	}

	// By default the current request wins over the link's own parameters, which
	// then only fill in missing keys. With OverrideQueryString the link wins, so
	// it can change or (with null) drop a value.
	merged := persisted.MergedInto(query)
	if opts.OverrideQueryString {
		merged = query.MergedInto(persisted)
	}

	return merged.Set("sort", parameter).Set("direction", string(direction)).Build()
}

func attributeString(attrs []attribute) string {
	var b strings.Builder
	for _, a := range attrs {
		if a.name == "href" || !isAttributeName(a.name) {
			continue
		}
		b.WriteString(" " + a.name)
		if a.value != "" {
			b.WriteString(`="` + escape(a.value) + `"`)
		}
	}

	return b.String()
}

func isAttributeName(name string) bool {
	if name == "" {
		return false
	}
	for _, r := range name {
		ok := r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || strings.ContainsRune("-_:.@", r)
		if !ok {
			return false
		}
	}

	return true
}

// buildURL is the target: the href attribute (or the current path) with the
// query string, and the fragment at the very end.
func buildURL(query string, attrs []attribute, req *RequestState) string {
	href := ""
	for _, a := range attrs {
		if a.name == "href" {
			href = a.value

			break
		}
	}
	fragment := ""

	// A fragment must follow the query string: in "/page#tab?sort=x" the browser
	// reads "tab?sort=x" as the fragment.
	if i := strings.IndexByte(href, '#'); i >= 0 {
		href, fragment = href[:i], href[i:]
	}

	if href == "" {
		// Root-relative, so a request to /javascript://x/ can never become the
		// href by being mistaken for an absolute URL.
		return req.BaseURL() + "/" + strings.TrimLeft(req.Path(), "/") + "?" + query + fragment
	}

	separator := "?"
	if strings.Contains(href, "?") {
		separator = "&"
	}

	return toURL(href, req.BaseURL()) + separator + query + fragment
}

// toURL is Laravel's url() for a path: absolute URLs stay as they are,
// anything else is joined to the base URL.
func toURL(path, base string) string {
	if isAbsolute(path) {
		return path
	}

	return base + "/" + strings.TrimLeft(path, "/")
}

func isAbsolute(path string) bool {
	lower := strings.ToLower(path)
	for _, prefix := range []string{"#", "//", "mailto:", "tel:", "sms:", "http://", "https://"} {
		if strings.HasPrefix(lower, prefix) {
			return true
		}
	}

	scheme, _, ok := strings.Cut(lower, "://")
	if !ok || scheme == "" || scheme[0] < 'a' || scheme[0] > 'z' {
		return false
	}
	for _, r := range scheme {
		if !(r >= 'a' && r <= 'z' || r >= '0' && r <= '9' || r == '+' || r == '-' || r == '.') {
			return false
		}
	}

	return true
}

var htmlEscaper = strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;", `"`, "&quot;", "'", "&#039;")

// escape is htmlspecialchars with quotes, like Laravel's e().
func escape(s string) string { return htmlEscaper.Replace(s) }
