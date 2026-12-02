package netgsm_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/ozkanozcan/ozsuite-go/netgsm"
)

type permanenter interface{ Permanent() bool }

func TestAPIErrorCodes(t *testing.T) {
	const (
		send   = netgsm.EndpointSend
		otp    = netgsm.EndpointOTP
		cancel = netgsm.EndpointCancel
		bal    = netgsm.EndpointBalance
	)
	tests := []struct {
		endpoint  netgsm.Endpoint
		code      string
		permanent bool
		category  error // expected errors.Is match, nil for none
		contains  string
	}{
		{send, netgsm.CodeInvalidMessage, true, netgsm.ErrInvalidMessage, "text"},
		{otp, netgsm.CodeInvalidMessage, true, netgsm.ErrInvalidMessage, "text"},
		{send, netgsm.CodeAuth, true, netgsm.ErrAuth, "usercode"},
		{bal, netgsm.CodeAuth, true, netgsm.ErrAuth, "usercode"},
		{send, netgsm.CodeHeaderNotDefined, true, netgsm.ErrInvalidHeader, "not defined"},
		{otp, netgsm.CodeHeaderNotDefined, true, netgsm.ErrInvalidHeader, "not defined"},
		{otp, netgsm.CodeHeaderInvalid, true, netgsm.ErrInvalidHeader, "not valid"},
		{send, netgsm.CodeIYSNotAvailable, true, nil, "IYS-controlled"},
		{send, netgsm.CodeIYSBrandNotFound, true, nil, "IYS brand"},
		{otp, netgsm.CodeIYSNotAvailable, true, netgsm.ErrInvalidNumber, "recipient"},
		{otp, netgsm.CodeIYSBrandNotFound, true, netgsm.ErrInvalidNumber, "recipient"},
		{otp, netgsm.CodeRecipientRejected, true, netgsm.ErrInvalidNumber, "recipient"},
		{otp, netgsm.CodeNotFound, true, nil, "OTP credit"},
		{cancel, netgsm.CodeNotFound, true, nil, "job id"},
		{bal, netgsm.CodeNotFound, true, nil, "No records"},
		{send, netgsm.CodeInvalidRequest, true, netgsm.ErrInvalidParameter, "Invalid request"},
		{send, netgsm.CodeRateLimit, false, netgsm.ErrRateLimited, "rate limit"},
		{send, netgsm.CodeDuplicateLimit, false, netgsm.ErrRateLimited, "Duplicate"},
		{send, netgsm.CodeSystemError, false, netgsm.ErrSystem, "system error"},
		{send, netgsm.CodeSystemError2, false, netgsm.ErrSystem, "system error"},
		{send, netgsm.CodeUndefined, false, netgsm.ErrSystem, "Undefined"},
		{send, "999", false, nil, "unknown"},
	}

	categories := []error{netgsm.ErrAuth, netgsm.ErrInvalidHeader, netgsm.ErrInvalidMessage, netgsm.ErrInvalidNumber,
		netgsm.ErrInvalidParameter, netgsm.ErrRateLimited, netgsm.ErrSystem}

	for _, tc := range tests {
		t.Run(string(tc.endpoint)+"/"+tc.code, func(t *testing.T) {
			var err error = &netgsm.APIError{Endpoint: tc.endpoint, Code: tc.code}

			if got := err.(permanenter).Permanent(); got != tc.permanent {
				t.Errorf("Permanent() = %v, want %v", got, tc.permanent)
			}
			if !strings.Contains(err.Error(), tc.contains) && !strings.Contains(strings.ToLower(err.Error()), strings.ToLower(tc.contains)) {
				t.Errorf("Error() = %q, want it to contain %q", err.Error(), tc.contains)
			}
			if !errors.Is(err, &netgsm.APIError{Code: tc.code}) {
				t.Error("errors.Is with a code target failed")
			}
			if errors.Is(err, &netgsm.APIError{Code: tc.code + "x"}) {
				t.Error("errors.Is matched a different code")
			}
			for _, c := range categories {
				if want := c == tc.category; errors.Is(err, c) != want {
					t.Errorf("errors.Is(err, %v) = %v, want %v", c, !want, want)
				}
			}
			var apiErr *netgsm.APIError
			if !errors.As(err, &apiErr) || apiErr.MessageTR() == "" {
				t.Error("errors.As or MessageTR failed")
			}
		})
	}
}

