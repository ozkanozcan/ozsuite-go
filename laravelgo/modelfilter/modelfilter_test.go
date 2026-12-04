package modelfilter_test

import (
	"context"
	"net/url"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/db"
	"go.laravel.com/db/sqlite"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"
	"go.laravel.com/pagination"
	"go.laravel.com/schema"

	"github.com/ozkanozcan/ozsuite-go/laravelgo/modelfilter"
)

type Author struct {
	ID        int64     `json:"id"`
	Name      string    `json:"name"`
	CompanyID int64     `json:"company_id"`
	Age       int64     `json:"age"`
	Posts     []Post    `json:"posts,omitzero" model:"has_many"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

type Post struct {
	ID        int64     `json:"id"`
	AuthorID  int64     `json:"author_id"`
	Title     string    `json:"title"`
	Votes     int64     `json:"votes"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

func postFilter() *modelfilter.Filter[Post] {
	return modelfilter.NewFilter[Post]().
		Method("title", func(q *model.Builder[Post], v any) *model.Builder[Post] {
			text, _ := modelfilter.String(v)
			return modelfilter.WhereLike(q, "title", text)
		}).
		Method("votes", func(q *model.Builder[Post], v any) *model.Builder[Post] {
			n, _ := modelfilter.Int(v)
			return q.WhereGe("votes", n)
		})
}

func (*Author) ModelFilter() *modelfilter.Filter[Author] {
	f := modelfilter.NewFilter[Author]().
		Method("name", func(q *model.Builder[Author], v any) *model.Builder[Author] {
			text, _ := modelfilter.String(v)
			return modelfilter.WhereLike(q, "name", text)
		}).
		Method("company", func(q *model.Builder[Author], v any) *model.Builder[Author] {
			n, _ := modelfilter.Int(v)
			return q.WhereEq("company_id", n)
		}).
		Method("minAge", func(q *model.Builder[Author], v any) *model.Builder[Author] {
			n, _ := modelfilter.Int(v)
			return q.WhereGe("age", n)
		}).
		Method("secret", func(q *model.Builder[Author], _ any) *model.Builder[Author] { return q.WhereEq("id", -1) }).
		BlacklistMethod("secret")
	return modelfilter.WhereHas(f, "posts", "posts",
		modelfilter.NewRelationSpec[Post]().Key("post_title", "title").Keys("votes").Filter(postFilter()))
}

// Plain has no ModelFilter method.
type Plain struct {
	ID int64 `json:"id"`
}

var migrations = []db.Migration{
	{Name: "2026_01_01_000000_create_filter_tables", Run: func(ctx context.Context) error {
		if err := schema.Create(ctx, "authors", func(t *db.Blueprint) {
			t.ID()
			t.String("name")
			t.BigInteger("company_id")
			t.BigInteger("age")
			t.Timestamps()
		}); err != nil {
			return err
		}
		return schema.Create(ctx, "posts", func(t *db.Blueprint) {
			t.ID()
			t.BigInteger("author_id")
			t.String("title")
			t.BigInteger("votes")
			t.Timestamps()
		})
	}},
}

func options(env map[string]string, configure ...func(*modelfilter.Config)) laravel.Options {
	vars := map[string]string{"DATABASE_URL": "sqlite::memory:"}
	for k, v := range env {
		vars[k] = v
	}
	return laravel.Options{
		Drivers:    []db.Driver{sqlite.Driver},
		Packages:   []laravel.Package{modelfilter.New(configure...)},
		Migrations: migrations,
		Env:        config.NewEnv(vars),
	}
}

func newApp(t *testing.T, env map[string]string, configure ...func(*modelfilter.Config)) *laraveltest.Client {
	t.Helper()
	return laraveltest.New(t, options(env, configure...), laraveltest.RefreshDatabase, laraveltest.Env(env))
}

func seed(t *testing.T, ctx context.Context) {
	t.Helper()
	authors := []*Author{
		{Name: "Ada Lovelace", CompanyID: 1, Age: 36},
		{Name: "Grace Hopper", CompanyID: 1, Age: 85},
		{Name: "Linus Torvalds", CompanyID: 2, Age: 55},
	}
	for _, a := range authors {
		if err := model.Create(ctx, a); err != nil {
			t.Fatal(err)
		}
	}
	posts := []*Post{
		{AuthorID: authors[0].ID, Title: "Notes on the engine", Votes: 50},
		{AuthorID: authors[0].ID, Title: "A quiet day", Votes: 2},
		{AuthorID: authors[1].ID, Title: "Compilers", Votes: 99},
	}
	for _, p := range posts {
		if err := model.Create(ctx, p); err != nil {
			t.Fatal(err)
		}
	}
}

func names(t *testing.T, ctx context.Context, f *modelfilter.Filtered[Author], err error) []string {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
	rows, err := f.Get(ctx)
	if err != nil {
		t.Fatal(err)
	}
	out := make([]string, 0, len(rows))
	for _, r := range rows {
		out = append(out, r.Name)
	}
	slices.Sort(out)
	return out
}

func of(input map[string]any) (*modelfilter.Filtered[Author], error) {
	return modelfilter.Of[Author](modelfilter.InputFromMap(input))
}

func check(t *testing.T, got, want any) {
	t.Helper()
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %#v, want %#v", got, want)
	}
}

