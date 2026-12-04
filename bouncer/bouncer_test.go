package bouncer_test

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/ozkanozcan/ozsuite-go/bouncer"
)

var ctx = context.Background()

func newBouncer() *bouncer.Bouncer { return bouncer.New(bouncer.NewMemoryStore()) }

func cached() *bouncer.Bouncer { return newBouncer().WithCache(bouncer.NewMemoryCache()) }

func user(id int64) bouncer.Entity { return bouncer.NewEntity("users", id) }
func post(id int64) bouncer.Entity { return bouncer.NewEntity("posts", id) }

var posts = bouncer.Class("posts")

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func can(t *testing.T, b *bouncer.Bouncer, who bouncer.Entity, ability string, args ...bouncer.Entity) bool {
	t.Helper()
	ok, err := b.Can(ctx, who, ability, args...)
	must(t, err)
	return ok
}

func expect(t *testing.T, got, want bool, what string) {
	t.Helper()
	if got != want {
		t.Errorf("%s: got %v, want %v", what, got, want)
	}
}

func TestSimpleAbility(t *testing.T) {
	b, alice := newBouncer(), user(1)
	expect(t, can(t, b, alice, "edit-site"), false, "before")
	must(t, b.Allow(alice).To(ctx, "edit-site"))
	expect(t, can(t, b, alice, "edit-site"), true, "after allow")
	expect(t, can(t, b, user(2), "edit-site"), false, "other user")
	must(t, b.Disallow(alice).To(ctx, "edit-site"))
	expect(t, can(t, b, alice, "edit-site"), false, "after disallow")
}

func TestAllowingTwiceCreatesOnePermission(t *testing.T) {
	b, alice := newBouncer(), user(1)
	must(t, b.Allow(alice).To(ctx, "a"))
	must(t, b.Allow(alice).To(ctx, "a", "b"))
	got, _ := b.AbilitiesOf(ctx, alice)
	all, _ := b.Abilities(ctx)
	if len(got) != 2 || len(all) != 2 {
		t.Fatalf("got %d and %d abilities", len(got), len(all))
	}
}

func TestModelAbilities(t *testing.T) {
	b, alice := newBouncer(), user(1)
	must(t, b.Allow(alice).ToOn(ctx, []any{"edit"}, posts))
	expect(t, can(t, b, alice, "edit", posts), true, "class")
	expect(t, can(t, b, alice, "edit", post(5)), true, "record")
	expect(t, can(t, b, alice, "delete", post(5)), false, "other action")
	expect(t, can(t, b, alice, "edit", bouncer.NewEntity("comments", 5)), false, "other kind")
	expect(t, can(t, b, alice, "edit"), false, "no model")

	must(t, b.Allow(alice).ToOn(ctx, []any{"view"}, post(9)))
	expect(t, can(t, b, alice, "view", post(9)), true, "one record")
	expect(t, can(t, b, alice, "view", post(8)), false, "other record")
	expect(t, can(t, b, alice, "view", posts), false, "class of one-record ability")
}

func TestManageAndEverything(t *testing.T) {
	b, alice := newBouncer(), user(1)
	must(t, b.Allow(alice).ToManage(ctx, posts))
	expect(t, can(t, b, alice, "anything", post(1)), true, "manage")
	expect(t, can(t, b, alice, "anything", bouncer.NewEntity("comments", 1)), false, "manage other kind")
	expect(t, can(t, b, alice, "anything"), false, "manage simple")

	must(t, b.Allow(alice).Everything(ctx))
	expect(t, can(t, b, alice, "anything"), true, "everything simple")
	expect(t, can(t, b, alice, "anything", bouncer.Any()), true, "everything any")
	expect(t, can(t, b, alice, "anything", bouncer.Class("comments")), true, "everything class")
}

func TestForbidWins(t *testing.T) {
	b, alice := newBouncer(), user(1)
	must(t, b.Allow(alice).Everything(ctx))
	must(t, b.Forbid(alice).ToOn(ctx, []any{"delete"}, posts))
	expect(t, can(t, b, alice, "edit", post(1)), true, "edit")
	expect(t, can(t, b, alice, "delete", post(1)), false, "delete")
	must(t, b.Unforbid(alice).ToOn(ctx, []any{"delete"}, posts))
	expect(t, can(t, b, alice, "delete", post(1)), true, "after unforbid")
}

func TestRolesCarryAbilities(t *testing.T) {
	b, alice, bob := newBouncer(), user(1), user(2)
	must(t, b.Allow("admin").To(ctx, "ban-users"))
	must(t, b.Assign("admin").To(ctx, alice))
	expect(t, can(t, b, alice, "ban-users"), true, "member")
	expect(t, can(t, b, bob, "ban-users"), false, "non member")
	must(t, b.Retract("admin").From(ctx, alice))
	expect(t, can(t, b, alice, "ban-users"), false, "retracted")

	must(t, b.Assign("banned").To(ctx, alice))
	must(t, b.Forbid("banned").To(ctx, "comment"))
	must(t, b.Allow(alice).To(ctx, "comment"))
	expect(t, can(t, b, alice, "comment"), false, "forbidden role ability")
}

