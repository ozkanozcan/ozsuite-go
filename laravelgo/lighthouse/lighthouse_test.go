package lighthouse_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"go.laravel.com/db"
)

func TestRouteAnswersPostAndGet(t *testing.T) {
	a := newApp(t, testSchema, nil)

	a.GraphQL.GraphQLWith(`query ($name: String!) { hello(name: $name) }`, map[string]any{"name": "Go"}).
		AssertOK().AssertGraphQLOK().AssertData("hello", "Hello, Go!")
	a.GraphQL.GraphQLGet(`{ hello(name: "Get") }`).
		AssertOK().AssertGraphQLOK().AssertData("hello", "Hello, Get!")
	a.GraphQL.GraphQLBatch(`{ hello(name: "a") }`, `{ hello(name: "b") }`).
		AssertOK().AssertJSONPath("1.data.hello", "Hello, b!")
	a.Get("/graphql").AssertOK().AssertSee("must include at least one of those two parameters")
}

func TestRouteConfiguration(t *testing.T) {
	query := `{ hello(name: "x") }`

	t.Run("custom uri", func(t *testing.T) {
		a := newApp(t, testSchema, map[string]string{"LIGHTHOUSE_ROUTE_URI": "/gql"})
		if a.GraphQL.Endpoint() != "/gql" {
			t.Fatalf("endpoint %q", a.GraphQL.Endpoint())
		}
		a.GraphQL.GraphQL(query).AssertOK().AssertData("hello", "Hello, x!")
		a.PostJSON("/graphql", map[string]any{"query": query}).AssertNotFound()
	})
	t.Run("disabled", func(t *testing.T) {
		a := newApp(t, testSchema, map[string]string{"LIGHTHOUSE_ROUTE_ENABLED": "false"})
		a.PostJSON("/graphql", map[string]any{"query": query}).AssertNotFound()
	})
	t.Run("api group", func(t *testing.T) {
		a := newApp(t, testSchema, map[string]string{"LIGHTHOUSE_ROUTE_GROUP": "api"})
		if a.GraphQL.Endpoint() != "/api/graphql" {
			t.Fatalf("endpoint %q", a.GraphQL.Endpoint())
		}
		a.GraphQL.GraphQL(query).AssertOK().AssertData("hello", "Hello, x!")
	})
	t.Run("web group has no csrf check", func(t *testing.T) {
		a := newApp(t, testSchema, map[string]string{"LIGHTHOUSE_ROUTE_GROUP": "web"})
		a.GraphQL.GraphQL(query).AssertOK().AssertData("hello", "Hello, x!")
	})
	t.Run("invalid group", func(t *testing.T) {
		failure := startFailure(t, testSchema, map[string]string{"LIGHTHOUSE_ROUTE_GROUP": "nope"})
		if !strings.Contains(failure, "LIGHTHOUSE_ROUTE_GROUP must be none, api or web") {
			t.Fatalf("an invalid group must stop the application from starting, got %q", failure)
		}
	})
}

func TestSecurityConfiguration(t *testing.T) {
	t.Run("introspection on by default", func(t *testing.T) {
		a := newApp(t, testSchema, nil)
		a.GraphQL.GraphQL(`{ __schema { queryType { name } } }`).AssertGraphQLOK().AssertData("__schema.queryType.name", "Query")
	})
	t.Run("introspection disabled", func(t *testing.T) {
		a := newApp(t, testSchema, map[string]string{"LIGHTHOUSE_SECURITY_DISABLE_INTROSPECTION": "true"})
		a.GraphQL.GraphQL(`{ __schema { queryType { name } } }`).
			AssertGraphQLErrorMessage("GraphQL introspection is not allowed, but the query contained __schema or __type")
	})
	t.Run("max depth", func(t *testing.T) {
		a := newApp(t, testSchema, map[string]string{"LIGHTHOUSE_SECURITY_MAX_QUERY_DEPTH": "2"})
		a.seedUsers(t)
		a.GraphQL.GraphQL(`{ allUsers { posts { author { posts { id } } } } }`).
			AssertGraphQLErrorMessage("Max query depth should be 2 but got 3.")
		a.GraphQL.GraphQL(`{ allUsers { name } }`).AssertGraphQLOK()
	})
	t.Run("pagination max count", func(t *testing.T) {
		a := newApp(t, testSchema, map[string]string{"LIGHTHOUSE_PAGINATION_MAX_COUNT": "1"})
		a.seedUsers(t)
		a.GraphQL.GraphQL(`{ users(first: 2) { data { id } } }`).
			AssertGraphQLErrorMessage("Maximum number of 1 requested items exceeded, got 2. Fetch smaller chunks.")
	})
}