func TestInputKeysCallTheMatchingMethods(t *testing.T) {
	ctx := newApp(t, nil).Context()
	seed(t, ctx)
	f, err := of(map[string]any{"name": "grace"})
	check(t, names(t, ctx, f, err), []string{"Grace Hopper"})
	f, err = of(map[string]any{"company_id": 1, "min_age": "50"})
	check(t, names(t, ctx, f, err), []string{"Grace Hopper"})
	f, err = of(map[string]any{"company_id": "2"})
	check(t, names(t, ctx, f, err), []string{"Linus Torvalds"})
	f, err = of(nil)
	check(t, len(names(t, ctx, f, err)), 3)
}

func TestEmptyInputAndBlacklistedMethodsAreIgnored(t *testing.T) {
	ctx := newApp(t, nil).Context()
	seed(t, ctx)
	f, err := of(map[string]any{"name": "", "company_id": nil, "min_age": []string{}, "secret": 1, "unknown": 5})
	if err != nil {
		t.Fatal(err)
	}
	check(t, f.Input.Keys(), []string{"secret", "unknown"})
	check(t, len(names(t, ctx, f, err)), 3)
}

func TestAModelWithoutAFilterIsRefused(t *testing.T) {
	if _, err := modelfilter.Of[Plain](nil); err != modelfilter.ErrNotFilterable {
		t.Errorf("err = %v", err)
	}
}

func TestARelationFilterAddsAnExistsSubquery(t *testing.T) {
	ctx := newApp(t, nil).Context()
	seed(t, ctx)
	cases := []struct {
		input map[string]any
		want  []string
	}{
		{map[string]any{"post_title": "engine"}, []string{"Ada Lovelace"}},
		{map[string]any{"post_title": "compilers"}, []string{"Grace Hopper"}},
		// Both related keys must hold on the same post.
		{map[string]any{"post_title": "quiet", "votes": 10}, []string{}},
		{map[string]any{"post_title": "quiet", "votes": 1}, []string{"Ada Lovelace"}},
		{map[string]any{"company_id": 1, "votes": 60}, []string{"Grace Hopper"}},
		{map[string]any{"company_id": 2, "votes": 1}, []string{}},
	}
	for _, c := range cases {
		f, err := of(c.input)
		check(t, names(t, ctx, f, err), c.want)
	}
}

func TestRelationsCanBeDisabledAndLocalConstraintsApplyWithoutInput(t *testing.T) {
	ctx := newApp(t, nil).Context()
	seed(t, ctx)
	base := (*Author)(nil).ModelFilter()

	f := modelfilter.Using(base.Clone().DisableRelations(), modelfilter.InputFromMap(map[string]any{"post_title": "engine"}))
	check(t, len(names(t, ctx, f, nil)), 3)

	popular := modelfilter.Related(base.Clone(), "posts", "posts", func(q *model.Builder[Post]) *model.Builder[Post] {
		return q.WhereGe("votes", 90)
	})
	check(t, names(t, ctx, modelfilter.Using(popular, nil), nil), []string{"Grace Hopper"})

	spec := modelfilter.NewRelationSpec[Post]().Keys("title").Filter(postFilter()).
		Setup(func(q *model.Builder[Post]) *model.Builder[Post] { return q.WhereGe("votes", 10) }).
		AddRelated(func(in *modelfilter.Input) func(*model.Builder[Post]) *model.Builder[Post] {
			v, ok := in.Get("min_votes")
			if !ok {
				return nil
			}
			n, _ := modelfilter.Int(v)
			return func(q *model.Builder[Post]) *model.Builder[Post] { return q.WhereGe("votes", n) }
		})
	combined := modelfilter.WhereHas(modelfilter.NewFilter[Author](), "posts", "posts", spec)
	check(t, names(t, ctx, modelfilter.Using(combined, modelfilter.InputFromMap(map[string]any{"title": "o", "min_votes": 60})), nil), []string{"Grace Hopper"})
	check(t, names(t, ctx, modelfilter.Using(combined, modelfilter.InputFromMap(map[string]any{"title": "o"})), nil), []string{"Ada Lovelace", "Grace Hopper"})
}

