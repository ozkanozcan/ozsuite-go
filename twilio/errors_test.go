package twilio_test

import (
	"errors"
	"fmt"
	"testing"

	"github.com/ozkanozcan/ozsuite-go/twilio"
)

func TestSentinelsArePermanent(t *testing.T) {
	for _, err := range []error{
		twilio.ErrInvalidConfig, twilio.ErrMissingCredentials, twilio.ErrMissingRecipient, twilio.ErrMissingFrom,
		twilio.ErrEmptyMessage, twilio.ErrMessageTooLong, twilio.ErrMissingTwiML, twilio.ErrTwiMLTooLong,
		twilio.ErrInvalidSignature,
	} {
		var p interface{ Permanent() bool }
		if !errors.As(err, &p) || !p.Permanent() {
			t.Errorf("%v must be permanent", err)
		}
	}
}

func TestAPIErrorPermanentByStatus(t *testing.T) {
	tests := []struct {
		err       twilio.APIError
		permanent bool
	}{
		{twilio.APIError{Code: 21211, Status: 400}, true},
		{twilio.APIError{Code: 20003, Status: 401}, true},
		{twilio.APIError{Code: 20404, Status: 404}, true},
		{twilio.APIError{Code: 408, Status: 408}, false},
		{twilio.APIError{Code: 429, Status: 429}, false},
		{twilio.APIError{Code: twilio.CodeTooManyRequests, Status: 400}, false},
		{twilio.APIError{Code: 500, Status: 500}, false},
		{twilio.APIError{Code: 503, Status: 503}, false},
		{twilio.APIError{Status: 201}, true},
		{twilio.APIError{}, false},
	}
	for _, tc := range tests {
		if got := tc.err.Permanent(); got != tc.permanent {
			t.Errorf("%+v Permanent() = %v, want %v", tc.err, got, tc.permanent)
		}
	}
}

func TestAPIErrorWrapped(t *testing.T) {
	err := fmt.Errorf("sending: %w", &twilio.APIError{Code: twilio.CodeUnverifiedTo, Message: "m", Status: 400})
	if !errors.Is(err, twilio.ErrUnverifiedNumber) || !errors.Is(err, &twilio.APIError{Code: twilio.CodeUnverifiedTo}) {
		t.Error("errors.Is does not see through wrapping")
	}
	if errors.Is(err, &twilio.APIError{}) {
		t.Error("an empty target must not match everything")
	}
}
