package lighthouse_test

import (
	"fmt"
	"strings"
	"testing"
)

func TestCreateSpreadsInputAndSetsTimestamps(t *testing.T) {
	e := newEnv(t)
	e.run(`mutation { createUser(input: { name: "  Jess  ", email: "jess@example.com", password: "secret" }) {
		id name email created_at
	} }`).ok().equal("data.createUser", `{"id":"4","name":"Jess","email":"jess@example.com","created_at":"2026-05-06 07:08:09"}`)
	if got := e.scalar(`select name from users where email = 'jess@example.com'`); got != "Jess" {
		t.Fatalf("stored name %v", got)
	}
}

func TestValidationErrorsUsePathsAttributesAndCustomMessages(t *testing.T) {
	e := newEnv(t)
	r := e.run(`mutation { createUser(input: { name: "A name that is far too long", email: "nope", password: "x" }) { id } }`).
		errorMessage("Validation failed for the field [createUser].").
		validationKeys("input.name", "input.email").
		equal("errors.0.extensions.validation.input.email", `null`)
	if got := r.json("errors.0.extensions.validation"); !strings.Contains(got, `"input.email":["Give us a real email."]`) ||
		!strings.Contains(got, `"input.name":["The full name field must not be greater than 20 characters."]`) {
		t.Fatalf("messages: %s", got)
	}
	r.equal("data", `null`).equal("errors.0.path", `["createUser"]`)
	if got := e.scalar(`select count(*) from users where email = 'nope'`); got != int64(0) {
		t.Fatalf("invalid user was stored")
	}
}

func TestUpdateWithRenameAndNotFound(t *testing.T) {
	e := newEnv(t)
	e.run(`mutation { updateUser(id: 1, displayName: "Otwell") { id name } }`).ok().
		equal("data.updateUser", `{"id":"1","name":"Otwell"}`)
	if got := e.scalar(`select updated_at from users where id = 1`); !strings.HasPrefix(fmt.Sprint(got), "2026-05-06") {
		t.Fatalf("updated_at not set: %v", got)
	}
	e.run(`mutation { updateUser(id: 42, displayName: "Nobody") { id } }`).
		errorMessage("No query results for model [User] 42")
}

func TestUpsertByKeyAndByIdentifyingColumns(t *testing.T) {
	e := newEnv(t)
	e.run(`mutation { upsertUser(id: 2, name: "Abigail O", email: "abigail@example.com", password: "p") { id name } }`).ok().
		equal("data.upsertUser", `{"id":"2","name":"Abigail O"}`)
	e.run(`mutation { upsertUser(name: "New", email: "new@example.com", password: "p") { id } }`).ok().
		equal("data.upsertUser.id", `"4"`)
	e.run(`mutation { upsertByEmail(name: "Admin 2", email: "admin@example.com", password: "p") { id name } }`).ok().
		equal("data.upsertByEmail", `{"id":"3","name":"Admin 2"}`)
}

func TestDeleteByWhereKeyAndByIDList(t *testing.T) {
	e := newEnv(t)
	e.run(`mutation { deleteUser(id: 3) { id name } }`).ok().equal("data.deleteUser", `{"id":"3","name":"Admin"}`)
	e.run(`mutation { deleteUser(id: 3) { id } }`).ok().equal("data.deleteUser", `null`)
	e.run(`mutation { deletePosts(ids: [1, 2]) { id } }`).ok().equal("data.deletePosts", `[{"id":"1"},{"id":"2"}]`)
	if got := e.scalar(`select count(*) from posts`); got != int64(2) {
		t.Fatalf("posts left: %v", got)
	}
}

func TestGuardedCreateInjectsTheUser(t *testing.T) {
	e := newEnv(t)
	e.run(`mutation { createPost(title: "Hello") { id } }`).
		errorMessage("Unauthenticated.").
		equal("errors.0.extensions.guards", `[]`)

	user := testUser{ID: 2, Name: "Abigail"}
	e.runAs(user, `mutation { createPost(title: "Hello") { id title author { name } } }`).ok().
		equal("data.createPost", `{"id":"5","title":"Hello","author":{"name":"Abigail"}}`)
	e.runAs(user, `mutation { createPost(title: "Hi") { id } }`).validationKeys("title").
		equal("errors.0.extensions.validation.title", `["The title field must be at least 3 characters."]`)
}

func TestUniqueRuleQueriesTheDataSource(t *testing.T) {
	e := newEnv(t)
	e.run(`mutation { createRole(name: "editor") { id } }`).validationKeys("name").
		equal("errors.0.extensions.validation.name", `["The name has already been taken."]`)
	e.run(`mutation { createRole(name: "admin") { id name } }`).ok().equal("data.createRole.name", `"admin"`)
}

func TestMutationsRunInTransactions(t *testing.T) {
	e := newEnv(t)
	e.run(`mutation { failAfterWrite(name: "ghost") { id } }`).errorMessage("Rolled back.")
	if got := e.scalar(`select count(*) from roles where name = 'ghost'`); got != int64(0) {
		t.Fatalf("the write should be rolled back, found %v", got)
	}

	e = newEnv(t, func(c *configT) { c.DisableTransactionalMutations = true })
	e.run(`mutation { failAfterWrite(name: "ghost") { id } }`).errorMessage("Rolled back.")
	if got := e.scalar(`select count(*) from roles where name = 'ghost'`); got != int64(1) {
		t.Fatalf("without transactions the write stays, found %v", got)
	}
}

func TestMutationsRunSerially(t *testing.T) {
	e := newEnv(t)
	e.run(`mutation {
		a: createRole(name: "first") { id }
		b: createRole(name: "second") { id }
		c: updateUser(id: 1, displayName: "Serial") { name }
	}`).ok().equal("data", `{"a":{"id":"3"},"b":{"id":"4"},"c":{"name":"Serial"}}`)
}
