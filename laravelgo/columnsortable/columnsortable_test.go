package columnsortable_test

import (
	"context"
	"errors"
	"html/template"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/crypt"
	"go.laravel.com/db"
	"go.laravel.com/db/sqlite"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"
	"go.laravel.com/routing"
	"go.laravel.com/schema"
	"go.laravel.com/web"

	"github.com/ozkanozcan/ozsuite-go/laravelgo/columnsortable"
)

type User struct {
	ID        int64     `json:"id"`
	Name      string    `json:"name"`
	Email     string    `json:"email"`
	Secret    string    `json:"secret" db:",default"`
	ManagerID *int64    `json:"manager_id"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

type UserDetail struct {
	ID          int64     `json:"id"`
	UserID      int64     `json:"user_id"`
	Address     string    `json:"address"`
	PhoneNumber string    `json:"phone_number"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
}

var userSorter = columnsortable.Sorter[User]{
	Spec: columnsortable.NewSpec("users").
		Sortable("id", "name", "email", "manager_id").
		SortableAs("name_length").
		Relation(columnsortable.HasOne("detail", "user_details", "user_id", "id").Sortable("address", "phone_number")).
		Relation(columnsortable.BelongsTo("manager", "users", "manager_id", "id").Sortable("name")).
		Relation(columnsortable.Unsupported("posts", "has_many")),
	Hooks: map[string]columnsortable.HookFunc[User]{
		"email_domain": func(b *model.Builder[User], d columnsortable.Direction) *model.Builder[User] {
			return b.OrderByDirection("users.email", db.Desc)
		},
	},
}

var migrations = []db.Migration{
	{Name: "2026_01_01_000000_create_sortable_tables", Run: func(ctx context.Context) error {
		if err := schema.Create(ctx, "users", func(t *db.Blueprint) {
			t.ID()
			t.String("name")
			t.String("email")
			t.String("secret").Default("")
			t.BigInteger("manager_id").Nullable()
			t.Timestamps()
		}); err != nil {
			return err
		}

		return schema.Create(ctx, "user_details", func(t *db.Blueprint) {
			t.ID()
			t.BigInteger("user_id")
			t.String("address")
			t.String("phone_number")
			t.Timestamps()
		})
	}},
}

func names(t *testing.T, ctx context.Context, q *model.Builder[User]) []string {
	t.Helper()
	users, err := q.Get(ctx)
	if err != nil {
		t.Fatal(err)
	}
	out := make([]string, len(users))
	for i, u := range users {
		out[i] = u.Name
	}

	return out
}

func seed(t *testing.T, ctx context.Context) {
	t.Helper()
	carol := User{Name: "Carol", Email: "carol@x.test"}
	must(t, model.Create(ctx, &carol))
	alice := User{Name: "Alice", Email: "alice@x.test", ManagerID: &carol.ID}
	must(t, model.Create(ctx, &alice))
	bob := User{Name: "Bob", Email: "bob@x.test", ManagerID: &alice.ID}
	must(t, model.Create(ctx, &bob))
	must(t, model.Create(ctx, &UserDetail{UserID: alice.ID, Address: "Zeta street", PhoneNumber: "300"}))
	must(t, model.Create(ctx, &UserDetail{UserID: bob.ID, Address: "Alpha street", PhoneNumber: "100"}))
}

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func opts(env map[string]string, configure ...func(*columnsortable.Config)) laravel.Options {
	vars := map[string]string{"DATABASE_URL": "sqlite::memory:", "APP_URL": "http://example.com", "APP_KEY": crypt.GenerateKey(crypt.AES256CBC), "SESSION_DRIVER": "memory", "CACHE_STORE": "memory"}
	for k, v := range env {
		vars[k] = v
	}

	return laravel.Options{
		Drivers:    []db.Driver{sqlite.Driver},
		Packages:   []laravel.Package{columnsortable.New(configure...)},
		Migrations: migrations,
		Env:        config.NewEnv(vars),
		Views: fstest.MapFS{
			"users.html": {Data: []byte(`<table>{{ sortablelink "name" }}|{{ sortablelink "detail.phone_number" "Phone" }}{{ range .Names }}<tr>{{ . }}</tr>{{ end }}</table><a id="url" href="{{ sortableurl "name" (sortableQuery "direction" "desc") }}">z-a</a>`)},
			"custom.html": {Data: []byte(`{{ sortablelink "name" "Who <b>" (sortableQuery "tab" "orders" "tags" .Tags "skip" nil) (sortableAttrs "class" "btn" "rel" "nofollow" "href" "/people#list") }}
{{ sortablelink "name" "Positional" (sortableQuery "direction" "desc") }}
{{ sortablelink "name" .Raw }}
{{ sortableurl "name" nil "/elsewhere?x=1" }}`)},
			"broken.html": {Data: []byte(`{{ sortablelink "a.b.c" }}`)},
		},
		Routes: laravel.Routes{Web: routes},
	}
}

