package whatsapp_test

import (
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/ozkanozcan/ozsuite-go/whatsapp"
)

func TestConfigValidation(t *testing.T) {
	good := whatsapp.Config{PhoneNumberID: "1", AccessToken: "t"}
	tests := []struct {
		name   string
		mutate func(*whatsapp.Config)
		want   error
	}{
		{"valid", func(*whatsapp.Config) {}, nil},
		{"missing token", func(c *whatsapp.Config) { c.AccessToken = " " }, whatsapp.ErrMissingToken},
		{"missing phone id", func(c *whatsapp.Config) { c.PhoneNumberID = "" }, whatsapp.ErrMissingPhoneNumberID},
		{"negative timeout", func(c *whatsapp.Config) { c.Timeout = -time.Second }, whatsapp.ErrInvalidConfig},
		{"negative retry sleep", func(c *whatsapp.Config) { c.RetrySleep = -1 }, whatsapp.ErrInvalidConfig},
		{"bad proxy", func(c *whatsapp.Config) { c.Proxy = "not a url" }, whatsapp.ErrInvalidConfig},
		{"good proxy", func(c *whatsapp.Config) { c.Proxy = "http://proxy.local:8080" }, nil},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			cfg := good
			tc.mutate(&cfg)
			_, err := whatsapp.New(cfg)
			if tc.want == nil {
				if err != nil {
					t.Fatalf("err = %v", err)
				}
				return
			}
			if !errors.Is(err, tc.want) || !errors.Is(err, whatsapp.ErrInvalidConfig) {
				t.Errorf("err = %v, want %v wrapping ErrInvalidConfig", err, tc.want)
			}
		})
	}
}

func TestNewRejectsBadBaseURL(t *testing.T) {
	_, err := whatsapp.New(whatsapp.Config{PhoneNumberID: "1", AccessToken: "t"}, whatsapp.WithBaseURL("graph.facebook.com"))
	if !errors.Is(err, whatsapp.ErrInvalidConfig) {
		t.Errorf("err = %v", err)
	}
}

func TestConfigNeverPrintsTheToken(t *testing.T) {
	cfg := whatsapp.Config{PhoneNumberID: "1", AccessToken: testToken, To: "+90555"}
	for _, out := range []string{cfg.String(), fmt.Sprintf("%v", cfg), fmt.Sprintf("%+v", cfg), fmt.Sprintf("%#v", cfg)} {
		if strings.Contains(out, testToken) || !strings.Contains(out, "<redacted>") {
			t.Errorf("output = %q", out)
		}
	}
	if !strings.Contains(whatsapp.Config{}.String(), "<unset>") {
		t.Error("an empty token prints <unset>")
	}
}

func TestDefaults(t *testing.T) {
	if whatsapp.DefaultBaseURL != "https://graph.facebook.com/v27.0" {
		t.Errorf("DefaultBaseURL = %s", whatsapp.DefaultBaseURL)
	}
}
