package geoip_test

import (
	"errors"
	"fmt"
	"testing"

	"github.com/ozkanozcan/ozsuite-go/geoip"
)

func TestAPIErrorCategories(t *testing.T) {
	tests := []struct {
		status    int
		auth      bool
		limited   bool
		permanent bool
	}{
		{status: 200, permanent: true},
		{status: 400, permanent: true},
		{status: 401, auth: true, permanent: true},
		{status: 402, limited: true},
		{status: 403, auth: true, permanent: true},
		{status: 404, permanent: true},
		{status: 408},
		{status: 429, limited: true},
		{status: 500},
		{status: 503},
	}
	for _, tt := range tests {
		err := error(&geoip.APIError{Driver: "x", StatusCode: tt.status, Code: "C", Message: "m"})
		if errors.Is(err, geoip.ErrAuth) != tt.auth {
			t.Errorf("status %d: ErrAuth = %v", tt.status, !tt.auth)
		}
		if errors.Is(err, geoip.ErrRateLimited) != tt.limited {
			t.Errorf("status %d: ErrRateLimited = %v", tt.status, !tt.limited)
		}
		if isPermanent(err) != tt.permanent {
			t.Errorf("status %d: Permanent = %v", tt.status, !tt.permanent)
		}
	}

	got := (&geoip.APIError{Driver: "ipinfo", StatusCode: 429, Code: "LIMIT", Message: "slow down"}).Error()
	if got != "geoip: ipinfo answered HTTP 429 LIMIT: slow down" {
		t.Errorf("Error() = %q", got)
	}
}

func TestDriverErrorUnwraps(t *testing.T) {
	inner := &geoip.APIError{Driver: "x", StatusCode: 401}
	err := fmt.Errorf("outer: %w", &geoip.DriverError{Driver: "x", Err: inner})

	var apiErr *geoip.APIError
	if !errors.As(err, &apiErr) || !errors.Is(err, geoip.ErrAuth) {
		t.Fatal("DriverError should unwrap to the APIError")
	}
	if !isPermanent(err) {
		t.Error("a 401 should be permanent through DriverError")
	}
	if isPermanent(&geoip.DriverError{Driver: "x", Err: errors.New("boom")}) {
		t.Error("an unknown error should be transient")
	}
}

func TestLocalErrorsArePermanent(t *testing.T) {
	for _, err := range []error{geoip.ErrInvalidConfig, geoip.ErrInvalidIP, geoip.ErrNotFound, geoip.ErrDatabase, geoip.ErrUpdate} {
		if !isPermanent(err) {
			t.Errorf("%v should be permanent", err)
		}
	}
}
