package lighthouse_test

import (
	"context"
	"strings"
	"testing"

	"github.com/ozkanozcan/ozsuite-go/lighthouse"
)

const morphSQL = `
create table countries (id integer primary key, name varchar);
insert into countries (id, name) values (1, 'NL'), (2, 'TR');
alter table users add column country_id integer;
update users set country_id = 1 where id in (1, 2);
update users set country_id = 2 where id = 3;
create table images (id integer primary key, url varchar, imageable_id integer, imageable_type varchar);
insert into images (id, url, imageable_id, imageable_type) values
    (1, 'u1.png', 1, 'App\Models\User'), (2, 'p1.png', 1, 'post'), (3, 'p1b.png', 1, 'post'), (4, 'p3.png', 3, 'post');
create table tags (id integer primary key, name varchar);
insert into tags (id, name) values (1, 'go'), (2, 'graphql');
create table taggables (tag_id integer, taggable_id integer, taggable_type varchar);
insert into taggables (tag_id, taggable_id, taggable_type) values
    (1, 1, 'post'), (2, 3, 'post'), (1, 3, 'post'), (2, 1, 'App\Models\User')`

const morphSchema = `
type Query {
    countries: [Country!]! @all
    images: [Image!]! @all
    tags: [Tag!]! @all
    users: [User!]! @all
    posts: [Post!]! @all
}
type Country {
    id: ID!
    users: [User!]! @hasMany
    posts: [Post!]! @hasManyThrough(through: "User")
    pagedPosts: [Post!]! @hasManyThrough(through: "User", type: PAGINATOR, defaultCount: 2, relation: "posts")
    firstPost: Post @hasOneThrough(through: "User", relation: "posts")
    postCount: Int! @count(relation: "posts")
}
type User @model(class: "App\\Models\\User") {
    id: ID!
    name: String!
    avatar: Image @morphOne(morphName: "imageable")
    tags: [Tag!]! @morphToMany(morphName: "taggable")
}
type Post {
    id: ID!
    title: String!
    images: [Image!]! @morphMany(morphName: "imageable")
    tags: [Tag!]! @morphToMany(morphName: "taggable")
}
type Image { id: ID! url: String! imageable: Imageable @morphTo }
union Imageable = User | Post
type Tag {
    id: ID!
    name: String!
    posts: [Post!]! @morphedByMany(morphName: "taggable")
    users: [User!]! @morphedByMany(morphName: "taggable")
}`

func TestThroughRelations(t *testing.T) {
	e := sdlEnv(t, morphSchema, morphSQL, nil, func(b *lighthouse.Builder) { b.MorphMap("post", "Post") })
	e.run(`{ countries { id users { id } posts { id } firstPost { id } postCount pagedPosts { data { id } paginatorInfo { total } } } }`).ok().
		equal("data.countries", `[
			{"id":"1","users":[{"id":"1"},{"id":"2"}],"posts":[{"id":"1"},{"id":"2"},{"id":"3"},{"id":"4"}],"firstPost":{"id":"1"},"postCount":4,
			 "pagedPosts":{"data":[{"id":"1"},{"id":"2"}],"paginatorInfo":{"total":4}}},
			{"id":"2","users":[{"id":"3"}],"posts":[],"firstPost":null,"postCount":0,"pagedPosts":{"data":[],"paginatorInfo":{"total":0}}}
		]`)
}

func TestPolymorphicRelations(t *testing.T) {
	e := sdlEnv(t, morphSchema, morphSQL, nil, func(b *lighthouse.Builder) { b.MorphMap("post", "Post") })
	e.run(`{ images { id imageable { __typename ... on User { name } ... on Post { title } } } }`).ok().
		equal("data.images", `[
			{"id":"1","imageable":{"__typename":"User","name":"Taylor"}},
			{"id":"2","imageable":{"__typename":"Post","title":"Go tips"}},
			{"id":"3","imageable":{"__typename":"Post","title":"Go tips"}},
			{"id":"4","imageable":{"__typename":"Post","title":"GraphQL 101"}}
		]`)
	e.run(`{ users { id avatar { url } tags { name } } }`).ok().
		equal("data.users", `[
			{"id":"1","avatar":{"url":"u1.png"},"tags":[{"name":"graphql"}]},
			{"id":"2","avatar":null,"tags":[]},
			{"id":"3","avatar":null,"tags":[]}
		]`)
	e.run(`{ posts { id images { id } tags { name } } }`).ok().
		equal("data.posts", `[
			{"id":"1","images":[{"id":"2"},{"id":"3"}],"tags":[{"name":"go"}]},
			{"id":"2","images":[],"tags":[]},
			{"id":"3","images":[{"id":"4"}],"tags":[{"name":"go"},{"name":"graphql"}]},
			{"id":"4","images":[],"tags":[]}
		]`)
	e.run(`{ tags { name posts { id } users { id } } }`).ok().
		equal("data.tags", `[{"name":"go","posts":[{"id":"1"},{"id":"3"}],"users":[]},{"name":"graphql","posts":[{"id":"3"}],"users":[{"id":"1"}]}]`)

	// morphTo batches one query per related type.
	e.querier.queries.Store(0)
	e.run(`{ images { imageable { __typename } } }`).ok()
	if got := e.querier.queries.Load(); got != 3 {
		t.Fatalf("expected 3 queries (images, users, posts), got %d", got)
	}
}

