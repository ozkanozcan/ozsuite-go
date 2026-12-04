package lighthouse_test

import (
	"strings"
	"testing"

	"github.com/ozkanozcan/ozsuite-go/lighthouse"
)

const softDeleteSQL = `
alter table posts add column deleted_at datetime;
update posts set deleted_at = '2025-01-01 00:00:00' where id = 2`

const softDeleteSchema = `
type Query {
    posts: [Post!]! @all @softDeletes
    pagedPosts: [Post!]! @paginate(defaultCount: 10) @softDeletes
    post(id: ID! @eq): Post @find
    users: [User!]! @all
}
type User { id: ID! posts: [Post!]! @hasMany postsCount: Int! @count(relation: "posts") }
type Post @softDeletes { id: ID! title: String! deleted_at: String }
type Mutation {
    deletePost(id: ID! @whereKey): Post @delete
    restorePost(id: ID! @whereKey): Post @restore
    forceDeletePost(id: ID! @whereKey): Post @forceDelete
}`

func TestSoftDeletesFilterQueriesAndRelations(t *testing.T) {
	e := sdlEnv(t, softDeleteSchema, softDeleteSQL, nil, nil)
	e.run(`{ posts { id } }`).ok().idsEqual("data.posts", "1,3,4")
	e.run(`{ posts(trashed: WITH) { id } }`).ok().idsEqual("data.posts", "1,2,3,4")
	e.run(`{ posts(trashed: ONLY) { id } }`).ok().idsEqual("data.posts", "2")
	e.run(`{ posts(trashed: WITHOUT) { id } }`).ok().idsEqual("data.posts", "1,3,4")
	e.run(`{ pagedPosts(trashed: ONLY) { data { id } paginatorInfo { total } } }`).ok().
		equal("data.pagedPosts", `{"data":[{"id":"2"}],"paginatorInfo":{"total":1}}`)
	e.run(`{ post(id: 2) { id } }`).ok().equal("data.post", `null`)
	e.run(`{ users { id posts { id } postsCount } }`).ok().
		equal("data.users.0", `{"id":"1","posts":[{"id":"1"}],"postsCount":1}`)
	if !strings.Contains(e.server.PrintSchema(false), "enum Trashed") {
		t.Fatal("the Trashed enum should be part of the client schema")
	}
}

func TestSoftDeleteRestoreAndForceDelete(t *testing.T) {
	e := sdlEnv(t, softDeleteSchema, softDeleteSQL, nil, nil)
	e.run(`mutation { deletePost(id: 1) { id deleted_at } }`).ok().
		equal("data.deletePost", `{"id":"1","deleted_at":"2026-05-06 07:08:09"}`)
	if got := e.scalar(`select count(*) from posts where id = 1 and deleted_at is not null`); got != int64(1) {
		t.Fatalf("post 1 should be soft deleted, got %v", got)
	}
	e.run(`mutation { restorePost(id: 1) { id deleted_at } }`).ok().equal("data.restorePost", `{"id":"1","deleted_at":null}`)
	e.run(`mutation { restorePost(id: 1) { id } }`).ok().equal("data.restorePost", `null`)
	e.run(`mutation { forceDeletePost(id: 2) { id } }`).ok().equal("data.forceDeletePost", `{"id":"2"}`)
	if got := e.scalar(`select count(*) from posts where id = 2`); got != int64(0) {
		t.Fatalf("post 2 should be gone, got %v", got)
	}
}

func TestSoftDeletesThroughBuilderRegistration(t *testing.T) {
	e := sdlEnv(t, `type Query { posts: [Post!]! @all } type Post { id: ID! }`, softDeleteSQL, nil,
		func(b *lighthouse.Builder) { b.SoftDeletes("Post", "") })
	e.run(`{ posts { id } }`).ok().idsEqual("data.posts", "1,3,4")

	msg := sdlBuildError(t, `type Query { a: String } type Mutation { f(id: ID! @whereKey): Role @forceDelete } type Role { id: ID! }`, nil)
	if !strings.Contains(msg, "@forceDelete needs a soft deleting model") {
		t.Fatalf("unexpected error: %s", msg)
	}
}

