package lighthousetest_test

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"testing"

	laravel "go.laravel.com"
	"go.laravel.com/db"
	"go.laravel.com/db/sqlite"
	"go.laravel.com/laraveltest"

	"github.com/ozkanozcan/ozsuite-go/laravelgo/lighthouse"
	"github.com/ozkanozcan/ozsuite-go/laravelgo/lighthouse/lighthousetest"
	core "github.com/ozkanozcan/ozsuite-go/lighthouse"
)

const sdl = `
type Query {
    hello(name: String!): String! @field(resolver: "Hello")
    list: [Item!]! @field(resolver: "List")
    me: String @guard @field(resolver: "Hello")
}
type Mutation {
    save(name: String! @rules(apply: ["min:3"]), email: String @rules(apply: ["email"])): String @field(resolver: "Hello")
}
type Item { id: ID! }
`

type user struct {
	ID int64 `json:"id"`
}

func (u user) AuthIdentifier() string    { return strconv.FormatInt(u.ID, 10) }
func (u user) AuthPassword() string      { return "" }
func (u user) AuthRememberToken() string { return "" }

// recorder captures the failure of an assertion instead of failing the test.
type recorder struct {
	testing.TB
	failure string
}

func (r *recorder) Fatalf(format string, args ...any) { r.failure = fmt.Sprintf(format, args...) }
func (r *recorder) Helper()                           {}

func newClient(t testing.TB) *laraveltest.Client {
	base := t.TempDir()
	path := filepath.Join(base, "graphql", "schema.graphql")
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(sdl), 0o644); err != nil {
		t.Fatal(err)
	}
	return laraveltest.New(t, laravel.Options{
		Drivers: []db.Driver{sqlite.Driver},
		Packages: []laravel.Package{lighthouse.New(
			lighthouse.Auth[user](),
			lighthouse.Resolver("Hello", func(p core.ResolveParams) (any, error) {
				name, _ := p.Args["name"].(string)
				return "Hello, " + name, nil
			}),
			lighthouse.Resolver("List", func(core.ResolveParams) (any, error) {
				return []any{core.Row{"id": 1}, core.Row{"id": 2}}, nil
			}),
		)},
	}, laraveltest.Env(map[string]string{"DATABASE_URL": "sqlite::memory:", "APP_BASE_PATH": base}), laraveltest.RefreshDatabase)
}

func TestClientSendsQueriesAndAssertsData(t *testing.T) {
	gql := lighthousetest.New(t, newClient(t))
	if gql.Endpoint() != "/graphql" {
		t.Fatalf("endpoint %q", gql.Endpoint())
	}

	res := gql.GraphQLWith(`query ($n: String!) { hello(name: $n) list { id } }`, map[string]any{"n": "Go"})
	res.AssertGraphQLOK().
		AssertData("hello", "Hello, Go").
		AssertDataCount("list", 2).
		AssertData("list.1.id", "2").
		AssertDataMissing("nothing")

	data := lighthousetest.Data[struct {
		Hello string `json:"hello"`
		List  []struct{ ID string }
	}](res)
	if data.Hello != "Hello, Go" || len(data.List) != 2 {
		t.Fatalf("Data decoded %+v", data)
	}

	gql.GraphQLGet(`{ hello(name: "Get") }`).AssertData("hello", "Hello, Get")
	gql.GraphQLBatch(`{ hello(name: "a") }`, `{ hello(name: "b") }`).AssertJSONPath("0.data.hello", "Hello, a")
}

func TestClientActingAsAndModifiers(t *testing.T) {
	gql := lighthousetest.New(t, newClient(t))
	gql.GraphQL(`{ me(name: "x") }`).AssertGraphQLErrorMessage(`Unknown argument "name" on field "Query.me".`)
	gql.GraphQL(`{ list { id } }`).AssertGraphQLOK()

	// me has no arguments in the schema, so use a guarded field that does not need one.
	rec := &recorder{TB: t}
	guest := lighthousetest.New(rec, newClient(t))
	guest.GraphQL(`{ me }`).AssertGraphQLErrorMessage("Unauthenticated.")
	if rec.failure != "" {
		t.Fatalf("unexpected failure: %s", rec.failure)
	}
	if got := gql.ActingAs(&user{ID: 1}).WithHeader("X-Test", "1").WithToken("t").WithEndpoint("/graphql"); got == gql {
		t.Fatal("modifiers must return copies")
	}
}

func TestAssertionsReportFailures(t *testing.T) {
	rec := &recorder{TB: t}
	gql := lighthousetest.New(rec, newClient(t))

	gql.GraphQL(`mutation { save(name: "ab", email: "nope") }`).
		AssertGraphQLValidationKeys("email", "name").
		AssertGraphQLValidationError("name", "The name field must be at least 3 characters.").
		AssertGraphQLErrorMessage("Validation failed for the field [save].")
	if rec.failure != "" {
		t.Fatalf("the assertions must pass: %s", rec.failure)
	}

	res := gql.GraphQL(`mutation { save(name: "ab") }`)
	res.AssertGraphQLOK()
	if rec.failure == "" {
		t.Fatal("AssertGraphQLOK must fail when there are errors")
	}
	for _, check := range []func(){
		func() { res.AssertGraphQLValidationKeys("email") },
		func() { res.AssertGraphQLValidationError("name", "wrong message") },
		func() { res.AssertGraphQLErrorMessage("wrong message") },
	} {
		rec.failure = ""
		check()
		if rec.failure == "" {
			t.Fatal("an assertion that does not hold must fail")
		}
	}
}
