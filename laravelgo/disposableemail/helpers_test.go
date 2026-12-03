package disposableemail_test

import (
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"sync/atomic"
	"testing"

	laravel "go.laravel.com"
	"go.laravel.com/laraveltest"

	de "github.com/ozkanozcan/ozsuite-go/laravelgo/disposableemail"
)

// source serves one body and counts the requests.
type source struct {
	*httptest.Server
	hits atomic.Int32
}

func newSource(t *testing.T, status int, body string) *source {
	t.Helper()
	s := &source{}
	s.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		s.hits.Add(1)
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		_, _ = w.Write([]byte(body))
	}))
	t.Cleanup(s.Close)
	return s
}

// app boots an application whose storage file is in a temporary folder. The
// returned path is that storage file.
func app(t *testing.T, vars map[string]string, configure ...func(*de.Config)) (*laraveltest.Client, string) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "disposable_domains.json")
	all := map[string]string{"DISPOSABLE_EMAIL_STORAGE": path}
	for k, v := range vars {
		all[k] = v
	}
	client := laraveltest.New(t,
		laravel.Options{Packages: []laravel.Package{de.New(configure...)}},
		laraveltest.Env(all))
	return client, path
}
