package lighthouse_test

import (
	"context"
	"fmt"
	"testing"

	"github.com/ozkanozcan/ozsuite-go/lighthouse"
)

func ownerOf(subject any) any {
	row, _ := subject.(lighthouse.Row)
	return fmt.Sprint(row["user_id"])
}

const canSchema = `
type Query {
    posts: [Post!]! @all @canModel(ability: "viewAny")
    post(id: ID! @eq): Post @find @canFind(ability: "view", find: "id")
    legacy(id: ID! @eq): Post @find @can(ability: ["view"], find: "id")
    queried(user_id: ID! @eq): [Post!]! @all @canQuery(ability: "view")
    firstPost: Post @first @canResolved(ability: "view")
    allPosts: [Post!]! @all
    secret: String @canModel(ability: "admin", action: EXCEPTION_NOT_AUTHORIZED) @field(resolver: "Secret")
    passed: String @canModel(ability: "admin") @field(resolver: "Secret")
    hidden: String @canModel(ability: "admin", action: RETURN_VALUE, returnValue: "nope") @field(resolver: "Secret")
    check(value: Int!): String @canModel(ability: "args", injectArgs: true, args: "x") @field(resolver: "Secret")
    myPosts: [Post!]! @all @whereAuth(relation: "user")
}
type Post {
    id: ID!
    title: String! @canRoot(ability: "view", action: RETURN_VALUE, returnValue: "***")
}`

func canGate() lighthouse.Gate {
	return lighthouse.Abilities{
		"viewAny": func(ctx context.Context, c lighthouse.GateCheck) (bool, error) { return c.User != nil, nil },
		"view": func(ctx context.Context, c lighthouse.GateCheck) (bool, error) {
			user, ok := c.User.(testUser)
			if c.Model != "Post" || !ok || ownerOf(c.Subject) != fmt.Sprint(user.ID) {
				return false, &lighthouse.AuthorizationError{Message: "Not your post."}
			}
			return true, nil
		},
		"admin": func(ctx context.Context, c lighthouse.GateCheck) (bool, error) {
			return false, &lighthouse.AuthorizationError{Message: "Admins only."}
		},
		"args": func(ctx context.Context, c lighthouse.GateCheck) (bool, error) {
			args, _ := c.Args[0].(map[string]any)
			return len(c.Args) == 2 && args["value"] == int64(1) && c.Args[1] == "x", nil
		},
	}
}

func TestCanDirectives(t *testing.T) {
	e := sdlEnv(t, canSchema, "", func(c *lighthouse.Config) { c.Gate = canGate() }, nil)
	taylor, abigail := testUser{ID: 1, Name: "Taylor"}, testUser{ID: 2, Name: "Abigail"}

	e.run(`{ posts { id } }`).errorMessage("This action is unauthorized.").equal("data", `null`)
	e.runAs(taylor, `{ posts { id } }`).ok().idsEqual("data.posts", "1,2,3,4")

	e.runAs(taylor, `{ post(id: 1) { id } }`).ok().equal("data.post.id", `"1"`)
	e.runAs(taylor, `{ post(id: 3) { id } }`).errorMessage("Not your post.")
	e.runAs(taylor, `{ post(id: 42) { id } }`).errorMessage("No query results for model [Post] 42")
	e.runAs(taylor, `{ legacy(id: 1) { id } }`).ok()
	e.runAs(abigail, `{ legacy(id: 1) { id } }`).errorMessage("Not your post.")

	e.runAs(taylor, `{ queried(user_id: 1) { id } }`).ok().idsEqual("data.queried", "1,2")
	e.runAs(taylor, `{ queried(user_id: 2) { id } }`).errorMessage("Not your post.")

	e.runAs(taylor, `{ firstPost { id } }`).ok().equal("data.firstPost.id", `"1"`)
	e.runAs(abigail, `{ firstPost { id } }`).errorMessage("Not your post.").equal("data.firstPost", `null`)

	e.runAs(taylor, `{ secret }`).errorMessage("This action is unauthorized.")
	e.runAs(taylor, `{ passed }`).errorMessage("Admins only.")
	e.runAs(taylor, `{ hidden }`).ok().equal("data.hidden", `"nope"`)
	e.runAs(taylor, `{ check(value: 1) }`).ok().equal("data.check", `"s3cret"`)
	e.runAs(taylor, `{ check(value: 2) }`).errorMessage("This action is unauthorized.")

	e.runAs(abigail, `{ allPosts { id title } }`).ok().equal("data.allPosts", `[
		{"id":"1","title":"***"},{"id":"2","title":"***"},{"id":"3","title":"GraphQL 101"},{"id":"4","title":"  Spaced  "}
	]`)

	e.runAs(abigail, `{ myPosts { id } }`).ok().idsEqual("data.myPosts", "3,4")
	e.run(`{ myPosts { id } }`).ok().idsEqual("data.myPosts", "")
}

func TestThrottle(t *testing.T) {
	e := sdlEnv(t, `type Query {
    limited: String @throttle(maxAttempts: 2) @field(resolver: "Secret")
    named: String @throttle(name: "App\\Limiters\\Strict") @field(resolver: "Secret")
}`, "", nil, func(b *lighthouse.Builder) {
		b.RateLimiter("Strict", func(ctx context.Context) []lighthouse.RateLimit {
			return []lighthouse.RateLimit{{Key: "all", MaxAttempts: 1, Decay: 60e9}}
		})
	})
	e.run(`{ limited }`).ok()
	e.runAs(testUser{ID: 1}, `{ limited }`).ok()
	e.run(`{ limited }`).ok()
	e.run(`{ limited }`).errorMessage("Rate limit for Query.limited exceeded. Try again later.")
	e.runAs(testUser{ID: 1}, `{ limited }`).ok()
	e.run(`{ named }`).ok()
	e.runAs(testUser{ID: 2}, `{ named }`).errorMessage("Rate limit for Query.named exceeded. Try again later.")
}
