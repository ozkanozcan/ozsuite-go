package lighthouse_test

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/ozkanozcan/ozsuite-go/lighthouse"
)

func TestFragmentsAliasesAndDirectives(t *testing.T) {
	e := newEnv(t)
	e.run(`
		query ($withEmail: Boolean!, $skipName: Boolean = false) {
			first: user(id: 1) { ...UserParts email @include(if: $withEmail) }
			second: user(id: 2) { ... on User { id name @skip(if: $skipName) } }
		}
		fragment UserParts on User { id name }
	`, map[string]any{"withEmail": true, "skipName": true}).ok().
		equal("data", `{"first":{"id":"1","name":"Taylor","email":"taylor@example.com"},"second":{"id":"2"}}`)
}

func TestVariablesAndOperationName(t *testing.T) {
	e := newEnv(t)
	e.run(`query ($id: ID) { user(id: $id) { name } }`, map[string]any{"id": "2"}).ok().equal("data.user.name", `"Abigail"`)
	e.run(`query ($votes: VoteRange) { postsBetween(votes: $votes) { id } }`,
		map[string]any{"votes": map[string]any{"from": json.Number("5"), "to": 10}}).ok().idsEqual("data.postsBetween", "1,2")
	e.run(`query ($s: PostStatus) { firstPost(status: $s) { id } }`, map[string]any{"s": "PUBLISHED"}).ok().
		equal("data.firstPost.id", `"1"`)

	resp := e.server.Execute(context.Background(), lighthouse.Request{
		Query:         `query A { hello(name: "a") } query B { hello(name: "b") }`,
		OperationName: "B",
	})
	if string(resp.Data) != `{"hello":"Hello, b!"}` {
		t.Fatalf("operation B: %s", resp.Data)
	}
	resp = e.server.Execute(context.Background(), lighthouse.Request{Query: `query A { hello(name: "a") } query B { hello(name: "b") }`})
	if len(resp.Errors) != 1 || resp.Errors[0].Message != "Must provide operation name if query contains multiple operations." {
		t.Fatalf("errors: %+v", resp.Errors)
	}
	e.run(`query ($id: ID!) { user(id: $id) { name } }`).errorMessage(`Variable "$id" must be defined`)
}

func TestValidationAndSyntaxErrors(t *testing.T) {
	e := newEnv(t)
	r := e.run(`{ user(id: 1) { nope } }`)
	if msg, _ := r.get("errors.0.message").(string); !strings.Contains(msg, `Cannot query field "nope"`) {
		t.Fatalf("message: %s", r.raw)
	}
	r.equal("errors.0.locations", `[{"line":1,"column":17}]`)
	if r.get("data") != nil {
		t.Fatalf("data must be absent: %s", r.raw)
	}
	if msg, _ := e.run(`{ user(id: 1) {`).get("errors.0.message").(string); msg == "" {
		t.Fatal("expected a syntax error")
	}
}

func TestErrorsHavePathsLocationsAndPartialData(t *testing.T) {
	e := newEnv(t)
	e.run(`{ secret hello(name: "guest") }`).
		errorMessage("Unauthenticated.").
		equal("data", `{"secret":null,"hello":"Hello, guest!"}`).
		equal("errors.0.path", `["secret"]`).
		equal("errors.0.locations", `[{"line":1,"column":3}]`)
	e.runAs(testUser{ID: 2}, `{ secret }`).ok().equal("data.secret", `"s3cret"`)
}

func TestInternalErrorsAreHiddenUnlessDebug(t *testing.T) {
	e := newEnv(t)
	e.run(`{ failing }`).errorMessage("Internal server error").equal("errors.0.extensions", `null`)
	e.run(`{ clientFailing }`).errorMessage("Try again tomorrow.")
	e = newEnv(t, func(c *configT) { c.Debug = true })
	e.run(`{ failing }`).errorMessage("Internal server error").
		equal("errors.0.extensions.debugMessage", `"database exploded"`)
}

const abstractSchema = `
interface Node { id: ID! }
type Book implements Node { id: ID! title: String! }
type Film implements Node { id: ID! minutes: Int! }
union Media = Book | Film
type Item { id: ID! name: String! }
type Query {
    nodes: [Node!]! @field(resolver: "Nodes")
    media: [Media!]! @field(resolver: "Media")
    strict: [Item!]! @field(resolver: "Strict")
    nullableList: [Item] @field(resolver: "Strict")
    required: Item! @field(resolver: "Missing")
    wrapper: Wrapper @field(resolver: "Wrapper")
    batched: [Item!]! @field(resolver: "Strict")
}
type Wrapper { inner: Item! @field(resolver: "Missing") other: String }
`

