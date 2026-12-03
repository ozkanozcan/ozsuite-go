package disposableemail_test

import (
	"context"
	"errors"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	de "github.com/ozkanozcan/ozsuite-go/disposableemail"
)

func source(t *testing.T, status int, body string) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		_, _ = w.Write([]byte(body))
	}))
	t.Cleanup(srv.Close)
	return srv
}

func TestHTTPFetcher(t *testing.T) {
	srv := source(t, 200, `["B.example","a.example","a.example"]`)
	got, err := de.HTTPFetcher{}.Fetch(context.Background(), srv.URL)
	if err != nil || !slices.Equal(got, []string{"a.example", "b.example"}) {
		t.Fatalf("got %v, %v", got, err)
	}
}

func TestHTTPFetcherFailures(t *testing.T) {
	ctx := context.Background()
	for name, c := range map[string]struct {
		url  string
		want error
	}{
		"empty":     {"", de.ErrEmptySource},
		"scheme":    {"file:///etc/passwd", de.ErrInvalidSource},
		"no host":   {"http://", de.ErrInvalidSource},
		"not json":  {source(t, 200, `<html>`).URL, de.ErrInvalidSource},
		"object":    {source(t, 200, `{"a":"b"}`).URL, de.ErrInvalidSource},
		"empty arr": {source(t, 200, `[]`).URL, de.ErrInvalidSource},
		"blank arr": {source(t, 200, `["", " "]`).URL, de.ErrInvalidSource},
	} {
		t.Run(name, func(t *testing.T) {
			if _, err := (de.HTTPFetcher{}).Fetch(ctx, c.url); !errors.Is(err, c.want) {
				t.Errorf("err = %v, want %v", err, c.want)
			}
		})
	}
	if _, err := (de.HTTPFetcher{}).Fetch(ctx, source(t, 503, `["a.example"]`).URL); err == nil || !strings.Contains(err.Error(), "503") {
		t.Errorf("status error = %v", err)
	}
	big := source(t, 200, `["`+strings.Repeat("a", 200)+`.example"]`)
	if _, err := (de.HTTPFetcher{MaxBytes: 100}).Fetch(ctx, big.URL); !errors.Is(err, de.ErrInvalidSource) {
		t.Errorf("oversize error = %v", err)
	}
}

func TestErrorsDoNotLeakQueryOrUserInfo(t *testing.T) {
	_, err := de.HTTPFetcher{}.Fetch(context.Background(), "http://user:pw@127.0.0.1:1/list.json?token=SECRET")
	if err == nil {
		t.Fatal("expected a connection error")
	}
	if strings.Contains(err.Error(), "SECRET") || strings.Contains(err.Error(), "pw@") {
		t.Errorf("error leaks credentials: %v", err)
	}
	_, err = de.HTTPFetcher{}.Fetch(context.Background(), source(t, 500, ``).URL+"?token=SECRET")
	if err == nil || strings.Contains(err.Error(), "SECRET") {
		t.Errorf("status error leaks the query: %v", err)
	}
}

func TestFetchAllMergesAndStopsOnFailure(t *testing.T) {
	one := source(t, 200, `["a.example"]`)
	two := source(t, 200, `["b.example","A.example"]`)
	got, err := de.FetchAll(context.Background(), nil, []string{one.URL, two.URL})
	if err != nil || !slices.Equal(got, []string{"a.example", "b.example"}) {
		t.Fatalf("got %v, %v", got, err)
	}
	bad := source(t, 500, ``)
	if _, err := de.FetchAll(context.Background(), nil, []string{one.URL, bad.URL}); err == nil {
		t.Error("a failing source must fail the fetch")
	}
	if _, err := de.FetchAll(context.Background(), nil, nil); !errors.Is(err, de.ErrNoSources) {
		t.Errorf("no sources = %v", err)
	}
}

func TestCustomFetcher(t *testing.T) {
	f := de.FetcherFunc(func(_ context.Context, s string) ([]string, error) { return []string{s}, nil })
	got, err := de.FetchAll(context.Background(), f, []string{"bar"})
	if err != nil || !slices.Equal(got, []string{"bar"}) {
		t.Fatalf("got %v, %v", got, err)
	}
	empty := de.FetcherFunc(func(context.Context, string) ([]string, error) { return []string{" "}, nil })
	if _, err := de.FetchAll(context.Background(), empty, []string{"x"}); !errors.Is(err, de.ErrEmptyList) {
		t.Errorf("empty merge = %v", err)
	}
}

func TestStorage(t *testing.T) {
	path := filepath.Join(t.TempDir(), "nested", "domains.json")
	if _, err := de.LoadFile(path); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("missing file = %v", err)
	}
	if err := de.RemoveFile(path); err != nil {
		t.Errorf("removing a missing file: %v", err)
	}
	if err := de.SaveFile(path, nil); !errors.Is(err, de.ErrEmptyList) {
		t.Errorf("empty save = %v", err)
	}
	if err := de.SaveFile(path, []string{"B.example", "a.example"}); err != nil {
		t.Fatal(err)
	}
	got, err := de.LoadFile(path)
	if err != nil || !slices.Equal(got, []string{"a.example", "b.example"}) {
		t.Fatalf("got %v, %v", got, err)
	}
	// An empty save must keep the previous file.
	_ = de.SaveFile(path, []string{""})
	if got, _ := de.LoadFile(path); len(got) != 2 {
		t.Error("a refused save must not touch the stored list")
	}
	if entries, _ := os.ReadDir(filepath.Dir(path)); len(entries) != 1 {
		t.Errorf("temporary files left behind: %v", entries)
	}
	if err := de.RemoveFile(path); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(path); !errors.Is(err, fs.ErrNotExist) {
		t.Error("file not removed")
	}
}

func TestLoadOrder(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "d.json")

	list, err := de.Load(path) // missing: the bundled list
	if err != nil || len(list) < 50000 {
		t.Fatalf("bundled fallback: %d, %v", len(list), err)
	}
	if err := de.SaveFile(path, []string{"foo.example"}); err != nil {
		t.Fatal(err)
	}
	if list, _ := de.Load(path); !slices.Equal(list, []string{"foo.example"}) {
		t.Errorf("storage first: %v", list)
	}
	if err := os.WriteFile(path, []byte("garbage"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := de.Load(path); !errors.Is(err, de.ErrInvalidSource) {
		t.Errorf("corrupt file = %v", err)
	}
	if list, err := de.Load(""); err != nil || len(list) < 50000 {
		t.Errorf("empty path: %d, %v", len(list), err)
	}
}
