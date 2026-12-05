package flash

import (
	"encoding/json"
	"errors"
	"reflect"
	"strings"
	"sync"
	"testing"
)

func newNotifier() (*MemoryStore, *Notifier) {
	store := NewMemoryStore()

	return store, New(store)
}

func levels(messages []Message) []Level {
	out := make([]Level, len(messages))
	for i, m := range messages {
		out[i] = m.Level
	}

	return out
}

func TestPlainMessageIsInfo(t *testing.T) {
	store, n := newNotifier()

	n.Message("Welcome Aboard!")

	got := store.Pending()
	if len(got) != 1 {
		t.Fatalf("pending = %+v", got)
	}
	want := Message{Message: "Welcome Aboard!", Level: LevelInfo}
	if got[0] != want {
		t.Errorf("message = %+v, want %+v", got[0], want)
	}
}

func TestLevels(t *testing.T) {
	store, n := newNotifier()

	n.Info("a").Success("b").Warning("c").Error("d")

	want := []Level{LevelInfo, LevelSuccess, LevelWarning, LevelDanger}
	if got := levels(store.Pending()); !reflect.DeepEqual(got, want) {
		t.Errorf("levels = %v, want %v", got, want)
	}
	if LevelDanger != "danger" || LevelSuccess != "success" {
		t.Error("level names changed")
	}
}

func TestModifiersChangeTheLastMessage(t *testing.T) {
	store, n := newNotifier()

	n.Message("first")
	n.Message("second").Level(LevelSuccess).Important()

	got := store.Pending()
	if got[0].Level != LevelInfo || got[0].Important {
		t.Errorf("the first message changed: %+v", got[0])
	}
	if got[1].Level != LevelSuccess || !got[1].Important {
		t.Errorf("the second message was not updated: %+v", got[1])
	}
}

func TestCustomLevelIsKept(t *testing.T) {
	store, n := newNotifier()

	n.Message("Hi").Level("primary")

	if got := store.Pending()[0].Level; got != "primary" {
		t.Errorf("level = %q", got)
	}
}

func TestChainingSeveralMessages(t *testing.T) {
	store, n := newNotifier()

	n.Message("Message 1")
	n.Message("Message 2").Important()
	n.Success("Message 3").Title("Heads up")

	got := store.Pending()
	if len(got) != 3 || len(n.Messages()) != 3 {
		t.Fatalf("pending = %+v", got)
	}
	if !got[1].Important || got[2].Title != "Heads up" || got[0].Important {
		t.Errorf("modifiers landed on the wrong messages: %+v", got)
	}
}

func TestOverlay(t *testing.T) {
	store, n := newNotifier()

	n.Overlay("You are now a member!", "Yay")
	n.Overlay("No title given", "")

	got := store.Pending()
	if !got[0].Overlay || got[0].Title != "Yay" {
		t.Errorf("overlay = %+v", got[0])
	}
	if got[1].Title != DefaultOverlayTitle || DefaultOverlayTitle != "Notice" {
		t.Errorf("default title = %q", got[1].Title)
	}
}

func TestMessageBecomesOverlay(t *testing.T) {
	store, n := newNotifier()

	n.Message("Modal Message").AsOverlay("Modal Title")

	got := store.Pending()[0]
	if !got.Overlay || got.Title != "Modal Title" || got.Message != "Modal Message" {
		t.Errorf("message = %+v", got)
	}
}

func TestModifiersWithoutAMessageDoNothing(t *testing.T) {
	store, n := newNotifier()

	n.Important().Level(LevelDanger).Title("x").AsOverlay("y").AsHTML()

	if len(n.Messages()) != 0 || len(store.Pending()) != 0 {
		t.Errorf("messages = %+v, pending = %+v", n.Messages(), store.Pending())
	}
}

func TestEmptyMessageIsIgnored(t *testing.T) {
	store, n := newNotifier()

	n.Message("").Success("")

	if len(store.Pending()) != 0 {
		t.Errorf("pending = %+v", store.Pending())
	}
}

func TestAddFillsAnEmptyLevel(t *testing.T) {
	store, n := newNotifier()

	n.Add(Message{Message: "raw"})

	if got := store.Pending()[0].Level; got != LevelInfo {
		t.Errorf("level = %q", got)
	}
}

