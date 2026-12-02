package geoip_test

import (
	"testing"

	"github.com/ozkanozcan/ozsuite-go/geoip"
)

func TestCurrencyForCountry(t *testing.T) {
	tests := map[string]string{
		"TR": "TRY", "tr": "TRY", " gb ": "GBP", "DE": "EUR", "US": "USD", "JP": "JPY", "ZW": "USD", "AD": "EUR",
		"ZZ": "", "": "", "USA": "", "T": "",
	}
	for in, want := range tests {
		if got := geoip.CurrencyForCountry(in); got != want {
			t.Errorf("CurrencyForCountry(%q) = %q, want %q", in, got, want)
		}
	}
}