func TestRoleChecks(t *testing.T) {
	b, alice := newBouncer(), user(1)
	must(t, b.Assign("admin", "editor").To(ctx, alice))
	is := b.Is(alice)
	for _, tc := range []struct {
		name string
		got  func() (bool, error)
		want bool
	}{
		{"a", func() (bool, error) { return is.A(ctx, "admin") }, true},
		{"any", func() (bool, error) { return is.A(ctx, "admin", "nobody") }, true},
		{"all", func() (bool, error) { return is.All(ctx, "admin", "editor") }, true},
		{"all missing", func() (bool, error) { return is.All(ctx, "admin", "nobody") }, false},
		{"not", func() (bool, error) { return is.NotA(ctx, "nobody") }, true},
		{"not has", func() (bool, error) { return is.NotA(ctx, "admin") }, false},
	} {
		got, err := tc.got()
		must(t, err)
		expect(t, got, tc.want, tc.name)
	}
	names, _ := b.RolesOf(ctx, alice)
	slices.Sort(names)
	if !slices.Equal(names, []string{"admin", "editor"}) {
		t.Fatalf("roles %v", names)
	}
}

func TestEveryone(t *testing.T) {
	b := newBouncer()
	must(t, b.Allow(bouncer.Everyone).To(ctx, "see"))
	expect(t, can(t, b, user(7), "see"), true, "everyone")
	must(t, b.Forbid(bouncer.Everyone).To(ctx, "see"))
	expect(t, can(t, b, user(7), "see"), false, "forbidden for everyone")
	must(t, b.Unforbid(bouncer.Everyone).To(ctx, "see"))
	must(t, b.Disallow(bouncer.Everyone).To(ctx, "see"))
	expect(t, can(t, b, user(7), "see"), false, "removed")
}

func TestOwnership(t *testing.T) {
	b, alice := newBouncer(), user(1)
	must(t, b.Allow(alice).ToOwn(posts).To(ctx, "edit"))
	expect(t, can(t, b, alice, "edit", post(1).With("user_id", 1)), true, "owned")
	expect(t, can(t, b, alice, "edit", post(2).With("user_id", 2)), false, "someone else's")
	expect(t, can(t, b, alice, "edit", post(3)), false, "no attribute")

	b.OwnedVia("articles", bouncer.OwnerRule{Attribute: "author_id"})
	b.OwnedVia("comments", bouncer.OwnerRule{Func: func(m, a bouncer.Entity) bool { return m.Attrs["by"] == "alice" && a.ID == 1 }})
	must(t, b.Allow(alice).ToOwnEverything(ctx))
	expect(t, can(t, b, alice, "edit", bouncer.NewEntity("articles", 1).With("author_id", 1)), true, "custom attribute")
	expect(t, can(t, b, alice, "edit", bouncer.NewEntity("comments", 1).With("by", "alice")), true, "callback")
}

func TestSync(t *testing.T) {
	b, alice := newBouncer(), user(1)
	must(t, b.Assign("a", "b").To(ctx, alice))
	must(t, b.Allow("c").To(ctx, "x"))
	must(t, b.Sync(alice).Roles(ctx, "b", "c"))
	names, _ := b.RolesOf(ctx, alice)
	slices.Sort(names)
	if !slices.Equal(names, []string{"b", "c"}) {
		t.Fatalf("roles %v", names)
	}
	must(t, b.Sync(alice).Abilities(ctx, "one", "two"))
	must(t, b.Sync(alice).Abilities(ctx, "two", "three"))
	abs, _ := b.AbilitiesOf(ctx, alice)
	var got []string
	for _, a := range abs {
		got = append(got, a.Name)
	}
	slices.Sort(got)
	if !slices.Equal(got, []string{"three", "two", "x"}) {
		t.Fatalf("abilities %v", got)
	}
	must(t, b.Sync(alice).ForbiddenAbilities(ctx, "three"))
	expect(t, can(t, b, alice, "three"), false, "forbidden by sync")
}

