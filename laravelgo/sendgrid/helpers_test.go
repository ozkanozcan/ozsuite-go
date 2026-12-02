package sendgrid_test

import (
	"testing"

	laravel "go.laravel.com"
	"go.laravel.com/config"

	core "github.com/ozkanozcan/ozsuite-go/sendgrid"

	"github.com/ozkanozcan/ozsuite-go/laravelgo/sendgrid"
)

func newCoreClient(baseURL string) (*core.Client, error) {
	return core.New(core.Config{APIKey: testKey}, core.WithBaseURL(baseURL))
}

// startErr boots an application with the package against the given
// environment and returns the startup error.
func startErr(t *testing.T, vars map[string]string) error {
	t.Helper()

	_, err := laravel.New(laravel.Options{Env: config.NewEnv(vars), Packages: []laravel.Package{sendgrid.New()}})

	return err
}
