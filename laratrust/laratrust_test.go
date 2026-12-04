package laratrust_test

import (
	"context"
	"errors"
	"reflect"
	"testing"

	"github.com/ozkanozcan/ozsuite-go/laratrust"
)

var ctx = context.Background()

func engine(configure func(*laratrust.Settings)) (*laratrust.Laratrust, *laratrust.MemoryStore) {
	s := laratrust.DefaultSettings()
	if configure != nil {
		configure(&s)
	}
	store := laratrust.NewMemoryStore(s)
	return laratrust.New(store), store
}

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func check(t *testing.T, name string, got bool, err error, want bool) {
	t.Helper()
	must(t, err)
	if got != want {
		t.Errorf("%s = %v, want %v", name, got, want)
	}
}

func blog(t *testing.T, l *laratrust.Laratrust) {
	t.Helper()
	for _, r := range []string{"admin", "editor", "reader"} {
		_, err := l.CreateRole(ctx, laratrust.NewRecord{Name: r})
		must(t, err)
	}
	for _, p := range []string{"posts.create", "posts.edit", "posts.delete", "users.read"} {
		_, err := l.CreatePermission(ctx, laratrust.NewRecord{Name: p})
		must(t, err)
	}
	admin, _ := l.Role(ctx, "admin")
	must(t, admin.GivePermissions(ctx, "posts.create", "posts.edit", "posts.delete", "users.read"))
	editor, _ := l.Role(ctx, "editor")
	must(t, editor.GivePermissions(ctx, "posts.create", "posts.edit"))
}

func TestRolesAreCheckedByNameListAndPipeString(t *testing.T) {
	l, _ := engine(nil)
	blog(t, l)
	user := l.User(laratrust.User(1))
	must(t, user.AddRole(ctx, "editor"))

	ok, err := user.HasRole(ctx, "admin|editor")
	check(t, "admin|editor", ok, err, true)
	ok, err = user.HasRole(ctx, []string{"admin", "editor"})
	check(t, "list", ok, err, true)
	ok, err = user.HasRole(ctx, "admin")
	check(t, "admin", ok, err, false)
	ok, err = user.HasAllRoles(ctx, "admin|editor")
	check(t, "all", ok, err, false)
	ok, err = user.HasRole(ctx, []string{})
	check(t, "empty passes", ok, err, true)
	roles, _ := user.Roles(ctx)
	if !reflect.DeepEqual(roles, []string{"editor"}) {
		t.Errorf("roles = %v", roles)
	}
}

func TestPermissionsComeFromRolesAndDirectlyAndSupportWildcards(t *testing.T) {
	l, _ := engine(nil)
	blog(t, l)
	user := l.User(laratrust.User(1))
	must(t, user.AddRole(ctx, "editor"))
	must(t, user.GivePermission(ctx, "users.read"))

	for _, c := range []struct {
		perm string
		want bool
	}{{"posts.edit", true}, {"posts.*", true}, {"users.read", true}, {"posts.delete", false}, {"nothing.*", false}, {"posts.delete|posts.edit", true}} {
		ok, err := user.IsAbleTo(ctx, c.perm)
		check(t, c.perm, ok, err, c.want)
	}
	ok, err := user.HasAllPermissions(ctx, "posts.delete|posts.edit")
	check(t, "all", ok, err, false)
	ok, err = user.IsNotAbleTo(ctx, "posts.delete")
	check(t, "not able", ok, err, true)
	all, _ := user.AllPermissions(ctx)
	if len(all) != 3 {
		t.Errorf("all permissions = %d", len(all))
	}
}

func TestAbilityCombinesRolesAndPermissions(t *testing.T) {
	l, _ := engine(nil)
	blog(t, l)
	user := l.User(laratrust.User(1))
	must(t, user.AddRole(ctx, "editor"))

	ok, err := user.Ability(ctx, "admin", "posts.edit", false)
	check(t, "any", ok, err, true)
	ok, err = user.Ability(ctx, "admin", "posts.edit", true)
	check(t, "all", ok, err, false)
	ok, err = user.Ability(ctx, "editor", "posts.edit|posts.create", true)
	check(t, "all ok", ok, err, true)

	report, err := user.AbilityReport(ctx, "admin|editor", "posts.delete|posts.edit", false)
	must(t, err)
	if !report.Passes || report.Roles["admin"] || !report.Roles["editor"] || report.Permissions["posts.delete"] || !report.Permissions["posts.edit"] {
		t.Errorf("report = %+v", report)
	}
	strict, _ := user.AbilityReport(ctx, "admin|editor", "posts.edit", true)
	if strict.Passes {
		t.Error("strict report passes")
	}
}

