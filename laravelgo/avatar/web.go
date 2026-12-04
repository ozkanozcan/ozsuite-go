package avatar

import (
	"go.laravel.com/web"
)

// SVGResponse returns a 200 response with the avatar as an image/svg+xml
// body and a Cache-Control header from the cache settings.
//
//	func Show(r *web.Request) *web.Response {
//		return avatar.SVGResponse(avatar.Make(r, r.PathValue("name")).WithSize(64))
//	}
func SVGResponse(a Avatar) *web.Response {
	return respond(a, "image/svg+xml", []byte(a.SVG()))
}

// PNGResponse renders the avatar as a PNG and returns a 200 response with
// Content-Type image/png. A failure (a bad color, a bad size, a broken font)
// becomes the error response web.Fail produces.
func PNGResponse(a Avatar) *web.Response {
	data, err := a.PNG()
	if err != nil {
		return web.Fail(err)
	}

	return respond(a, "image/png", data)
}

func respond(a Avatar, contentType string, body []byte) *web.Response {
	res := web.Text("").
		WithHeader("Content-Type", contentType).
		WithHeader("Cache-Control", cacheControl(a.Config().Cache))
	res.Body = body

	return res
}

func cacheControl(c CacheConfig) string {
	switch {
	case !c.Active():
		return "no-cache"
	case c.Forever:
		return "public, max-age=31536000, immutable"
	}

	return "public, max-age=" + itoa(int(c.Duration.Seconds()))
}