func TestGlobalScopesScopeAndBuilder(t *testing.T) {
	e := sdlEnv(t, `
type Query {
    posts(
        all: Boolean @withoutGlobalScopes(names: ["published"])
        minVotes: Int @scope
        status: String @builder(method: "Status")
    ): [Post!]! @all @orderBy(column: "id")
    popular: [Post!]! @all @builder(method: "App\\Builders\\MinVotes@__invoke", value: 10) @orderBy(column: "id")
}
type Post { id: ID! }`, "", nil, func(b *lighthouse.Builder) {
		b.GlobalScope("Post", "published", func(q *lighthouse.Query, _ any) { q.WhereEq("published", true) }).
			Scope("Post", "minVotes", func(q *lighthouse.Query, value any) {
				q.Where(lighthouse.Compare{Column: "votes", Operator: lighthouse.OpGe, Value: value})
			}).
			BuilderMethod("Status", func(q *lighthouse.Query, value any) { q.WhereEq("status", value) }).
			BuilderMethod("MinVotes", func(q *lighthouse.Query, value any) {
				q.Where(lighthouse.Compare{Column: "votes", Operator: lighthouse.OpGe, Value: value})
			})
	})
	e.run(`{ posts { id } }`).ok().idsEqual("data.posts", "1,3")
	e.run(`{ posts(all: true) { id } }`).ok().idsEqual("data.posts", "1,2,3,4")
	e.run(`{ posts(all: false) { id } }`).ok().idsEqual("data.posts", "1,3")
	e.run(`{ posts(all: true, minVotes: 10) { id } }`).ok().idsEqual("data.posts", "1,3")
	e.run(`{ posts(all: true, status: "draft") { id } }`).ok().idsEqual("data.posts", "2,4")
	e.run(`{ popular { id } }`).ok().idsEqual("data.popular", "1,3")
}

func TestFilterDirectives(t *testing.T) {
	e := sdlEnv(t, `
input Range { from: Int!, to: Int! }
input Filter { title: String @like(template: "%{}%") }
type Query {
    search(title: String @like(template: "%{}%"), raw: String @like(key: "title")): [Post!]! @all
    withoutBody(missing: Boolean @whereNull(key: "body")): [Post!]! @all
    withBody(present: Boolean @whereNotNull(key: "body")): [Post!]! @all
    drafts: [Post!]! @all @like(key: "status", value: "dr%")
    outside(votes: Range @whereNotBetween): [Post!]! @all
    tagged(tags: [String!] @whereJsonContains): [Post!]! @all
    nested(filter: Filter @nest): [Post!]! @all
}
type Post { id: ID! }`, `
alter table posts add column tags text;
update posts set tags = '["go","tips"]' where id = 1;
update posts set tags = '["laravel"]' where id = 2;
update posts set tags = '["graphql","go"]' where id = 3`, nil, nil)
	e.run(`{ search(title: "Go") { id } }`).ok().idsEqual("data.search", "1")
	e.run(`{ search(title: "%") { id } }`).ok().idsEqual("data.search", "")
	e.run(`{ search(raw: "%news") { id } }`).ok().idsEqual("data.search", "2")
	e.run(`{ withoutBody(missing: true) { id } }`).ok().idsEqual("data.withoutBody", "2")
	e.run(`{ withoutBody(missing: false) { id } }`).ok().idsEqual("data.withoutBody", "1,3,4")
	e.run(`{ withBody(present: true) { id } }`).ok().idsEqual("data.withBody", "1,3,4")
	e.run(`{ drafts { id } }`).ok().idsEqual("data.drafts", "2,4")
	e.run(`{ outside(votes: { from: 5, to: 10 }) { id } }`).ok().idsEqual("data.outside", "3,4")
	e.run(`{ tagged(tags: ["go"]) { id } }`).ok().idsEqual("data.tagged", "1,3")
	e.run(`{ tagged(tags: ["go", "tips"]) { id } }`).ok().idsEqual("data.tagged", "1")
	e.run(`{ nested(filter: { title: "news" }) { id } }`).ok().idsEqual("data.nested", "2")
}