func TestAssignmentsAreIdempotentAndFireEvents(t *testing.T) {
	l, store := engine(nil)
	blog(t, l)
	user := l.User(laratrust.User(1))
	must(t, user.AddRole(ctx, "editor"))
	must(t, user.AddRole(ctx, "editor"))
	must(t, user.AddRoles(ctx, "reader", "admin"))
	must(t, user.RemoveRole(ctx, "reader"))
	must(t, user.RemoveRole(ctx, "reader"))

	n := 0
	for _, e := range store.Events() {
		switch e.(type) {
		case laratrust.RoleAdded, laratrust.RoleRemoved:
			n++
		}
	}
	if n != 4 {
		t.Errorf("role events = %d, want 4", n)
	}
	roles, _ := user.Roles(ctx)
	if !reflect.DeepEqual(roles, []string{"editor", "admin"}) {
		t.Errorf("roles = %v", roles)
	}
	must(t, user.SyncRoles(ctx, "reader"))
	roles, _ = user.Roles(ctx)
	if !reflect.DeepEqual(roles, []string{"reader"}) {
		t.Errorf("synced roles = %v", roles)
	}
	must(t, user.SyncRolesWithoutDetaching(ctx, "admin"))
	roles, _ = user.Roles(ctx)
	if !reflect.DeepEqual(roles, []string{"reader", "admin"}) {
		t.Errorf("roles = %v", roles)
	}
	must(t, user.RemoveRoles(ctx))
	roles, _ = user.Roles(ctx)
	if len(roles) != 2 {
		t.Errorf("an empty remove removed roles: %v", roles)
	}
}

func TestUnknownNamesAreNotFoundAndNumericStringsAreKeys(t *testing.T) {
	l, _ := engine(nil)
	blog(t, l)
	user := l.User(laratrust.User(1))
	if err := user.AddRole(ctx, "ghost"); !errors.Is(err, laratrust.ErrNotFound) {
		t.Errorf("err = %v", err)
	}
	must(t, user.AddRole(ctx, "1"))
	roles, _ := user.Roles(ctx)
	if !reflect.DeepEqual(roles, []string{"admin"}) {
		t.Errorf("roles = %v", roles)
	}
	must(t, user.AddRole(ctx, laratrust.ByID(2)))
	ok, err := user.HasAllRoles(ctx, "admin|editor")
	check(t, "both", ok, err, true)
}

func TestRolePermissionsCanBeChangedAndChecked(t *testing.T) {
	l, store := engine(nil)
	blog(t, l)
	editor, _ := l.Role(ctx, "editor")
	ok, err := editor.HasAllPermissions(ctx, "posts.edit|posts.create")
	check(t, "all", ok, err, true)
	ok, err = editor.HasAllPermissions(ctx, "posts.edit|posts.delete")
	check(t, "not all", ok, err, false)
	ok, err = editor.HasPermission(ctx, "posts.*")
	check(t, "wildcard", ok, err, true)
	must(t, editor.RemovePermission(ctx, "posts.create"))
	must(t, editor.GivePermission(ctx, "users.read"))
	ok, err = editor.HasPermission(ctx, "posts.create")
	check(t, "removed", ok, err, false)
	must(t, editor.SyncPermissions(ctx, "posts.delete"))
	perms, _ := editor.Permissions(ctx)
	if len(perms) != 1 || perms[0].Name != "posts.delete" {
		t.Errorf("perms = %v", perms)
	}
	found := false
	for _, e := range store.Events() {
		if s, ok := e.(laratrust.PermissionSynced); ok && s.Holder.Role == editor.ID() {
			found = true
		}
	}
	if !found {
		t.Error("no PermissionSynced for the role")
	}
}

