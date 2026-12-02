package mutlucell_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/ozkanozcan/ozsuite-go/mutlucell"
)

type permanenter interface{ Permanent() bool }

func TestAPIErrorCodes(t *testing.T) {
	tests := []struct {
		code      string
		permanent bool
		category  error // expected errors.Is match, nil for none
		contains  string
	}{
		{mutlucell.CodeInvalidRequest, true, mutlucell.ErrInvalidRequest, "malformed"},
		{mutlucell.CodeInvalidOriginator, true, mutlucell.ErrOriginatorNotOwned, "originator"},
		{mutlucell.CodeInsufficientCredit, true, mutlucell.ErrInsufficientCredit, "credit"},
		{mutlucell.CodeAuth, true, mutlucell.ErrAuth, "password"},
		{mutlucell.CodeBusy, false, mutlucell.ErrUnavailable, "another operation"},
		{mutlucell.CodeSMSCStopped, false, mutlucell.ErrUnavailable, "SMSC"},
		{mutlucell.CodeCancelFailed, true, nil, "cancellation"},
		{mutlucell.CodeNotActivated, true, mutlucell.ErrAuth, "activated"},
		{mutlucell.CodeAPIClosed, true, mutlucell.ErrAuth, "API access"},
		{"999", false, nil, "unknown"},
		{"http_502", false, nil, "unknown"},
	}

	categories := []error{mutlucell.ErrAuth, mutlucell.ErrOriginatorNotOwned, mutlucell.ErrInsufficientCredit,
		mutlucell.ErrInvalidRequest, mutlucell.ErrUnavailable}

	for _, tc := range tests {
		t.Run(tc.code, func(t *testing.T) {
			var err error = &mutlucell.APIError{Endpoint: mutlucell.EndpointSend, Code: tc.code}

			if got := err.(permanenter).Permanent(); got != tc.permanent {
				t.Errorf("Permanent() = %v, want %v", got, tc.permanent)
			}
			if !strings.Contains(strings.ToLower(err.Error()), strings.ToLower(tc.contains)) {
				t.Errorf("Error() = %q, want it to contain %q", err.Error(), tc.contains)
			}
			if !errors.Is(err, &mutlucell.APIError{Code: tc.code}) {
				t.Error("errors.Is with a code target failed")
			}
			if errors.Is(err, &mutlucell.APIError{Code: tc.code + "x"}) {
				t.Error("errors.Is matched a different code")
			}
			for _, c := range categories {
				if want := c == tc.category; errors.Is(err, c) != want {
					t.Errorf("errors.Is(err, %v) = %v, want %v", c, !want, want)
				}
			}
			var apiErr *mutlucell.APIError
			if !errors.As(err, &apiErr) || apiErr.MessageTR() == "" {
				t.Error("errors.As or MessageTR failed")
			}
		})
	}
}

func TestEveryDocumentedCodeIsDescribedInBothLanguages(t *testing.T) {
	for _, code := range []string{"20", "21", "22", "23", "24", "25", "27", "30", "34"} {
		text, ok := mutlucell.Describe(code)
		if !ok || text.EN == "" || text.TR == "" {
			t.Errorf("code %s is not described in both languages", code)
		}
	}
	if _, ok := mutlucell.Describe("999"); ok {
		t.Error("999 is not documented")
	}
	if !strings.Contains((&mutlucell.APIError{Code: "23"}).MessageTR(), "parolanız") {
		t.Error("code 23 lost its Turkish text")
	}
}

func TestAPIErrorEndpointMatching(t *testing.T) {
	err := &mutlucell.APIError{Endpoint: mutlucell.EndpointCancel, Code: mutlucell.CodeCancelFailed}

	if !errors.Is(err, &mutlucell.APIError{Endpoint: mutlucell.EndpointCancel, Code: mutlucell.CodeCancelFailed}) {
		t.Error("same endpoint and code should match")
	}
	if errors.Is(err, &mutlucell.APIError{Endpoint: mutlucell.EndpointSend, Code: mutlucell.CodeCancelFailed}) {
		t.Error("a different endpoint must not match")
	}
}

func TestAPIErrorPredicates(t *testing.T) {
	if !(&mutlucell.APIError{Code: "23"}).IsAuth() || !(&mutlucell.APIError{Code: "30"}).IsAuth() ||
		!(&mutlucell.APIError{Code: "34"}).IsAuth() || (&mutlucell.APIError{Code: "22"}).IsAuth() ||
		!(&mutlucell.APIError{Code: "21"}).IsInvalidOriginator() ||
		!(&mutlucell.APIError{Code: "22"}).IsInsufficientCredit() ||
		!(&mutlucell.APIError{Code: "24"}).IsRetryable() || !(&mutlucell.APIError{Code: "25"}).IsRetryable() ||
		(&mutlucell.APIError{Code: "23"}).IsRetryable() {
		t.Error("predicate mismatch")
	}
}

func TestLocalErrorsArePermanent(t *testing.T) {
	for _, err := range []error{
		mutlucell.ErrInvalidConfig, mutlucell.ErrMissingCredentials, mutlucell.ErrMissingRecipient,
		mutlucell.ErrEmptyMessage, mutlucell.ErrNothingToSend, mutlucell.ErrInvalidPhone, mutlucell.ErrInvalidCharset,
		mutlucell.ErrInvalidOriginator, mutlucell.ErrPayloadTooLarge, mutlucell.ErrUnexpectedResponse,
	} {
		p, ok := err.(permanenter)
		if !ok || !p.Permanent() {
			t.Errorf("%v should be permanent", err)
		}
	}
}

func TestDeliveryStatusTexts(t *testing.T) {
	for _, code := range []int{0, 1, 2, 3, 4, 5, 6, 7, 11, 12, 13, 15, 16, 17, 18, 19, 20, 21, 22} {
		text, ok := mutlucell.DescribeStatus(code)
		if !ok || text.EN == "" || text.TR == "" {
			t.Errorf("state %d is not described", code)
		}
	}
	if _, ok := mutlucell.DescribeStatus(99); ok {
		t.Error("state 99 is not documented")
	}

	delivered := mutlucell.DeliveryStatus{Number: "905321234567", Code: 3}
	if !delivered.IsDelivered() || delivered.Description() != "Delivered" || delivered.DescriptionTR() != "Başarılı" {
		t.Errorf("state 3 = %q / %q", delivered.Description(), delivered.DescriptionTR())
	}
	blacklisted := mutlucell.DeliveryStatus{Code: 21}
	if blacklisted.IsDelivered() || blacklisted.DescriptionTR() != "Kara liste" {
		t.Error("state 21 mismatch")
	}
	if (mutlucell.DeliveryStatus{Code: 99}).Description() != "" {
		t.Error("an unknown state has no description")
	}
}
