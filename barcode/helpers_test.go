package barcode_test

import (
	"bytes"
	"encoding/xml"
	"image"
	"image/png"
	"testing"

	"github.com/ozkanozcan/ozsuite-go/barcode"
)

// samples holds data every type accepts.
func samples() map[barcode.Type]string {
	return map[barcode.Type]string{
		barcode.Code128:              "Hello, World! 0123456789",
		barcode.Code128A:             "ABC 123",
		barcode.Code128B:             "abc xyz",
		barcode.Code128C:             "00123456",
		barcode.Code39:               "hello-123",
		barcode.Code39Checksum:       "CODE39",
		barcode.Code39Ext:            "Hello $World",
		barcode.Code39ExtChecksum:    "Hello $World",
		barcode.Code93:               "TEST93",
		barcode.Code93Ext:            "Test 93",
		barcode.EAN13:                "4006381333931",
		barcode.EAN8:                 "96385074",
		barcode.UPCA:                 "036000291452",
		barcode.ITF:                  "12345670",
		barcode.ITFChecksum:          "1234567",
		barcode.Standard2of5:         "123456",
		barcode.Standard2of5Checksum: "123456",
		barcode.Codabar:              "40156",
		barcode.EAN2:                 "05",
		barcode.EAN5:                 "52495",
		barcode.UPCE:                 "0425261",
		barcode.MSI:                  "1234567",
		barcode.MSIChecksum:          "1234567",
		barcode.Code11:               "123-45",
		barcode.Pharmacode:           "1234",
		barcode.Pharmacode2Track:     "12345",
		barcode.GS1128:               "(01)09501101530003(17)140704(10)AB-123",
		barcode.Postnet:              "55555",
		barcode.Planet:               "12345678901",
		barcode.RMS4CC:               "BX11LT1A",
		barcode.KIX:                  "1231FZ13XHS",
		barcode.IMB:                  "01234567094987654321-01234567891",
		barcode.QR:                   "https://example.com/ürün?id=1",
		barcode.DataMatrix:           "DataMatrix 42",
		barcode.PDF417:               "PDF417 sample text",
		barcode.Aztec:                "Aztec sample",
	}
}

func mustEncode(t *testing.T, g barcode.Generator, data string) *barcode.Encoded {
	t.Helper()

	e, err := g.Encode(data)
	if err != nil {
		t.Fatalf("Encode(%q) with %s: %v", data, g.BarcodeType(), err)
	}

	return e
}

// modules renders row 0 of a 1D code as a string of 1 and 0.
func modules(e *barcode.Encoded) string {
	var b bytes.Buffer
	for x := 0; x < e.Width(); x++ {
		if e.Dark(x, 0) {
			b.WriteByte('1')
		} else {
			b.WriteByte('0')
		}
	}

	return b.String()
}

func decodePNG(t *testing.T, data []byte) image.Image {
	t.Helper()

	img, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		t.Fatalf("the output is not a PNG: %v", err)
	}

	return img
}

// svgDoc is the part of an SVG document the tests look at.
type svgDoc struct {
	XMLName xml.Name `xml:"svg"`
	Width   int      `xml:"width,attr"`
	Height  int      `xml:"height,attr"`
	ViewBox string   `xml:"viewBox,attr"`
	Rect    []struct {
		Fill string `xml:"fill,attr"`
	} `xml:"rect"`
	Path struct {
		Fill string `xml:"fill,attr"`
		D    string `xml:"d,attr"`
	} `xml:"path"`
	Text []string `xml:"text"`
}

func parseSVG(t *testing.T, s string) svgDoc {
	t.Helper()

	var doc svgDoc
	if err := xml.Unmarshal([]byte(s), &doc); err != nil {
		t.Fatalf("the output is not well formed XML: %v\n%s", err, s)
	}

	return doc
}

// barHeights reports the types that draw bars of different heights.
func barHeights(t barcode.Type) bool {
	switch t {
	case barcode.Postnet, barcode.Planet, barcode.RMS4CC, barcode.KIX, barcode.IMB, barcode.Pharmacode2Track:
		return true
	}

	return false
}
