package breadcrumbs

import (
	"strings"
	"unicode"
)

// HTML renders the trail as an HTML nav element. An empty trail renders as an
// empty string. Titles and URLs are escaped, and URLs with a scheme other than
// http, https, mailto and tel (such as javascript:) are not linked.
func (t Trail) HTML(opts HTMLOptions) string {
	if len(t) == 0 {
		return ""
	}

	label := opts.AriaLabel
	if label == "" {
		label = "breadcrumb"
	}

	if opts.Style == StyleTailwind {
		return t.tailwind(opts, label)
	}

	return t.bootstrap(opts, label)
}

func (t Trail) bootstrap(opts HTMLOptions, label string) string {
	var sb strings.Builder

	sb.WriteString(`<nav aria-label="` + escape(label) + `"><ol class="breadcrumb">`)

	last := len(t) - 1
	for i, crumb := range t {
		url, linked := link(crumb, i == last, opts)

		switch {
		case linked:
			sb.WriteString(`<li class="breadcrumb-item"><a href="` + escape(url) + `">` + escape(crumb.Title) + `</a></li>`)
		case i == last:
			sb.WriteString(`<li class="breadcrumb-item active" aria-current="page">` + escape(crumb.Title) + `</li>`)
		default:
			sb.WriteString(`<li class="breadcrumb-item">` + escape(crumb.Title) + `</li>`)
		}
	}

	sb.WriteString(`</ol></nav>`)

	return sb.String()
}

const (
	chevron = `<svg class="rtl:rotate-180 w-3 h-3 text-gray-400 mx-1" aria-hidden="true" ` +
		`xmlns="http://www.w3.org/2000/svg" fill="none" viewBox="0 0 6 10"><path stroke="currentColor" ` +
		`stroke-linecap="round" stroke-linejoin="round" stroke-width="2" d="m1 9 4-4-4-4"/></svg>`
	linkClass = "text-sm font-medium text-gray-700 hover:text-blue-600 dark:text-gray-400 dark:hover:text-white"
	textClass = "text-sm font-medium text-gray-500 dark:text-gray-400"
)

func (t Trail) tailwind(opts HTMLOptions, label string) string {
	var sb strings.Builder

	sb.WriteString(`<nav class="flex" aria-label="` + escape(label) +
		`"><ol class="inline-flex items-center space-x-1 md:space-x-2 rtl:space-x-reverse">`)

	last := len(t) - 1
	for i, crumb := range t {
		var inner string
		if url, linked := link(crumb, i == last, opts); linked {
			inner = `<a href="` + escape(url) + `" class="` + linkClass + `">` + escape(crumb.Title) + `</a>`
		} else {
			inner = `<span class="` + textClass + `">` + escape(crumb.Title) + `</span>`
		}

		current := ""
		if i == last {
			current = ` aria-current="page"`
		}

		if i == 0 {
			sb.WriteString(`<li class="inline-flex items-center"` + current + `>` + inner + `</li>`)
		} else {
			sb.WriteString(`<li` + current + `><div class="flex items-center">` + chevron + inner + `</div></li>`)
		}
	}

	sb.WriteString(`</ol></nav>`)

	return sb.String()
}

// link returns the URL to link a crumb to, or false for plain text.
func link(c Crumb, isLast bool, opts HTMLOptions) (string, bool) {
	if (isLast && !opts.LinkCurrent) || c.URL == "" || !safeURL(c.URL) {
		return "", false
	}

	return c.URL, true
}

// safeURL allows relative URLs and http, https, mailto and tel, and refuses
// javascript:, data: and friends.
func safeURL(url string) bool {
	// Browsers ignore leading whitespace and control characters, and tabs or
	// newlines inside the scheme.
	cleaned := strings.TrimLeftFunc(url, func(r rune) bool { return unicode.IsSpace(r) || unicode.IsControl(r) })
	cleaned = strings.NewReplacer("\t", "", "\n", "", "\r", "").Replace(cleaned)

	i := strings.IndexAny(cleaned, ":/?#")
	if i < 0 || cleaned[i] != ':' {
		return true
	}

	switch strings.ToLower(cleaned[:i]) {
	case "http", "https", "mailto", "tel":
		return true
	default:
		return false
	}
}

var escaper = strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;", `"`, "&quot;", "'", "&#39;")

func escape(s string) string { return escaper.Replace(s) }
