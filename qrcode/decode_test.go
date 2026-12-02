package qrcode_test

import (
	"bytes"
	"fmt"
	"image/png"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"github.com/ozkanozcan/ozsuite-go/qrcode"
)

// This file is a tiny QR decoder for the tests. It reads versions 1 and 2,
// which have a single error correction block, without applying error
// correction (the matrices under test are intact). That is enough to prove
// that what the builder renders to SVG and PNG scans back to the input.

// decoded is what the test decoder read from a matrix.
type decoded struct {
	Text    string
	Version int
	EC      qrcode.ErrorCorrection
	Mask    int
	Modes   []string
}

// dataCodewords[version-1][level] for versions 1 and 2, levels L, M, Q, H.
var dataCodewords = [2][4]int{{19, 16, 13, 9}, {34, 28, 22, 16}}

var formatECBits = map[int]qrcode.ErrorCorrection{
	1: qrcode.Low, 0: qrcode.Medium, 3: qrcode.Quartile, 2: qrcode.High,
}

func levelIndex(ec qrcode.ErrorCorrection) int { return int(ec) - 1 }

func maskBit(mask, i, j int) bool {
	switch mask {
	case 0:
		return (i+j)%2 == 0
	case 1:
		return i%2 == 0
	case 2:
		return j%3 == 0
	case 3:
		return (i+j)%3 == 0
	case 4:
		return (i/2+j/3)%2 == 0
	case 5:
		return (i*j)%2+(i*j)%3 == 0
	case 6:
		return ((i*j)%2+(i*j)%3)%2 == 0
	default:
		return ((i+j)%2+(i*j)%3)%2 == 0
	}
}

// decodeRows decodes a module grid (rows[y][x], true is dark).
func decodeRows(rows [][]bool) (decoded, error) {
	n := len(rows)
	if n != 21 && n != 25 {
		return decoded{}, fmt.Errorf("the test decoder reads versions 1 and 2, got width %d", n)
	}

	version := (n - 17) / 4
	get := func(x, y int) bool { return rows[y][x] }

	// Format information, the first copy.
	bits := 0
	push := func(x, y int) {
		bits <<= 1
		if get(x, y) {
			bits |= 1
		}
	}
	for x := 0; x <= 5; x++ {
		push(x, 8)
	}
	push(7, 8)
	push(8, 8)
	push(8, 7)
	for y := 5; y >= 0; y-- {
		push(8, y)
	}

	data := (bits ^ 0x5412) >> 10
	ec, ok := formatECBits[data>>3]
	if !ok {
		return decoded{}, fmt.Errorf("bad format bits %b", bits)
	}
	mask := data & 7

	isFunction := func(x, y int) bool {
		switch {
		case x < 9 && y < 9, x >= n-8 && y < 9, x < 9 && y >= n-8:
			return true // finders, separators, format information
		case x == 6 || y == 6:
			return true // timing patterns
		case version == 2 && x >= 16 && x <= 20 && y >= 16 && y <= 20:
			return true // the alignment pattern
		}

		return false
	}

	var stream []bool
	upward := true
	for col := n - 1; col > 0; col -= 2 {
		if col == 6 {
			col--
		}

		for i := 0; i < n; i++ {
			y := i
			if upward {
				y = n - 1 - i
			}

			for _, x := range []int{col, col - 1} {
				if isFunction(x, y) {
					continue
				}

				bit := get(x, y)
				if maskBit(mask, y, x) {
					bit = !bit
				}

				stream = append(stream, bit)
			}
		}

		upward = !upward
	}

	codewords := dataCodewords[version-1][levelIndex(ec)]
	text, modes, err := parseStream(stream[:codewords*8], version)
	if err != nil {
		return decoded{}, err
	}

	return decoded{Text: text, Version: version, EC: ec, Mask: mask, Modes: modes}, nil
}

const alnumChars = "0123456789ABCDEFGHIJKLMNOPQRSTUVWXYZ $%*+-./:"

