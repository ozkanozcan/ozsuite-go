package lighthouse_test

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/ozkanozcan/ozsuite-go/lighthouse"
)

func TestDropAndConvertEmptyStringsToNull(t *testing.T) {
	e := sdlEnv(t, `
type Query {
    echo(a: String, b: String @convertEmptyStringsToNull): String @field(resolver: "Echo")
    echoAll(a: String, b: String): String @field(resolver: "Echo") @convertEmptyStringsToNull
}
type Mutation { createRole(name: String!, note: String @drop @rules(apply: ["max:3"])): Role @create }
type Role { id: ID! name: String! }`, "", func(c *lighthouse.Config) { c.DisableEmptyStringsToNull = true }, nil)
	e.run(`{ echo(a: "", b: "") }`).ok().equal("data.echo", `"map[a: b:\u003cnil\u003e]"`)
	e.run(`{ echoAll(a: "", b: "") }`).ok().equal("data.echoAll", `"map[a:\u003cnil\u003e b:\u003cnil\u003e]"`)
	e.run(`mutation { createRole(name: "ops", note: "ignored") { name } }`).validationKeys("note")
	e.run(`mutation { createRole(name: "ops", note: "ok") { id name } }`).ok().equal("data.createRole", `{"id":"3","name":"ops"}`)
}

func TestHashRulesForArrayAndValidatorClasses(t *testing.T) {
	e := sdlEnv(t, `
input ContactInput @validator { email: String, phone: String }
type Query {
    tags(list: [String!]! @rulesForArray(apply: ["min:2"]) @rules(apply: ["max:3"])): String @field(resolver: "Echo")
    contact(input: ContactInput!): String @field(resolver: "Echo")
    shout(word: String): String @field(resolver: "Echo") @validator
}
type Mutation {
    register(name: String!, email: String!, password: String! @rules(apply: ["min:3"]) @hash): User @create
}
type User { id: ID! password: String! }`, "", func(c *lighthouse.Config) {
		c.Hasher = lighthouse.HasherFunc(func(ctx context.Context, value string) (string, error) { return "hashed:" + value, nil })
	}, func(b *lighthouse.Builder) {
		b.ValidatorClass("ContactInputValidator", lighthouse.ValidatorClass{
			Rules: func(args map[string]any) map[string][]string {
				if args["phone"] == nil {
					return map[string][]string{"email": {"required", "email"}}
				}
				return map[string][]string{}
			},
			Messages: map[string]string{"email.email": "Give us a real email."},
		}).ValidatorClass("App\\GraphQL\\Validators\\Query\\ShoutValidator", lighthouse.ValidatorClass{
			Rules: func(args map[string]any) map[string][]string { return map[string][]string{"word": {"max:3"}} },
		})
	})
	e.run(`{ tags(list: ["a"]) }`).validationKeys("list")
	e.run(`{ tags(list: ["a", "toolong"]) }`).validationKeys("list.1")
	e.run(`{ tags(list: ["a", "b"]) }`).ok()

	e.run(`{ contact(input: { email: "nope" }) }`).validationKeys("input.email").
		equal("errors.0.extensions.validation", `{"input.email":["Give us a real email."]}`)
	e.run(`{ contact(input: { phone: "123" }) }`).ok()
	e.run(`{ shout(word: "loud") }`).validationKeys("word")
	e.run(`{ shout(word: "hi") }`).ok()

	e.run(`mutation { register(name: "N", email: "n@example.com", password: "ab") { id } }`).validationKeys("password")
	e.run(`mutation { register(name: "N", email: "n@example.com", password: "secret") { password } }`).ok().
		equal("data.register.password", `"hashed:secret"`)

	msg := sdlBuildError(t, `type Query { a(x: Int): Int @field(resolver: "Echo") @validator(class: "Missing") }`, nil)
	if !strings.Contains(msg, "no validator class [Missing]") {
		t.Fatalf("unexpected error: %s", msg)
	}
}

func TestCreateUpdateAndUpsertMany(t *testing.T) {
	e := sdlEnv(t, `
input RoleInput { id: ID, name: String! }
type Query { roles: [Role!]! @all }
type Mutation {
    createRoles(inputs: [RoleInput!]!): [Role!]! @createMany
    updateRoles(inputs: [RoleInput!]!): [Role!]! @updateMany
    upsertRoles(inputs: [RoleInput!]!): [Role!]! @upsertMany
}
type Role { id: ID! name: String! }`, "", nil, nil)
	e.run(`mutation { createRoles(inputs: [{ name: "a" }, { name: "b" }]) { id name } }`).ok().
		equal("data.createRoles", `[{"id":"3","name":"a"},{"id":"4","name":"b"}]`)
	e.run(`mutation { updateRoles(inputs: [{ id: 1, name: "x" }]) { id name } }`).ok().
		equal("data.updateRoles", `[{"id":"1","name":"x"}]`)
	e.run(`mutation { upsertRoles(inputs: [{ id: 2, name: "y" }, { name: "z" }]) { id name } }`).ok().
		equal("data.upsertRoles", `[{"id":"2","name":"y"},{"id":"5","name":"z"}]`)
	e.run(`mutation { updateRoles(inputs: [{ id: 1, name: "rolled back" }, { id: 99, name: "missing" }]) { id } }`).
		errorMessage("No query results for model [Role] 99")
	if got := e.scalar(`select name from roles where id = 1`); got != "x" {
		t.Fatalf("the first update should be rolled back, got %v", got)
	}

	msg := sdlBuildError(t, `type Query { a: Int } type Mutation { m(a: String): [Role!]! @createMany } type Role { id: ID! }`, nil)
	if !strings.Contains(msg, "@createMany needs exactly one argument, a list of input objects") {
		t.Fatalf("unexpected error: %s", msg)
	}
}

func TestNamespacedAndEvents(t *testing.T) {
	var events []string
	e := sdlEnv(t, `
type Query { a: String }
type Mutation { role: RoleMutations! @namespaced }
type RoleMutations { create(name: String!): Role! @create @event(dispatch: "App\\Events\\RoleCreated") }
type Role { id: ID! name: String! }`, "", func(c *lighthouse.Config) {
		c.Events = func(ctx context.Context, event string, payload any) error {
			if payload.(lighthouse.Row)["name"] == "boom" {
				return errors.New("listener failed")
			}
			events = append(events, fmt.Sprintf("%s:%v", event, payload.(lighthouse.Row)["name"]))
			return nil
		}
	}, nil)
	e.run(`mutation { role { create(name: "ops") { id name } } }`).ok().
		equal("data.role.create", `{"id":"3","name":"ops"}`)
	if len(events) != 1 || events[0] != `App\Events\RoleCreated:ops` {
		t.Fatalf("events: %v", events)
	}
	e.run(`mutation { role { create(name: "boom") { id } } }`).errorMessage("Internal server error")
}
