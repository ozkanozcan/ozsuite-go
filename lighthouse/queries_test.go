package lighthouse_test

import (
	"testing"
)

func TestFindWithEqRenameMethodAndDateTime(t *testing.T) {
	e := newEnv(t)
	e.run(`{ user(id: 1) { id name displayName shout created_at } }`).ok().
		equal("data.user", `{"id":"1","name":"Taylor","displayName":"Taylor","shout":"TAYLOR","created_at":"2025-01-02 03:04:05"}`)
	e.run(`{ user(email: "abigail@example.com") { name } }`).ok().equal("data.user.name", `"Abigail"`)
	e.run(`{ user(id: 99) { name } }`).ok().equal("data.user", `null`)
}

func TestRulesOnFindArguments(t *testing.T) {
	e := newEnv(t)
	e.run(`{ user(id: 1, email: "taylor@example.com") { name } }`).
		errorMessage("Validation failed for the field [user].").
		validationKeys("id", "email").
		equal("data.user", `null`)
	e.run(`{ user(email: "not-an-email") { name } }`).
		validationKeys("email").
		equal("errors.0.extensions.validation.email", `["The email field must be a valid email address."]`)
	e.run(`{ user { name } }`).validationKeys("id", "email").
		equal("errors.0.extensions.validation.id", `["The id field is required when email is not present."]`)
}

func TestPaginateWithWhereLikeAndOrderByEnum(t *testing.T) {
	e := newEnv(t)
	r := e.run(`{ users(first: 2, page: 1, orderBy: [{ column: NAME, order: DESC }]) {
		paginatorInfo { count currentPage firstItem hasMorePages lastItem lastPage perPage total }
		data { id name }
	} }`).ok()
	r.equal("data.users.paginatorInfo", `{"count":2,"currentPage":1,"firstItem":1,"hasMorePages":true,"lastItem":2,"lastPage":2,"perPage":2,"total":3}`)
	r.idsEqual("data.users.data", "1,3")

	e.run(`{ users(name: "%a%", orderBy: [{ column: ID, order: ASC }]) { paginatorInfo { total perPage } data { name } } }`).ok().
		equal("data.users.paginatorInfo", `{"total":3,"perPage":10}`)
	e.run(`{ users(name: "Tay%") { data { name } } }`).ok().equal("data.users.data", `[{"name":"Taylor"}]`)
	e.run(`{ users(first: 1, page: 3, orderBy: [{ column: ID, order: ASC }]) { paginatorInfo { currentPage hasMorePages firstItem } data { id } } }`).ok().
		equal("data.users", `{"paginatorInfo":{"currentPage":3,"hasMorePages":false,"firstItem":3},"data":[{"id":"3"}]}`)
}

func TestPaginateLimitsSimpleAndConnection(t *testing.T) {
	e := newEnv(t)
	e.run(`{ users(first: 51) { data { id } } }`).
		errorMessage("Maximum number of 50 requested items exceeded, got 51. Fetch smaller chunks.")
	e.run(`{ users(first: -1) { data { id } } }`).
		errorMessage("Requested pagination amount must be non-negative, got -1.")

	e.run(`{ usersSimple(first: 2, page: 2) { paginatorInfo { count currentPage firstItem lastItem perPage hasMorePages } data { id } } }`).ok().
		equal("data.usersSimple.paginatorInfo", `{"count":1,"currentPage":2,"firstItem":3,"lastItem":3,"perPage":2,"hasMorePages":false}`)
	e.run(`{ usersSimple(first: 2) { paginatorInfo { hasMorePages } } }`).ok().
		equal("data.usersSimple.paginatorInfo.hasMorePages", `true`)

	e.run(`{ usersConnection(first: 2) { pageInfo { hasNextPage hasPreviousPage startCursor endCursor total count currentPage lastPage } edges { cursor node { id } } } }`).ok().
		equal("data.usersConnection.pageInfo", `{"hasNextPage":true,"hasPreviousPage":false,"startCursor":"MQ==","endCursor":"Mg==","total":3,"count":2,"currentPage":1,"lastPage":2}`).
		equal("data.usersConnection.edges.1.cursor", `"Mg=="`)
	e.run(`{ usersConnection(first: 2, after: "Mg==") { pageInfo { hasNextPage currentPage hasPreviousPage } edges { node { id } } } }`).ok().
		equal("data.usersConnection.pageInfo", `{"hasNextPage":false,"currentPage":2,"hasPreviousPage":true}`).
		equal("data.usersConnection.edges", `[{"node":{"id":"3"}}]`)
}

