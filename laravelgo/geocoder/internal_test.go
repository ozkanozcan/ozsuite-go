package geocoder

import (
	"errors"
	"strings"
	"testing"

	core "github.com/ozkanozcan/ozsuite-go/geocoder"
)

func TestBuildRejectsInvalidSettings(t *testing.T) {
	cases := map[string]struct {
		cfg  Config
		want string
	}{
		"unknown provider": {Config{Providers: []string{"carrier_pigeon"}}, "carrier_pigeon"},
		"no providers":     {Config{}, "GEOCODER_PROVIDERS"},
		"no user agent":    {Config{Providers: []string{"nominatim"}}, "NOMINATIM_USER_AGENT"},
	}
	for name, c := range cases {
		_, err := build(c.cfg)
		if !errors.Is(err, core.ErrInvalidConfig) || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: err = %v", name, err)
		}
	}
}

func TestChainNormalisesNamesAndAliases(t *testing.T) {
	got := Config{Providers: []string{" Google ", "OSM", "google_maps", "", "bing", "GeoPlugin"}}.chain()
	if strings.Join(got, ",") != "google_maps,nominatim,bing_maps,geo_plugin" {
		t.Errorf("chain = %v", got)
	}
}