func TestSetupScopesEveryFilter(t *testing.T) {
	ctx := newApp(t, nil).Context()
	seed(t, ctx)
	adults := (*Author)(nil).ModelFilter().Clone().Setup(func(q *model.Builder[Author], in *modelfilter.Input) *model.Builder[Author] {
		in.Set("min_age", 50)
		return q
	})
	f := modelfilter.Using(adults, modelfilter.InputFromMap(map[string]any{"company_id": 1}))
	check(t, names(t, ctx, f, nil), []string{"Grace Hopper"})
}

func TestPaginationKeepsTheFiltersInThePageLinks(t *testing.T) {
	ctx := newApp(t, nil).Context()
	seed(t, ctx)
	f, err := of(map[string]any{"company_id": 1, "name": "", "tags": []string{"a", "b"}})
	if err != nil {
		t.Fatal(err)
	}
	f.Scope(func(q *model.Builder[Author]) *model.Builder[Author] { return q.OrderBy("id") })
	page, err := f.PaginateFilter(ctx, pagination.Page{Number: 1, Size: 1})
	if err != nil {
		t.Fatal(err)
	}
	if len(page.Items()) != 1 || page.Items()[0].Name != "Ada Lovelace" {
		t.Fatalf("items = %+v", page.Items())
	}
	next, err := url.QueryUnescape(page.NextPageURL())
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"company_id=1", "page=2", "tags[0]=a"} {
		if !strings.Contains(next, want) {
			t.Errorf("next page url %q lacks %q", next, want)
		}
	}
	if strings.Contains(next, "name=") {
		t.Errorf("the empty name is in %q", next)
	}
	simple, err := f.SimplePaginateFilter(ctx, pagination.Page{Number: 1, Size: 1})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(simple.NextPageURL(), "company_id=1") {
		t.Errorf("simple next = %q", simple.NextPageURL())
	}
}

func TestThePageSizeComesFromTheConfig(t *testing.T) {
	ctx := newApp(t, map[string]string{"PAGINATION_LIMIT_DEFAULT": "2"}).Context()
	seed(t, ctx)
	f, _ := of(nil)
	page, err := f.PaginateFilter(ctx, pagination.Page{})
	if err != nil {
		t.Fatal(err)
	}
	check(t, len(page.Items()), 2)
	page, err = f.PaginateFilter(ctx, pagination.Page{Size: 3})
	if err != nil {
		t.Fatal(err)
	}
	check(t, len(page.Items()), 3)
}

func TestTheDefaultsApplyWithoutThePackage(t *testing.T) {
	check(t, modelfilter.ConfigFrom(context.Background()), modelfilter.DefaultConfig())
	check(t, modelfilter.DefaultConfig().PaginateLimit, 15)
}

func TestRegisterReadsTheEnvironmentAndConfigureFunctions(t *testing.T) {
	ctx := newApp(t, map[string]string{
		"PAGINATION_LIMIT_DEFAULT": "30", "ELOQUENTFILTER_PATH": "x/filters", "ELOQUENTFILTER_MODEL_IMPORT": "m/models",
		"ELOQUENTFILTER_STUB": "s.stub",
	}, func(c *modelfilter.Config) { c.PaginateLimit = 7 }).Context()
	check(t, modelfilter.From(ctx).Config, modelfilter.Config{PaginateLimit: 7, Path: "x/filters", ModelImport: "m/models", Stub: "s.stub"})
}

func TestRegisterFails(t *testing.T) {
	for name, tt := range map[string]struct {
		env  map[string]string
		want string
	}{
		"bad number": {map[string]string{"PAGINATION_LIMIT_DEFAULT": "many"}, "PAGINATION_LIMIT_DEFAULT"},
		"zero limit": {map[string]string{"PAGINATION_LIMIT_DEFAULT": "0"}, "at least 1"},
	} {
		t.Run(name, func(t *testing.T) {
			_, err := laravel.New(options(tt.env))
			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Errorf("error = %v, want %q", err, tt.want)
			}
		})
	}
}

func TestRegisterRefusesAnEmptyPath(t *testing.T) {
	_, err := laravel.New(options(nil, func(c *modelfilter.Config) { c.Path = "" }))
	if err == nil || !strings.Contains(err.Error(), "path is empty") {
		t.Errorf("error = %v", err)
	}
}