func TestAPIErrorEndpointMatching(t *testing.T) {
	err := &netgsm.APIError{Endpoint: netgsm.EndpointCancel, Code: netgsm.CodeNotFound}

	if !errors.Is(err, &netgsm.APIError{Endpoint: netgsm.EndpointCancel, Code: netgsm.CodeNotFound}) {
		t.Error("same endpoint and code should match")
	}
	if errors.Is(err, &netgsm.APIError{Endpoint: netgsm.EndpointOTP, Code: netgsm.CodeNotFound}) {
		t.Error("a different endpoint must not match")
	}
}

func TestAPIErrorMessages(t *testing.T) {
	known := &netgsm.APIError{Endpoint: netgsm.EndpointSend, Code: "40", Description: "raw"}
	if !strings.Contains(known.Message(), "header") || !strings.Contains(known.MessageTR(), "başlığı") {
		t.Errorf("documented code lost its text: %q / %q", known.Message(), known.MessageTR())
	}
	if want := "netgsm: API error [40]: " + known.Message(); known.Error() != want {
		t.Errorf("Error() = %q, want %q", known.Error(), want)
	}

	odd := &netgsm.APIError{Endpoint: netgsm.EndpointSend, Code: "999", Description: "odd"}
	if odd.Message() != "odd" || odd.MessageTR() != "odd" {
		t.Errorf("unknown code should use NetGSM's description, got %q", odd.Message())
	}
	if (&netgsm.APIError{Code: "999"}).Message() == "" {
		t.Error("generic fallback missing")
	}

	// The same code differs by endpoint.
	send, _ := netgsm.Describe(netgsm.EndpointSend, "50")
	otp, _ := netgsm.Describe(netgsm.EndpointOTP, "50")
	if send.EN == otp.EN {
		t.Error("code 50 should read differently on send and otp")
	}
	if _, ok := netgsm.Describe(netgsm.EndpointSend, "999"); ok {
		t.Error("999 is not documented")
	}
}

func TestAPIErrorPredicates(t *testing.T) {
	if !(&netgsm.APIError{Endpoint: netgsm.EndpointSend, Code: "30"}).IsAuth() ||
		!(&netgsm.APIError{Endpoint: netgsm.EndpointSend, Code: "85"}).IsRateLimit() ||
		(&netgsm.APIError{Endpoint: netgsm.EndpointOTP, Code: "80"}).IsRateLimit() ||
		!(&netgsm.APIError{Endpoint: netgsm.EndpointOTP, Code: "70"}).IsParameterError() ||
		!(&netgsm.APIError{Endpoint: netgsm.EndpointOTP, Code: "41"}).IsInvalidHeader() ||
		(&netgsm.APIError{Endpoint: netgsm.EndpointBalance, Code: "40"}).IsInvalidHeader() {
		t.Error("predicate mismatch")
	}
}

func TestLocalErrorsArePermanent(t *testing.T) {
	for _, err := range []error{
		netgsm.ErrInvalidConfig, netgsm.ErrMissingCredentials, netgsm.ErrMissingHeader, netgsm.ErrMissingRecipient,
		netgsm.ErrEmptyMessage, netgsm.ErrMessageTooLong, netgsm.ErrNothingToSend, netgsm.ErrInvalidPhone, netgsm.ErrInvalidEncoding,
	} {
		p, ok := err.(permanenter)
		if !ok || !p.Permanent() {
			t.Errorf("%v should be permanent", err)
		}
	}
}
