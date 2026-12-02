package mutlucell_test

import (
	"encoding/json"
	"errors"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/ozkanozcan/ozsuite-go/mutlucell"
)

func TestMessageValidate(t *testing.T) {
	tests := []struct {
		name string
		msg  mutlucell.Message
		want error
	}{
		{"ok", mutlucell.Message{Text: "Merhaba"}, nil},
		{"empty", mutlucell.Message{Text: " "}, mutlucell.ErrEmptyMessage},
		{"bad charset", mutlucell.Message{Text: "x", Options: mutlucell.Options{Charset: "utf-16"}}, mutlucell.ErrInvalidCharset},
		{"long originator", mutlucell.Message{Text: "x", Options: mutlucell.Options{Originator: "TWELVECHARS1"}}, mutlucell.ErrInvalidOriginator},
		{"turkish originator", mutlucell.Message{Text: "x", Options: mutlucell.Options{Originator: "ŞİRKET"}}, mutlucell.ErrInvalidOriginator},
		{"eleven chars", mutlucell.Message{Text: "x", Options: mutlucell.Options{Originator: "ELEVENCHARS"}}, nil},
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

func TestParseCharset(t *testing.T) {
	for in, want := range map[string]mutlucell.Charset{
		"turkish": mutlucell.CharsetTurkish, "TR": mutlucell.CharsetTurkish, " Turkish ": mutlucell.CharsetTurkish,
		"default": mutlucell.CharsetDefault, "gsm": mutlucell.CharsetDefault, "ASCII": mutlucell.CharsetDefault, "": mutlucell.CharsetDefault,
		"unicode": mutlucell.CharsetUnicode,
	} {
		got, err := mutlucell.ParseCharset(in)
		if err != nil || got != want {
			t.Errorf("ParseCharset(%q) = %q, %v, want %q", in, got, err, want)
		}
	}
	if _, err := mutlucell.ParseCharset("latin1"); !errors.Is(err, mutlucell.ErrInvalidCharset) {
		t.Errorf("ParseCharset(latin1) error = %v", err)
	}
}

func TestMessageJSONRoundTrip(t *testing.T) {
	yes := true
	in := mutlucell.Message{
		Text: "Siparişiniz yola çıktı", To: "0532 123 45 67",
		Options: mutlucell.Options{
			Originator: "BRAND", Charset: mutlucell.CharsetUnicode,
			StartAt: time.Date(2026, 12, 24, 9, 30, 0, 0, time.UTC), AppendUnsubscribeLink: &yes, BrandCode: "B1",
		},
	}

	raw, err := json.Marshal(in)
	if err != nil {
		t.Fatal(err)
	}
	var out mutlucell.Message
	if err := json.Unmarshal(raw, &out); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(in, out) {
		t.Errorf("round trip: %+v != %+v", out, in)
	}

	// A zero time and nil pointers stay out of the JSON.
	raw, _ = json.Marshal(mutlucell.Message{Text: "x"})
	if strings.Contains(string(raw), "start_at") || strings.Contains(string(raw), "append") {
		t.Errorf("zero options leaked into the JSON: %s", raw)
	}
}