func TestWithWithCountLazyLoadAndAggregate(t *testing.T) {
	titles := func(ctx context.Context, root any, args map[string]any) (any, error) {
		posts, _ := root.(lighthouse.Row)["posts"].([]any)
		var out []string
		for _, post := range posts {
			out = append(out, post.(lighthouse.Row)["title"].(string))
		}
		return strings.Join(out, ", "), nil
	}
	e := sdlEnv(t, `
type Query {
    users: [User!]! @all
    lazyUsers: [User!]! @all @lazyLoad(relations: ["posts"])
    totalVotes: Int! @aggregate(model: "Post", column: "votes", function: SUM)
    avgVotes(status: String @eq): Float @aggregate(model: "Post", column: "votes", function: AVG)
    maxDraftVotes: Int @aggregate(builder: "Drafts", column: "votes", function: MAX)
}
type User {
    id: ID!
    posts: [Post!]! @hasMany
    roles: [Role!]! @belongsToMany
    postTitles: String @with(relation: "posts") @method(name: "titles")
    lazyTitles: String @method(name: "titles")
    posts_count: Int @withCount(relation: "posts")
    totalVotes: Int @aggregate(relation: "posts", column: "votes", function: SUM)
    minVotes: Int @aggregate(relation: "posts", column: "votes", function: MIN)
}
type Post { id: ID! title: String! }
type Role { id: ID! }`, "", nil, func(b *lighthouse.Builder) {
		b.Method("User", "titles", titles).
			QueryBuilder("Drafts", func(q *lighthouse.Query, args map[string]any) {
				q.Table = "posts"
				q.WhereEq("status", "draft")
			})
	})
	e.run(`{ users { id postTitles posts_count totalVotes minVotes } }`).ok().equal("data.users", `[
		{"id":"1","postTitles":"Go tips, Laravel news","posts_count":2,"totalVotes":15,"minVotes":5},
		{"id":"2","postTitles":"GraphQL 101,   Spaced  ","posts_count":2,"totalVotes":21,"minVotes":1},
		{"id":"3","postTitles":"","posts_count":0,"totalVotes":null,"minVotes":null}
	]`)
	e.run(`{ lazyUsers { id lazyTitles } }`).ok().equal("data.lazyUsers.0.lazyTitles", `"Go tips, Laravel news"`)
	e.run(`{ totalVotes avgVotes(status: "published") maxDraftVotes }`).ok().
		equal("data", `{"totalVotes":36,"avgVotes":15,"maxDraftVotes":5}`)
}

func TestWhereConditions(t *testing.T) {
	e := sdlEnv(t, `
type Query {
    people(where: _ @whereConditions(columns: ["name", "id"])): [User!]! @all
    anyPosts(where: _ @whereConditions): [Post!]! @all
    everyone(where: _ @whereConditions): [User!]! @all
    writers(hasPosts: _ @whereHasConditions(columns: ["votes", "status"])): [User!]! @all
    editors(roles: _ @whereHasConditions(relation: "roles")): [User!]! @all
}
type User { id: ID! posts: [Post!]! @hasMany roles: [Role!]! @belongsToMany }
type Post { id: ID! votes: Int! }
type Role { id: ID! name: String! }`, "", nil, nil)
	e.run(`{ people(where: { column: NAME, value: "Taylor" }) { id } }`).ok().idsEqual("data.people", "1")
	e.run(`{ people(where: { OR: [{ column: NAME, value: "Taylor" }, { column: ID, operator: GT, value: 2 }] }) { id } }`).ok().
		idsEqual("data.people", "1,3")
	e.run(`{ people(where: null) { id } }`).ok().idsEqual("data.people", "1,2,3")
	e.run(`{ people(where: { HAS: { relation: "posts", amount: 2 } }) { id } }`).ok().idsEqual("data.people", "1,2")
	e.run(`{ everyone(where: { HAS: { relation: "posts", condition: { column: "votes", operator: GTE, value: 5 }, amount: 2 } }) { id } }`).ok().
		idsEqual("data.everyone", "1")
	e.run(`{ people(where: { HAS: { relation: "posts", operator: LT, amount: 1 } }) { id } }`).ok().idsEqual("data.people", "3")
	e.run(`{ everyone(where: { HAS: { relation: "roles", condition: { column: "name", value: "editor" } } }) { id } }`).ok().
		idsEqual("data.everyone", "1")
	e.run(`{ anyPosts(where: { column: "votes", operator: BETWEEN, value: [5, 10] }) { id } }`).ok().idsEqual("data.anyPosts", "1,2")
	e.run(`{ anyPosts(where: { AND: [{ column: "status", operator: IN, value: ["draft"] }, { column: "body", operator: IS_NOT_NULL }] }) { id } }`).ok().
		idsEqual("data.anyPosts", "4")
	e.run(`{ anyPosts(where: { column: "title", operator: NOT_LIKE, value: "%o%" }) { id } }`).ok().idsEqual("data.anyPosts", "2,3,4")
	e.run(`{ writers(hasPosts: { column: VOTES, operator: GTE, value: 20 }) { id } }`).ok().idsEqual("data.writers", "2")
	e.run(`{ writers(hasPosts: {}) { id } }`).ok().idsEqual("data.writers", "1,2")
	e.run(`{ editors(roles: { column: "name", value: "author" }) { id } }`).ok().idsEqual("data.editors", "1,2")

	schema := e.server.PrintSchema(false)
	for _, want := range []string{"input QueryPeopleWhereWhereConditions", "enum QueryPeopleWhereColumn", "input QueryPeopleWhereWhereConditionsRelation",
		"input QueryWritersHasPostsWhereConditions", "enum SQLOperator", "scalar Mixed", "input WhereConditions"} {
		if !strings.Contains(schema, want) {
			t.Fatalf("schema misses %q:\n%s", want, schema)
		}
	}
	if strings.Contains(schema, "QueryWritersHasPostsWhereConditionsRelation") {
		t.Fatal("whereHasConditions inputs have no HAS field")
	}
}