func TestQueryRelationPaginateAndMutation(t *testing.T) {
	a := newApp(t, testSchema, nil)
	a.seedUsers(t)

	a.GraphQL.GraphQL(`{ user(id: 1) { name posts { title } } }`).
		AssertGraphQLOK().
		AssertData("user.name", "Taylor").
		AssertDataCount("user.posts", 2).
		AssertData("user.posts.1.title", "Second")

	a.GraphQL.GraphQL(`{ users(first: 1, orderBy: [{column: NAME, order: ASC}]) {
		paginatorInfo { total hasMorePages } data { name posts { id } } } }`).
		AssertGraphQLOK().
		AssertData("users.paginatorInfo.total", 2).
		AssertData("users.paginatorInfo.hasMorePages", true).
		AssertData("users.data.0.name", "Abigail")

	a.GraphQL.GraphQL(`mutation { createUser(name: "  Jess  ", email: "jess@example.com", password: "secret") { id name } }`).
		AssertGraphQLOK().
		AssertData("createUser.name", "Jess")
	a.AssertDatabaseHas("users", db.Values{"name": "Jess", "email": "jess@example.com"})
	a.AssertDatabaseCount("users", 3)
}

func TestMutationsRunInATransaction(t *testing.T) {
	a := newApp(t, testSchema, nil)
	a.GraphQL.GraphQL(`mutation { failAfterWrite(name: "x") { id } }`).AssertOK()
	a.AssertDatabaseMissing("users", db.Values{"email": "ghost@example.com"})

	b := newApp(t, testSchema, map[string]string{"LIGHTHOUSE_TRANSACTIONAL_MUTATIONS": "false"})
	b.GraphQL.GraphQL(`mutation { failAfterWrite(name: "x") { id } }`).AssertOK()
	b.AssertDatabaseHas("users", db.Values{"email": "ghost@example.com"})
}

func TestGuardAndAuth(t *testing.T) {
	a := newApp(t, testSchema, nil)
	a.seedUsers(t)

	a.GraphQL.GraphQL(`{ secret }`).AssertGraphQLErrorMessage("Unauthenticated.")
	a.GraphQL.GraphQL(`{ me { id } }`).AssertGraphQLOK().AssertData("me", nil)

	taylor := &testUser{ID: 1, Name: "Taylor"}
	a.GraphQL.ActingAs(taylor).GraphQL(`{ secret }`).AssertGraphQLOK().AssertData("secret", "s3cret")
	a.GraphQL.ActingAs(taylor).GraphQL(`{ me { id name } }`).
		AssertGraphQLOK().AssertData("me.id", "1").AssertData("me.name", "Taylor")

	a.GraphQL.GraphQL(`mutation { createPost(title: "Hello") { id } }`).AssertGraphQLErrorMessage("Unauthenticated.")
	a.GraphQL.ActingAs(taylor).GraphQL(`mutation { createPost(title: "Hello") { title author { name } } }`).
		AssertGraphQLOK().AssertData("createPost.author.name", "Taylor")
	a.AssertDatabaseHas("posts", db.Values{"title": "Hello", "user_id": 1})
}

func TestGuardWithoutTheUserType(t *testing.T) {
	// Without lighthouse.Auth the package still knows who is signed in.
	a := newApp(t, testSchema, nil)
	a.seedUsers(t)
	a.GraphQL.GraphQL(`{ secret }`).AssertGraphQLErrorMessage("Unauthenticated.")
	a.GraphQL.ActingAs(&testUser{ID: 2}).GraphQL(`{ secret }`).AssertGraphQLOK()
}

func TestRulesValidationErrorFormat(t *testing.T) {
	a := newApp(t, testSchema, nil)
	a.GraphQL.GraphQL(`mutation { createUser(name: "ab", email: "nope", password: "x") { id } }`).
		AssertGraphQLErrorMessage("Validation failed for the field [createUser].").
		AssertGraphQLValidationKeys("name", "email").
		AssertGraphQLValidationError("name", "The name field must be at least 3 characters.").
		AssertGraphQLValidationError("email", "The email field must be a valid email address.")
	a.AssertDatabaseCount("users", 0)
}

