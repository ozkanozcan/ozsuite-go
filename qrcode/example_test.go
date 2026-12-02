package qrcode_test

import (
	"fmt"
	"strings"

	"github.com/ozkanozcan/ozsuite-go/qrcode"
)

func ExampleBuilder_SVG() {
	svg, err := qrcode.New().
		Size(256).
		Margin(2).
		ErrorCorrection(qrcode.High).
		ForegroundHex("#1d4ed8").
		SVG("https://laravel.com/go")
	if err != nil {
		panic(err)
	}

	fmt.Println(strings.Contains(svg, `<svg `), strings.Contains(svg, `fill="#1d4ed8"`))
	// Output: true true
}

func ExampleBuilder_PNGDataURI() {
	uri, err := qrcode.New().Size(200).PNGDataURI(qrcode.Phone("+905551112233"))
	if err != nil {
		panic(err)
	}

	fmt.Println(strings.HasPrefix(uri, "data:image/png;base64,"))
	// Output: true
}

func ExampleWiFi() {
	fmt.Println(qrcode.WiFi{SSID: "Office", Password: "s3cret", Hidden: true})
	// Output: WIFI:T:WPA;S:Office;P:s3cret;H:true;;
}

func ExampleBuilder_Matrix() {
	m, err := qrcode.New().Matrix("HELLO")
	if err != nil {
		panic(err)
	}

	fmt.Println(m.Version(), m.Width())
	// Output: 1 21
}
