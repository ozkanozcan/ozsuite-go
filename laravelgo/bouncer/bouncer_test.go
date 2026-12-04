package bouncer_test

import (
	"slices"
	"testing"

	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/db"
	"go.laravel.com/db/sqlite"
	"go.laravel.com/laraveltest"

	"github.com/ozkanozcan/ozsuite-go/laravelgo/bouncer"
)

func options(configure ...func(*bouncer.Config)) laravel.Options {
	return laravel.Options{
		Drivers:  []db.Driver{sqlite.Driver},
		Packages: []laravel.Package{bouncer.New(configure...)},
		Env:      config.NewEnv(map[string]string{"DATABASE_URL": "sqlite::memory:"}),
	}
}

func newApp(t *testing.T, configure ...func(*bouncer.Config)) *laraveltest.Client {
	t.Helper()
	return laraveltest.New(t, options(configure...), laraveltest.RefreshDatabase)
}

func user(id int64) bouncer.Entity { return bouncer.NewEntity("users", id) }
func post(id int64) bouncer.Entity { return bouncer.NewEntity("posts", id) }

var posts = bouncer.Class("posts")

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func check(t *testing.T, got bool, want bool, what string) {
	t.Helper()
	if got != want {
		t.Errorf("%s: got %v, want %v", what, got, want)
	}
}

func TestAbilitiesRolesAndForbids(t *testing.T) {
	client := newApp(t)
	ctx := client.Context()
	b := bouncer.From(ctx)
	alice, bob := user(1), user(2)

	ok, err := b.Can(ctx, alice, "edit-site")
	must(t, err)
	check(t, ok, false, "before")
	must(t, b.Allow(alice).To(ctx, "edit-site"))
	ok, _ = b.Can(ctx, alice, "edit-site")
	check(t, ok, true, "after allow")

	must(t, b.Allow("editor").ToOn(ctx, []any{"edit", "delete"}, posts))
	must(t, b.Assign("editor").To(ctx, bob))
	ok, _ = b.Can(ctx, bob, "edit", post(3))
	check(t, ok, true, "role ability")
	is, _ := b.Is(bob).A(ctx, "editor")
	check(t, is, true, "has role")

	must(t, b.Forbid(bob).ToOn(ctx, []any{"delete"}, posts))
	ok, _ = b.Can(ctx, bob, "delete", post(3))
	check(t, ok, false, "forbidden")
	must(t, b.Unforbid(bob).ToOn(ctx, []any{"delete"}, posts))
	ok, _ = b.Can(ctx, bob, "delete", post(3))
	check(t, ok, true, "unforbidden")

	must(t, b.Retract("editor").From(ctx, bob))
	ok, _ = b.Can(ctx, bob, "edit", post(3))
	check(t, ok, false, "retracted")
}

func TestModelAbilitiesEverythingAndEveryone(t *testing.T) {
	client := newApp(t)
	ctx := client.Context()
	b := bouncer.From(ctx)
	alice := user(1)

	must(t, b.Allow(alice).ToOn(ctx, []any{"view"}, post(5)))
	for _, tc := range []struct {
		target bouncer.Entity
		want   bool
	}{{post(5), true}, {post(6), false}, {posts, false}} {
		ok, _ := b.Can(ctx, alice, "view", tc.target)
		check(t, ok, tc.want, "view")
	}
	must(t, b.Allow(bouncer.Everyone).To(ctx, "see-landing"))
	ok, _ := b.Can(ctx, user(77), "see-landing")
	check(t, ok, true, "everyone")
	must(t, b.Allow(alice).Everything(ctx))
	ok, _ = b.Can(ctx, alice, "whatever", bouncer.Any())
	check(t, ok, true, "everything")

	abilities, _ := b.Abilities(ctx)
	var titles []string
	for _, a := range abilities {
		titles = append(titles, a.Title)
	}
	if !slices.Contains(titles, "View posts #5") || !slices.Contains(titles, "All abilities") {
		t.Errorf("titles %v", titles)
	}
}

func TestOwnership(t *testing.T) {
	client := newApp(t)
	ctx := client.Context()
	b := bouncer.From(ctx)
	alice := user(1)

	must(t, b.Allow(alice).ToOwn(posts).To(ctx, "edit"))
	ok, _ := b.Can(ctx, alice, "edit", post(1).With("user_id", 1))
	check(t, ok, true, "owned")
	ok, _ = b.Can(ctx, alice, "edit", post(2).With("user_id", 2))
	check(t, ok, false, "not owned")
}

func TestScopes(t *testing.T) {
	client := newApp(t)
	ctx := client.Context()
	root := bouncer.From(ctx)
	one, two := root.ScopedTo(1), root.ScopedTo(2)
	alice := user(1)

	must(t, one.Assign("admin").To(ctx, alice))
	must(t, one.Allow("admin").To(ctx, "manage"))
	ok, _ := one.Can(ctx, alice, "manage")
	check(t, ok, true, "tenant one")
	ok, _ = two.Can(ctx, alice, "manage")
	check(t, ok, false, "tenant two")

	// The same role name can exist once per tenant.
	must(t, two.Assign("admin").To(ctx, alice))
	for scope, want := range map[*bouncer.Bouncer]int{root: 0, one: 1, two: 1} {
		roles, _ := scope.Roles(ctx)
		if len(roles) != want {
			t.Errorf("roles in scope: %d, want %d", len(roles), want)
		}
	}
}

