package qrcode

import (
	"strconv"
	"strings"
)

// renderSVG draws the matrix as one path of horizontal runs (or circles for
// the dot style), so the output stays small.
func renderSVG(m *Matrix, b Builder, prolog bool) string {
	margin := b.margin
	total := m.width + margin*2

	var s strings.Builder
	s.Grow(total*total/2 + 256)

	if prolog {
		s.WriteString("<?xml version=\"1.0\" encoding=\"UTF-8\"?>\n")
	}

	size, tot := strconv.Itoa(b.size), strconv.Itoa(total)
	s.WriteString(`<svg xmlns="http://www.w3.org/2000/svg" version="1.1" width="` + size + `" height="` + size +
		`" viewBox="0 0 ` + tot + ` ` + tot + `" shape-rendering="crispEdges">`)

	if b.background.A() != 0 {
		s.WriteString(`<rect width="` + tot + `" height="` + tot + `"` + svgFill(b.background) + `/>`)
	}

	s.WriteString(`<path` + svgFill(b.foreground) + ` d="`)

	for y := 0; y < m.width; y++ {
		for x := 0; x < m.width; {
			if !m.IsDark(x, y) {
				x++

				continue
			}

			if b.style == StyleDot && !m.isFinder(x, y) {
				s.WriteString("M" + strconv.Itoa(x+margin) + "," + strconv.Itoa(y+margin) + ".5a.5,.5 0 1,0 1,0a.5,.5 0 1,0 -1,0z")
				x++

				continue
			}

			start := x
			for x < m.width && m.IsDark(x, y) && (b.style == StyleSquare || m.isFinder(x, y)) {
				x++
			}

			run := strconv.Itoa(x - start)
			s.WriteString("M" + strconv.Itoa(start+margin) + "," + strconv.Itoa(y+margin) + "h" + run + "v1h-" + run + "z")
		}
	}

	s.WriteString(`"/></svg>`)

	if prolog {
		s.WriteByte('\n')
	}

	return s.String()
}

func svgFill(c Color) string {
	if c.A() == 255 {
		return ` fill="` + c.rgbHex() + `"`
	}

	opacity := strconv.FormatFloat(float64(c.A())/255, 'f', 3, 64)
	opacity = strings.TrimRight(strings.TrimRight(opacity, "0"), ".")

	return ` fill="` + c.rgbHex() + `" fill-opacity="` + opacity + `"`
}