func TestDeletingARoleOrPermissionRemovesItsAssignments(t *testing.T) {
	l, _ := engine(nil)
	blog(t, l)
	user := l.User(laratrust.User(1))
	must(t, user.AddRole(ctx, "editor"))
	must(t, user.GivePermission(ctx, "users.read"))
	_, err := l.Delete(ctx, laratrust.KindPermission, "users.read")
	must(t, err)
	_, err = l.Delete(ctx, laratrust.KindRole, "editor")
	must(t, err)
	fresh := l.User(laratrust.User(1))
	roles, _ := fresh.Roles(ctx)
	ok, err := fresh.HasPermission(ctx, "posts.edit")
	check(t, "perm", ok, err, false)
	if len(roles) != 0 {
		t.Errorf("roles = %v", roles)
	}
}

func TestDuplicateAndEmptyNamesAreRefusedAndRecordsCanBeUpdated(t *testing.T) {
	l, _ := engine(nil)
	role, err := l.CreateRole(ctx, laratrust.NewRecord{Name: "admin", DisplayName: "Admin"})
	must(t, err)
	if _, err := l.CreateRole(ctx, laratrust.NewRecord{Name: "admin"}); !errors.Is(err, laratrust.ErrDuplicate) {
		t.Errorf("err = %v", err)
	}
	if _, err := l.CreateRole(ctx, laratrust.NewRecord{Name: "  "}); !errors.Is(err, laratrust.ErrInvalidName) {
		t.Errorf("err = %v", err)
	}
	renamed, err := l.Update(ctx, laratrust.KindRole, role.ID, laratrust.NewRecord{Name: "owner", Description: "Owns"})
	must(t, err)
	if renamed.Name != "owner" || renamed.Description != "Owns" {
		t.Errorf("renamed = %+v", renamed)
	}
	if _, ok, _ := l.Find(ctx, laratrust.KindRole, "admin"); ok {
		t.Error("old name still found")
	}
}

func teamsEngine(t *testing.T, strict bool) *laratrust.Laratrust {
	t.Helper()
	l, _ := engine(func(s *laratrust.Settings) { s.Teams, s.TeamsStrictCheck = true, strict })
	blog(t, l)
	for _, team := range []string{"acme", "globex"} {
		_, err := l.CreateTeam(ctx, laratrust.NewRecord{Name: team})
		must(t, err)
	}
	return l
}

func TestTeamsScopeChecksAndAMissingTeamMatchesNothing(t *testing.T) {
	l := teamsEngine(t, false)
	user := l.User(laratrust.User(1))
	must(t, user.InTeam("acme").AddRole(ctx, "admin"))
	must(t, user.AddRole(ctx, "reader"))
	_, err := l.CreatePermission(ctx, laratrust.NewRecord{Name: "billing.read"})
	must(t, err)
	must(t, user.InTeam("globex").GivePermission(ctx, "billing.read"))

	ok, err := user.HasRole(ctx, "admin")
	check(t, "any team", ok, err, true)
	ok, err = user.InTeam("acme").HasRole(ctx, "admin")
	check(t, "acme", ok, err, true)
	ok, err = user.InTeam("globex").HasRole(ctx, "admin")
	check(t, "globex", ok, err, false)
	ok, err = user.InTeam("nope").HasRole(ctx, "admin")
	check(t, "unknown team", ok, err, false)
	ok, err = user.InTeam("globex").HasPermission(ctx, "billing.read")
	check(t, "globex perm", ok, err, true)
	ok, err = user.InTeam("acme").HasPermission(ctx, "billing.read")
	check(t, "acme perm", ok, err, false)
	ok, err = user.InTeam(1).HasPermission(ctx, "posts.*")
	check(t, "team by key", ok, err, true)

	teams, _ := user.AllTeams(ctx)
	if len(teams) != 2 || teams[0].Name != "acme" || teams[1].Name != "globex" {
		t.Errorf("teams = %v", teams)
	}
	acme, _ := user.InTeam("acme").AllPermissions(ctx)
	if len(acme) != 4 {
		t.Errorf("acme permissions = %d", len(acme))
	}
	without, _ := user.AllPermissionsWithoutTeam(ctx)
	if len(without) != 0 {
		t.Errorf("without team = %d", len(without))
	}
	if err := user.InTeam("zzz").AddRole(ctx, "admin"); !errors.Is(err, laratrust.ErrNotFound) {
		t.Errorf("err = %v", err)
	}
}