func TestSyncWhereIsAndConstraints(t *testing.T) {
	client := newApp(t)
	ctx := client.Context()
	b := bouncer.From(ctx)
	alice := user(1)

	must(t, b.Assign("a", "b").To(ctx, alice))
	must(t, b.Assign("a").To(ctx, user(2)))
	must(t, b.Sync(alice).Roles(ctx, "b"))
	names, _ := b.RolesOf(ctx, alice)
	if !slices.Equal(names, []string{"b"}) {
		t.Fatalf("roles %v", names)
	}
	ids, _ := b.WhereIs(ctx, "users", "a")
	if !slices.Equal(ids, []int64{2}) {
		t.Errorf("where is %v", ids)
	}

	must(t, b.Sync(alice).Abilities(ctx, "one", "two"))
	must(t, b.Sync(alice).Abilities(ctx, "two", "three"))
	got, _ := b.AbilitiesOf(ctx, alice)
	var gotNames []string
	for _, a := range got {
		gotNames = append(gotNames, a.Name)
	}
	slices.Sort(gotNames)
	if !slices.Equal(gotNames, []string{"three", "two"}) {
		t.Errorf("abilities %v", gotNames)
	}

	c, err := bouncerWhere()
	must(t, err)
	ab, err := b.CreateAbility(ctx, "edit", &posts, bouncer.AbilityAttributes{Title: "Edit active posts"}.WithConstraints(c))
	must(t, err)
	all, _ := b.Abilities(ctx)
	var stored bouncer.Ability
	for _, a := range all {
		if a.ID == ab.ID {
			stored = a
		}
	}
	if stored.Title != "Edit active posts" || !stored.HasConstraints() {
		t.Errorf("stored ability %+v", stored)
	}
}

func TestCacheFollowsChanges(t *testing.T) {
	client := newApp(t)
	ctx := client.Context()
	b := bouncer.From(ctx)
	alice := user(1)
	if !b.UsesCache() {
		t.Fatal("the cache is on by default")
	}
	ok, _ := b.Can(ctx, alice, "x")
	check(t, ok, false, "cold")
	must(t, b.Allow(alice).To(ctx, "x"))
	ok, _ = b.Can(ctx, alice, "x")
	check(t, ok, true, "after allow")
	must(t, b.Disallow(alice).To(ctx, "x"))
	ok, _ = b.Can(ctx, alice, "x")
	check(t, ok, false, "after disallow")
}

func TestPrefixAndConfigure(t *testing.T) {
	client := newApp(t, func(cfg *bouncer.Config) {
		cfg.Tables = bouncer.Tables{Abilities: "acl_abilities", Roles: "acl_roles", AssignedRoles: "acl_assigned", Permissions: "acl_permissions"}
		cfg.Cache = false
	})
	ctx := client.Context()
	b := bouncer.From(ctx)
	if b.UsesCache() {
		t.Error("cache must be off")
	}
	must(t, b.Allow(user(1)).To(ctx, "x"))
	ok, _ := b.Can(ctx, user(1), "x")
	check(t, ok, true, "custom tables")
	n, err := db.SelectOne[int64](ctx, "select count(*) from acl_permissions")
	must(t, err)
	if n != 1 {
		t.Errorf("rows in acl_permissions: %d", n)
	}
}

func TestInvalidTableNameFailsToStart(t *testing.T) {
	if _, err := bouncer.NewSQLStore(bouncer.Tables{Abilities: "a;drop", Roles: "r", AssignedRoles: "ar", Permissions: "p"}); err == nil {
		t.Fatal("expected an error for an unsafe table name")
	}
}

func TestCleanCommand(t *testing.T) {
	client := newApp(t, func(cfg *bouncer.Config) { cfg.EntityTables = map[string]string{"posts": "blog_posts"} })
	ctx := client.Context()
	b := bouncer.From(ctx)

	_, err := db.Exec(ctx, "create table blog_posts (id integer primary key)")
	must(t, err)
	_, err = db.Exec(ctx, "insert into blog_posts (id) values (1)")
	must(t, err)
	alice := user(1)
	must(t, b.Allow(alice).ToOn(ctx, []any{"edit"}, post(1)))
	must(t, b.Allow(alice).ToOn(ctx, []any{"edit"}, post(2)))
	must(t, b.Allow(alice).To(ctx, "kept"))
	_, err = b.CreateAbility(ctx, "unused", nil, bouncer.AbilityAttributes{})
	must(t, err)

	client.Command("bouncer:clean").AssertSuccessful().
		AssertErrorOutputContains("Deleted 1 unassigned abilities.").
		AssertErrorOutputContains("Deleted 1 orphaned abilities.")
	all, _ := b.Abilities(ctx)
	if len(all) != 2 {
		t.Errorf("abilities left: %d", len(all))
	}
	client.Command("bouncer:clean --unassigned").AssertSuccessful().AssertErrorOutputContains("No unassigned abilities.")
}

func bouncerWhere() (bouncer.Constraint, error) { return bouncer.Where("active", "=", true) }
