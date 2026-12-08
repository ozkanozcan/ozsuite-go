package lighthouse_test

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"testing"

	laravel "go.laravel.com"
	"go.laravel.com/db"
	"go.laravel.com/db/sqlite"
	"go.laravel.com/laraveltest"
	"go.laravel.com/schema"

	"github.com/ozkanozcan/ozsuite-go/laravelgo/lighthouse"
	"github.com/ozkanozcan/ozsuite-go/laravelgo/lighthouse/lighthousetest"
	core "github.com/ozkanozcan/ozsuite-go/lighthouse"
)

const testSchema = `
type Query {
    hello(name: String!): String! @field(resolver: "Hello")
    users(orderBy: _ @orderBy(columns: ["id", "name"])): [User!]! @paginate(defaultCount: 10)
    allUsers: [User!]! @all @orderBy(column: "id")
    user(id: ID @eq): User @find
    me: User @auth
    secret: String @guard @field(resolver: "Secret")
}

type Mutation {
    createUser(name: String! @rules(apply: ["required", "min:3"]), email: String! @rules(apply: ["email"]), password: String!): User! @create
    createPost(title: String! @rules(apply: ["min:3"]), body: String): Post! @guard @inject(context: "user.id", name: "user_id") @create
    failAfterWrite(name: String!): User @field(resolver: "WriteThenFail")
}

type User {
    id: ID!
    name: String!
    email: String!
    posts: [Post!]! @hasMany
}

type Post {
    id: ID!
    title: String!
    body: String
    author: User! @belongsTo(relation: "user")
}
`

// testUser is the application's user type of the tests.
type testUser struct {
	ID    int64  `json:"id"`
	Name  string `json:"name"`
	Email string `json:"email"`
}

func (u testUser) AuthIdentifier() string    { return strconv.FormatInt(u.ID, 10) }
func (u testUser) AuthPassword() string      { return "" }
func (u testUser) AuthRememberToken() string { return "" }

var migrations = []db.Migration{{
	Name: "2026_01_01_000000_create_tables",
	Run: func(ctx context.Context) error {
		if err := schema.Create(ctx, "users", func(t *schema.Blueprint) {
			t.ID()
			t.String("name")
			t.String("email")
			t.String("password")
			t.Timestamps()
		}); err != nil {
			return err
		}
		return schema.Create(ctx, "posts", func(t *schema.Blueprint) {
			t.ID()
			t.Integer("user_id")
			t.String("title")
			t.Text("body").Nullable()
			t.Timestamps()
		})
	},
}}

// app is a test application with the GraphQL package installed.
type app struct {
	*laraveltest.Client
	GraphQL *lighthousetest.Client
	Base    string
}

func newApp(t testing.TB, schemaSDL string, env map[string]string, options ...lighthouse.Option) *app {
	t.Helper()
	base := t.TempDir()
	if schemaSDL != "" {
		path := filepath.Join(base, "graphql", "schema.graphql")
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(schemaSDL), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	vars := map[string]string{"DATABASE_URL": "sqlite::memory:", "APP_BASE_PATH": base}
	for key, value := range env {
		vars[key] = value
	}
	options = append([]lighthouse.Option{
		lighthouse.Auth[testUser](),
		lighthouse.Resolver("Hello", func(p core.ResolveParams) (any, error) {
			return "Hello, " + p.Args["name"].(string) + "!", nil
		}),
		lighthouse.Resolver("Secret", func(core.ResolveParams) (any, error) { return "s3cret", nil }),
		lighthouse.Resolver("WriteThenFail", func(p core.ResolveParams) (any, error) {
			_, err := p.Source().Create(p.Context, "users", "id", core.Row{
				"name": "Ghost", "email": "ghost@example.com", "password": "x",
			})
			if err != nil {
				return nil, err
			}
			return nil, os.ErrInvalid
		}),
	}, options...)

	client := laraveltest.New(t, laravel.Options{
		Drivers:    []db.Driver{sqlite.Driver},
		Packages:   []laravel.Package{lighthouse.New(options...)},
		Migrations: migrations,
	}, laraveltest.Env(vars), laraveltest.RefreshDatabase)
	return &app{Client: client, GraphQL: lighthousetest.New(t, client), Base: base}
}

func (a *app) seedUsers(t testing.TB) {
	t.Helper()
	_, err := db.Unprepared(a.Context(), `
		insert into users (id, name, email, password) values (1, 'Taylor', 'taylor@example.com', 'x'), (2, 'Abigail', 'abigail@example.com', 'x');
		insert into posts (id, user_id, title, body) values (1, 1, 'First', 'one'), (2, 1, 'Second', null), (3, 2, 'Third', 'three');
	`)
	if err != nil {
		t.Fatal(err)
	}
}

// skipUnlessSupported skips the test when the core has no directive yet.
func skipUnlessSupported(t testing.TB, a *app, directive string) {
	t.Helper()
	if _, err := lighthouse.From(a.Context()).Server(); err != nil && strings.Contains(err.Error(), "@"+directive) {
		t.Skipf("the core does not support @%s yet: %v", directive, err)
	}
}

// fataler records a fatal error instead of failing the test, then stops its goroutine like
// testing.T does.
type fataler struct {
	testing.TB
	mu      sync.Mutex
	message string
}

func (f *fataler) Fatalf(format string, args ...any) {
	f.mu.Lock()
	f.message = fmt.Sprintf(format, args...)
	f.mu.Unlock()
	runtime.Goexit()
}

func (f *fataler) Fatal(args ...any) { f.Fatalf("%s", fmt.Sprint(args...)) }

// startFailure builds an application that is expected to refuse to start and returns the error.
func startFailure(t testing.TB, schemaSDL string, env map[string]string) string {
	t.Helper()
	f := &fataler{TB: t}
	done := make(chan struct{})
	go func() {
		defer close(done)
		newApp(f, schemaSDL, env)
	}()
	<-done
	return f.message
}
