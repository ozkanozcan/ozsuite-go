package breadcrumbs

import (
	"encoding/json"
	"strings"
)

// BreadcrumbList is the schema.org BreadcrumbList structured data of a trail.
// It marshals to the JSON-LD document search engines read.
type BreadcrumbList struct {
	// Context is always "https://schema.org".
	Context string `json:"@context"`
	// Type is always "BreadcrumbList".
	Type string `json:"@type"`
	// Items are the crumbs in order.
	Items []ListItem `json:"itemListElement"`
}

// ListItem is one entry of a [BreadcrumbList].
type ListItem struct {
	// Type is always "ListItem".
	Type string `json:"@type"`
	// Position is the 1-based place in the trail.
	Position int `json:"position"`
	// Name is the crumb's title.
	Name string `json:"name"`
	// Item is the crumb's absolute URL, left out when the crumb has none.
	Item string `json:"item,omitempty"`
}

// JSONLD returns the trail as a schema.org BreadcrumbList. Relative URLs that
// start with a single "/" are made absolute with baseURL (such as
// "https://example.com") because schema.org items should be absolute; with an
// empty baseURL they stay as they are.
func (t Trail) JSONLD(baseURL string) BreadcrumbList {
	list := BreadcrumbList{
		Context: "https://schema.org",
		Type:    "BreadcrumbList",
		Items:   make([]ListItem, 0, len(t)),
	}

	for i, crumb := range t {
		list.Items = append(list.Items, ListItem{
			Type:     "ListItem",
			Position: i + 1,
			Name:     crumb.Title,
			Item:     absolute(crumb.URL, baseURL),
		})
	}

	return list
}

// JSONLDScript returns the JSON-LD as a script element of type
// application/ld+json, safe to place in HTML: "<", ">" and "&" are written as
// \u escapes, so a title such as "</script>" cannot end the element early.
func (t Trail) JSONLDScript(baseURL string) string {
	// Marshal of this struct cannot fail, and it escapes <, >, & and the
	// U+2028 and U+2029 separators by default.
	data, _ := json.Marshal(t.JSONLD(baseURL))

	return `<script type="application/ld+json">` + string(data) + `</script>`
}

func absolute(url, baseURL string) string {
	if baseURL != "" && strings.HasPrefix(url, "/") && !strings.HasPrefix(url, "//") {
		return strings.TrimRight(baseURL, "/") + url
	}

	return url
}