func TestAStrictCheckWithoutATeamOnlySeesAssignmentsWithoutATeam(t *testing.T) {
	l := teamsEngine(t, true)
	user := l.User(laratrust.User(1))
	must(t, user.InTeam("acme").AddRole(ctx, "admin"))
	must(t, user.AddRole(ctx, "reader"))
	ok, err := user.HasRole(ctx, "admin")
	check(t, "admin strict", ok, err, false)
	ok, err = user.HasRole(ctx, "reader")
	check(t, "reader", ok, err, true)
	ok, err = user.InTeam("acme").HasRole(ctx, "admin")
	check(t, "acme", ok, err, true)
}

func TestSyncingInATeamOnlyTouchesThatTeam(t *testing.T) {
	l := teamsEngine(t, false)
	user := l.User(laratrust.User(1))
	must(t, user.InTeam("acme").AddRoles(ctx, "admin", "editor"))
	must(t, user.InTeam("globex").AddRole(ctx, "admin"))
	must(t, user.InTeam("acme").SyncRoles(ctx, "reader"))
	acme, _ := user.InTeam("acme").Roles(ctx)
	globex, _ := user.InTeam("globex").Roles(ctx)
	if !reflect.DeepEqual(acme, []string{"reader"}) || !reflect.DeepEqual(globex, []string{"admin"}) {
		t.Errorf("acme = %v globex = %v", acme, globex)
	}
	must(t, user.InTeam("acme").AddRole(ctx, "admin"))
	must(t, user.InTeam("acme").RemoveRole(ctx, "admin"))
	ok, err := user.InTeam("globex").HasRole(ctx, "admin")
	check(t, "globex keeps", ok, err, true)
}

func TestDeletingATeamRemovesItsAssignments(t *testing.T) {
	l := teamsEngine(t, false)
	must(t, l.User(laratrust.User(1)).InTeam("acme").AddRole(ctx, "admin"))
	_, err := l.Delete(ctx, laratrust.KindTeam, "acme")
	must(t, err)
	roles, _ := l.User(laratrust.User(1)).Roles(ctx)
	if len(roles) != 0 {
		t.Errorf("roles = %v", roles)
	}
}

func TestTheCacheIsUsedAndForgottenOnChanges(t *testing.T) {
	l, store := engine(func(s *laratrust.Settings) { s.Cache.Enabled, s.Cache.ExpirationSeconds = true, 60 })
	blog(t, l)
	subject := laratrust.User(1)
	must(t, l.User(subject).AddRole(ctx, "editor"))
	if store.CachedEntries() != 0 {
		t.Errorf("changes must forget the cache, entries = %d", store.CachedEntries())
	}
	ok, err := l.User(subject).HasPermission(ctx, "posts.edit")
	check(t, "cached check", ok, err, true)
	if store.CachedEntries() != 2 {
		t.Errorf("cached entries = %d, want 2", store.CachedEntries())
	}
	editor, _ := l.Role(ctx, "editor")
	must(t, editor.RemovePermission(ctx, "posts.edit"))
	ok, err = l.User(subject).HasPermission(ctx, "posts.edit")
	check(t, "after role change", ok, err, false)
	must(t, l.User(subject).RemoveRole(ctx, "editor"))
	roles, _ := l.User(subject).Roles(ctx)
	if len(roles) != 0 {
		t.Errorf("roles = %v", roles)
	}
}

func TestAHandleRemembersWhatItLoadedUntilItChangesSomething(t *testing.T) {
	l, _ := engine(nil)
	blog(t, l)
	user := l.User(laratrust.User(1))
	other := l.User(laratrust.User(1))
	ok, err := user.HasRole(ctx, "reader")
	check(t, "loads", ok, err, false)
	must(t, other.AddRole(ctx, "reader"))
	ok, err = user.HasRole(ctx, "reader")
	check(t, "keeps", ok, err, false)
	must(t, user.FlushCache(ctx))
	ok, err = user.HasRole(ctx, "reader")
	check(t, "after flush", ok, err, true)
	must(t, user.AddRole(ctx, "admin"))
	ok, err = user.HasRole(ctx, "admin")
	check(t, "own change", ok, err, true)
}

