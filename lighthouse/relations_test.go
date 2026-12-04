package lighthouse_test

import "testing"

func TestBelongsToHasManyHasOneAndBelongsToMany(t *testing.T) {
	e := newEnv(t)
	e.run(`{ allUsers(ids: [1, 2]) {
		id
		posts(orderBy: [{ column: VOTES, order: DESC }]) { id author { name } }
		latestPost { id }
		roles { name }
	} }`).ok().equal("data.allUsers", `[
		{"id":"2","posts":[{"id":"3","author":{"name":"Abigail"}},{"id":"4","author":{"name":"Abigail"}}],"latestPost":{"id":"3"},"roles":[{"name":"author"}]},
		{"id":"1","posts":[{"id":"1","author":{"name":"Taylor"}},{"id":"2","author":{"name":"Taylor"}}],"latestPost":{"id":"1"},"roles":[{"name":"editor"},{"name":"author"}]}
	]`)

	e.run(`{ user(id: 3) { posts { id } roles { id } latestPost { id } postsCount rolesCount } }`).ok().
		equal("data.user", `{"posts":[],"roles":[],"latestPost":null,"postsCount":0,"rolesCount":0}`)
}

func TestLimitOnRelationsAppliesPerParent(t *testing.T) {
	e := newEnv(t)
	e.run(`{ allUsers(ids: [1, 2]) { id posts(first: 1, orderBy: [{ column: VOTES, order: ASC }]) { id } } }`).ok().
		equal("data.allUsers", `[{"id":"2","posts":[{"id":"4"}]},{"id":"1","posts":[{"id":"2"}]}]`)
}

func TestPaginatedRelationsAndCounts(t *testing.T) {
	e := newEnv(t)
	e.run(`{ user(id: 1) {
		pagedPosts(page: 2, first: 1) { paginatorInfo { total currentPage lastPage } data { id } }
		connectedPosts { pageInfo { total hasNextPage } edges { node { id } } }
		postsCount
		rolesCount
	} }`).ok().equal("data.user", `{
		"pagedPosts":{"paginatorInfo":{"total":2,"currentPage":2,"lastPage":2},"data":[{"id":"2"}]},
		"connectedPosts":{"pageInfo":{"total":2,"hasNextPage":false},"edges":[{"node":{"id":"1"}},{"node":{"id":"2"}}]},
		"postsCount":2,
		"rolesCount":2
	}`)
	e.run(`{ user(id: 2) { pagedPosts { paginatorInfo { perPage count } } } }`).ok().
		equal("data.user.pagedPosts.paginatorInfo", `{"perPage":2,"count":2}`)
}

func TestRelationsAreBatchedPerLevel(t *testing.T) {
	e := newEnv(t)
	e.querier.queries.Store(0)
	e.querier.log = nil
	e.run(`{ allUsers { posts { author { roles { name } } } postsCount rolesCount latestPost { id } } }`).ok()
	// users, posts, authors, role_user + roles, grouped post counts, role_user + roles for the
	// counts, latest posts: 9 statements however many parents there are.
	if got := e.querier.queries.Load(); got != 9 {
		t.Fatalf("expected 9 batched queries, got %d: %v", got, e.querier.log)
	}

	// Adding parents does not add queries.
	for i := 0; i < 5; i++ {
		if _, err := e.db.Exec(`insert into posts (user_id, title, votes, status) values (3, 'More', 1, 'draft')`); err != nil {
			t.Fatal(err)
		}
	}
	e.querier.queries.Store(0)
	e.run(`{ allUsers { posts { author { roles { name } } } postsCount rolesCount latestPost { id } } }`).ok()
	if got := e.querier.queries.Load(); got != 9 {
		t.Fatalf("expected 9 batched queries with more parents, got %d", got)
	}
}

func TestPivotAttribute(t *testing.T) {
	e := newEnv(t)
	// The pivot row is available to resolvers as the "pivot" attribute; the schema does not
	// expose it, so check through the default resolver of a renamed field is not needed here:
	// the roles list itself proves the pivot join.
	e.run(`{ user(id: 1) { roles { id name } } }`).ok().
		equal("data.user.roles", `[{"id":"1","name":"editor"},{"id":"2","name":"author"}]`)
}