func routes(route *routing.Router, _ *config.Config) {
	handler := func(sorter columnsortable.Sorter[User]) web.Handler {
		return func(r *web.Request) *web.Response {
			q, err := sorter.Apply(r, model.Query[User]())
			if err != nil {
				return web.Fail(web.Errorf(400, "bad sort"))
			}
			users, err := q.Get(r)
			if err != nil {
				return web.Fail(err)
			}
			names := make([]string, len(users))
			for i, u := range users {
				names[i] = u.Name
			}

			return web.View("users", map[string]any{"Names": names})
		}
	}

	withDefault := userSorter
	withDefault.Default = &columnsortable.DefaultSort{Column: "name", Direction: columnsortable.Desc}

	route.Get("/users", handler(userSorter))
	route.Get("/default", handler(withDefault))
	route.Get("/custom", func(*web.Request) *web.Response {
		return web.View("custom", map[string]any{"Raw": template.HTML("<i>raw</i>"), "Tags": []string{"a", "b"}})
	})
	route.Get("/appends", func(r *web.Request) *web.Response { return web.JSON(columnsortable.QueryAppends(r)) })
	route.Get("/broken", func(*web.Request) *web.Response { return web.View("broken", nil) })
}

func app(t *testing.T, env map[string]string, configure ...func(*columnsortable.Config)) *laraveltest.Client {
	t.Helper()

	return laraveltest.New(t, opts(env, configure...), laraveltest.RefreshDatabase, laraveltest.Env(env))
}

func TestColumnOrdersInBothDirections(t *testing.T) {
	ctx := app(t, nil).Context()
	seed(t, ctx)

	for _, tt := range []struct {
		sort, dir string
		want      string
	}{
		{"name", "asc", "Alice,Bob,Carol"},
		{"name", "desc", "Carol,Bob,Alice"},
		{"secret", "desc", "Carol,Alice,Bob"}, // not allowlisted: insertion order
	} {
		state := columnsortable.NewRequestState("/users", "sort="+tt.sort+"&direction="+tt.dir)
		q, err := userSorter.ApplyState(model.Query[User](), state, columnsortable.DefaultOptions())
		must(t, err)
		if got := strings.Join(names(t, ctx, q), ","); got != tt.want {
			t.Errorf("%s %s = %s, want %s", tt.sort, tt.dir, got, tt.want)
		}
	}
}

func TestRelationSorting(t *testing.T) {
	ctx := app(t, nil).Context()
	seed(t, ctx)

	for _, tt := range []struct {
		sort, dir string
		inner     bool
		want      string
	}{
		{"detail.phone_number", "asc", false, "Carol,Bob,Alice"}, // NULL first, the left join keeps Carol
		{"detail.address", "desc", false, "Alice,Bob,Carol"},
		{"detail.phone_number", "asc", true, "Bob,Alice"}, // inner join drops Carol
		{"manager.name", "asc", false, "Carol,Bob,Alice"}, // self join through an alias
	} {
		opts := columnsortable.DefaultOptions()
		if tt.inner {
			opts.JoinType = columnsortable.JoinInner
		}
		state := columnsortable.NewRequestState("/users", "sort="+tt.sort+"&direction="+tt.dir)
		q, err := userSorter.ApplyState(model.Query[User](), state, opts)
		must(t, err)
		if got := strings.Join(names(t, ctx, q), ","); got != tt.want {
			t.Errorf("%s %s inner=%v = %s, want %s", tt.sort, tt.dir, tt.inner, got, tt.want)
		}
	}
}

