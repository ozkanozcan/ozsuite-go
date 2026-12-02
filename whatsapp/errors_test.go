package whatsapp_test

import (
	"errors"
	"fmt"
	"testing"

	"github.com/ozkanozcan/ozsuite-go/whatsapp"
)

func TestAPIErrorHelpers(t *testing.T) {
	type flags struct{ rate, token, invalid, notOn, notAllowed, window bool }
	tests := []struct {
		name  string
		err   whatsapp.APIError
		want  flags
		perm  bool
		categ []error
	}{
		{"131009", whatsapp.APIError{Code: 131009, HTTPStatus: 400}, flags{invalid: true}, true, []error{whatsapp.ErrInvalidNumber}},
		{"131026", whatsapp.APIError{Code: 131026, HTTPStatus: 400}, flags{notOn: true}, true, []error{whatsapp.ErrNotOnWhatsApp}},
		{"131030", whatsapp.APIError{Code: 131030, HTTPStatus: 400}, flags{notAllowed: true}, true, []error{whatsapp.ErrRecipientNotAllowed}},
		{"131047", whatsapp.APIError{Code: 131047, HTTPStatus: 400}, flags{window: true}, true, []error{whatsapp.ErrOutsideWindow}},
		{"190", whatsapp.APIError{Code: 190, HTTPStatus: 400}, flags{token: true}, true, []error{whatsapp.ErrAuth}},
		{"190 http 401", whatsapp.APIError{Code: 190, HTTPStatus: 401}, flags{token: true}, true, []error{whatsapp.ErrAuth}},
		{"401 code", whatsapp.APIError{Code: 401}, flags{token: true}, true, []error{whatsapp.ErrAuth}},
		{"http 401 other code", whatsapp.APIError{Code: 7, HTTPStatus: 401}, flags{token: true}, true, []error{whatsapp.ErrAuth}},
		{"429 code", whatsapp.APIError{Code: 429}, flags{rate: true}, false, []error{whatsapp.ErrRateLimited}},
		{"130429 throughput", whatsapp.APIError{Code: 130429, HTTPStatus: 400}, flags{rate: true}, false, []error{whatsapp.ErrRateLimited}},
		{"80007 account", whatsapp.APIError{Code: 80007, HTTPStatus: 400}, flags{rate: true}, false, []error{whatsapp.ErrRateLimited}},
		{"4 app", whatsapp.APIError{Code: 4, HTTPStatus: 400}, flags{rate: true}, false, []error{whatsapp.ErrRateLimited}},
		{"http 429 other code", whatsapp.APIError{Code: 1, HTTPStatus: 429}, flags{rate: true}, false, []error{whatsapp.ErrRateLimited}},
		{"130472 is not an invalid number", whatsapp.APIError{Code: 130472, HTTPStatus: 400}, flags{}, false, nil},
		{"100 invalid parameter", whatsapp.APIError{Code: 100, HTTPStatus: 400}, flags{}, true, nil},
		{"131008 required parameter", whatsapp.APIError{Code: 131008}, flags{}, true, nil},
		{"10 permission", whatsapp.APIError{Code: 10}, flags{}, true, nil},
		{"200 permission range", whatsapp.APIError{Code: 200}, flags{}, true, nil},
		{"299 permission range", whatsapp.APIError{Code: 299}, flags{}, true, nil},
		{"131051 unsupported type", whatsapp.APIError{Code: 131051}, flags{}, true, nil},
		{"132001 template missing", whatsapp.APIError{Code: 132001}, flags{}, true, nil},
		{"132999 template range", whatsapp.APIError{Code: 132999}, flags{}, true, nil},
		{"1 unknown", whatsapp.APIError{Code: 1, HTTPStatus: 500}, flags{}, false, nil},
		{"2 service unavailable", whatsapp.APIError{Code: 2, HTTPStatus: 503}, flags{}, false, nil},
		{"131000 generic", whatsapp.APIError{Code: 131000}, flags{}, false, nil},
		{"131016 service", whatsapp.APIError{Code: 131016}, flags{}, false, nil},
		{"500 no code", whatsapp.APIError{Code: 500, HTTPStatus: 500}, flags{}, false, nil},
		{"unknown code", whatsapp.APIError{Code: 999999}, flags{}, false, nil},
	}

	allCategories := []error{whatsapp.ErrAuth, whatsapp.ErrRateLimited, whatsapp.ErrInvalidNumber,
		whatsapp.ErrNotOnWhatsApp, whatsapp.ErrRecipientNotAllowed, whatsapp.ErrOutsideWindow}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			e := &tc.err
			got := flags{e.IsRateLimit(), e.IsInvalidToken(), e.IsInvalidPhoneNumber(), e.IsPhoneNumberNotOnWhatsApp(),
				e.IsRecipientNotAllowed(), e.IsOutsideMessageWindow()}
			if got != tc.want {
				t.Errorf("helpers = %+v, want %+v", got, tc.want)
			}
			if e.Permanent() != tc.perm {
				t.Errorf("Permanent() = %v, want %v", e.Permanent(), tc.perm)
			}
			for _, c := range allCategories {
				want := false
				for _, w := range tc.categ {
					want = want || w == c
				}
				if errors.Is(e, c) != want {
					t.Errorf("errors.Is(%v) = %v, want %v", c, !want, want)
				}
			}
			if !errors.Is(e, &whatsapp.APIError{Code: tc.err.Code}) {
				t.Error("exact-code match failed")
			}
			if errors.Is(e, &whatsapp.APIError{Code: tc.err.Code + 1}) {
				t.Error("a different code must not match")
			}
		})
	}
}

func TestAPIErrorMessage(t *testing.T) {
	e := &whatsapp.APIError{Code: 131009, Description: "boom"}
	if e.Error() != "whatsapp: API error [131009]: boom" {
		t.Errorf("Error() = %q", e.Error())
	}
	if (&whatsapp.APIError{Code: 1}).Error() != "whatsapp: API error [1]: unknown WhatsApp API error" {
		t.Error("empty description fallback")
	}
}

func TestDescribe(t *testing.T) {
	for _, code := range []int{130429, 190, 131009, 131047} {
		text, ok := (&whatsapp.APIError{Code: code}).Describe()
		if !ok || text.EN == "" || text.TR == "" {
			t.Errorf("code %d: %+v %v", code, text, ok)
		}
	}
	if _, ok := (&whatsapp.APIError{Code: 131026}).Describe(); ok {
		t.Error("131026 has no canned text")
	}
}

func TestLocalErrorsArePermanentAndWrapped(t *testing.T) {
	cases := []error{whatsapp.ErrInvalidConfig, whatsapp.ErrMissingToken, whatsapp.ErrMissingPhoneNumberID,
		whatsapp.ErrMissingRecipient, whatsapp.ErrEmptyMessage, whatsapp.ErrMessageTooLong,
		whatsapp.ErrInvalidTemplate, whatsapp.ErrInvalidMedia}
	for _, err := range cases {
		wrapped := fmt.Errorf("context: %w", err)
		var p interface{ Permanent() bool }
		if !errors.As(wrapped, &p) || !p.Permanent() {
			t.Errorf("%v must be permanent", err)
		}
	}
}