func TestTheLikeHelpers(t *testing.T) {
	ctx := newApp(t, nil).Context()
	seed(t, ctx)
	count := func(q *model.Builder[Author]) int {
		n, err := q.Count(ctx)
		if err != nil {
			t.Fatal(err)
		}
		return n
	}
	check(t, count(modelfilter.WhereLike(model.Query[Author](), "name", "ovel")), 1)
	check(t, count(modelfilter.WhereBeginsWith(model.Query[Author](), "name", "Grace")), 1)
	check(t, count(modelfilter.WhereEndsWith(model.Query[Author](), "name", "Hopper")), 1)
	check(t, count(modelfilter.WhereEndsWith(model.Query[Author](), "name", "Grace")), 0)
}

func read(t *testing.T, base string, elem ...string) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(append([]string{base}, elem...)...))
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func exists(base string, elem ...string) bool {
	_, err := os.Stat(filepath.Join(append([]string{base}, elem...)...))
	return err == nil
}

func commandApp(t *testing.T, env map[string]string) (*laraveltest.Client, string) {
	t.Helper()
	base := t.TempDir()
	vars := map[string]string{"APP_BASE_PATH": base}
	for k, v := range env {
		vars[k] = v
	}
	return newApp(t, vars), base
}

func TestModelFilterWritesAFilter(t *testing.T) {
	app, base := commandApp(t, nil)
	if err := os.WriteFile(filepath.Join(base, "go.mod"), []byte("module example.com/shop\n\ngo 1.27\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	app.Command("model:filter user").AssertSuccessful().AssertErrorOutputContains("UserFilter Created Successfully!")
	src := read(t, base, "app", "filters", "user_filter.go")
	for _, want := range []string{
		"package filters",
		`"example.com/shop/app/models"`,
		"func NewUserFilter() *modelfilter.Filter[models.User] {",
		"return modelfilter.NewFilter[models.User]()",
	} {
		if !strings.Contains(src, want) {
			t.Errorf("filter lacks %q:\n%s", want, src)
		}
	}
	app.Command("model:filter Admin/ReportFilter").AssertSuccessful()
	nested := read(t, base, "app", "filters", "admin", "report_filter.go")
	if !strings.Contains(nested, "package admin") || !strings.Contains(nested, "NewReportFilter") {
		t.Errorf("nested filter:\n%s", nested)
	}
}

func TestModelFilterRefusesToOverwriteWithoutForce(t *testing.T) {
	app, base := commandApp(t, nil)
	path := filepath.Join(base, "app", "filters", "user_filter.go")
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("// mine\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	app.Command("model:filter User").AssertFailed().AssertErrorOutputContains("Already Exists!")
	check(t, read(t, base, "app", "filters", "user_filter.go"), "// mine\n")
	app.Command("model:filter User --force").AssertSuccessful()
	if !strings.Contains(read(t, base, "app", "filters", "user_filter.go"), "func NewUserFilter()") {
		t.Error("the file was not overwritten")
	}
	app.Command("model:filter ../Evil").AssertFailed().AssertErrorOutputContains("invalid filter name")
	if exists(base, "app", "Evil_filter.go") {
		t.Error("a file escaped the directory")
	}
}

func TestModelFilterHonoursTheConfiguredPathsAndStub(t *testing.T) {
	app, base := commandApp(t, map[string]string{
		"ELOQUENTFILTER_PATH": "internal/queryfilters", "ELOQUENTFILTER_MODEL_IMPORT": "example.com/x/entities",
		"ELOQUENTFILTER_STUB": "stubs/filter.stub",
	})
	if err := os.MkdirAll(filepath.Join(base, "stubs"), 0o755); err != nil {
		t.Fatal(err)
	}
	stub := "package {{package}} // {{class}} {{function}} {{model_import}} {{model_package}}.{{model}}\n"
	if err := os.WriteFile(filepath.Join(base, "stubs", "filter.stub"), []byte(stub), 0o644); err != nil {
		t.Fatal(err)
	}
	app.Command("model:filter Post").AssertSuccessful()
	check(t, read(t, base, "internal", "queryfilters", "post_filter.go"),
		"package queryfilters // PostFilter NewPostFilter example.com/x/entities entities.Post\n")
}

func TestAMissingStubFailsTheCommand(t *testing.T) {
	app, base := commandApp(t, map[string]string{"ELOQUENTFILTER_STUB": "nope.stub"})
	app.Command("model:filter Post").AssertFailed().AssertErrorOutputContains("does not exist or is unreadable")
	if exists(base, "app", "filters", "post_filter.go") {
		t.Error("a file was written")
	}
}
