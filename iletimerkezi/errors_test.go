package iletimerkezi_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/ozkanozcan/ozsuite-go/iletimerkezi"
)

type permanenter interface{ Permanent() bool }

func TestAPIErrorCodes(t *testing.T) {
	tests := []struct {
		code      string
		permanent bool
		category  error // expected errors.Is match, nil for none
		contains  string
	}{
		{"110", false, nil, "being sent"},
		{"111", false, nil, "was sent"},
		{"112", false, nil, "could not be sent"},
		{"113", false, nil, "still being sent"},
		{"114", false, nil, "order was sent"},
		{"115", false, nil, "order could not"},
		{"200", false, nil, "successful"},
		{"400", true, iletimerkezi.ErrInvalidRequest, "parsed"},
		{"401", true, iletimerkezi.ErrAuth, "credentials"},
		{"402", false, iletimerkezi.ErrInsufficientBalance, "balance"},
		{"403", true, nil, "subscription"},
		{"404", true, nil, "no such method"},
		{"405", false, nil, "quota"},
		{"422", true, iletimerkezi.ErrInvalidRequest, "validated"},
		{"450", true, iletimerkezi.ErrInvalidSender, "not approved"},
		{"451", true, iletimerkezi.ErrDuplicate, "Duplicate"},
		{"452", true, iletimerkezi.ErrInvalidRecipient, "recipients"},
		{"453", true, nil, "too large"},
		{"454", true, nil, "empty"},
		{"455", true, iletimerkezi.ErrOrderNotFound, "not found"},
		{"456", false, nil, "not arrived"},
		{"457", true, nil, "date format"},
		{"458", true, nil, "date range"},
		{"459", true, iletimerkezi.ErrInvalidSender, "cannot be empty"},
		{"460", true, iletimerkezi.ErrInvalidSender, "11 characters"},
		{"466", true, iletimerkezi.ErrInvalidRecipient, "Invalid number"},
		{"467", true, nil, "Document"},
		{"468", true, iletimerkezi.ErrIYS, "iys"},
		{"469", true, iletimerkezi.ErrIYS, "BIREYSEL"},
		{"470", true, iletimerkezi.ErrIYS, "brand code"},
		{"475", true, nil, "5000"},
		{"503", false, iletimerkezi.ErrUnavailable, "unavailable"},
		{"0", false, nil, "unknown"},
		{"999", false, nil, "unknown"},
	}

	categories := []error{iletimerkezi.ErrAuth, iletimerkezi.ErrInsufficientBalance, iletimerkezi.ErrInvalidSender,
		iletimerkezi.ErrDuplicate, iletimerkezi.ErrInvalidRecipient, iletimerkezi.ErrIYS, iletimerkezi.ErrOrderNotFound,
		iletimerkezi.ErrInvalidRequest, iletimerkezi.ErrUnavailable}

	for _, tc := range tests {
		t.Run(tc.code, func(t *testing.T) {
			var err error = &iletimerkezi.APIError{Code: tc.code}

			if got := err.(permanenter).Permanent(); got != tc.permanent {
				t.Errorf("Permanent() = %v, want %v", got, tc.permanent)
			}
			if !strings.Contains(strings.ToLower(err.Error()), strings.ToLower(tc.contains)) {
				t.Errorf("Error() = %q, want it to contain %q", err.Error(), tc.contains)
			}
			if !errors.Is(err, &iletimerkezi.APIError{Code: tc.code}) {
				t.Error("errors.Is with a code target failed")
			}
			if errors.Is(err, &iletimerkezi.APIError{Code: tc.code + "x"}) {
				t.Error("errors.Is matched a different code")
			}
			for _, c := range categories {
				if want := c == tc.category; errors.Is(err, c) != want {
					t.Errorf("errors.Is(err, %v) = %v, want %v", c, !want, want)
				}
			}
			var apiErr *iletimerkezi.APIError
			if !errors.As(err, &apiErr) || apiErr.MessageTR() == "" {
				t.Error("errors.As or MessageTR failed")
			}
		})
	}
}

func TestAPIErrorMessages(t *testing.T) {
	known := &iletimerkezi.APIError{Code: "450", Description: "raw"}
	if !strings.Contains(known.Message(), "sender is not approved") || known.MessageTR() != "Gönderilen başlık kullanıma uygun değil" {
		t.Errorf("documented code lost its text: %q / %q", known.Message(), known.MessageTR())
	}
	if want := "iletimerkezi: API error [450]: " + known.Message(); known.Error() != want {
		t.Errorf("Error() = %q, want %q", known.Error(), want)
	}

	odd := &iletimerkezi.APIError{Code: "999", Description: "odd"}
	if odd.Message() != "odd" || odd.MessageTR() != "odd" {
		t.Errorf("unknown code should use the server description, got %q", odd.Message())
	}
	if (&iletimerkezi.APIError{Code: "999"}).Message() == "" || (&iletimerkezi.APIError{Code: "999"}).MessageTR() == "" {
		t.Error("generic fallback missing")
	}
	if _, ok := iletimerkezi.Describe("999"); ok {
		t.Error("999 is not documented")
	}
}

func TestAPIErrorPredicates(t *testing.T) {
	if !(&iletimerkezi.APIError{Code: "401"}).IsAuth() ||
		!(&iletimerkezi.APIError{Code: "402"}).IsInsufficientBalance() ||
		!(&iletimerkezi.APIError{Code: "450"}).IsInvalidSender() ||
		!(&iletimerkezi.APIError{Code: "451"}).IsDuplicate() ||
		(&iletimerkezi.APIError{Code: "200"}).IsAuth() {
		t.Error("predicate mismatch")
	}
}

func TestLocalErrorsArePermanent(t *testing.T) {
	for _, err := range []error{
		iletimerkezi.ErrInvalidConfig, iletimerkezi.ErrMissingCredentials, iletimerkezi.ErrMissingSender,
		iletimerkezi.ErrMissingRecipient, iletimerkezi.ErrEmptyMessage, iletimerkezi.ErrNothingToSend,
		iletimerkezi.ErrInvalidPhone, iletimerkezi.ErrInvalidIYSList,
	} {
		p, ok := err.(permanenter)
		if !ok || !p.Permanent() {
			t.Errorf("%v should be permanent", err)
		}
	}
}
