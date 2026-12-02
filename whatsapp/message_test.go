package whatsapp_test

import (
	"encoding/json"
	"errors"
	"reflect"
	"testing"

	"github.com/ozkanozcan/ozsuite-go/whatsapp"
)

func TestMessageJSONRoundTrip(t *testing.T) {
	tests := []whatsapp.Message{
		whatsapp.NewTextMessage("hello"),
		{Text: "hi", To: "+90555", NoPreview: true},
		whatsapp.NewTemplateMessage("order_shipped", "tr", whatsapp.BodyComponent("#1234", "Ayşe")),
		{To: "+90555", Template: &whatsapp.Template{Name: "hello_world", Language: "en_US"}},
	}
	for _, msg := range tests {
		data, err := json.Marshal(msg)
		if err != nil {
			t.Fatal(err)
		}
		var back whatsapp.Message
		if err := json.Unmarshal(data, &back); err != nil {
			t.Fatal(err)
		}
		// Components decode as generic maps; compare through a second encoding.
		again, _ := json.Marshal(back)
		if string(again) != string(data) {
			t.Errorf("round trip changed %s into %s", data, again)
		}
		if back.IsTemplate() != msg.IsTemplate() || back.Text != msg.Text || back.To != msg.To || back.NoPreview != msg.NoPreview {
			t.Errorf("round trip lost fields: %+v vs %+v", back, msg)
		}
	}
}

func TestMessageValidate(t *testing.T) {
	tests := []struct {
		name string
		msg  whatsapp.Message
		want error
	}{
		{"text ok", whatsapp.Message{Text: "hi"}, nil},
		{"empty", whatsapp.Message{}, whatsapp.ErrEmptyMessage},
		{"blank text", whatsapp.Message{Text: "  \n"}, whatsapp.ErrEmptyMessage},
		{"template ok", whatsapp.NewTemplateMessage("n", "en"), nil},
		{"template without name", whatsapp.NewTemplateMessage("", "en"), whatsapp.ErrInvalidTemplate},
		{"template without language", whatsapp.NewTemplateMessage("n", " "), whatsapp.ErrInvalidTemplate},
		{"template ignores text", whatsapp.Message{Template: &whatsapp.Template{Name: "n", Language: "en"}}, nil},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if err := tc.msg.Validate(); !errors.Is(err, tc.want) {
				t.Errorf("Validate() = %v, want %v", err, tc.want)
			}
		})
	}
}

func TestBodyComponent(t *testing.T) {
	want := whatsapp.Component{"type": "body", "parameters": []any{
		map[string]any{"type": "text", "text": "a"}, map[string]any{"type": "text", "text": "b"},
	}}
	if got := whatsapp.BodyComponent("a", "b"); !reflect.DeepEqual(got, want) {
		t.Errorf("got %v", got)
	}
}
