package lighthouse_test

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/ozkanozcan/ozsuite-go/lighthouse"
)

// sdlEnv builds a schema from text over the seeded database after running extra SQL statements.
func sdlEnv(t *testing.T, sdl, extraSQL string, configure func(*lighthouse.Config), register func(*lighthouse.Builder)) *env {
	t.Helper()
	server, e, err := buildSDLEnv(t, sdl, extraSQL, configure, register)
	if err != nil {
		t.Fatal(err)
	}
	e.server = server
	return e
}

func buildSDLEnv(t *testing.T, sdl, extraSQL string, configure func(*lighthouse.Config), register func(*lighthouse.Builder)) (*lighthouse.Server, *env, error) {
	t.Helper()
	db := openDB(t)
	for _, statement := range strings.Split(extraSQL, ";") {
		if strings.TrimSpace(statement) == "" {
			continue
		}
		if _, err := db.Exec(statement); err != nil {
			t.Fatalf("%v: %s", err, statement)
		}
	}
	querier := &countingQuerier{db: db}
	cfg := lighthouse.Config{
		SchemaSDL: sdl,
		DataSource: lighthouse.NewSQLSource(querier, lighthouse.SQLOptions{
			Now: func() time.Time { return time.Date(2026, 5, 6, 7, 8, 9, 0, time.UTC) },
		}),
	}
	if configure != nil {
		configure(&cfg)
	}
	b := registrations(lighthouse.New(cfg)).
		Resolver("Echo", func(p lighthouse.ResolveParams) (any, error) { return fmt.Sprint(p.Args), nil })
	if register != nil {
		register(b)
	}
	server, err := b.Build()
	return server, &env{t: t, db: db, querier: querier}, err
}

// sdlBuildError builds a schema that must fail and returns the error text.
func sdlBuildError(t *testing.T, sdl string, register func(*lighthouse.Builder)) string {
	t.Helper()
	_, _, err := buildSDLEnv(t, sdl, "", nil, register)
	if err == nil {
		t.Fatalf("expected a build error for %s", sdl)
	}
	return err.Error()
}

func runAsCtx(user any) context.Context { return lighthouse.WithUser(context.Background(), user) }