func TestQueryScopesReturnTheMatchingKeys(t *testing.T) {
	l := teamsEngine(t, false)
	must(t, l.User(laratrust.User(1)).InTeam("acme").AddRole(ctx, "admin"))
	must(t, l.User(laratrust.User(2)).InTeam("globex").AddRole(ctx, "editor"))
	must(t, l.User(laratrust.User(3)).GivePermission(ctx, "users.read"))
	must(t, l.User(laratrust.Subject{Type: "admins", ID: 9}).AddRole(ctx, "admin"))

	got, _ := l.UsersWithRole(ctx, "users", "admin|editor", nil)
	if !reflect.DeepEqual(got, []int64{1, 2}) {
		t.Errorf("with role = %v", got)
	}
	got, _ = l.UsersWithRole(ctx, "users", "admin", "globex")
	if len(got) != 0 {
		t.Errorf("globex admins = %v", got)
	}
	got, _ = l.UsersWithRole(ctx, "users", "admin", "acme")
	if !reflect.DeepEqual(got, []int64{1}) {
		t.Errorf("acme admins = %v", got)
	}
	got, _ = l.UsersWithPermission(ctx, "users", "users.read", nil)
	if !reflect.DeepEqual(got, []int64{1, 3}) {
		t.Errorf("with permission = %v", got)
	}
	got, _ = l.UsersWithPermission(ctx, "users", "posts.edit", "globex")
	if !reflect.DeepEqual(got, []int64{2}) {
		t.Errorf("globex posts.edit = %v", got)
	}
	got, _ = l.UsersWithoutRoles(ctx, "users", []int64{1, 2, 3, 4})
	if !reflect.DeepEqual(got, []int64{3, 4}) {
		t.Errorf("without roles = %v", got)
	}
	got, _ = l.UsersWithoutPermissions(ctx, "users", []int64{1, 2, 3, 4})
	if !reflect.DeepEqual(got, []int64{4}) {
		t.Errorf("without permissions = %v", got)
	}
}

func TestTheSeederCreatesRolesAndPermissionsAndIsRepeatable(t *testing.T) {
	l, _ := engine(nil)
	cfg, err := laratrust.ParseSeederConfig([]byte(`{"roles_structure":{"administrator":{"users":"c,r,u,d","profile":"r,u"},"user":{"profile":"r,u"}}}`))
	must(t, err)
	report, err := l.Seed(ctx, cfg)
	must(t, err)
	if report.RolesCreated != 2 || report.PermissionsCreated != 6 || report.PermissionsExisting != 2 {
		t.Errorf("report = %+v", report)
	}
	again, _ := l.Seed(ctx, cfg)
	if again.RolesCreated != 2 {
		t.Errorf("truncate should start over: %+v", again)
	}
	cfg.TruncateTables = false
	third, _ := l.Seed(ctx, cfg)
	if third.RolesCreated != 0 || third.RolesExisting != 2 {
		t.Errorf("third = %+v", third)
	}
	user := l.User(laratrust.User(1))
	must(t, user.AddRole(ctx, "user"))
	ok, err := user.HasPermission(ctx, "profile-update")
	check(t, "profile-update", ok, err, true)
	ok, err = user.HasPermission(ctx, "users-read")
	check(t, "users-read", ok, err, false)
}

func TestTheSeederExpandsLikeThePHPSeeder(t *testing.T) {
	cfg, err := laratrust.ParseSeederConfig([]byte(`{"roles_structure":{"super_admin":{"users":"c,r","profile":"u"}}}`))
	must(t, err)
	plan, err := cfg.Plan()
	must(t, err)
	if plan[0].Role.DisplayName != "Super Admin" || plan[0].Permissions[0].Name != "users-create" || plan[0].Permissions[0].DisplayName != "Create Users" || plan[0].Permissions[2].Name != "profile-update" {
		t.Errorf("plan = %+v", plan)
	}
	bad, _ := laratrust.ParseSeederConfig([]byte(`{"roles_structure":{"a":{"m":"x"}}}`))
	if _, err := bad.Plan(); !errors.Is(err, laratrust.ErrSeeder) {
		t.Errorf("err = %v", err)
	}
}