func abstractServer(t *testing.T) *lighthouse.Server {
	t.Helper()
	items := func(lighthouse.ResolveParams) (any, error) {
		return []any{
			lighthouse.Row{"id": 1, "name": "ok"},
			lighthouse.Row{"id": 2, "name": nil},
		}, nil
	}
	server, err := lighthouse.New(lighthouse.Config{SchemaSDL: abstractSchema}).
		Resolver("Nodes", func(lighthouse.ResolveParams) (any, error) {
			return []lighthouse.Row{
				{"__typename": "Book", "id": 1, "title": "Dune"},
				{"__typename": "Film", "id": 2, "minutes": 155},
			}, nil
		}).
		Resolver("Media", func(lighthouse.ResolveParams) (any, error) {
			return []any{map[string]any{"title": "Dune"}, map[string]any{"minutes": 90}}, nil
		}).
		TypeResolver("Media", func(v any) string {
			if _, ok := v.(map[string]any)["title"]; ok {
				return "Book"
			}
			return "Film"
		}).
		Resolver("Strict", items).
		Resolver("Missing", func(lighthouse.ResolveParams) (any, error) { return nil, nil }).
		Resolver("Wrapper", func(lighthouse.ResolveParams) (any, error) { return lighthouse.Row{"other": "x"}, nil }).
		Build()
	if err != nil {
		t.Fatal(err)
	}
	return server
}

func runOn(t *testing.T, s *lighthouse.Server, query string) *result {
	t.Helper()
	data, _ := json.Marshal(s.Execute(context.Background(), lighthouse.Request{Query: query}))
	return decode(t, data)
}

func TestInterfacesAndUnions(t *testing.T) {
	s := abstractServer(t)
	runOn(t, s, `{ nodes { __typename id ... on Book { title } ... on Film { minutes } } }`).ok().
		equal("data.nodes", `[{"__typename":"Book","id":"1","title":"Dune"},{"__typename":"Film","id":"2","minutes":155}]`)
	runOn(t, s, `{ media { ... on Book { title } ... on Film { minutes } } }`).ok().
		equal("data.media", `[{"title":"Dune"},{"minutes":90}]`)
}

func TestNullPropagation(t *testing.T) {
	s := abstractServer(t)
	// A null in a non-null item nulls the non-null list, which nulls the nullable root: data null.
	r := runOn(t, s, `{ strict { id name } }`)
	r.equal("data", `null`).errorMessage("Cannot return null for non-nullable field Item.name.").
		equal("errors.0.path", `["strict",1,"name"]`)
	// A nullable item becomes null on its own.
	runOn(t, s, `{ nullableList { id name } }`).equal("data.nullableList", `[{"id":"1","name":"ok"},null]`)
	// A null non-null field nulls its nullable parent object.
	runOn(t, s, `{ wrapper { other inner { id } } }`).equal("data", `{"wrapper":null}`).
		errorMessage("Cannot return null for non-nullable field Wrapper.inner.")
}

func TestIntrospection(t *testing.T) {
	e := newEnv(t)
	e.run(`{ __type(name: "Post") { fields(includeDeprecated: true) { name isDeprecated deprecationReason } } }`).ok()
	r := e.run(`{ __type(name: "Post") { name kind fields { name } } }`).ok()
	if strings.Contains(r.raw, `"legacy"`) {
		t.Fatalf("deprecated fields are hidden by default: %s", r.raw)
	}
	r = e.run(`{ __type(name: "Post") { fields(includeDeprecated: true) { name isDeprecated deprecationReason } } }`)
	if !strings.Contains(r.raw, `{"name":"legacy","isDeprecated":true,"deprecationReason":"Use title."}`) {
		t.Fatalf("deprecated field: %s", r.raw)
	}

	full := e.run(lighthouse.IntrospectionQuery()).ok()
	full.equal("data.__schema.queryType", `{"name":"Query"}`).equal("data.__schema.mutationType", `{"name":"Mutation"}`)
	for _, hidden := range []string{"_LighthouseAny", `"name":"paginate"`, "_LighthousePaginateType"} {
		if strings.Contains(full.raw, hidden) {
			t.Fatalf("server-side definitions must not leak: %s", hidden)
		}
	}
	for _, shown := range []string{`"name":"UserPaginator"`, `"name":"PaginatorInfo"`, `"name":"deprecated"`, `"name":"__Schema"`} {
		if !strings.Contains(full.raw, shown) {
			t.Fatalf("introspection lacks %s", shown)
		}
	}
	e.run(`{ __type(name: "_LighthouseAny") { name } }`).ok().equal("data.__type", `null`)

	data, err := e.server.IntrospectionJSON()
	if err != nil || !strings.HasPrefix(string(data), `{"__schema":{`) {
		t.Fatalf("IntrospectionJSON: %v %.80s", err, data)
	}
}

