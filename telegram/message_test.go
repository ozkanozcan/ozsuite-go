package telegram_test

import (
	"encoding/json"
	"errors"
	"reflect"
	"strings"
	"testing"

	"github.com/ozkanozcan/ozsuite-go/telegram"
)

func TestMessagePayload(t *testing.T) {
	tests := []struct {
		name string
		msg  telegram.Message
		want map[string]any
	}{
		{"text only", telegram.NewMessage("Hello"), map[string]any{"text": "Hello"}},
		{"html", telegram.NewMessage("<b>x</b>").HTML(), map[string]any{"text": "<b>x</b>", "parse_mode": "HTML"}},
		{"markdown", telegram.NewMessage("*x*").Markdown(), map[string]any{"text": "*x*", "parse_mode": "Markdown"}},
		{"markdown v2", telegram.NewMessage("*x*").MarkdownV2(), map[string]any{"text": "*x*", "parse_mode": "MarkdownV2"}},
		{"parse mode last wins", telegram.NewMessage("x").HTML().MarkdownV2(), map[string]any{"text": "x", "parse_mode": "MarkdownV2"}},
		{"preview off", telegram.NewMessage("x").WithDisablePreview(true), map[string]any{"text": "x", "disable_web_page_preview": true}},
		{"preview explicit false", telegram.NewMessage("x").WithDisablePreview(false), map[string]any{"text": "x", "disable_web_page_preview": false}},
		{"silent", telegram.NewMessage("x").WithSilent(true), map[string]any{"text": "x", "disable_notification": true}},
		{"url button", telegram.NewMessage("x").WithButton("Go", "https://example.com"), map[string]any{
			"text": "x",
			"reply_markup": map[string]any{"inline_keyboard": [][]telegram.Button{
				{{Text: "Go", URL: "https://example.com"}},
			}},
		}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := tc.msg.Payload()
			// Compare through JSON, the way the payload travels.
			a, _ := json.Marshal(got)
			b, _ := json.Marshal(tc.want)
			if string(a) != string(b) {
				t.Errorf("payload = %s, want %s", a, b)
			}
		})
	}
}

func TestMessageKeyboardRows(t *testing.T) {
	m := telegram.NewMessage("x").
		WithButton("Site", "https://example.com").
		WithCallbackButton("Ack", "ack:1").
		WithButtonRow(telegram.URLButton("A", "https://a.test"), telegram.CallbackButton("B", "b"))

	want := [][]telegram.Button{
		{{Text: "Site", URL: "https://example.com"}},
		{{Text: "Ack", CallbackData: "ack:1"}},
		{{Text: "A", URL: "https://a.test"}, {Text: "B", CallbackData: "b"}},
	}
	if !reflect.DeepEqual(m.Keyboard, want) {
		t.Errorf("keyboard = %+v", m.Keyboard)
	}
}

func TestMessageChainDoesNotMutateTheOriginal(t *testing.T) {
	base := telegram.NewMessage("x").WithButton("One", "https://one.test")
	a := base.WithButton("A", "https://a.test")
	b := base.WithButton("B", "https://b.test")

	if len(base.Keyboard) != 1 || len(a.Keyboard) != 2 || len(b.Keyboard) != 2 {
		t.Fatalf("rows: base %d, a %d, b %d", len(base.Keyboard), len(a.Keyboard), len(b.Keyboard))
	}
	if a.Keyboard[1][0].Text != "A" || b.Keyboard[1][0].Text != "B" {
		t.Errorf("copies share a backing array: %+v %+v", a.Keyboard, b.Keyboard)
	}
}

func TestMessageValidate(t *testing.T) {
	tests := []struct {
		name string
		msg  telegram.Message
		want error
	}{
		{"ok", telegram.NewMessage("hi"), nil},
		{"ok at the limit", telegram.NewMessage(strings.Repeat("ç", telegram.MaxTextChars)), nil},
		{"empty", telegram.Message{}, telegram.ErrEmptyMessage},
		{"blank", telegram.NewMessage("  \n"), telegram.ErrEmptyMessage},
		{"too long", telegram.NewMessage(strings.Repeat("a", telegram.MaxTextChars+1)), telegram.ErrMessageTooLong},
		{"bad parse mode", telegram.NewMessage("x").WithParseMode("Wiki"), telegram.ErrInvalidParseMode},
		{"button without text", telegram.NewMessage("x").WithButton("", "https://a.test"), telegram.ErrInvalidButton},
		{"button without target", telegram.NewMessage("x").WithButtonRow(telegram.Button{Text: "A"}), telegram.ErrInvalidButton},
		{"button with both", telegram.NewMessage("x").WithButtonRow(telegram.Button{Text: "A", URL: "u", CallbackData: "d"}), telegram.ErrInvalidButton},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			err := tc.msg.Validate()
			if !errors.Is(err, tc.want) || (tc.want == nil && err != nil) {
				t.Errorf("Validate = %v, want %v", err, tc.want)
			}
		})
	}
}

func TestMessageRoundTripsThroughJSON(t *testing.T) {
	in := telegram.NewMessage("<b>Hi</b>").HTML().WithDisablePreview(false).WithSilent(true).WithTo("@channel").
		WithButton("Site", "https://example.com").
		WithButtonRow(telegram.CallbackButton("Yes", "y"), telegram.CallbackButton("No", "n"))

	raw, err := json.Marshal(in)
	if err != nil {
		t.Fatal(err)
	}
	var out telegram.Message
	if err := json.Unmarshal(raw, &out); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(in, out) {
		t.Errorf("round trip:\n in  %+v\n out %+v", in, out)
	}
	// An explicit false must survive the trip.
	if out.DisablePreview == nil || *out.DisablePreview {
		t.Error("explicit DisablePreview=false lost")
	}
}

func TestParseModeFrom(t *testing.T) {
	for in, want := range map[string]telegram.ParseMode{
		"HTML": telegram.ParseModeHTML, "html": telegram.ParseModeHTML, " Markdown ": telegram.ParseModeMarkdown,
		"markdownv2": telegram.ParseModeMarkdownV2, "MarkdownV2": telegram.ParseModeMarkdownV2,
	} {
		got, err := telegram.ParseModeFrom(in)
		if err != nil || got != want {
			t.Errorf("ParseModeFrom(%q) = %q, %v", in, got, err)
		}
	}
	for _, bad := range []string{"", "xml", "markdown2"} {
		if _, err := telegram.ParseModeFrom(bad); !errors.Is(err, telegram.ErrInvalidParseMode) {
			t.Errorf("ParseModeFrom(%q) err = %v", bad, err)
		}
	}
}