func TestRelationErrorsCarryThePHPCodes(t *testing.T) {
	for sort, code := range map[string]int{"detail..phone_number": 0, "nope.column": 1, "posts.title": 2, "truncate.x": 1} {
		state := columnsortable.NewRequestState("/users", "sort="+sort+"&direction=asc")
		_, err := userSorter.ApplyState(model.Query[User](), state, columnsortable.DefaultOptions())
		if got, ok := columnsortable.Code(err); !ok || got != code {
			t.Errorf("%s: code = %d %v (%v)", sort, got, ok, err)
		}
	}
}

func TestHookTakesOverTheOrdering(t *testing.T) {
	ctx := app(t, nil).Context()
	seed(t, ctx)

	state := columnsortable.NewRequestState("/users", "sort=email_domain&direction=asc")
	q, err := userSorter.ApplyState(model.Query[User](), state, columnsortable.DefaultOptions())
	must(t, err)
	if got := strings.Join(names(t, ctx, q), ","); got != "Carol,Bob,Alice" {
		t.Errorf("hook order = %s", got)
	}
}

func TestAliasIsOrderedWithoutAPrefixAndMustBeAnIdentifier(t *testing.T) {
	ctx := app(t, nil).Context()
	seed(t, ctx)

	state := columnsortable.NewRequestState("/users", "sort=name_length&direction=desc")
	// The alias does not exist as a column, so this only checks the SQL builds.
	q, err := userSorter.ApplyState(model.Query[User](), state, columnsortable.DefaultOptions())
	must(t, err)
	sql, _, err := q.ToSQL(ctx)
	must(t, err)
	if !strings.Contains(sql, "name_length desc") && !strings.Contains(sql, "name_length DESC") {
		t.Errorf("sql = %s", sql)
	}

	bad := columnsortable.Sorter[User]{Spec: columnsortable.NewSpec("users").SortableAs("a b")}
	_, err = bad.ApplyState(model.Query[User](), columnsortable.NewRequestState("/", "sort=a+b&direction=asc"), columnsortable.DefaultOptions())
	if !errors.Is(err, columnsortable.ErrInvalidOption) {
		t.Errorf("unsafe alias: %v", err)
	}
}

func TestSortedPageOrdersRowsAndTogglesLinks(t *testing.T) {
	client := app(t, nil)
	seed(t, client.Context())

	page := client.Get("/users?sort=name&direction=asc&tab=staff&page=4").AssertOK().
		AssertSeeInOrder("Alice", "Bob", "Carol").
		AssertSeeHTML(`<a href="http://example.com/users?tab=staff&amp;sort=name&amp;direction=desc">Name</a> <i class="fa fa-sort-alpha-asc"></i>`).
		AssertSeeHTML(`<a href="http://example.com/users?tab=staff&amp;sort=detail.phone_number&amp;direction=asc">Phone</a> <i class="fa fa-sort"></i>`)
	_ = page

	client.Get("/users?sort=name&direction=desc").AssertSeeInOrder("Carol", "Bob", "Alice")
	client.Get("/users?sort=detail.phone_number&direction=desc").AssertSeeInOrder("Alice", "Bob").
		AssertSeeHTML("fa fa-sort-numeric-desc")
	client.Get("/users?sort=name&direction=asc&tab=staff").
		AssertSeeHTML(`<a id="url" href="http://example.com/users?tab=staff&amp;sort=name&amp;direction=desc">`)
}

func TestBadSortIsAnErrorResponse(t *testing.T) {
	client := app(t, nil)
	seed(t, client.Context())

	client.Get("/users?sort=nope.name&direction=asc").AssertStatus(400)
	client.Get("/users?sort=detail..phone_number&direction=asc").AssertStatus(400)
	client.Get("/users?sort=secret&direction=asc").AssertOK()
}

func TestDefaultSortShowsInTheLinksOfTheFirstVisit(t *testing.T) {
	client := app(t, nil)
	seed(t, client.Context())

	client.Get("/default").AssertOK().
		AssertSeeInOrder("Carol", "Bob", "Alice").
		AssertSeeHTML("fa fa-sort-alpha-desc").
		AssertSeeHTML("sort=name&amp;direction=asc")
}