func TestPaginateRequiresFirstWithoutDefault(t *testing.T) {
	e := newEnv(t)
	r := e.run(`{ usersSimple { data { id } } }`)
	if r.get("errors") == nil {
		t.Fatalf("first should be required: %s", r.raw)
	}
	e = newEnv(t, func(c *configT) { c.PaginationDefaultCount = 2 })
	e.run(`{ usersSimple { paginatorInfo { perPage } } }`).ok().equal("data.usersSimple.paginatorInfo.perPage", `2`)
}

func TestAllWithInNeqNotInAndFieldOrderBy(t *testing.T) {
	e := newEnv(t)
	e.run(`{ allUsers(ids: [1, 2, 3], notName: "Admin") { id } }`).ok().idsEqual("data.allUsers", "2,1")
	e.run(`{ allUsers(except: [2]) { id } }`).ok().idsEqual("data.allUsers", "3,1")
	e.run(`{ allUsers(ids: []) { id } }`).ok().idsEqual("data.allUsers", "")
}

func TestFirstWithEnumValuesAndDeprecatedRename(t *testing.T) {
	e := newEnv(t)
	e.run(`{ firstPost(status: DRAFT) { id status published legacy } }`).ok().
		equal("data.firstPost", `{"id":"2","status":"DRAFT","published":false,"legacy":"Laravel news"}`)
	e.run(`{ firstPost(status: PUBLISHED) { id status published } }`).ok().
		equal("data.firstPost", `{"id":"1","status":"PUBLISHED","published":true}`)
}

func TestWhereBetweenWhereKeyLimitAndDateClause(t *testing.T) {
	e := newEnv(t)
	e.run(`{ postsBetween(votes: { from: 5, to: 10 }) { id } }`).ok().idsEqual("data.postsBetween", "1,2")
	e.run(`{ postsByKey(ids: [4, 1, 3], first: 2) { id } }`).ok().idsEqual("data.postsByKey", "1,3")
	e.run(`{ postsSince(year: 2026) { id } }`).ok().idsEqual("data.postsSince", "3,4")
	e.run(`{ postsAbove(votes: 5) { id } }`).ok().idsEqual("data.postsAbove", "1,3")
	e.run(`{ postsAbove(votes: null) { id } }`).ok().idsEqual("data.postsAbove", "1,2,3,4")
}

func TestScopesBuildersAndSpread(t *testing.T) {
	e := newEnv(t)
	e.run(`{ publishedPosts { id } }`).ok().idsEqual("data.publishedPosts", "1,3")
	e.run(`{ builtPosts(minVotes: 10) { id } }`).ok().idsEqual("data.builtPosts", "1,3")
	e.run(`{ filteredPosts(filter: { status: DRAFT }) { id } }`).ok().idsEqual("data.filteredPosts", "2,4")
	e.run(`{ filteredPosts(filter: { status: PUBLISHED, minVotes: 15 }) { id } }`).ok().idsEqual("data.filteredPosts", "3")
}

func TestTrimCountAndFieldLevelEq(t *testing.T) {
	e := newEnv(t)
	e.run(`{ trimmed(title: "  Laravel news  ") { id } }`).ok().equal("data.trimmed.id", `"2"`)
	e.run(`{ postCount draftCount }`).ok().equal("data", `{"postCount":4,"draftCount":2}`)
}

func TestTrimStringsByDefaultAndOptOut(t *testing.T) {
	e := newEnv(t)
	e.run(`{ user(email: "  admin@example.com ") { id } }`).ok().equal("data.user.id", `"3"`)
	e = newEnv(t, func(c *configT) { c.DisableTrimStrings = true })
	e.run(`{ user(email: " admin@example.com") { id } }`).validationKeys("email")
}

func TestCustomResolversAndScalars(t *testing.T) {
	e := newEnv(t)
	e.run(`{ hello(name: "Lighthouse") }`).ok().equal("data.hello", `"Hello, Lighthouse!"`)
	e.run(`{ userByEmail(email: "admin@example.com") { id } }`).ok().equal("data.userByEmail.id", `"3"`)
	e.run(`{ userByEmail(email: "nope") { id } }`).
		errorMessage(`Expected value of type "Email", found "nope"; not an email address`)
}