func TestClear(t *testing.T) {
	store, n := newNotifier()

	n.Message("one").Message("two")
	n.Clear()

	if len(n.Messages()) != 0 || len(store.Pending()) != 0 || len(store.Queued()) != 0 {
		t.Fatalf("not cleared: %+v %+v %+v", n.Messages(), store.Pending(), store.Queued())
	}

	n.Message("three")
	if len(store.Pending()) != 1 {
		t.Errorf("pending = %+v", store.Pending())
	}
}

func TestClearAlsoDropsWhatThePreviousRequestLeft(t *testing.T) {
	store, n := newNotifier()

	n.Message("old")
	store.NextRequest()
	if len(store.Pending()) != 1 {
		t.Fatal("the old message should be pending")
	}

	New(store).Clear()

	if len(store.Pending()) != 0 {
		t.Errorf("pending = %+v", store.Pending())
	}
}

func TestSecondNotifierAddsToTheSameRequest(t *testing.T) {
	store, first := newNotifier()

	first.Message("one")
	New(store).Message("two")

	got := store.Pending()
	if len(got) != 2 || got[0].Message != "one" || got[1].Message != "two" {
		t.Errorf("pending = %+v", got)
	}
}

func TestMessagesLastOneMoreRequest(t *testing.T) {
	store, n := newNotifier()

	n.Success("Saved")
	if len(store.Pending()) != 1 {
		t.Fatal("visible in the same request")
	}

	store.NextRequest()
	if len(store.Pending()) != 1 {
		t.Fatal("visible in the next request")
	}
	if len(store.Queued()) != 0 {
		t.Fatal("but not queued again")
	}

	store.NextRequest()
	if len(store.Pending()) != 0 {
		t.Errorf("still pending: %+v", store.Pending())
	}
}

func TestFlashingAgainReplacesTheOldMessages(t *testing.T) {
	store, n := newNotifier()

	n.Message("old")
	store.NextRequest()
	New(store).Message("new")

	got := store.Pending()
	if len(got) != 1 || got[0].Message != "new" {
		t.Errorf("pending = %+v", got)
	}
}

func TestStoreReturnsCopies(t *testing.T) {
	store, n := newNotifier()
	n.Message("a")

	store.Pending()[0].Message = "changed"
	n.Messages()[0].Message = "changed"

	if got := store.Pending()[0].Message; got != "a" {
		t.Errorf("message = %q", got)
	}
}

func TestMemoryStoreIsSafeForConcurrentUse(t *testing.T) {
	store := NewMemoryStore()
	var wg sync.WaitGroup

	for range 20 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			New(store).Message("x")
			store.Pending()
			store.NextRequest()
		}()
	}
	wg.Wait()
}

func TestJSONNamesAreThoseOfThePHPObject(t *testing.T) {
	m := NewOverlay("Body", "Title").WithLevel(LevelWarning).AsImportant()

	data, err := json.Marshal(m)
	if err != nil {
		t.Fatal(err)
	}
	want := `{"message":"Body","level":"warning","title":"Title","important":true,"overlay":true}`
	if string(data) != want {
		t.Errorf("json = %s, want %s", data, want)
	}

	var back Message
	if err := json.Unmarshal(data, &back); err != nil || back != m {
		t.Errorf("round trip = %+v, %v", back, err)
	}
}

func TestAlertHTML(t *testing.T) {
	tests := []struct {
		name string
		m    Message
		opts HTMLOptions
		want string
	}{
		{"success", NewMessage("Saved").WithLevel(LevelSuccess), DefaultHTMLOptions(),
			`<div class="alert alert-success" role="alert">Saved</div>`},
		{"zero level is info", Message{Message: "x"}, DefaultHTMLOptions(),
			`<div class="alert alert-info" role="alert">x</div>`},
		{"important bootstrap 3", NewMessage("Careful").WithLevel(LevelDanger).AsImportant(), DefaultHTMLOptions(),
			`<div class="alert alert-danger alert-important" role="alert"><button type="button" class="close" data-dismiss="alert" aria-hidden="true">&times;</button>Careful</div>`},
		{"important bootstrap 5", NewMessage("Careful").AsImportant(), HTMLOptions{Style: StyleBootstrap5},
			`<div class="alert alert-info alert-important alert-dismissible fade show" role="alert">Careful<button type="button" class="btn-close" data-bs-dismiss="alert" aria-label="Close"></button></div>`},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.m.Render(tt.opts); got != tt.want {
				t.Errorf("html =\n%s\nwant\n%s", got, tt.want)
			}
		})
	}
}