func TestArgumentsAttributesAndHTMLTitles(t *testing.T) {
	client := app(t, nil)

	client.Get("/custom?tab=users&page=2").AssertOK().
		AssertSeeHTML(`class="btn"`).
		AssertSeeHTML(`rel="nofollow"`).
		AssertSeeHTML("Who &lt;b&gt;").
		AssertSeeHTML(`href="http://example.com/people?tab=users&amp;tags%5B0%5D=a&amp;tags%5B1%5D=b&amp;sort=name&amp;direction=asc#list"`).
		AssertSeeHTML("Positional</a>").
		AssertSeeHTML("sort=name&amp;direction=desc").
		AssertSeeHTML("<i>raw</i></a>").
		AssertSeeHTML("http://example.com/elsewhere?x=1&amp;tab=users&amp;sort=name&amp;direction=asc")
}

func TestMalformedColumnFailsTheRender(t *testing.T) {
	app(t, nil).Get("/broken").AssertStatus(500)
}

func TestRegisterDefaults(t *testing.T) {
	client := app(t, nil)

	got := columnsortable.From(client.Context()).Options()
	want := columnsortable.DefaultOptions()
	if got.AscSuffix != want.AscSuffix || got.JoinType != want.JoinType || got.DefaultDirection != want.DefaultDirection ||
		len(got.Columns) != 3 || got.Columns[0].Class != "fa fa-sort-alpha" || got.FormattingFunction("a") != "A" {
		t.Errorf("options = %+v", got)
	}
}

func TestRegisterReadsTheEnvironment(t *testing.T) {
	client := app(t, map[string]string{
		"COLUMNSORTABLE_ASC_SUFFIX":            "-up",
		"COLUMNSORTABLE_DESC_SUFFIX":           "-down",
		"COLUMNSORTABLE_FORMATTING_FUNCTION":   "strtoupper",
		"COLUMNSORTABLE_ALPHA_ROWS":            "title, summary",
		"COLUMNSORTABLE_ANCHOR_CLASS":          "sortable",
		"COLUMNSORTABLE_DEFAULT_DIRECTION":     "desc",
		"COLUMNSORTABLE_JOIN_TYPE":             "inner",
		"COLUMNSORTABLE_ENABLE_ICONS":          "false",
		"COLUMNSORTABLE_OVERRIDE_QUERY_STRING": "true",
	})

	o := columnsortable.From(client.Context()).Options()
	if o.AscSuffix != "-up" || o.DescSuffix != "-down" || o.FormattingFunction("a") != "A" ||
		strings.Join(o.Columns[0].Rows, ",") != "title,summary" || o.AnchorClass != "sortable" ||
		o.DefaultDirection != columnsortable.Desc || o.JoinType != columnsortable.JoinInner || o.EnableIcons || !o.OverrideQueryString {
		t.Errorf("options = %+v", o)
	}

	client.Get("/users?sort=name&direction=asc").AssertSeeHTML(`class="sortable"`).AssertDontSeeHTML("<i class")
}

func TestConfigureFunctionsOverrideTheEnvironment(t *testing.T) {
	client := app(t, map[string]string{"COLUMNSORTABLE_ASC_SUFFIX": "-up"}, func(c *columnsortable.Config) {
		c.AscSuffix = "-custom"
		c.ExtraColumns = []columnsortable.ColumnType{{Name: "extra", Rows: []string{"stock"}, Class: "fa fa-sort-extra"}}
	})

	o := columnsortable.From(client.Context()).Options()
	if o.AscSuffix != "-custom" || len(o.Columns) != 4 || o.IconFor("stock") != "fa fa-sort-extra" {
		t.Errorf("options = %+v", o)
	}
}

func TestInvalidSettingsStopStartup(t *testing.T) {
	for name, env := range map[string]map[string]string{
		"format":    {"COLUMNSORTABLE_FORMATTING_FUNCTION": "shout"},
		"join":      {"COLUMNSORTABLE_JOIN_TYPE": "sideways"},
		"direction": {"COLUMNSORTABLE_DEFAULT_DIRECTION": "up"},
	} {
		_, err := laravel.New(laravel.Options{Packages: []laravel.Package{columnsortable.New()}, Env: config.NewEnv(env)})
		if !errors.Is(err, columnsortable.ErrInvalidOption) {
			t.Errorf("%s: err = %v", name, err)
		}
	}
}

func TestQueryAppendsDropThePage(t *testing.T) {
	client := app(t, nil)

	client.Get("/appends?sort=name&direction=desc&page=3&tab=x").AssertOK().
		AssertExactJSON(map[string]any{"sort": "name", "direction": "desc", "tab": "x"})
}
