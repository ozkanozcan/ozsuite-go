package purifier

import (
	"regexp"
	"strings"
)

var (
	allowedItem = regexp.MustCompile(`^([a-z0-9*-]+)(?:\[([^\[\]]*)\])?$`)
	allowedAttr = regexp.MustCompile(`^[a-z][a-z0-9:_.-]*$`)
)

// ParseAllowed builds a profile from the string syntax of HTMLPurifier's
// HTML.Allowed setting, which mews/purifier and stevebauman/purify use in their
// configuration files. It makes a PHP configuration easy to carry over:
//
//	p, err := purifier.ParseAllowed("p,b,i,a[href|title],img[src|alt|width|height],*[class]")
//
// Tags are separated by commas, a tag's attributes follow in square brackets
// separated by "|", and the tag "*" lists attributes that every tag may have.
// The result allows relative URLs and the URL schemes http, https, mailto and
// tel, strips comments and target, and adds rel="noreferrer" to links; adjust
// it with the other [Profile] methods. Attributes that need extra settings
// follow the usual rules: style is dropped until [Profile.StyleProperties]
// lists CSS properties (HTMLPurifier's CSS.AllowedProperties), and class keeps
// any class unless [Profile.Classes] restricts it.
//
// Spaces around names are ignored and names are case-insensitive. The negative
// attribute syntax of HTMLPurifier ("-attr") and the element.class syntax are
// not supported and return an error matching [ErrInvalidConfig], as does any
// other malformed item.
func ParseAllowed(spec string) (Profile, error) {
	p := Empty().URLSchemes("http", "https", "mailto", "tel")

	for _, item := range strings.Split(spec, ",") {
		item = strings.ToLower(strings.ReplaceAll(strings.TrimSpace(item), " ", ""))
		if item == "" {
			continue
		}

		match := allowedItem.FindStringSubmatch(item)
		if match == nil {
			return Empty(), configError("invalid allowed item %q", item)
		}
		tag, attributes := match[1], match[2]

		if tag != AnyTag {
			p = p.AddTags(tag)
		}
		if attributes == "" {
			continue
		}
		for _, attribute := range strings.Split(attributes, "|") {
			if !allowedAttr.MatchString(attribute) {
				return Empty(), configError("invalid attribute %q in allowed item %q", attribute, item)
			}
			p = p.AddAttributes(tag, attribute)
		}
	}

	return p, nil
}
