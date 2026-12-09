package webpush_test

import (
	"encoding/json"
	"errors"
	"reflect"
	"strings"
	"testing"

	"github.com/ozkanozcan/ozsuite-go/webpush"
)

func decode(t *testing.T, raw []byte) map[string]any {
	t.Helper()
	var out map[string]any
	if err := json.Unmarshal(raw, &out); err != nil {
		t.Fatalf("%s: %v", raw, err)
	}

	return out
}

func TestMessagePayloadMatchesThePHPToArray(t *testing.T) {
	message := webpush.NewMessage().
		WithTitle("Approved!").
		WithIcon("/approved-icon.png").
		WithBody("Your account was approved!").
		WithAction("View account", "view_account").
		WithAction("Settings", "settings", "/settings.png").
		WithBadge("/badge.png").WithDir("ltr").WithImage("/image.png").WithLang("en").
		WithRenotify(true).WithRequireInteraction(true).WithTag("account").WithVibrate(100, 50, 100).
		WithData(map[string]any{"id": 7}).
		WithOptions(webpush.Options{Urgency: webpush.UrgencyLow}).WithTTL(1000)

	raw, err := message.Payload()
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]any{
		"title": "Approved!",
		"actions": []any{
			map[string]any{"title": "View account", "action": "view_account"},
			map[string]any{"title": "Settings", "action": "settings", "icon": "/settings.png"},
		},
		"badge": "/badge.png", "body": "Your account was approved!", "dir": "ltr", "icon": "/approved-icon.png",
		"image": "/image.png", "lang": "en", "renotify": true, "requireInteraction": true, "tag": "account",
		"vibrate": []any{float64(100), float64(50), float64(100)}, "data": map[string]any{"id": float64(7)},
	}
	if got := decode(t, raw); !reflect.DeepEqual(got, want) {
		t.Errorf("payload = %s", raw)
	}
	// Keys in the order of the PHP properties.
	if !strings.HasPrefix(string(raw), `{"title":"Approved!","actions":[`) || !strings.HasSuffix(string(raw), `"data":{"id":7}}`) {
		t.Errorf("key order: %s", raw)
	}

	opts := message.PushOptions()
	if *opts.TTL != 1000 || opts.Urgency != webpush.UrgencyLow {
		t.Errorf("options = %+v", opts)
	}
	if err := message.Validate(); err != nil {
		t.Error(err)
	}
}

func TestMessagePayloadDropsEmptyValuesLikeArrayFilter(t *testing.T) {
	for _, data := range []any{nil, "", "0", 0, false, []any{}, map[string]any{}} {
		raw, err := webpush.NewMessage().WithTitle("Hi").WithRenotify(false).WithData(data).Payload()
		if err != nil || string(raw) != `{"title":"Hi"}` {
			t.Errorf("data %#v: %s %v", data, raw, err)
		}
	}
	if raw, _ := webpush.NewMessage().Payload(); string(raw) != `{}` {
		t.Errorf("empty message: %s", raw)
	}
}

func TestMessagesRoundTripThroughJSON(t *testing.T) {
	message := webpush.NewMessage().WithTitle("Hi").WithAction("Open", "open").WithData(map[string]any{"a": "b"}).WithTTL(60).WithTopic("t1")
	raw, err := json.Marshal(message)
	if err != nil {
		t.Fatal(err)
	}
	var back webpush.Message
	if err := json.Unmarshal(raw, &back); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(back, message) {
		t.Errorf("round trip: %+v != %+v", back, message)
	}

	declarative := webpush.NewDeclarativeMessage().WithTitle("Hi").WithNavigate("https://example.com").WithMutable(false).WithTTL(5)
	raw, _ = json.Marshal(declarative)
	var backDeclarative webpush.DeclarativeMessage
	if err := json.Unmarshal(raw, &backDeclarative); err != nil || !reflect.DeepEqual(backDeclarative, declarative) {
		t.Errorf("declarative round trip: %+v %v", backDeclarative, err)
	}
}

