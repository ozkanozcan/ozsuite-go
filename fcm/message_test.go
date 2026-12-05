package fcm_test

import (
	"encoding/json"
	"errors"
	"reflect"
	"testing"

	"github.com/ozkanozcan/ozsuite-go/fcm"
)

func TestAnEmptyMessageHasAnEmptyPayloadAndNoContent(t *testing.T) {
	m := fcm.NewMessage()

	if len(m.Payload()) != 0 || m.HasContent() || !errors.Is(m.Validate(), fcm.ErrEmptyMessage) {
		t.Errorf("payload = %v", m.Payload())
	}
}

func TestEmptyValuesAreFilteredLikeArrayFilter(t *testing.T) {
	m := fcm.NewMessage().WithName("").WithCustom(map[string]any{"android": map[string]any{}, "apns": nil, "webpush": map[string]any{"k": 1}})
	m.Notification = &fcm.Notification{}

	if got, want := m.Payload(), (map[string]any{"webpush": map[string]any{"k": 1}}); !reflect.DeepEqual(got, want) {
		t.Errorf("payload = %v", got)
	}
}

func TestNotificationFieldsAreIndependent(t *testing.T) {
	if got := (fcm.Notification{Title: "T"}).Payload(); !reflect.DeepEqual(got, map[string]any{"title": "T"}) {
		t.Errorf("payload = %v", got)
	}
	m := fcm.NewMessage().WithImage("https://x/i.png")
	if got := m.Payload()["notification"]; !reflect.DeepEqual(got, map[string]any{"image": "https://x/i.png"}) {
		t.Errorf("image only = %v", got)
	}
}

func TestCustomSectionsAreMergedLastAndWin(t *testing.T) {
	m := fcm.NewMessage().WithToken("typed").WithData(map[string]string{"a": "b"}).
		WithCustom(map[string]any{"token": "custom", "android": map[string]any{"priority": "high"}})

	want := map[string]any{"token": "custom", "data": map[string]string{"a": "b"}, "android": map[string]any{"priority": "high"}}
	if got := m.Payload(); !reflect.DeepEqual(got, want) {
		t.Errorf("payload = %v", got)
	}
}

func TestTheTargetPrefersTokenThenTopicThenCondition(t *testing.T) {
	m := fcm.NewMessage().WithCondition("c").WithTopic("t")
	if got, _ := m.Target(); got != (fcm.Target{Kind: fcm.KindTopic, Value: "t"}) {
		t.Errorf("topic over condition: %v", got)
	}
	if got, _ := m.WithToken("k").Target(); got != (fcm.Target{Kind: fcm.KindToken, Value: "k"}) {
		t.Errorf("token first: %v", got)
	}
	if got, _ := fcm.NewMessage().WithCondition("c").Target(); got != (fcm.Target{Kind: fcm.KindCondition, Value: "c"}) {
		t.Errorf("condition: %v", got)
	}
	if _, ok := fcm.NewMessage().Target(); ok {
		t.Error("an empty message has no target")
	}
}

func TestAimingAMessageClearsTheOtherTargets(t *testing.T) {
	m := fcm.NewMessage().WithToken("a").WithTopic("b").WithCondition("c")

	if got := m.AimedAt(fcm.Target{Kind: fcm.KindTopic, Value: "only"}).Payload(); !reflect.DeepEqual(got, map[string]any{"topic": "only"}) {
		t.Errorf("aimed = %v", got)
	}
	if m.Token != "a" || m.Topic != "b" || m.Condition != "c" {
		t.Error("AimedAt changed the original")
	}
}

func TestMessagesSurviveAQueueRoundTrip(t *testing.T) {
	m := fcm.NewMessage().WithNotification("T", "B").WithData(map[string]string{"k": "v"}).
		WithAndroid(map[string]any{"priority": "high"}).WithProject("admin")

	raw, err := json.Marshal(m)
	if err != nil {
		t.Fatal(err)
	}
	var back fcm.Message
	if err := json.Unmarshal(raw, &back); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(back, m) || back.Project != "admin" {
		t.Errorf("round trip: %s -> %+v", raw, back)
	}
}