func TestOverlayHTML(t *testing.T) {
	html := NewOverlay("You are now a member!", "Yay").Render(DefaultHTMLOptions())

	for _, want := range []string{
		`<div id="flash-overlay-modal" class="modal fade flash-modal">`,
		`<h4 class="modal-title">Yay</h4>`,
		`<p>You are now a member!</p>`,
		`data-dismiss="modal">Close</button>`,
	} {
		if !strings.Contains(html, want) {
			t.Errorf("html lacks %q:\n%s", want, html)
		}
	}

	v5 := NewOverlay("Body", "Title").Render(HTMLOptions{Style: StyleBootstrap5})
	if !strings.Contains(v5, `<h5 class="modal-title">Title</h5>`) || !strings.Contains(v5, "data-bs-dismiss") || strings.Contains(v5, "data-dismiss") {
		t.Errorf("bootstrap 5 modal:\n%s", v5)
	}
}

func TestModalClass(t *testing.T) {
	m := NewOverlay("b", "t")

	if got := m.Render(HTMLOptions{ModalClass: "my-modal"}); !strings.Contains(got, `class="modal fade my-modal"`) {
		t.Errorf("html = %s", got)
	}
	if got := m.Render(HTMLOptions{}); !strings.Contains(got, `class="modal fade">`) {
		t.Errorf("html = %s", got)
	}
}

func TestHTMLIsEscaped(t *testing.T) {
	alert := NewMessage(`<script>alert("x")</script> & 'y'`).WithLevel(Level(`"><b>`)).Render(DefaultHTMLOptions())

	if strings.Contains(alert, "<script>") || strings.Contains(alert, "<b>") {
		t.Errorf("markup got through:\n%s", alert)
	}
	if !strings.Contains(alert, "&lt;script&gt;alert(&quot;x&quot;)&lt;/script&gt; &amp; &#39;y&#39;") {
		t.Errorf("message not escaped:\n%s", alert)
	}

	modal := NewOverlay("<i>body</i>", "<u>title</u>").Render(DefaultHTMLOptions())
	if strings.Contains(modal, "<i>") || strings.Contains(modal, "<u>") {
		t.Errorf("markup got through:\n%s", modal)
	}
}

func TestTrustedHTMLIsPrintedButTheTitleStaysEscaped(t *testing.T) {
	alert := NewMessage(`See <a href="/x">this</a>`).AsHTML().Render(DefaultHTMLOptions())
	if !strings.Contains(alert, `See <a href="/x">this</a>`) {
		t.Errorf("html = %s", alert)
	}

	modal := NewOverlay("<b>bold</b>", "<b>t</b>").AsHTML().Render(DefaultHTMLOptions())
	if !strings.Contains(modal, "<p><b>bold</b></p>") || !strings.Contains(modal, "&lt;b&gt;t&lt;/b&gt;") {
		t.Errorf("html = %s", modal)
	}
}

func TestRender(t *testing.T) {
	opts := DefaultHTMLOptions()
	html := Render([]Message{NewMessage("a"), NewMessage("b").WithLevel(LevelWarning)}, opts)

	if strings.Count(html, `<div class="alert`) != 2 || strings.Index(html, "alert-info") > strings.Index(html, "alert-warning") {
		t.Errorf("html = %s", html)
	}
	if got := Render(nil, opts); got != "" {
		t.Errorf("render(nil) = %q", got)
	}
}

func TestParseStyle(t *testing.T) {
	tests := map[string]Style{"": StyleBootstrap3, "bootstrap3": StyleBootstrap3, " Bootstrap5 ": StyleBootstrap5}
	for in, want := range tests {
		if got, err := ParseStyle(in); err != nil || got != want {
			t.Errorf("ParseStyle(%q) = %q, %v", in, got, err)
		}
	}

	_, err := ParseStyle("tailwind")
	if !errors.Is(err, ErrUnknownStyle) || !strings.Contains(err.Error(), "tailwind") {
		t.Errorf("error = %v", err)
	}
}
