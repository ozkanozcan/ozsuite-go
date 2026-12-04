package localization

import (
	"maps"
	"net/url"
	"regexp"
	"strings"
)

var (
	paramPattern    = regexp.MustCompile(`\{\w+(:\w+)?\??\}`)
	requiredSegment = regexp.MustCompile(`^\{(\w+)(?::\w+)?\}$`)
	optionalParam   = regexp.MustCompile(`^\{(\w+)(?::\w+)?\?\}$`)
)

// extractAttributes returns the route attributes for a URL that is about to be
// localized. For the current URL (rawURL empty) they are c.Attributes plus what
// the attribute hook returns for locale. For another URL they are recovered by
// matching its path against c.Patterns.
func (l *Localization) extractAttributes(c Context, rawURL, locale string) map[string]any {
	if rawURL == "" {
		attrs := maps.Clone(c.Attributes)
		if attrs == nil {
			attrs = map[string]any{}
		}
		if l.hook != nil && locale != "" {
			maps.Copy(attrs, l.hook(locale, maps.Clone(attrs)))
		}
		return attrs
	}
	return l.matchPatterns(c, rawURL)
}

// Attributes recovers the route attributes of rawURL by matching its path
// against the route patterns of c ("/post/{id}"), like the router scan of the
// PHP package. Values are URL-decoded. An optional parameter that the URL
// does not have is present with a nil value. It returns an empty map when no
// pattern with parameters fits.
func (l *Localization) Attributes(c Context, rawURL string) map[string]any {
	return l.matchPatterns(c, rawURL)
}

func (l *Localization) matchPatterns(c Context, rawURL string) map[string]any {
	u := parseLoose(rawURL)
	path := strings.Trim(u.EscapedPath(), "/")
	if base := strings.Trim(c.BasePath, "/"); base != "" {
		if rest, ok := cutBase("/"+path, "/"+base); ok {
			path = strings.Trim(rest, "/")
		}
	}
	rest, _, _ := l.stripLocale("/" + path)
	path = strings.Trim(rest, "/")

	var segments []string
	if path != "" {
		segments = strings.Split(path, "/")
	}
	for _, pattern := range c.Patterns {
		pattern = strings.Trim(pattern, "/")
		if !paramPattern.MatchString(pattern) {
			continue
		}
		parts := strings.Split(pattern, "/")
		if len(parts) < len(segments) {
			continue
		}
		if attrs, ok := matchSegments(parts, segments); ok {
			return attrs
		}
	}
	return map[string]any{}
}

func matchSegments(parts, segments []string) (map[string]any, bool) {
	attrs := map[string]any{}
	i := 0
	for j, part := range parts {
		if i < len(segments) {
			seg := segments[i]
			switch {
			case part == seg:
				i++
			case requiredSegment.MatchString(part):
				attrs[requiredSegment.FindStringSubmatch(part)[1]] = unescape(seg)
				i++
			case optionalParam.MatchString(part):
				if j+1 < len(parts) && parts[j+1] == seg {
					return nil, false
				}
				attrs[optionalParam.FindStringSubmatch(part)[1]] = unescape(seg)
				i++
			default:
				return nil, false
			}
		} else if optionalParam.MatchString(part) {
			attrs[optionalParam.FindStringSubmatch(part)[1]] = nil
			i++
		} else {
			return nil, false
		}
	}
	if i < len(segments) {
		return nil, false
	}
	return attrs, true
}

func unescape(s string) string {
	if v, err := url.PathUnescape(s); err == nil {
		return v
	}
	return s
}
