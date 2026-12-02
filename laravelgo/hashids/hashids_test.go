package hashids_test

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"strings"
	"testing"

	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/db"
	"go.laravel.com/db/sqlite"
	"go.laravel.com/laraveltest"
	"go.laravel.com/routing"
	"go.laravel.com/schema"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"github.com/ozkanozcan/ozsuite-go/laravelgo/hashids"
)

const salt = "this is my salt"

func opts(extra laravel.Options, configure ...func(*hashids.Config)) laravel.Options {
	extra.Packages = append(extra.Packages, hashids.New(configure...))

	return extra
}

func app(t *testing.T, vars map[string]string, extra laravel.Options, configure ...func(*hashids.Config)) *laraveltest.Client {
	t.Helper()

	return laraveltest.New(t, opts(extra, configure...), laraveltest.Env(vars))
}

func TestRegisterReadsTheEnvironment(t *testing.T) {
	t.Parallel()

	client := app(t, map[string]string{
		"HASHIDS_SALT": salt, "HASHIDS_LENGTH": "8",
	}, laravel.Options{})

	m := hashids.From(client.Context())
	if got := m.EncodeOne(1); got != "gB0NV05e" {
		t.Errorf("EncodeOne(1) = %q, want gB0NV05e", got)
	}
	if m.Default().Name() != "main" {
		t.Errorf("default = %q", m.Default().Name())
	}
	if id, _ := m.Encode([]uint64{1, 2, 3}); len(id) < 8 {
		t.Errorf("id %q shorter than HASHIDS_LENGTH", id)
	}
}

func TestRegisterReadsAlphabetAndConnection(t *testing.T) {
	t.Parallel()

	const alphabet = "xzal86grmb4jhysfoqp3we7291kuct5iv0nd"
	client := app(t, map[string]string{
		"HASHIDS_SALT": salt, "HASHIDS_ALPHABET": alphabet, "HASHIDS_CONNECTION": "other",
	}, laravel.Options{}, func(c *hashids.Config) {
		c.Connections = map[string]hashids.ConnectionConfig{"other": {Salt: "another salt", Length: 10}}
	})

	m := hashids.From(client.Context())
	if m.Default().Name() != "other" {
		t.Fatalf("default = %q", m.Default().Name())
	}
	if got := m.EncodeOne(1); len(got) < 10 {
		t.Errorf("default connection ignores its length: %q", got)
	}
	main, err := m.Connection("main")
	if err != nil {
		t.Fatal(err)
	}
	if id := main.EncodeOne(1); strings.Trim(id, alphabet) != "" {
		t.Errorf("main id %q is not made of HASHIDS_ALPHABET", id)
	}
	if got := m.Names(); !slices.Equal(got, []string{"main", "other"}) {
		t.Errorf("names = %v", got)
	}
}

func TestNoSaltStillWorks(t *testing.T) {
	t.Parallel()

	client := app(t, nil, laravel.Options{})
	if got := hashids.From(client.Context()).EncodeOne(1); got != "jR" {
		t.Errorf("EncodeOne(1) = %q, want jR", got)
	}
}

func TestConfigureOverridesTheEnvironment(t *testing.T) {
	t.Parallel()

	client := app(t, map[string]string{"HASHIDS_SALT": "env salt"}, laravel.Options{}, func(c *hashids.Config) {
		c.Salt = salt
		c.Connections = map[string]hashids.ConnectionConfig{"main": {Salt: salt, Length: 8}}
	})
	if got := hashids.From(client.Context()).EncodeOne(1); got != "gB0NV05e" {
		t.Errorf("EncodeOne(1) = %q", got)
	}
}

func TestRegisterErrors(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		vars map[string]string
		conf func(*hashids.Config)
		want error
	}{
		{"bad length", map[string]string{"HASHIDS_LENGTH": "abc"}, nil, hashids.ErrInvalidConfig},
		{"negative length", map[string]string{"HASHIDS_LENGTH": "-1"}, nil, hashids.ErrInvalidConfig},
		{"short alphabet", map[string]string{"HASHIDS_ALPHABET": "abc"}, nil, hashids.ErrAlphabetTooShort},
		{"alphabet with space", map[string]string{"HASHIDS_ALPHABET": "a bcdefghijklmnopqrstuv"}, nil, hashids.ErrAlphabetHasSpace},
		{"unknown default", map[string]string{"HASHIDS_CONNECTION": "nope"}, nil, hashids.ErrUnknownConnection},
		{"bad extra connection", nil, func(c *hashids.Config) {
			c.Connections = map[string]hashids.ConnectionConfig{"x": {Alphabet: "abc"}}
		}, hashids.ErrInvalidConfig},
	}
	for _, tc := range tests {
		var configure []func(*hashids.Config)
		if tc.conf != nil {
			configure = append(configure, tc.conf)
		}
		err := boot(hashids.New(configure...), tc.vars)
		if !errors.Is(err, tc.want) {
			t.Errorf("%s: err = %v, want %v", tc.name, err, tc.want)
		}
		if err != nil && tc.name == "short alphabet" && strings.Contains(err.Error(), "=abc") {
			t.Errorf("%s: error leaks the alphabet: %v", tc.name, err)
		}
	}
}