func TestWildcards(t *testing.T) {
	for _, c := range []struct {
		pattern, name string
		want          bool
	}{{"posts.*", "posts.edit", true}, {"posts.*", "posts.", true}, {"posts.*", "post.edit", false}, {"*", "x", true},
		{"*-edit", "posts-edit", true}, {"a*b*c", "a--b--c", true}, {"a*b*c", "a--c--b", false}, {"a*a", "a", false},
		{"ab*ba", "aba", false}, {"ab*ba", "abba", true}} {
		if got := laratrust.WildcardMatches(c.pattern, c.name); got != c.want {
			t.Errorf("WildcardMatches(%q, %q) = %v", c.pattern, c.name, got)
		}
	}
}

func TestMiddlewareParameters(t *testing.T) {
	r, err := laratrust.RolesRequirement("admin|editor,my-team,require_all,guard:web|admin")
	must(t, err)
	if r.Options.Team != "my-team" || !r.Options.RequireAll || !reflect.DeepEqual(r.Options.Guards, []string{"web", "admin"}) {
		t.Errorf("options = %+v", r.Options)
	}
	if got := r.Parameters(); got != "admin|editor,my-team,require_all,guard:web|admin" {
		t.Errorf("parameters = %q", got)
	}
	o, err := laratrust.ParseOptions("require_all|guard:web|api")
	must(t, err)
	if !o.RequireAll || !reflect.DeepEqual(o.Guards, []string{"web", "api"}) || o.Team != "" {
		t.Errorf("8.x options = %+v", o)
	}
	if _, err := laratrust.PermissionsRequirement("posts.edit,require_all,my-team"); !errors.Is(err, laratrust.ErrInvalidParameter) {
		t.Errorf("err = %v", err)
	}
	if _, err := laratrust.AbilityRequirement("admin"); !errors.Is(err, laratrust.ErrInvalidParameter) {
		t.Errorf("err = %v", err)
	}
	a, err := laratrust.AbilityRequirement("admin|owner,posts.edit,team-1")
	must(t, err)
	if a.Parameters() != "admin|owner,posts.edit,team-1" {
		t.Errorf("ability = %q", a.Parameters())
	}
}

func TestRequirementPasses(t *testing.T) {
	l := teamsEngine(t, false)
	user := l.User(laratrust.User(1))
	must(t, user.InTeam("acme").AddRole(ctx, "editor"))
	r, _ := laratrust.PermissionsRequirement("posts.edit,acme")
	ok, err := r.Passes(ctx, user)
	check(t, "acme", ok, err, true)
	r, _ = laratrust.PermissionsRequirement("posts.edit,globex")
	ok, err = r.Passes(ctx, user)
	check(t, "globex", ok, err, false)
	r, _ = laratrust.RolesRequirement("editor|admin,acme,require_all")
	ok, err = r.Passes(ctx, user)
	check(t, "require all", ok, err, false)
}

func TestSettingsValidation(t *testing.T) {
	s := laratrust.DefaultSettings()
	s.Tables.Roles = "roles; drop table users"
	if err := s.Validate(); !errors.Is(err, laratrust.ErrSettings) {
		t.Errorf("err = %v", err)
	}
	if err := laratrust.DefaultSettings().Validate(); err != nil {
		t.Error(err)
	}
}

func TestSnapshot(t *testing.T) {
	l, _ := engine(nil)
	blog(t, l)
	user := l.User(laratrust.User(1))
	must(t, user.AddRole(ctx, "editor"))
	snap, err := user.Snapshot(ctx)
	must(t, err)
	if !reflect.DeepEqual(snap.Roles, []string{"editor"}) || !reflect.DeepEqual(snap.Permissions, []string{"posts.create", "posts.edit"}) {
		t.Errorf("snapshot = %+v", snap)
	}
	empty, _ := l.User(laratrust.User(99)).Snapshot(ctx)
	if empty.Roles == nil || empty.Permissions == nil {
		t.Error("an empty snapshot must hold empty lists")
	}
}
