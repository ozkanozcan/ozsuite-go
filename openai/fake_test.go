package openai_test

import (
	"context"
	"errors"
	"fmt"
	"io"
	"strings"
	"testing"

	"github.com/ozkanozcan/ozsuite-go/openai"
)

// recorder is a TB that records failures instead of stopping the test.
type recorder struct{ failures []string }

func (r *recorder) Helper() {}
func (r *recorder) Fatalf(format string, args ...any) {
	r.failures = append(r.failures, fmt.Sprintf(format, args...))
}

func TestFakeAnswersInOrderAndRecords(t *testing.T) {
	c := openai.NewFake(openai.FakeJSON(openai.FakeResponseText("first")), openai.FakeJSON(openai.FakeResponseText("second")))
	ctx := context.Background()

	a, err := c.Responses().Create(ctx, map[string]any{"model": "gpt-5", "input": "PHP is "})
	if err != nil {
		t.Fatal(err)
	}
	b, _ := c.Responses().Create(ctx, map[string]any{"model": "gpt-5", "input": "b"})
	if a.OutputText() != "first" || b.OutputText() != "second" || c.RemainingResponses() != 0 || !c.IsFake() {
		t.Fatalf("a = %q b = %q", a.OutputText(), b.OutputText())
	}

	c.AssertSent(t, openai.ResourceResponses, func(r openai.Recorded) bool {
		return r.Method == "create" && r.Params["model"] == "gpt-5" && r.Params["input"] == "PHP is "
	})
	c.AssertSentTimes(t, openai.ResourceResponses, 2, nil)
	c.AssertNotSent(t, openai.ResourceChat, nil)
	if r := c.Recorded()[0]; r.HTTPMethod != "POST" || r.Path != "/responses" {
		t.Fatalf("recorded = %+v", r)
	}
}

func TestFakeAssertionsFail(t *testing.T) {
	c := openai.NewFake(openai.FakeJSON(openai.FakeChatText("x")))
	rec := &recorder{}

	c.AssertSent(rec, openai.ResourceChat, nil)
	_, _ = c.Chat().Create(context.Background(), map[string]any{"model": "m", "messages": []any{}})
	c.AssertNothingSent(rec)
	c.AssertNotSent(rec, openai.ResourceChat, nil)
	c.AssertSentTimes(rec, openai.ResourceChat, 2, nil)

	if len(rec.failures) != 4 {
		t.Fatalf("failures = %q", rec.failures)
	}
	openai.NewFake().AssertNothingSent(t)
}

func TestFakeRunningOutAndErrors(t *testing.T) {
	c := openai.NewFake(openai.FakeError(429, "rate limited"))

	_, err := c.Models().List(context.Background())
	if !errors.Is(err, openai.ErrRateLimited) {
		t.Fatalf("err = %v", err)
	}
	_, err = c.Models().List(context.Background())
	if !errors.Is(err, openai.ErrNoFakeResponse) || !strings.Contains(err.Error(), "models.list") {
		t.Fatalf("err = %v", err)
	}
	if len(c.Recorded()) != 2 {
		t.Fatal("requests must be recorded even when unanswered")
	}
}

func TestFakeStreamsBytesAndMultipart(t *testing.T) {
	c := openai.NewFake(
		openai.FakeChatStream("Hel", "lo"),
		openai.FakeBytes([]byte{9, 8}),
		openai.FakeJSON(map[string]any{"text": "hi"}),
	)
	ctx := context.Background()

	stream, err := c.Chat().CreateStream(ctx, map[string]any{"model": "gpt-4o"})
	if err != nil {
		t.Fatal(err)
	}
	var text string
	for {
		chunk, err := stream.Recv()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			t.Fatal(err)
		}
		text += chunk.DeltaContent()
	}
	if text != "Hello" {
		t.Fatalf("text = %q", text)
	}
	c.AssertSent(t, openai.ResourceChat, func(r openai.Recorded) bool { return r.Method == "create_stream" && r.Params["stream"] == true })

	if b, err := c.Audio().Speech(ctx, map[string]any{"model": "tts-1"}); err != nil || len(b) != 2 {
		t.Fatalf("b = %v err = %v", b, err)
	}
	if _, err := c.Audio().Transcribe(ctx, openai.FileUpload{Filename: "clip.wav"}, map[string]any{"model": "whisper-1"}); err != nil {
		t.Fatal(err)
	}
	c.AssertSent(t, openai.ResourceAudio, func(r openai.Recorded) bool {
		return r.Method == "transcribe" && r.Params["model"] == "whisper-1" && r.Params["file"] == "clip.wav"
	})
}

func TestFakeWrongShapeAndPush(t *testing.T) {
	c := openai.NewFake(openai.FakeBytes([]byte("x")))

	if _, err := c.Chat().CreateStream(context.Background(), map[string]any{}); !errors.Is(err, openai.ErrFakeShape) {
		t.Fatalf("err = %v", err)
	}
	c.PushResponse(openai.FakeJSON(`{"id":"file-1","filename":"a.txt"}`))
	f, err := c.Files().Retrieve(context.Background(), "file-1")
	if err != nil || f.Filename != "a.txt" {
		t.Fatalf("f = %+v err = %v", f, err)
	}
}