func TestRegisterIsIdempotent(t *testing.T) {
	t.Parallel()

	p := hashids.New()
	for range 2 {
		if err := boot(p, map[string]string{"HASHIDS_SALT": salt}); err != nil {
			t.Fatal(err)
		}
	}
	if p.Manager() == nil {
		t.Fatal("manager missing after Register")
	}
	if got := p.Manager().EncodeOne(12345); got != "NkK9" {
		t.Errorf("EncodeOne(12345) = %q, want NkK9", got)
	}
}

func TestManagerBeforeRegisterIsNil(t *testing.T) {
	t.Parallel()

	if hashids.New().Manager() != nil {
		t.Error("Manager must be nil before Register")
	}
}

func TestConfigNeverPrintsKeyMaterial(t *testing.T) {
	t.Parallel()

	cfg := hashids.Config{Salt: "very secret salt", Alphabet: "xzal86grmb4jhysfoqp3we7291kuct5iv0nd",
		Connections: map[string]hashids.ConnectionConfig{"a": {Salt: "other secret"}}}
	for _, out := range []string{cfg.String(), cfg.GoString()} {
		for _, secret := range []string{"very secret", "xzal86", "other secret"} {
			if strings.Contains(out, secret) {
				t.Errorf("%q leaks %q", out, secret)
			}
		}
	}
}

// form is validated in the rule tests.
type form struct {
	Post  string `json:"post"`
	Other string `json:"other"`
}

func (f *form) Rules() []validation.FieldRules {
	return []validation.FieldRules{
		rule.Field(&f.Post, hashids.Valid{}),
		rule.Field(&f.Other, hashids.Valid{Connection: "alt"}),
	}
}

func TestValidRule(t *testing.T) {
	t.Parallel()

	client := app(t, map[string]string{"HASHIDS_SALT": salt}, laravel.Options{}, func(c *hashids.Config) {
		c.Connections = map[string]hashids.ConnectionConfig{"alt": {Salt: "alt salt"}}
	})
	ctx := client.Context()
	m := hashids.From(ctx)
	alt, _ := m.Connection("alt")
	multi, _ := m.Encode([]uint64{1, 2, 3})

	tests := []struct {
		name  string
		post  string
		other string
		bad   []string
	}{
		{"both valid", m.EncodeOne(42), alt.EncodeOne(42), nil},
		{"empty passes", "", "", nil},
		{"plain number", "42", "", []string{"post"}},
		{"wrong connection", alt.EncodeOne(42), m.EncodeOne(42), []string{"post", "other"}},
		{"several numbers", multi, "", []string{"post"}},
		{"garbage", "not an id!", "", []string{"post"}},
	}
	for _, tc := range tests {
		f := form{Post: tc.post, Other: tc.other}
		errs, err := validation.Validate(ctx, &f, f.Rules()...)
		if err != nil {
			t.Fatalf("%s: %v", tc.name, err)
		}
		var got []string
		for _, field := range []string{"post", "other"} {
			if len(errs.Messages(field)) > 0 {
				got = append(got, field)
			}
		}
		if !slices.Equal(got, tc.bad) {
			t.Errorf("%s: failed fields %v, want %v (%v)", tc.name, got, tc.bad, errs)
		}
	}
}

func TestValidRuleUnknownConnectionIsAnError(t *testing.T) {
	t.Parallel()

	client := app(t, map[string]string{"HASHIDS_SALT": salt}, laravel.Options{})
	f := form{Other: "abc"}
	_, err := validation.Validate(client.Context(), &f, f.Rules()...)
	if !errors.Is(err, hashids.ErrUnknownConnection) {
		t.Errorf("err = %v, want ErrUnknownConnection", err)
	}
}

// Post is a model whose primary key is exposed as a Hashids id.
type Post struct {
	ID    uint64
	Title string
}

func (Post) TableName() string { return "hashids_posts" }