func TestTitles(t *testing.T) {
	b := newBouncer()
	mk := func(name string, target *bouncer.Entity, attrs bouncer.AbilityAttributes) string {
		a, err := b.CreateAbility(ctx, name, target, attrs)
		must(t, err)
		return a.Title
	}
	cls, cat, one, anyE := bouncer.Class("Post"), bouncer.Class("Category"), bouncer.NewEntity("Post", 4), bouncer.Any()
	for _, tc := range []struct{ got, want string }{
		{mk("ban-users", nil, bouncer.AbilityAttributes{}), "Ban users"},
		{mk("*", &anyE, bouncer.AbilityAttributes{}), "All abilities"},
		{mk("edit", &cls, bouncer.AbilityAttributes{}), "Edit posts"},
		{mk("*", &cat, bouncer.AbilityAttributes{}), "Manage categories"},
		{mk("edit", &one, bouncer.AbilityAttributes{}), "Edit post #4"},
		{mk("edit", &anyE, bouncer.AbilityAttributes{OnlyOwned: true}), "Edit everything owned"},
		{mk("x", nil, bouncer.AbilityAttributes{Title: "Custom"}), "Custom"},
	} {
		if tc.got != tc.want {
			t.Errorf("title %q, want %q", tc.got, tc.want)
		}
	}
	r, _ := b.CreateRole(ctx, "super-admin", "")
	if r.Title != "Super admin" {
		t.Errorf("role title %q", r.Title)
	}
	if bouncer.Pluralize("Person") != "People" || bouncer.Pluralize("Box") != "Boxes" {
		t.Error("pluralize")
	}
}

func TestScopes(t *testing.T) {
	root := newBouncer()
	one, two := root.ScopedTo(1), root.ScopedTo(2)
	alice := user(1)
	must(t, one.Assign("admin").To(ctx, alice))
	must(t, one.Allow("admin").To(ctx, "manage"))
	expect(t, can(t, one, alice, "manage"), true, "tenant one")
	expect(t, can(t, two, alice, "manage"), false, "tenant two")
	expect(t, can(t, root, alice, "manage"), false, "root")
	must(t, root.Allow(alice).To(ctx, "global"))
	expect(t, can(t, one, alice, "global"), true, "global in one")
	expect(t, can(t, two, alice, "global"), true, "global in two")
}

func TestOnlyRelationsScope(t *testing.T) {
	rel := bouncer.Scope{}.OnlyRelations(true)
	root := newBouncer().WithScope(rel)
	one, two := root.WithScope(rel.To(1)), root.WithScope(rel.To(2))
	alice := user(1)
	must(t, one.Assign("admin").To(ctx, alice))
	must(t, one.Allow("admin").To(ctx, "manage"))
	expect(t, can(t, one, alice, "manage"), true, "one")
	expect(t, can(t, two, alice, "manage"), false, "two")
	roles, _ := root.Roles(ctx)
	if len(roles) != 1 {
		t.Fatalf("shared roles: %d", len(roles))
	}
}

func TestCacheAutoRefresh(t *testing.T) {
	b, alice := cached(), user(1)
	expect(t, can(t, b, alice, "x"), false, "cold")
	must(t, b.Allow(alice).To(ctx, "x"))
	expect(t, can(t, b, alice, "x"), true, "after allow")
	must(t, b.Assign("r").To(ctx, alice))
	ok, _ := b.Is(alice).A(ctx, "r")
	expect(t, ok, true, "role")
	must(t, b.Retract("r").From(ctx, alice))
	ok, _ = b.Is(alice).NotA(ctx, "r")
	expect(t, ok, true, "role retracted")
}

func TestStaleWithoutAutoRefresh(t *testing.T) {
	b, alice := cached(), user(1)
	b.SetAutoRefresh(false)
	expect(t, can(t, b, alice, "x"), false, "cold")
	must(t, b.Allow(alice).To(ctx, "x"))
	expect(t, can(t, b, alice, "x"), false, "stale")
	must(t, b.RefreshFor(ctx, alice))
	expect(t, can(t, b, alice, "x"), true, "refreshed for")
	must(t, b.Disallow(alice).To(ctx, "x"))
	expect(t, can(t, b, alice, "x"), true, "stale again")
	must(t, b.Refresh(ctx))
	expect(t, can(t, b, alice, "x"), false, "refreshed all")
}

func TestGate(t *testing.T) {
	b := newBouncer()
	b.Define("only-one", func(a bouncer.Entity, _ []bouncer.Entity) bool { return a.ID == 1 })
	expect(t, can(t, b, user(1), "only-one"), true, "defined")
	expect(t, can(t, b, user(2), "only-one"), false, "defined deny")
	must(t, b.Allow(user(2)).To(ctx, "only-one"))
	expect(t, can(t, b, user(2), "only-one"), false, "defined wins in after slot")
	b.RunBeforePolicies(true)
	expect(t, can(t, b, user(2), "only-one"), true, "clipboard first")
	b.RunBeforePolicies(false)
	b.Before(func(a bouncer.Entity, _ string, _ []bouncer.Entity) bouncer.Decision {
		if a.ID == 99 {
			return bouncer.Allow
		}
		return bouncer.Undecided
	})
	expect(t, can(t, b, user(99), "whatever"), true, "before callback")
	if err := b.Authorize(ctx, user(5), "whatever"); !errors.Is(err, bouncer.ErrUnauthorized) {
		t.Errorf("authorize: %v", err)
	}
}