func parseStream(bits []bool, version int) (string, []string, error) {
	pos := 0
	read := func(n int) (int, error) {
		if pos+n > len(bits) {
			return 0, fmt.Errorf("the data ends early")
		}

		v := 0
		for i := 0; i < n; i++ {
			v <<= 1
			if bits[pos+i] {
				v |= 1
			}
		}
		pos += n

		return v, nil
	}

	var out []byte
	var modes []string

	for {
		mode, err := read(4)
		if err != nil || mode == 0 {
			return string(out), modes, nil
		}

		switch mode {
		case 1: // numeric
			count, _ := read(10)
			modes = append(modes, "numeric")
			for ; count >= 3; count -= 3 {
				v, _ := read(10)
				out = append(out, fmt.Sprintf("%03d", v)...)
			}
			if count == 2 {
				v, _ := read(7)
				out = append(out, fmt.Sprintf("%02d", v)...)
			} else if count == 1 {
				v, _ := read(4)
				out = append(out, fmt.Sprintf("%d", v)...)
			}
		case 2: // alphanumeric
			count, _ := read(9)
			modes = append(modes, "alphanumeric")
			for ; count >= 2; count -= 2 {
				v, _ := read(11)
				out = append(out, alnumChars[v/45], alnumChars[v%45])
			}
			if count == 1 {
				v, _ := read(6)
				out = append(out, alnumChars[v])
			}
		case 4: // byte
			count, _ := read(8)
			modes = append(modes, "byte")
			for i := 0; i < count; i++ {
				v, err := read(8)
				if err != nil {
					return "", nil, err
				}
				out = append(out, byte(v))
			}
		default:
			return "", nil, fmt.Errorf("unsupported mode indicator %04b (version %d)", mode, version)
		}
	}
}

// rowsOfMatrix converts the library matrix to a grid.
func rowsOfMatrix(m *qrcode.Matrix) [][]bool {
	rows := make([][]bool, m.Width())
	for y := range rows {
		rows[y] = make([]bool, m.Width())
		for x := range rows[y] {
			rows[y][x] = m.IsDark(x, y)
		}
	}

	return rows
}

var (
	viewBoxRE = regexp.MustCompile(`viewBox="0 0 (\d+) (\d+)"`)
	runRE     = regexp.MustCompile(`M(\d+),(\d+)h(\d+)v1h-(\d+)z`)
	dotRE     = regexp.MustCompile(`M(\d+),(\d+)\.5a\.5,\.5 0 1,0 1,0a\.5,\.5 0 1,0 -1,0z`)
)

// rowsOfSVG reads the modules back from rendered SVG. The margin is the
// quiet zone the builder was set to.
func rowsOfSVG(t *testing.T, svg string, margin int) [][]bool {
	t.Helper()

	box := viewBoxRE.FindStringSubmatch(svg)
	if box == nil {
		t.Fatalf("no viewBox in %.120s", svg)
	}

	total, _ := strconv.Atoi(box[1])
	n := total - 2*margin
	rows := make([][]bool, n)
	for y := range rows {
		rows[y] = make([]bool, n)
	}

	set := func(x, y int) {
		x, y = x-margin, y-margin
		if x < 0 || y < 0 || x >= n || y >= n {
			t.Fatalf("module (%d,%d) is outside the code", x, y)
		}
		rows[y][x] = true
	}

	for _, m := range runRE.FindAllStringSubmatch(svg, -1) {
		x, _ := strconv.Atoi(m[1])
		y, _ := strconv.Atoi(m[2])
		w, _ := strconv.Atoi(m[3])
		for i := 0; i < w; i++ {
			set(x+i, y)
		}
	}

	for _, m := range dotRE.FindAllStringSubmatch(svg, -1) {
		x, _ := strconv.Atoi(m[1])
		y, _ := strconv.Atoi(m[2])
		set(x, y)
	}

	return rows
}

// rowsOfPNG samples one pixel at the center of every module of a PNG whose
// colors are black on white.
func rowsOfPNG(t *testing.T, data []byte, margin, width int) [][]bool {
	t.Helper()

	img, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		t.Fatalf("decoding the PNG: %v", err)
	}

	side := img.Bounds().Dx()
	total := width + 2*margin
	scale := side / total
	origin := (side-scale*total)/2 + margin*scale

	rows := make([][]bool, width)
	for y := range rows {
		rows[y] = make([]bool, width)
		for x := range rows[y] {
			r, _, _, _ := img.At(origin+x*scale+scale/2, origin+y*scale+scale/2).RGBA()
			rows[y][x] = r < 0x8000
		}
	}

	return rows
}

func gridString(rows [][]bool) string {
	var s strings.Builder
	for _, row := range rows {
		for _, dark := range row {
			if dark {
				s.WriteByte('#')
			} else {
				s.WriteByte('.')
			}
		}
		s.WriteByte('\n')
	}

	return s.String()
}
