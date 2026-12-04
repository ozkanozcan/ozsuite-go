package openai_test

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	laravel "go.laravel.com"
	"go.laravel.com/laraveltest"

	core "github.com/ozkanozcan/ozsuite-go/openai"

	"github.com/ozkanozcan/ozsuite-go/laravelgo/openai"
)

const key = "sk-test-key-123"

type recorded struct {
	Path   string
	Header http.Header
	Body   map[string]any
}

func newServer(t *testing.T) (*httptest.Server, func() []recorded) {
	t.Helper()
	var (
		mu   sync.Mutex
		reqs []recorded
	)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		var body map[string]any
		_ = json.Unmarshal(raw, &body)
		mu.Lock()
		reqs = append(reqs, recorded{r.URL.Path, r.Header.Clone(), body})
		mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(openai.FakeChatText("pong"))
	}))
	t.Cleanup(srv.Close)

	return srv, func() []recorded {
		mu.Lock()
		defer mu.Unlock()
		return append([]recorded(nil), reqs...)
	}
}

func app(t *testing.T, pkg *openai.Package, vars map[string]string) *laraveltest.Client {
	t.Helper()

	return laraveltest.New(t, laravel.Options{Packages: []laravel.Package{pkg}}, laraveltest.Env(vars))
}

func TestRegisterReadsTheEnvironment(t *testing.T) {
	client := app(t, openai.New(), map[string]string{
		"OPENAI_API_KEY": key, "OPENAI_ORGANIZATION": "org-1", "OPENAI_PROJECT": "proj-1",
		"OPENAI_BASE_URL": "https://proxy.example/v1", "OPENAI_REQUEST_TIMEOUT": "5",
		"OPENAI_CONNECT_TIMEOUT": "2", "OPENAI_MAX_RETRIES": "3",
	})

	c, err := openai.From(client.Context())
	if err != nil {
		t.Fatal(err)
	}
	cfg := c.Config()
	if cfg.APIKey != key || cfg.Organization != "org-1" || cfg.Project != "proj-1" || cfg.BaseURL != "https://proxy.example/v1" ||
		cfg.Timeout != 5*time.Second || cfg.ConnectTimeout != 2*time.Second || cfg.MaxRetries != 3 {
		t.Fatalf("config = %v", cfg)
	}
	if strings.Contains(cfg.String(), key) {
		t.Fatal("the key leaked into the config string")
	}
}

func TestDefaults(t *testing.T) {
	client := app(t, openai.New(), map[string]string{"OPENAI_API_KEY": key})

	c, err := openai.From(client.Context())
	if err != nil {
		t.Fatal(err)
	}
	cfg := c.Config()
	if cfg.Organization != "" || cfg.Project != "" || cfg.Timeout != 30*time.Second || cfg.ConnectTimeout != 10*time.Second || cfg.MaxRetries != 0 {
		t.Fatalf("config = %v", cfg)
	}
}

func TestClientIsASingleton(t *testing.T) {
	client := app(t, openai.New(), map[string]string{"OPENAI_API_KEY": key})

	a, _ := openai.From(client.Context())
	b, _ := openai.From(client.Context())
	if a != b {
		t.Fatal("the client must be built once")
	}
}

func TestMissingKeyIsReportedOnResolutionNotAtBoot(t *testing.T) {
	client := app(t, openai.New(), map[string]string{})

	_, err := openai.From(client.Context())
	if !errors.Is(err, openai.ErrMissingAPIKey) {
		t.Fatalf("err = %v", err)
	}
}

func TestConfigureFunctionsRunAfterTheEnvironment(t *testing.T) {
	client := app(t, openai.New(func(c *openai.Config) { c.MaxRetries = 4 }), map[string]string{"OPENAI_API_KEY": key})

	c, _ := openai.From(client.Context())
	if c.Config().MaxRetries != 4 {
		t.Fatalf("config = %v", c.Config())
	}
}

func TestRealCallUsesTheConfiguredBaseURL(t *testing.T) {
	srv, all := newServer(t)
	client := app(t, openai.New(), map[string]string{"OPENAI_API_KEY": key, "OPENAI_BASE_URL": srv.URL, "OPENAI_ORGANIZATION": "org-9"})

	c, err := openai.From(client.Context())
	if err != nil {
		t.Fatal(err)
	}
	resp, err := c.Chat().Create(client.Context(), openai.ChatRequest{Model: "gpt-4o", Messages: []openai.ChatMessage{openai.User("ping")}})
	if err != nil || resp.Content() != "pong" {
		t.Fatalf("resp = %+v err = %v", resp, err)
	}
	r := all()[0]
	if r.Path != "/chat/completions" || r.Header.Get("Authorization") != "Bearer "+key || r.Header.Get("OpenAI-Organization") != "org-9" {
		t.Fatalf("request = %+v", r)
	}
}

func TestWithClientServesAFake(t *testing.T) {
	fake := openai.NewFake(openai.FakeJSON(openai.FakeResponseText("faked")))
	client := app(t, openai.WithClient(fake), map[string]string{})

	c, err := openai.From(client.Context())
	if err != nil {
		t.Fatal(err)
	}
	resp, err := c.Responses().Create(client.Context(), map[string]any{"model": "gpt-5", "input": "x"})
	if err != nil || resp.OutputText() != "faked" {
		t.Fatalf("resp = %+v err = %v", resp, err)
	}
	fake.AssertSent(t, "responses", func(r core.Recorded) bool { return r.Params["input"] == "x" })
}

func TestInstallCommandAddsTheKeysOnce(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, ".env"), []byte("APP_NAME=Test"), 0o600); err != nil {
		t.Fatal(err)
	}
	client := app(t, openai.New(), map[string]string{})

	client.Command("openai:install --path=" + dir).AssertSuccessful().
		AssertOutputContains(".env: OPENAI_API_KEY and OPENAI_ORGANIZATION variables added").
		AssertOutputContains(".env.example: file not found")
	client.Command("openai:install --path=" + dir).AssertSuccessful().AssertOutputContains(".env: variables already exist")

	got, _ := os.ReadFile(filepath.Join(dir, ".env"))
	if string(got) != "APP_NAME=Test\n\nOPENAI_API_KEY=\nOPENAI_ORGANIZATION=\n" {
		t.Fatalf(".env = %q", got)
	}
}
