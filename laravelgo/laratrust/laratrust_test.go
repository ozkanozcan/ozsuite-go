package laratrust_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"sync/atomic"
	"testing"
	"time"

	laravel "go.laravel.com"
	"go.laravel.com/auth"
	"go.laravel.com/config"
	"go.laravel.com/db"
	"go.laravel.com/db/sqlite"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"
	"go.laravel.com/routing"
	"go.laravel.com/schema"
	"go.laravel.com/web"

	core "github.com/ozkanozcan/ozsuite-go/laratrust"
	"github.com/ozkanozcan/ozsuite-go/laravelgo/laratrust"
)

type User struct {
	ID        int64     `json:"id"`
	Name      string    `json:"name"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

func (u User) AuthIdentifier() string    { return strconv.FormatInt(u.ID, 10) }
func (u User) AuthPassword() string      { return "" }
func (u User) AuthRememberToken() string { return "" }

func (u User) LaratrustSubject() laratrust.Subject { return laratrust.User(u.ID) }

var usersMigration = db.Migration{Name: "2026_12_03_000002_create_users", Run: func(ctx context.Context) error {
	return schema.Create(ctx, "users", func(t *db.Blueprint) {
		t.ID()
		t.String("name")
		t.Timestamps()
	})
}}

var roleAdded atomic.Int32

func ok(r *web.Request) *web.Response { return web.Text("ok") }

func options(env map[string]string, configure ...func(*laratrust.Config)) laravel.Options {
	vars := map[string]string{"DATABASE_URL": "sqlite::memory:", "APP_URL": "http://example.com"}
	for k, v := range env {
		vars[k] = v
	}
	return laravel.Options{
		Drivers:    []db.Driver{sqlite.Driver},
		Packages:   []laravel.Package{laratrust.New(configure...)},
		Migrations: []db.Migration{usersMigration},
		Env:        config.NewEnv(vars),
		Listeners: []laravel.Listener{laravel.Listen(func(_ context.Context, _ core.RoleAdded) error {
			roleAdded.Add(1)
			return nil
		})},
		Middleware: func(m *laravel.Middleware, _ *config.Config) { m.Web.Append(auth.Session[User]{}) },
		Routes: laravel.Routes{Web: func(route *routing.Router, _ *config.Config) {
			route.Get("/admin", ok).Middleware(laratrust.Role[User]("admin|owner"))
			route.Get("/edit", ok).Middleware(laratrust.Permission[User]("posts.edit|posts.delete").RequireAll())
			route.Get("/ability", ok).Middleware(laratrust.Ability[User]("admin", "posts.*"))
			route.Get("/shared", ok).Middleware(laratrust.ShareAuthorization[User]{})
		}},
	}
}

func newApp(t *testing.T, env map[string]string, configure ...func(*laratrust.Config)) *laraveltest.Client {
	t.Helper()
	vars := map[string]string{"APP_URL": "http://example.com", "APP_KEY": "base64:J63qRTDLub5NuZvP+kb8YIorGS6qFYHKVo6u7179stY="}
	for k, v := range env {
		vars[k] = v
	}
	return laraveltest.New(t, options(vars, configure...), laraveltest.RefreshDatabase, laraveltest.Env(vars))
}

func newUser(t *testing.T, ctx context.Context, name string) User {
	t.Helper()
	u := User{Name: name}
	if err := model.Create(ctx, &u); err != nil {
		t.Fatal(err)
	}
	return u
}

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func TestChecksRunOnTheDatabase(t *testing.T) {
	ctx := newApp(t, nil).Context()
	user := newUser(t, ctx, "a")
	l := laratrust.From(ctx)

	_, err := l.CreateRole(ctx, laratrust.NewRecord{Name: "editor"})
	must(t, err)
	for _, p := range []string{"posts.edit", "posts.create"} {
		_, err = l.CreatePermission(ctx, laratrust.NewRecord{Name: p})
		must(t, err)
	}
	role, err := l.Role(ctx, "editor")
	must(t, err)
	must(t, role.GivePermissions(ctx, "posts.edit", "posts.create"))

	h := l.User(user.LaratrustSubject())
	must(t, h.AddRole(ctx, "editor"))
	must(t, h.GivePermission(ctx, "posts.create"))

	if ok, _ := h.HasRole(ctx, "admin|editor"); !ok {
		t.Error("has role")
	}
	if ok, _ := h.IsAbleTo(ctx, "posts.*"); !ok {
		t.Error("wildcard")
	}
	if ok, _ := h.HasAllPermissions(ctx, "posts.edit|posts.create"); !ok {
		t.Error("all permissions")
	}
	if all, _ := h.AllPermissions(ctx); len(all) != 2 {
		t.Errorf("all permissions = %d", len(all))
	}
	if ids, _ := l.UsersWithRole(ctx, "users", "editor", nil); len(ids) != 1 || ids[0] != user.ID {
		t.Errorf("users with role = %v", ids)
	}
	if ids, _ := l.UsersWithPermission(ctx, "users", "posts.edit", nil); len(ids) != 1 {
		t.Errorf("users with permission = %v", ids)
	}
	if ids, _ := l.UsersWithoutRoles(ctx, "users", []int64{user.ID, 999}); len(ids) != 1 || ids[0] != 999 {
		t.Errorf("without roles = %v", ids)
	}
	must(t, h.SyncRoles(ctx))
	if roles, _ := l.User(user.LaratrustSubject()).Roles(ctx); len(roles) != 0 {
		t.Errorf("roles after sync = %v", roles)
	}
	if err := h.AddRole(ctx, "ghost"); !errors.Is(err, laratrust.ErrNotFound) {
		t.Errorf("err = %v", err)
	}
	_, err = l.Delete(ctx, laratrust.KindPermission, "posts.create")
	must(t, err)
	if all, _ := l.User(user.LaratrustSubject()).AllPermissions(ctx); len(all) != 0 {
		t.Errorf("after delete = %d", len(all))
	}
	if _, err := l.CreateRole(ctx, laratrust.NewRecord{Name: "editor"}); !errors.Is(err, laratrust.ErrDuplicate) {
		t.Errorf("duplicate err = %v", err)
	}
}

func TestTeamsRunOnTheDatabase(t *testing.T) {
	ctx := newApp(t, map[string]string{"LARATRUST_TEAMS": "true"}).Context()
	user := newUser(t, ctx, "t")
	l := laratrust.From(ctx)
	_, err := l.CreateRole(ctx, laratrust.NewRecord{Name: "admin"})
	must(t, err)
	_, err = l.CreateTeam(ctx, laratrust.NewRecord{Name: "acme"})
	must(t, err)
	_, err = l.CreateTeam(ctx, laratrust.NewRecord{Name: "globex"})
	must(t, err)
	h := l.User(user.LaratrustSubject())
	must(t, h.InTeam("acme").AddRole(ctx, "admin"))
	must(t, h.InTeam("acme").AddRole(ctx, "admin"))

	for _, c := range []struct {
		team string
		want bool
	}{{"acme", true}, {"globex", false}, {"missing", false}} {
		if got, _ := h.InTeam(c.team).HasRole(ctx, "admin"); got != c.want {
			t.Errorf("team %s = %v", c.team, got)
		}
	}
	if teams, _ := h.AllTeams(ctx); len(teams) != 1 {
		t.Errorf("teams = %v", teams)
	}
	_, err = l.Delete(ctx, laratrust.KindTeam, "acme")
	must(t, err)
	if roles, _ := l.User(user.LaratrustSubject()).Roles(ctx); len(roles) != 0 {
		t.Errorf("roles after team delete = %v", roles)
	}
}

func TestTheCacheAndEventsUseTheFramework(t *testing.T) {
	roleAdded.Store(0)
	ctx := newApp(t, map[string]string{"LARATRUST_ENABLE_CACHE": "true"}).Context()
	user := newUser(t, ctx, "c")
	l := laratrust.From(ctx)

	_, err := l.CreateRole(ctx, laratrust.NewRecord{Name: "editor"})
	must(t, err)
	_, err = l.CreatePermission(ctx, laratrust.NewRecord{Name: "posts.edit"})
	must(t, err)
	role, _ := l.Role(ctx, "editor")
	must(t, role.GivePermission(ctx, "posts.edit"))
	must(t, l.User(user.LaratrustSubject()).AddRole(ctx, "editor"))

	if ok, _ := l.User(user.LaratrustSubject()).HasPermission(ctx, "posts.edit"); !ok {
		t.Error("check")
	}
	must(t, role.RemovePermission(ctx, "posts.edit"))
	if ok, _ := l.User(user.LaratrustSubject()).HasPermission(ctx, "posts.edit"); ok {
		t.Error("the role cache was not forgotten")
	}
	if roleAdded.Load() != 1 {
		t.Errorf("RoleAdded listeners ran %d times, want 1", roleAdded.Load())
	}
}

func TestTheMiddlewareAllowsAndRefuses(t *testing.T) {
	client := newApp(t, nil)
	ctx := client.Context()
	admin := newUser(t, ctx, "admin")
	plain := newUser(t, ctx, "plain")
	l := laratrust.From(ctx)
	_, err := l.CreateRole(ctx, laratrust.NewRecord{Name: "admin"})
	must(t, err)
	for _, p := range []string{"posts.edit", "posts.delete"} {
		_, err = l.CreatePermission(ctx, laratrust.NewRecord{Name: p})
		must(t, err)
	}
	must(t, l.User(admin.LaratrustSubject()).AddRole(ctx, "admin"))
	must(t, l.User(admin.LaratrustSubject()).GivePermissions(ctx, "posts.edit", "posts.delete"))
	must(t, l.User(plain.LaratrustSubject()).GivePermission(ctx, "posts.edit"))

	client.ActingAs(&admin).Get("/admin").AssertOK()
	client.ActingAs(&plain).Get("/admin").AssertForbidden()
	client.Get("/admin").AssertForbidden()
	client.ActingAs(&admin).Get("/edit").AssertOK()
	client.ActingAs(&plain).Get("/edit").AssertForbidden()
	client.ActingAs(&admin).Get("/ability").AssertOK()
	client.ActingAs(&admin).Get("/shared").AssertOK()
	client.Get("/shared").AssertOK()
}

func TestRedirectHandlingRedirects(t *testing.T) {
	client := newApp(t, map[string]string{"LARATRUST_MIDDLEWARE_HANDLING": "redirect", "LARATRUST_REDIRECT_URL": "/home", "LARATRUST_REDIRECT_MESSAGE": "No access"})
	plain := newUser(t, client.Context(), "r")
	client.ActingAs(&plain).Get("/admin").AssertRedirect("/home")
}

func TestInvalidTableNamesStopTheStart(t *testing.T) {
	_, err := laravel.New(options(map[string]string{"LARATRUST_TABLE_ROLES": "roles; drop table users"}))
	if err == nil {
		t.Fatal("the application started with an invalid table name")
	}
}

func TestTheCommandsCreateRecordsAndSeed(t *testing.T) {
	client := newApp(t, nil)
	path := filepath.Join(t.TempDir(), "seed.json")
	must(t, os.WriteFile(path, []byte(`{"roles_structure":{"administrator":{"users":"c,r"}}}`), 0o600))

	client.Command("laratrust:role moderator").AssertSuccessful()
	client.Command("laratrust:role moderator").AssertFailed()
	client.Command("laratrust:permission posts.edit").AssertSuccessful()
	client.Command("laratrust:seeder --file " + path).AssertSuccessful()
	client.Command("laratrust:list").AssertSuccessful().AssertOutputContains("administrator")
}