func TestDisabledIntrospection(t *testing.T) {
	e := newEnv(t, func(c *configT) { c.DisableIntrospection = true })
	e.run(`{ __schema { queryType { name } } }`).
		errorMessage("GraphQL introspection is not allowed, but the query contained __schema or __type").
		equal("data", `null`)
	e.run(`{ __typename }`).ok().equal("data.__typename", `"Query"`)
	if _, err := e.server.IntrospectionJSON(); err != nil {
		t.Fatalf("IntrospectionJSON ignores the switch: %v", err)
	}
}

func TestMaxDepthAndComplexity(t *testing.T) {
	e := newEnv(t, func(c *configT) { c.MaxQueryDepth = 1 })
	e.run(`{ user(id: 1) { posts { id } } }`).ok()
	e.run(`{ user(id: 1) { posts { author { name } } } }`).errorMessage("Max query depth should be 1 but got 2.")

	e = newEnv(t, func(c *configT) { c.MaxQueryComplexity = 3 })
	e.run(`{ user(id: 1) { id name } }`).ok()
	e.run(`{ user(id: 1) { id name email } }`).errorMessage("Max query complexity should be 3 but got 4.")
	// A paginated field multiplies its children by the page size: 1 + (1 + 1) * 10 = 21.
	e = newEnv(t, func(c *configT) { c.MaxQueryComplexity = 20 })
	e.run(`{ users { data { id } } }`).errorMessage("Max query complexity should be 20 but got 21.")
}

func TestDataSourceFromContext(t *testing.T) {
	e := newEnv(t, func(c *configT) { c.DataSource = nil })
	e.run(`{ user(id: 1) { name } }`).errorMessage("Internal server error")
	other := openDB(t)
	if _, err := other.Exec(`update users set name = 'Other' where id = 1`); err != nil {
		t.Fatal(err)
	}
	ctx := lighthouse.WithDataSource(context.Background(), lighthouse.NewSQLSource(other, lighthouse.SQLOptions{}))
	e.runCtx(ctx, `{ user(id: 1) { name } }`).ok().equal("data.user.name", `"Other"`)
}

func TestAuthenticatorAndAuthDirective(t *testing.T) {
	var guardsSeen []string
	e := newEnv(t, func(c *configT) {
		c.Authenticator = lighthouse.AuthenticatorFunc(func(ctx context.Context, guards []string) (any, error) {
			guardsSeen = guards
			if lighthouse.HTTPRequest(ctx) == nil && ctx.Value(tokenKey{}) == "secret" {
				return lighthouse.Row{"id": int64(1), "name": "Taylor"}, nil
			}
			return nil, nil
		})
	})
	e.run(`{ me { id } }`).ok().equal("data.me", `null`)
	ctx := context.WithValue(context.Background(), tokenKey{}, "secret")
	e.runCtx(ctx, `{ me { id name posts { id } } }`).ok().
		equal("data.me", `{"id":"1","name":"Taylor","posts":[{"id":"1"},{"id":"2"}]}`)
	if len(guardsSeen) != 0 {
		t.Fatalf("guards: %v", guardsSeen)
	}
	// A struct user works for @inject.
	e.runAs(&testUser{ID: 3}, `mutation { createPost(title: "Struct") { author { name } } }`).ok().
		equal("data.createPost.author.name", `"Admin"`)
}

type tokenKey struct{}

func TestBatchResolverGetsAllParents(t *testing.T) {
	calls := 0
	server, err := lighthouse.New(lighthouse.Config{SchemaSDL: `
		type Item { id: ID! double: Int! @field(resolver: "Double") }
		type Query { items: [Item!]! @field(resolver: "Items") }
	`}).
		Resolver("Items", func(lighthouse.ResolveParams) (any, error) {
			return []any{lighthouse.Row{"id": 1}, lighthouse.Row{"id": 2}, lighthouse.Row{"id": 3}}, nil
		}).
		BatchResolver("Double", func(p lighthouse.ResolveParams, roots []any) ([]any, error) {
			calls++
			out := make([]any, len(roots))
			for i, root := range roots {
				out[i] = root.(lighthouse.Row)["id"].(int) * 2
			}
			return out, nil
		}).Build()
	if err != nil {
		t.Fatal(err)
	}
	runOn(t, server, `{ items { id double } }`).ok().
		equal("data.items", `[{"id":"1","double":2},{"id":"2","double":4},{"id":"3","double":6}]`)
	if calls != 1 {
		t.Fatalf("the batch resolver ran %d times", calls)
	}
}
