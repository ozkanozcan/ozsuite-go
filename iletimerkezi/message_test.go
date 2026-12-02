package iletimerkezi_test

import (
	"encoding/json"
	"errors"
	"reflect"
	"testing"
	"time"

	"github.com/ozkanozcan/ozsuite-go/iletimerkezi"
)

func TestMessageValidate(t *testing.T) {
	tests := []struct {
		name string
		msg  iletimerkezi.Message
		want error
	}{
		{"ok", iletimerkezi.Message{Text: "Merhaba"}, nil},
		{"empty", iletimerkezi.Message{Text: " "}, iletimerkezi.ErrEmptyMessage},
		{"bad iys list", iletimerkezi.Message{Text: "x", Options: iletimerkezi.Options{IYSList: "OTHER"}}, iletimerkezi.ErrInvalidIYSList},
		{"good iys list", iletimerkezi.Message{Text: "x", Options: iletimerkezi.Options{IYSList: iletimerkezi.IYSTradesperson}}, nil},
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

func TestParseIYSList(t *testing.T) {
	for in, want := range map[string]iletimerkezi.IYSList{
		"BIREYSEL": iletimerkezi.IYSIndividual, "bireysel": iletimerkezi.IYSIndividual, "individual": iletimerkezi.IYSIndividual,
		"TACIR": iletimerkezi.IYSTradesperson, " tacir ": iletimerkezi.IYSTradesperson, "Tradesperson": iletimerkezi.IYSTradesperson,
	} {
		if got, err := iletimerkezi.ParseIYSList(in); err != nil || got != want {
			t.Errorf("ParseIYSList(%q) = %q, %v", in, got, err)
		}
	}
	for _, in := range []string{"", "other"} {
		if _, err := iletimerkezi.ParseIYSList(in); !errors.Is(err, iletimerkezi.ErrInvalidIYSList) {
			t.Errorf("ParseIYSList(%q) error = %v", in, err)
		}
	}
}

func TestMessageRoundTripsThroughJSON(t *testing.T) {
	in := iletimerkezi.Message{Text: "Merhaba", To: "5321234567", Options: iletimerkezi.Options{
		Sender:  "BRAND",
		SendAt:  time.Date(2026, 12, 24, 9, 30, 0, 0, time.UTC),
		IYS:     iletimerkezi.Bool(false),
		IYSList: iletimerkezi.IYSTradesperson,
	}}

	raw, err := json.Marshal(in)
	if err != nil {
		t.Fatal(err)
	}
	var out iletimerkezi.Message
	if err := json.Unmarshal(raw, &out); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(out, in) {
		t.Errorf("round trip: %+v != %+v", out, in)
	}

	// Zero options are omitted, so a queued payload stays small.
	raw, _ = json.Marshal(iletimerkezi.Message{Text: "x"})
	if string(raw) != `{"text":"x"}` {
		t.Errorf("minimal message = %s", raw)
	}
}
