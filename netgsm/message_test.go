package netgsm_test

import (
	"encoding/json"
	"errors"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/ozkanozcan/ozsuite-go/netgsm"
)

func TestMessageValidate(t *testing.T) {
	tests := []struct {
		name string
		msg  netgsm.Message
		want error
	}{
		{"ok", netgsm.Message{Text: "Merhaba"}, nil},
		{"empty", netgsm.Message{Text: " "}, netgsm.ErrEmptyMessage},
		{"too long", netgsm.Message{Text: strings.Repeat("ş", netgsm.MaxTextChars+1)}, netgsm.ErrMessageTooLong},
		{"max length", netgsm.Message{Text: strings.Repeat("ş", netgsm.MaxTextChars)}, nil},
		{"bad encoding", netgsm.Message{Text: "x", Options: netgsm.Options{Encoding: "utf-16"}}, netgsm.ErrInvalidEncoding},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			err := tc.msg.Validate()
			if tc.want == nil && err != nil || tc.want != nil && !errors.Is(err, tc.want) {
				t.Errorf("Validate() = %v, want %v", err, tc.want)
			}
		})
	}
}

func TestMessageJSONRoundTrip(t *testing.T) {
	start := time.Date(2026, 12, 24, 9, 30, 0, 0, time.UTC)
	in := netgsm.Message{
		Text: "Siparişiniz yola çıktı", To: "0532 123 45 67",
		Options: netgsm.Options{Header: "BRAND", Encoding: netgsm.EncodingDefault, StartAt: start, IYSFilter: "11"},
	}

	raw, err := json.Marshal(in)
	if err != nil {
		t.Fatal(err)
	}
	var out netgsm.Message
	if err := json.Unmarshal(raw, &out); err != nil {
		t.Fatal(err)
	}
	if !out.StartAt.Equal(start) {
		t.Errorf("StartAt = %v", out.StartAt)
	}
	out.StartAt = in.StartAt
	if !reflect.DeepEqual(in, out) {
		t.Errorf("round trip changed the message: %+v != %+v", out, in)
	}

	// Zero options stay out of the JSON.
	raw, _ = json.Marshal(netgsm.Message{Text: "hi"})
	if string(raw) != `{"text":"hi"}` {
		t.Errorf("unexpected JSON %s", raw)
	}
}

func TestParseEncoding(t *testing.T) {
	for in, want := range map[string]netgsm.Encoding{"TR": netgsm.EncodingTurkish, "turkish": netgsm.EncodingTurkish, " Default ": netgsm.EncodingDefault, "gsm": netgsm.EncodingDefault} {
		if got, err := netgsm.ParseEncoding(in); err != nil || got != want {
			t.Errorf("ParseEncoding(%q) = %q, %v", in, got, err)
		}
	}
	for _, in := range []string{"", "utf-16"} {
		if _, err := netgsm.ParseEncoding(in); !errors.Is(err, netgsm.ErrInvalidEncoding) {
			t.Errorf("ParseEncoding(%q) error = %v", in, err)
		}
	}
}