func createPosts(ctx context.Context) error {
	return schema.Create(ctx, "hashids_posts", func(table *schema.Blueprint) {
		table.ID()
		table.String("title")
	})
}

func routes(route *routing.Router, _ *config.Config) {
	route.Get("/ids/{post}", func(r *web.Request) *web.Response {
		id, err := hashids.RouteID(r, "post")
		if err != nil {
			return web.Fail(err)
		}

		return web.Text("id=" + itoa(id))
	})
	route.Get("/alt/{post}", func(r *web.Request) *web.Response {
		id, err := hashids.RouteID(r, "post", hashids.OnConnection("alt"))
		if err != nil {
			return web.Fail(err)
		}

		return web.Text("id=" + itoa(id))
	})
	route.Get("/missing/{post}", func(r *web.Request) *web.Response {
		id, err := hashids.RouteID(r, "post", hashids.OnConnection("nope"))
		if err != nil {
			return web.Fail(err)
		}

		return web.Text("id=" + itoa(id))
	})
}

func TestRouteID(t *testing.T) {
	t.Parallel()

	client := app(t, map[string]string{"HASHIDS_SALT": salt}, laravel.Options{Routes: laravel.Routes{Web: routes}}, func(c *hashids.Config) {
		c.Connections = map[string]hashids.ConnectionConfig{"alt": {Salt: "alt salt"}}
	})
	m := hashids.From(client.Context())
	alt, _ := m.Connection("alt")

	client.Get("/ids/" + m.EncodeOne(42)).AssertOK().AssertSee("id=42")
	client.Get("/alt/" + alt.EncodeOne(7)).AssertOK().AssertSee("id=7")
	client.Get("/ids/42").AssertNotFound()
	client.Get("/ids/" + alt.EncodeOne(42)).AssertNotFound()
	client.Get("/ids/tampered").AssertNotFound()
	client.Get("/missing/" + m.EncodeOne(1)).AssertStatus(http.StatusInternalServerError)
}

func TestNotFoundErrorContract(t *testing.T) {
	t.Parallel()

	err := error(&hashids.NotFoundError{Param: "post"})
	var nf *hashids.NotFoundError
	if !errors.As(err, &nf) || nf.StatusCode() != http.StatusNotFound || nf.Error() == "" {
		t.Errorf("unexpected NotFoundError: %v", err)
	}
}

func TestEncodeBuildsLinks(t *testing.T) {
	t.Parallel()

	client := app(t, map[string]string{"HASHIDS_SALT": salt}, laravel.Options{}, func(c *hashids.Config) {
		c.Connections = map[string]hashids.ConnectionConfig{"alt": {Salt: "alt salt"}}
	})
	ctx := client.Context()

	if got, err := hashids.Encode(ctx, 12345); err != nil || got != "NkK9" {
		t.Errorf("Encode = %q, %v", got, err)
	}
	if _, err := hashids.Encode(ctx, 1, hashids.OnConnection("alt")); err != nil {
		t.Errorf("alt: %v", err)
	}
	if _, err := hashids.Encode(ctx, 1, hashids.OnConnection("nope")); !errors.Is(err, hashids.ErrUnknownConnection) {
		t.Errorf("unknown err = %v", err)
	}
}

func dbRoutes(route *routing.Router, _ *config.Config) {
	route.Get("/posts/{post}", func(r *web.Request) *web.Response {
		post, err := hashids.FindFromRoute[Post](r, "post")
		if err != nil {
			return web.Fail(err)
		}

		return web.Text(post.Title)
	})
}

func TestFindFromRoute(t *testing.T) {
	client := laraveltest.New(t, opts(laravel.Options{
		Drivers:    []db.Driver{sqlite.Driver},
		Migrations: []db.Migration{{Name: "2026_01_01_000000_create_hashids_posts", Run: createPosts}},
		Routes:     laravel.Routes{Web: dbRoutes},
	}), laraveltest.RefreshDatabase, laraveltest.Env(map[string]string{
		"HASHIDS_SALT": salt, "DATABASE_URL": "sqlite::memory:",
	}))

	post := Post{Title: "Hello Hashids"}
	if err := createModel(client.Context(), &post); err != nil {
		t.Fatal(err)
	}

	id, err := hashids.Encode(client.Context(), post.ID)
	if err != nil {
		t.Fatal(err)
	}
	client.Get("/posts/" + id).AssertOK().AssertSee("Hello Hashids")
	client.Get("/posts/" + hashids.From(client.Context()).EncodeOne(999)).AssertNotFound() // no such row
	client.Get("/posts/1").AssertNotFound()                                                // not an id
}
