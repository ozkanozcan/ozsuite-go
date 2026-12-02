package captcha

import (
	"fmt"
	"html"
	"html/template"
	"net/url"
	"strings"
)

// ScriptTag returns the script tag that loads the provider's JavaScript. Put it
// once on the page, after the widget.
func (c *Client) ScriptTag() template.HTML {
	cfg := c.cfg

	var src string
	switch cfg.Driver {
	case DriverRecaptcha:
		src = withQuery("https://www.google.com/recaptcha/api.js", "hl", cfg.Language)
	case DriverRecaptchaV3:
		src = withQuery("https://www.google.com/recaptcha/api.js", "render", cfg.SiteKey, "hl", cfg.Language)
	case DriverTurnstile:
		src = "https://challenges.cloudflare.com/turnstile/v0/api.js"
	case DriverHCaptcha:
		src = withQuery("https://js.hcaptcha.com/1/api.js", "hl", cfg.Language)
	}

	return template.HTML(`<script src="` + html.EscapeString(src) + `" async defer></script>`) //nolint:gosec // every value is escaped
}

// Widget returns the widget markup: a div for reCAPTCHA v2, Turnstile and
// hCaptcha, and a hidden input plus a script that fills it for reCAPTCHA v3.
// action names the reCAPTCHA v3 or Turnstile action; empty falls back to
// Config.ExpectedAction. All configured values are HTML escaped.
func (c *Client) Widget(action string) template.HTML {
	cfg := c.cfg
	key := html.EscapeString(cfg.SiteKey)
	theme := attribute("data-theme", cfg.Theme)
	size := attribute("data-size", cfg.Size)

	var out string
	switch cfg.Driver {
	case DriverRecaptcha:
		out = fmt.Sprintf(`<div class="g-recaptcha" data-sitekey="%s"%s%s></div>`, key, theme, size)
	case DriverHCaptcha:
		out = fmt.Sprintf(`<div class="h-captcha" data-sitekey="%s"%s%s></div>`, key, theme, size)
	case DriverTurnstile:
		language := attribute("data-language", cfg.Language)
		act := attribute("data-action", firstNonEmpty(action, cfg.ExpectedAction))
		out = fmt.Sprintf(`<div class="cf-turnstile" data-sitekey="%s"%s%s%s%s></div>`, key, theme, size, language, act)
	case DriverRecaptchaV3:
		act := jsSafe(firstNonEmpty(action, cfg.ExpectedAction), func(r rune) bool {
			return isASCIIAlnum(r) || r == '/' || r == '_'
		})
		siteKey := jsSafe(cfg.SiteKey, func(r rune) bool { return isASCIIAlnum(r) || r == '-' || r == '_' })

		// The token expires after two minutes, so refresh it before.
		out = `<input type="hidden" name="g-recaptcha-response" class="captcha-response">` +
			`<script>(function(){var i=document.currentScript.previousElementSibling;` +
			`function run(){grecaptcha.execute('` + siteKey + `',{action:'` + act + `'}).then(function(t){i.value=t;});}` +
			`grecaptcha.ready(run);setInterval(function(){grecaptcha.ready(run);},100000);})();</script>`
	}

	return template.HTML(out) //nolint:gosec // every value is escaped or filtered
}

func attribute(name, value string) string {
	if value == "" {
		return ""
	}

	return fmt.Sprintf(` %s="%s"`, name, html.EscapeString(value))
}

// withQuery appends the non-empty name/value pairs as a query string.
func withQuery(base string, pairs ...string) string {
	var parts []string
	for i := 0; i+1 < len(pairs); i += 2 {
		if pairs[i+1] != "" {
			parts = append(parts, pairs[i]+"="+url.QueryEscape(pairs[i+1]))
		}
	}
	if len(parts) == 0 {
		return base
	}

	return base + "?" + strings.Join(parts, "&")
}

func jsSafe(value string, allowed func(rune) bool) string {
	var b strings.Builder
	for _, r := range value {
		if allowed(r) {
			b.WriteRune(r)
		}
	}

	return b.String()
}

func isASCIIAlnum(r rune) bool {
	return (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9')
}