func TestBuildersDoNotShareActions(t *testing.T) {
	base := webpush.NewMessage().WithAction("A", "a")
	one, two := base.WithAction("B", "b"), base.WithAction("C", "c")
	if one.Actions[1].Title != "B" || two.Actions[1].Title != "C" || len(base.Actions) != 1 {
		t.Error("With methods must not change the receiver's actions")
	}
}

func TestDeclarativeMessagePayload(t *testing.T) {
	message := webpush.NewDeclarativeMessage().
		WithTitle("Approved!").
		WithIcon("/approved-icon.png").
		WithBody("Your account was approved!").
		WithAction("View account", "view_account", "https://myapp.com/accounts").
		WithNavigate("https://myapp.com").
		WithSilent(true).WithTimestamp(1700000000000).WithMutable(true).
		WithData(map[string]any{"id": 1})

	raw, err := message.Payload()
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]any{
		"web_push": float64(8030),
		"notification": map[string]any{
			"title":    "Approved!",
			"actions":  []any{map[string]any{"title": "View account", "action": "view_account", "navigate": "https://myapp.com/accounts"}},
			"body":     "Your account was approved!",
			"icon":     "/approved-icon.png",
			"navigate": "https://myapp.com",
			"silent":   true, "timestamp": float64(1700000000000), "data": map[string]any{"id": float64(1)},
		},
		"mutable": true,
	}
	if got := decode(t, raw); !reflect.DeepEqual(got, want) {
		t.Errorf("payload = %s", raw)
	}
	if !strings.HasPrefix(string(raw), `{"web_push":8030,"notification":{"title":"Approved!"`) {
		t.Errorf("shape: %s", raw)
	}

	// mutable is left out unless set; false is kept at the top level.
	raw, _ = webpush.NewDeclarativeMessage().WithTitle("A").WithNavigate("/").Payload()
	if string(raw) != `{"web_push":8030,"notification":{"title":"A","navigate":"/"}}` {
		t.Errorf("minimal: %s", raw)
	}
	raw, _ = webpush.NewDeclarativeMessage().WithTitle("A").WithNavigate("/").WithMutable(false).Payload()
	if !strings.HasSuffix(string(raw), `,"mutable":false}`) {
		t.Errorf("mutable false: %s", raw)
	}

	if ct := message.PushOptions().ContentType; ct != "application/json" {
		t.Errorf("content type = %q", ct)
	}
	if ct := message.WithOptions(webpush.Options{ContentType: "application/notification+json"}).PushOptions().ContentType; ct != "application/notification+json" {
		t.Errorf("custom content type = %q", ct)
	}
}

func TestDeclarativeMessageRequiresTitleAndNavigate(t *testing.T) {
	if err := webpush.NewDeclarativeMessage().WithNavigate("/").Validate(); !errors.Is(err, webpush.ErrTitleRequired) {
		t.Errorf("no title: %v", err)
	}
	if err := webpush.NewDeclarativeMessage().WithTitle("A").Validate(); !errors.Is(err, webpush.ErrNavigateRequired) {
		t.Errorf("no navigate: %v", err)
	}
}

func TestMessageValidation(t *testing.T) {
	big := webpush.NewMessage().WithBody(strings.Repeat("x", webpush.MaxPayloadLength))
	if err := big.Validate(); !errors.Is(err, webpush.ErrPayloadTooLarge) {
		t.Errorf("too large: %v", err)
	}
	if err := webpush.NewMessage().WithUrgency("now").Validate(); !errors.Is(err, webpush.ErrInvalidOptions) {
		t.Errorf("urgency: %v", err)
	}
	if err := webpush.NewMessage().WithTopic(strings.Repeat("a", 33)).Validate(); !errors.Is(err, webpush.ErrInvalidOptions) {
		t.Errorf("topic: %v", err)
	}
	if err := webpush.NewMessage().WithTTL(-1).Validate(); !errors.Is(err, webpush.ErrInvalidOptions) {
		t.Errorf("ttl: %v", err)
	}
}