func TestHashDirectiveUsesTheFrameworkHasher(t *testing.T) {
	sdl := strings.Replace(testSchema, "password: String!)", "password: String! @hash)", 1)
	a := newApp(t, sdl, nil)
	skipUnlessSupported(t, a, "hash")
	a.GraphQL.GraphQL(`mutation { createUser(name: "Jess", email: "jess@example.com", password: "secret") { id } }`).AssertGraphQLOK()
	rows, err := db.Select[struct {
		Password string `db:"password"`
	}](a.Context(), `select password from users where email = ?`, "jess@example.com")
	if err != nil || len(rows) != 1 || !strings.HasPrefix(rows[0].Password, "$2y$") {
		t.Fatalf("the password was not hashed: %v %+v", err, rows)
	}
}

func TestCanDirectiveUsesRegisteredPolicies(t *testing.T) {
	sdl := strings.Replace(testSchema, "secret: String @guard", `secret: String @guard @can(ability: "viewSecret")`, 1)
	sdl = strings.Replace(sdl, "@guard @field", "@field", 1)
	a := newApp(t, sdl, nil, policyOption())
	skipUnlessSupported(t, a, "can")
	a.GraphQL.GraphQL(`{ secret }`).AssertGraphQLErrorMessage("Unauthenticated.")
	a.GraphQL.ActingAs(&testUser{ID: 2}).GraphQL(`{ secret }`).AssertGraphQLErrorMessage("This action is unauthorized.")
	a.GraphQL.ActingAs(&testUser{ID: 1}).GraphQL(`{ secret }`).AssertGraphQLOK().AssertData("secret", "s3cret")
}

func TestPrintSchemaCommand(t *testing.T) {
	a := newApp(t, testSchema, nil)

	a.Command("lighthouse:print-schema").AssertSuccessful().
		AssertOutputContains("type Query").
		AssertOutputContains("type UserPaginator").
		AssertOutputContains("hello(name: String!): String!")

	sorted := a.Command("lighthouse:print-schema --sort").AssertSuccessful()
	if out := sorted.Stdout; strings.Index(out, "type Post") > strings.Index(out, "type User ") {
		t.Fatalf("--sort did not sort the types:\n%s", out)
	}

	a.Command("lighthouse:print-schema --json").AssertSuccessful().
		AssertOutputContains(`"__schema"`).AssertOutputContains(`"name": "Query"`)

	a.Command("lighthouse:print-schema --sort --json").AssertFailed().
		AssertErrorOutputContains("--sort option is not supported with --json")

	a.Command("lighthouse:print-schema --write").AssertSuccessful().AssertErrorOutputContains("Wrote schema to")
	written, err := os.ReadFile(filepath.Join(a.Base, "storage", "app", "lighthouse-schema.graphql"))
	if err != nil || !strings.Contains(string(written), "type Query") {
		t.Fatalf("the schema was not written: %v", err)
	}
	a.Command("lighthouse:print-schema --write --json").AssertSuccessful()
	if raw, err := os.ReadFile(filepath.Join(a.Base, "storage", "app", "lighthouse-schema.json")); err != nil || !strings.Contains(string(raw), "__schema") {
		t.Fatalf("the introspection was not written: %v", err)
	}
}

func TestValidateSchemaCommand(t *testing.T) {
	a := newApp(t, testSchema, nil)
	a.Command("lighthouse:validate-schema").AssertSuccessful().AssertErrorOutputContains("The defined schema is valid.")

	bad := newApp(t, `type Query { x: String @nonexistent }`, nil)
	bad.Command("lighthouse:validate-schema").AssertFailed().AssertErrorOutputContains("nonexistent")

	missing := newApp(t, "", nil)
	missing.Command("lighthouse:validate-schema").AssertFailed()
}

func TestValidateOnBootStopsTheApplication(t *testing.T) {
	failure := startFailure(t, `type Query { x: String @nonexistent }`, map[string]string{"LIGHTHOUSE_VALIDATE_ON_BOOT": "true"})
	if !strings.Contains(failure, "nonexistent") {
		t.Fatalf("an invalid schema must stop the application when LIGHTHOUSE_VALIDATE_ON_BOOT is set, got %q", failure)
	}
}

func TestBrokenSchemaFailsTheRequestNotTheApplication(t *testing.T) {
	a := newApp(t, `type Query { x: String @nonexistent }`, nil)
	a.PostJSON("/graphql", map[string]any{"query": "{ x }"}).AssertStatus(500)
}
