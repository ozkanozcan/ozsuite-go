package captcha_test

import (
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/ozkanozcan/ozsuite-go/captcha"
)

func TestNewValidatesConfig(t *testing.T) {
	tests := []struct {
		name    string
		cfg     captcha.Config
		opts    []captcha.Option
		wantErr error
	}{
		{"minimal", captcha.Config{Secret: "s"}, nil, nil},
		{"every driver v3", captcha.Config{Secret: "s", Driver: captcha.DriverRecaptchaV3}, nil, nil},
		{"no secret", captcha.Config{}, nil, captcha.ErrMissingSecret},
		{"unknown driver", captcha.Config{Secret: "s", Driver: "friendlycaptcha"}, nil, captcha.ErrInvalidDriver},
		{"score above 1", captcha.Config{Secret: "s", ScoreThreshold: 1.5}, nil, captcha.ErrInvalidConfig},
		{"negative score", captcha.Config{Secret: "s", ScoreThreshold: -0.1}, nil, captcha.ErrInvalidConfig},
		{"negative timeout", captcha.Config{Secret: "s", Timeout: -time.Second}, nil, captcha.ErrInvalidConfig},
		{"negative connect timeout", captcha.Config{Secret: "s", ConnectTimeout: -time.Second}, nil, captcha.ErrInvalidConfig},
		{"bad verify URL in config", captcha.Config{Secret: "s", VerifyURL: "not a url"}, nil, captcha.ErrInvalidConfig},
		{"bad verify URL option", captcha.Config{Secret: "s"}, []captcha.Option{captcha.WithVerifyURL("::")}, captcha.ErrInvalidConfig},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := captcha.New(tt.cfg, tt.opts...)
			if tt.wantErr == nil {
				if err != nil {
					t.Fatal(err)
				}

				return
			}
			if !errors.Is(err, tt.wantErr) || !errors.Is(err, captcha.ErrInvalidConfig) {
				t.Fatalf("err = %v, want %v wrapped in ErrInvalidConfig", err, tt.wantErr)
			}
			if p, ok := err.(interface{ Permanent() bool }); ok && !p.Permanent() {
				t.Error("configuration errors are permanent")
			}
		})
	}
}

func TestDefaultsAreApplied(t *testing.T) {
	c, err := captcha.New(captcha.Config{Secret: "s"})
	if err != nil {
		t.Fatal(err)
	}
	cfg := c.Config()
	if cfg.Driver != captcha.DriverRecaptcha || cfg.ScoreThreshold != captcha.DefaultScoreThreshold ||
		cfg.Timeout != captcha.DefaultTimeout || cfg.ConnectTimeout != captcha.DefaultConnectTimeout {
		t.Errorf("defaults = %v", cfg)
	}
	if c.Driver() != captcha.DriverRecaptcha {
		t.Error("Driver()")
	}
}

func TestConfigRedactsTheSecret(t *testing.T) {
	cfg := captcha.Config{Driver: captcha.DriverTurnstile, SiteKey: "site", Secret: "very-secret"}
	for _, out := range []string{cfg.String(), fmt.Sprintf("%v", cfg), fmt.Sprintf("%+v", cfg), fmt.Sprintf("%#v", cfg), fmt.Sprint(&cfg)} {
		if strings.Contains(out, "very-secret") || !strings.Contains(out, "<redacted>") {
			t.Errorf("output %q", out)
		}
	}
	if !strings.Contains(captcha.Config{}.String(), "<unset>") {
		t.Error("an empty secret is shown as <unset>")
	}
}

func TestParseDriver(t *testing.T) {
	tests := []struct {
		in      string
		want    captcha.Driver
		wantErr bool
	}{
		{"recaptcha", captcha.DriverRecaptcha, false},
		{"recaptcha_v3", captcha.DriverRecaptchaV3, false},
		{"turnstile", captcha.DriverTurnstile, false},
		{"hcaptcha", captcha.DriverHCaptcha, false},
		{"  Turnstile ", captcha.DriverTurnstile, false},
		{"HCAPTCHA", captcha.DriverHCaptcha, false},
		{"", captcha.DriverRecaptcha, false},
		{"recaptcha_v2", "", true},
		{"nope", "", true},
	}
	for _, tt := range tests {
		got, err := captcha.ParseDriver(tt.in)
		if (err != nil) != tt.wantErr || got != tt.want {
			t.Errorf("ParseDriver(%q) = %q, %v", tt.in, got, err)
		}
		if err != nil && !errors.Is(err, captcha.ErrInvalidDriver) {
			t.Errorf("error does not wrap ErrInvalidDriver: %v", err)
		}
	}
}

func TestDriverProperties(t *testing.T) {
	fields := map[captcha.Driver]string{
		captcha.DriverRecaptcha:   "g-recaptcha-response",
		captcha.DriverRecaptchaV3: "g-recaptcha-response",
		captcha.DriverTurnstile:   "cf-turnstile-response",
		captcha.DriverHCaptcha:    "h-captcha-response",
	}
	for d, field := range fields {
		if !d.Valid() || d.ResponseField() != field || d.VerifyURL() == "" {
			t.Errorf("%s: valid=%v field=%q", d, d.Valid(), d.ResponseField())
		}
		if d.ScoreBased() != (d == captcha.DriverRecaptchaV3) {
			t.Errorf("%s ScoreBased", d)
		}
	}
	var unknown captcha.Driver = "x"
	if unknown.Valid() || unknown.VerifyURL() != "" || unknown.ResponseField() != "" {
		t.Error("unknown driver")
	}
}
