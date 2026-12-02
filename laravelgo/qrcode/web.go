package qrcode

import (
	"go.laravel.com/web"
)

// SVGResponse renders data as an SVG with the builder's options and returns a
// 200 response with Content-Type image/svg+xml. A failure (empty data, data
// that does not fit, a bad option) becomes the error response web.Fail
// produces. The builder's Format is ignored.
//
//	func Show(r *web.Request) *web.Response {
//		return qrcode.SVGResponse(qrcode.From(r).Size(240), "https://laravel.com/go")
//	}
func SVGResponse(b Builder, data string) *web.Response {
	return respond(b.Format(FormatSVG), data)
}

// PNGResponse renders data as a PNG with the builder's options and returns a
// 200 response with Content-Type image/png. Failures, including a size below
// one pixel per module, become the error response web.Fail produces. The
// builder's Format is ignored.
func PNGResponse(b Builder, data string) *web.Response {
	return respond(b.Format(FormatPNG), data)
}

// Response renders data in the builder's own format, see Builder.Format, and
// sets the matching Content-Type.
func Response(b Builder, data string) *web.Response {
	return respond(b, data)
}

func respond(b Builder, data string) *web.Response {
	body, err := b.Generate(data)
	if err != nil {
		return web.Fail(err)
	}

	res := web.Text("").WithHeader("Content-Type", b.ContentType())
	res.Body = body

	return res
}
