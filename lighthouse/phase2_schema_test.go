package lighthouse_test

import (
	"strings"
	"testing"

	"github.com/ozkanozcan/ozsuite-go/lighthouse"
)

func TestGlobalIDAndNode(t *testing.T) {
	e := sdlEnv(t, `
type Query {
    user(id: ID! @globalId(decode: ID) @eq): User @find
    decode(id: ID! @globalId, kind: ID @globalId(decode: TYPE)): String @field(resolver: "Echo")
}
type User @node { id: ID! @globalId name: String! }
type Country @node(resolver: "App\\Nodes\\CountryByID") { id: ID! @globalId name: String! }`, "", nil, func(b *lighthouse.Builder) {
		b.Resolver("CountryByID", func(p lighthouse.ResolveParams) (any, error) {
			if p.Args["id"] == "DE" {
				return lighthouse.Row{"id": "DE", "name": "Germany"}, nil
			}
			return nil, nil
		})
	})
	user2 := lighthouse.EncodeGlobalID("User", 2)
	if user2 != "VXNlcjoy" {
		t.Fatalf("global id %s", user2)
	}
	e.run(`{ user(id: "`+user2+`") { id name } }`).ok().equal("data.user", `{"id":"VXNlcjoy","name":"Abigail"}`)
	e.run(`{ decode(id: "VXNlcjoy", kind: "VXNlcjoy") }`).ok().equal("data.decode", `"map[id:[User 2] kind:User]"`)

	e.run(`{ node(id: "`+lighthouse.EncodeGlobalID("User", 1)+`") { __typename id ... on User { name } } }`).ok().
		equal("data.node", `{"__typename":"User","id":"VXNlcjox","name":"Taylor"}`)
	de := lighthouse.EncodeGlobalID("Country", "DE")
	e.run(`{ node(id: "`+de+`") { id ... on Country { name } } }`).ok().
		equal("data.node", `{"id":"`+de+`","name":"Germany"}`)
	e.run(`{ node(id: "` + lighthouse.EncodeGlobalID("Post", 1) + `") { id } }`).errorMessage("[Post] is not a type registered for @node.")

	typeName, id, err := lighthouse.DecodeGlobalID(de)
	if err != nil || typeName != "Country" || id != "DE" {
		t.Fatalf("decode: %s %s %v", typeName, id, err)
	}
	schema := e.server.PrintSchema(false)
	for _, want := range []string{"interface Node", "type User implements Node", "node(", "): Node", "Global identifier"} {
		if !strings.Contains(schema, want) {
			t.Fatalf("schema misses %q:\n%s", want, schema)
		}
	}
}

func TestInterfaceAndUnionTypeResolvers(t *testing.T) {
	e := sdlEnv(t, `
type Query {
    named: [Named!]! @field(resolver: "Things")
    found: [Found!]! @field(resolver: "Things")
}
interface Named @interface(resolveType: "App\\GraphQL\\NamedType") { name: String! }
type Thing implements Named { name: String! }
type Other implements Named { name: String! }
union Found @union(resolveType: "FoundType") = Thing | Other`, "", nil, func(b *lighthouse.Builder) {
		b.Resolver("Things", func(p lighthouse.ResolveParams) (any, error) {
			return []any{lighthouse.Row{"name": "a", "kind": "thing"}, lighthouse.Row{"name": "b", "kind": "other"}}, nil
		})
		pick := func(value any) string {
			if value.(lighthouse.Row)["kind"] == "thing" {
				return "Thing"
			}
			return "Other"
		}
		b.TypeResolver("NamedType", pick).TypeResolver("FoundType", pick)
	})
	e.run(`{ named { __typename name } found { __typename } }`).ok().equal("data", `{
		"named":[{"__typename":"Thing","name":"a"},{"__typename":"Other","name":"b"}],
		"found":[{"__typename":"Thing"},{"__typename":"Other"}]
	}`)
	msg := sdlBuildError(t, `type Query { a: U } type A { a: Int } union U @union(resolveType: "Nope") = A`, nil)
	if !strings.Contains(msg, "no type resolver [Nope]") {
		t.Fatalf("unexpected error: %s", msg)
	}
}

func TestShowHideAndFeature(t *testing.T) {
	e := sdlEnv(t, `
type Query {
    hidden: String @hide(env: ["production"])
    shown: String @show(env: ["testing"])
    flagged: String @feature(name: "new-api")
    legacy: String @feature(name: "new-api", when: INACTIVE)
    other: String @feature(name: "other")
    always(debug: Boolean @show(env: ["local"]), limit: Int): String
    experiment: Experiment @feature(name: "new-api")
}
type Experiment @feature(name: "new-api") { a: Int }
type Gone @hide(env: ["production"]) { a: Int }`, "", func(c *lighthouse.Config) {
		c.Environment = "production"
		c.Features = func(name string) bool { return name == "new-api" }
	}, nil)
	query := e.server.Schema().Query
	for name, want := range map[string]bool{"hidden": false, "shown": false, "flagged": true, "legacy": false, "other": false, "always": true, "experiment": true} {
		if got := query.Fields.ForName(name) != nil; got != want {
			t.Fatalf("field %s present = %v, want %v", name, got, want)
		}
	}
	if args := query.Fields.ForName("always").Arguments; len(args) != 1 || args[0].Name != "limit" {
		t.Fatalf("arguments: %v", args)
	}
	if e.server.Schema().Types["Gone"] != nil || e.server.Schema().Types["Experiment"] == nil {
		t.Fatal("type inclusion is wrong")
	}
}

func TestComplexityDirective(t *testing.T) {
	e := sdlEnv(t, `type Query { posts(first: Int): [Post!]! @all @complexity(resolver: "App\\Complexity@posts") } type Post { id: ID! title: String! }`,
		"", func(c *lighthouse.Config) { c.MaxQueryComplexity = 5 }, func(b *lighthouse.Builder) {
			b.Complexity("Complexity", func(children int, args map[string]any) int {
				first, _ := args["first"].(int64)
				return 1 + children*int(first)
			})
		})
	e.run(`{ posts(first: 10) { id title } }`).errorMessage("Max query complexity should be 5 but got 21.")
	e.run(`{ posts(first: 2) { id } }`).ok()
	e.run(`query($n: Int) { posts(first: $n) { id title } }`, map[string]any{"n": 3}).errorMessage("Max query complexity should be 5 but got 7.")
}
