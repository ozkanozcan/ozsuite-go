package telegram_test

import (
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/ozkanozcan/ozsuite-go/telegram"
)

type permanenter interface{ Permanent() bool }

func TestAPIErrorClassification(t *testing.T) {
	tests := []struct {
		code      int
		sentinel  error
		permanent bool
	}{
		{400, telegram.ErrBadRequest, true},
		{401, telegram.ErrUnauthorized, true},
		{403, telegram.ErrForbidden, true},
		{404, telegram.ErrNotFound, true},
		{409, nil, true},
		{429, telegram.ErrRateLimited, false},
		{500, telegram.ErrServer, false},
		{502, telegram.ErrServer, false},
		{0, nil, false},
		{200, nil, false},
	}
	for _, tc := range tests {
		t.Run(fmt.Sprint(tc.code), func(t *testing.T) {
			err := error(&telegram.APIError{Code: tc.code, Description: "d"})
			if tc.sentinel != nil && !errors.Is(err, tc.sentinel) {
				t.Errorf("errors.Is(%v) false", tc.sentinel)
			}
			for _, other := range []error{telegram.ErrBadRequest, telegram.ErrUnauthorized, telegram.ErrForbidden, telegram.ErrNotFound, telegram.ErrRateLimited, telegram.ErrServer} {
				if other != tc.sentinel && errors.Is(err, other) {
					t.Errorf("code %d wrongly matches %v", tc.code, other)
				}
			}
			var p permanenter
			if !errors.As(err, &p) || p.Permanent() != tc.permanent {
				t.Errorf("Permanent = %v, want %v", p != nil && p.Permanent(), tc.permanent)
			}
			if tc.code != 0 && !errors.Is(err, &telegram.APIError{Code: tc.code}) {
				t.Error("exact code match failed")
			}
		})
	}
}

func TestAPIErrorHelpersAndText(t *testing.T) {
	e := &telegram.APIError{Method: "sendMessage", Code: 429, Description: "Too Many Requests", RetryAfter: 7 * time.Second}
	if !e.IsRateLimit() || e.IsBotBlocked() || e.IsBadRequest() {
		t.Error("429 helpers")
	}
	if !(&telegram.APIError{Code: 403}).IsBotBlocked() || !(&telegram.APIError{Code: 400}).IsBadRequest() {
		t.Error("403/400 helpers")
	}
	if got, want := e.Error(), "telegram: API error [429]: Too Many Requests"; got != want {
		t.Errorf("Error() = %q, want %q", got, want)
	}
	if errors.Is(e, &telegram.APIError{Code: 429, Method: "getMe"}) {
		t.Error("a target with a Method must match it")
	}
	if !errors.Is(e, &telegram.APIError{Code: 429, Method: "sendMessage"}) {
		t.Error("matching code and method must match")
	}
}

func TestLocalErrorsArePermanent(t *testing.T) {
	for _, err := range []error{
		telegram.ErrInvalidConfig, telegram.ErrMissingToken, telegram.ErrMissingChatID, telegram.ErrEmptyMessage,
		telegram.ErrMessageTooLong, telegram.ErrInvalidParseMode, telegram.ErrInvalidButton, telegram.ErrMissingMedia,
		telegram.ErrMissingMethod,
	} {
		var p permanenter
		if !errors.As(err, &p) || !p.Permanent() {
			t.Errorf("%v must be permanent", err)
		}
	}
}
