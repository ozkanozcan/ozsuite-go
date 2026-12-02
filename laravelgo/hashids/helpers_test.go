package hashids_test

import (
	"context"
	"strconv"

	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/model"

	"github.com/ozkanozcan/ozsuite-go/laravelgo/hashids"
)

func itoa(n uint64) string { return strconv.FormatUint(n, 10) }

func createModel(ctx context.Context, post *Post) error { return model.Create(ctx, post) }

// boot builds an application without the test client, so a Register error can
// be inspected instead of failing the test.
func boot(p *hashids.Package, vars map[string]string) error {
	_, err := laravel.New(laravel.Options{Packages: []laravel.Package{p}, Env: config.NewEnv(vars)})

	return err
}