func TestClipboardIgnoresMoreThanTwoArguments(t *testing.T) {
	b, alice := newBouncer(), user(1)
	must(t, b.Allow(alice).ToOn(ctx, []any{"edit"}, posts))
	expect(t, can(t, b, alice, "edit", post(1), post(2)), true, "two")
	expect(t, can(t, b, alice, "edit", post(1), post(2), post(3)), false, "three")
}

func TestWhereIs(t *testing.T) {
	b := newBouncer()
	must(t, b.Assign("admin").To(ctx, user(1)))
	must(t, b.Assign("admin", "editor").To(ctx, user(2)))
	must(t, b.Assign("editor").To(ctx, user(3)))
	got, _ := b.WhereIs(ctx, "users", "admin")
	if !slices.Equal(got, []int64{1, 2}) {
		t.Errorf("where is %v", got)
	}
	got, _ = b.WhereIsAll(ctx, "users", "admin", "editor")
	if !slices.Equal(got, []int64{2}) {
		t.Errorf("where is all %v", got)
	}
}

func TestClean(t *testing.T) {
	b, alice := newBouncer(), user(1)
	must(t, b.Allow(alice).ToOn(ctx, []any{"edit"}, post(1)))
	must(t, b.Allow(alice).ToOn(ctx, []any{"edit"}, post(2)))
	must(t, b.Allow(alice).To(ctx, "kept"))
	_, err := b.CreateAbility(ctx, "unused", nil, bouncer.AbilityAttributes{})
	must(t, err)
	rep, err := b.Clean(ctx, bouncer.CleanOptions{}, bouncer.StaticLookup{{Kind: "posts", ID: 1}: true})
	must(t, err)
	if rep.Unassigned != 1 || rep.Orphaned != 1 {
		t.Fatalf("report %+v", rep)
	}
	expect(t, can(t, b, alice, "edit", post(1)), true, "kept post")
	expect(t, can(t, b, alice, "edit", post(2)), false, "orphan removed")
}

func TestDeletingRoleAndAuthority(t *testing.T) {
	b, alice := newBouncer(), user(1)
	must(t, b.Assign("admin").To(ctx, alice))
	must(t, b.Allow("admin").To(ctx, "x"))
	must(t, b.Allow(alice).To(ctx, "y"))
	role, _ := b.FindRole(ctx, "admin")
	must(t, b.DeleteRole(ctx, *role))
	expect(t, can(t, b, alice, "x"), false, "role deleted")
	expect(t, can(t, b, alice, "y"), true, "direct kept")
	must(t, b.ForgetAuthority(ctx, alice))
	expect(t, can(t, b, alice, "y"), false, "authority forgotten")
}

func TestRemovingFromMissingRole(t *testing.T) {
	b := newBouncer()
	if err := b.Disallow("ghost").To(ctx, "x"); err != nil {
		t.Fatalf("nothing to remove: %v", err)
	}
	must(t, b.Allow(user(1)).To(ctx, "x"))
	if err := b.Disallow("ghost").To(ctx, "x"); !errors.Is(err, bouncer.ErrRoleNotFound) {
		t.Fatalf("got %v", err)
	}
}

func TestConstraints(t *testing.T) {
	c1, err := bouncer.Where("active", "=", true)
	must(t, err)
	c2, _ := bouncer.Where("votes", ">=", 10)
	c3, _ := bouncer.WhereColumn("owner_id", "=", "id")
	group := bouncer.Group(c1, c2, c3.Or())
	read, err := bouncer.ConstraintFromData(group.Data())
	must(t, err)
	post := post(1).With("active", true).With("votes", 12)
	authority := user(5).With("id", 5)
	expect(t, read.Check(post, &authority), true, "passes")
	expect(t, read.Check(post.With("votes", 3), &authority), false, "fails")
	expect(t, read.Check(post.With("votes", 3).With("owner_id", 5), &authority), true, "or branch")
	if _, err := bouncer.ParseOperator("~"); !errors.Is(err, bouncer.ErrInvalidConstraint) {
		t.Error("operator must be rejected")
	}

	b := newBouncer()
	ab, err := b.CreateAbility(ctx, "edit", &posts, bouncer.AbilityAttributes{}.WithConstraints(group))
	must(t, err)
	if !ab.HasConstraints() {
		t.Fatal("constraints not stored")
	}
	back, err := ab.Constraints()
	must(t, err)
	expect(t, back.Check(post, &authority), true, "stored constraints")
}

func TestTables(t *testing.T) {
	if got := bouncer.PrefixedTables("acl_"); got.Permissions != "acl_permissions" {
		t.Errorf("tables %+v", got)
	}
}
