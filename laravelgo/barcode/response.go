package barcode

import (
	"errors"
	"net/http"

	"go.laravel.com/web"
)

// SVGResponse renders data with g and returns it as an image/svg+xml
// response, for a handler to return. Invalid data answers 422 Unprocessable
// Content, so an invalid barcode is never drawn; any other failure is a server
// error.
//
//	func label(r *web.Request) *web.Response {
//		return barcode.SVGResponse(barcode.From(r).For(barcode.EAN13), r.PathValue("code"))
//	}
func SVGResponse(g Generator, data string) *web.Response {
	svg, err := g.SVG(data)
	if err != nil {
		return failure(err)
	}

	return &web.Response{
		Status: http.StatusOK,
		Header: http.Header{"Content-Type": {"image/svg+xml"}},
		Body:   []byte(svg),
	}
}

// PNGResponse renders data with g and returns it as an image/png response. It
// fails like [SVGResponse].
func PNGResponse(g Generator, data string) *web.Response {
	b, err := g.PNG(data)
	if err != nil {
		return failure(err)
	}

	return &web.Response{
		Status: http.StatusOK,
		Header: http.Header{"Content-Type": {"image/png"}},
		Body:   b,
	}
}

// failure maps an encoding error to a response: data or sizes the caller chose
// are a 422, everything else (an unsupported configured type) a server error.
func failure(err error) *web.Response {
	if errors.Is(err, ErrInvalidData) || errors.Is(err, ErrImageTooLarge) || errors.Is(err, ErrInvalidOption) {
		return web.Abortf(http.StatusUnprocessableEntity, "%w", err)
	}

	return web.Fail(err)
}
