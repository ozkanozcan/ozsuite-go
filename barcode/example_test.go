package barcode_test

import (
	"errors"
	"fmt"

	"github.com/ozkanozcan/ozsuite-go/barcode"
)

func ExampleGenerator_SVG() {
	svg, err := barcode.New(barcode.EAN13).
		ModuleWidth(2).
		Height(80).
		Foreground(barcode.MustColor("#111827")).
		SVG("400638133393") // the check digit 1 is computed
	if err != nil {
		fmt.Println(err)
		return
	}

	fmt.Println(len(svg) > 0, svg[:5])
	// Output: true <?xml
}

func ExampleGenerator_Encode() {
	e, err := barcode.New(barcode.EAN8).Encode("9638507")
	if err != nil {
		fmt.Println(err)
		return
	}

	fmt.Println(e.Text(), e.Width())
	// Output: 96385074 67
}

func ExampleValidate() {
	err := barcode.Validate(barcode.EAN13, "4006381333932")

	var de *barcode.DataError
	fmt.Println(err)
	fmt.Println(errors.Is(err, barcode.ErrChecksum), errors.As(err, &de))
	// Output:
	// barcode: EAN13: check digit is 2, expected 1
	// true true
}

func ExampleParseType() {
	t, _ := barcode.ParseType("ean-13")
	_, err := barcode.ParseType("POSTNET")

	fmt.Println(t, errors.Is(err, barcode.ErrUnsupportedType))
	// Output: EAN13 true
}
