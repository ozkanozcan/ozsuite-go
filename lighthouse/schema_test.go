package lighthouse_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ozkanozcan/ozsuite-go/lighthouse"
)

func buildError(t *testing.T, sdl string) string {
	t.Helper()
	_, err := registrations(lighthouse.New(lighthouse.Config{SchemaSDL: sdl})).Build()
	if err == nil {
		t.Fatalf("the schema should be rejected: %s", sdl)
	}
	return err.Error()
}

func TestRejectsInvalidSchemasWithClearMessages(t *testing.T) {
	cases := map[string]string{
		`type Query { a: String @nope }`:                                             "no directive found for `nope` on [Query.a]",
		`type Query { a: String @cache }`:                                            "@cache on [Query.a] is not supported yet",
		`type Query { a: String @field(resolver: "Missing") }`:                       "no resolver [Missing] is registered for @field",
		`type Query { a: Missing }`:                                                  "Missing",
		`type Query { a: String @eq }`:                                               "needs a `key`",
		`type Query { a(x: Int @rules(apply: ["what"])): String }`:                   "[what] is not supported",
		`type Query { a(x: Int @where(operator: "~")): String }`:                     "operator [~] is not supported",
		`type Mutation { a: String }`:                                                "Query type",
		`type Query { a: String`:                                                     "syntax error",
		`type Query { a: String @all @first }`:                                       "only one resolver directive",
		`type Query { a: String @method(name: "nope") }`:                             "no method [nope]",
		`type Query { posts: [Post!]! @all(scopes: ["nope"]) } type Post { id: ID }`: "no scope [nope]",
		`type Query { a: Int @paginate }`:                                            "must have a list type",
		`type Query { a: String @delete }`:                                           "needs an argument",
		`type Query { a: Int @count }`:                                               "needs a `relation` or a `model`",
	}
	for sdl, want := range cases {
		if got := buildError(t, sdl); !strings.Contains(got, want) {
			t.Errorf("%s:\n got  %s\n want %s", sdl, got, want)
		}
	}
	if !strings.Contains(buildError(t, `type Query { a(x: Int @all): String }`), "all") {
		t.Error("a directive in the wrong location should be rejected")
	}
	if _, err := lighthouse.New(lighthouse.Config{SchemaPath: "does/not/exist.graphql"}).Build(); err == nil {
		t.Error("a missing file should fail")
	}
}

func TestUserDeclaredDirectivesAreAllowed(t *testing.T) {
	server, err := lighthouse.New(lighthouse.Config{SchemaSDL: `
		"Marks internal fields."
		directive @internal on FIELD_DEFINITION
		type Query { a: String @internal }
	`}).Build()
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(server.PrintSchema(false), "directive @internal on FIELD_DEFINITION") {
		t.Fatal(server.PrintSchema(false))
	}
}

func TestImportsGlobsAndCycles(t *testing.T) {
	dir := t.TempDir()
	write := func(name, content string) {
		path := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("schema.graphql", "#import types/*.graphql\n#import other.graphql\ntype Query { a: A @field(resolver: \"A\") }\n")
	write("other.graphql", "#import schema.graphql\nextend type Query { b: B @field(resolver: \"A\") }\n")
	write("types/a.graphql", "type A { id: ID }\n")
	write("types/b.graphql", "type B { id: ID }\n")
	server, err := lighthouse.New(lighthouse.Config{SchemaPath: filepath.Join(dir, "schema.graphql")}).
		Resolver("A", func(lighthouse.ResolveParams) (any, error) { return nil, nil }).Build()
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"A", "B"} {
		if server.Schema().Types[name] == nil {
			t.Fatalf("type %s not imported", name)
		}
	}
	if server.Schema().Query.Fields.ForName("b") == nil {
		t.Fatal("extend type Query was not merged")
	}

	write("broken.graphql", "#import missing/*.graphql\ntype Query { a: String }\n")
	_, err = lighthouse.New(lighthouse.Config{SchemaPath: filepath.Join(dir, "broken.graphql")}).Build()
	if err == nil || !strings.Contains(err.Error(), "matches no file") {
		t.Fatalf("missing import: %v", err)
	}
}

func TestPrintSchemaWithGeneratedTypes(t *testing.T) {
	e := newEnv(t)
	sdl := e.server.PrintSchema(false)
	for _, want := range []string{
		"type UserPaginator {", "paginatorInfo: PaginatorInfo!", "data: [User!]!", "type PaginatorInfo {",
		"type UserConnection {", "type UserEdge {", "type PageInfo {", "type UserSimplePaginator {",
		"type SimplePaginatorInfo {", "input QueryUsersOrderByOrderByClause {", "enum QueryUsersOrderByColumn {",
		"enum SortOrder {", "first: Int! = 10", "users(\n", "): UserPaginator!", "orderBy: [QueryUsersOrderByOrderByClause!]",
		"legacy: String @deprecated(reason: \"Use title.\")", "roles: [Role!]!", "scalar DateTime",
		"pagedPosts(\n", "): PostPaginator!",
	} {
		if !strings.Contains(sdl, want) {
			t.Errorf("printed schema lacks %q", want)
		}
	}
	for _, unwanted := range []string{"@paginate", "@all", "@hasMany", "_Lighthouse", "__schema", "directive @eq"} {
		if strings.Contains(sdl, unwanted) {
			t.Errorf("printed schema contains %q", unwanted)
		}
	}
	sorted := e.server.PrintSchema(true)
	if strings.Index(sorted, "type Mutation") > strings.Index(sorted, "type Query") {
		t.Error("sorted schema should list Mutation before Query")
	}
	if _, err := lighthouse.New(lighthouse.Config{SchemaSDL: sdl}).Build(); err != nil {
		t.Fatalf("the printed schema should build again: %v", err)
	}
}
