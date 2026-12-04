package crosssearch_test

import (
	"context"
	"errors"
	"reflect"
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

	core "github.com/ozkanozcan/ozsuite-go/crosssearch"
	cross "github.com/ozkanozcan/ozsuite-go/laravelgo/crosssearch"
)

type Post struct {
	ID        int64     `json:"id"`
	Title     string    `json:"title"`
	Body      string    `json:"body"`
	Published bool      `json:"published"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
	Comments  []Comment `json:"comments,omitzero" model:"has_many"`
}

type Video struct {
	ID          int64     `json:"id"`
	Title       string    `json:"title"`
	Description string    `json:"description"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
}

// SearchType names videos "clip" in results.
func (Video) SearchType() string { return "clip" }

type Comment struct {
	ID        int64     `json:"id"`
	PostID    int64     `json:"post_id"`
	Body      string    `json:"body"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

var migrations = []db.Migration{
	{Name: "2026_01_01_000000_create_search_tables", Run: func(ctx context.Context) error {
		if err := schema.Create(ctx, "posts", func(t *db.Blueprint) {
			t.ID()
			t.String("title").Default("")
			t.Text("body").Default("")
			t.Boolean("published").Default(true)
			t.Timestamps()
		}); err != nil {
			return err
		}
		if err := schema.Create(ctx, "videos", func(t *db.Blueprint) {
			t.ID()
			t.String("title").Default("")
			t.Text("description").Default("")
			t.Timestamps()
		}); err != nil {
			return err
		}
		return schema.Create(ctx, "comments", func(t *db.Blueprint) {
			t.ID()
			t.Integer("post_id").Default(0)
			t.Text("body").Default("")
			t.Timestamps()
		})
	}},
}

func ts(text string) time.Time {
	v, err := time.Parse("2006-01-02 15:04:05", text)
	if err != nil {
		panic(err)
	}
	return v
}

func options(env map[string]string, configure ...func(*cross.Config)) laravel.Options {
	vars := map[string]string{"DATABASE_URL": "sqlite::memory:"}
	for k, v := range env {
		vars[k] = v
	}
	return laravel.Options{
		Drivers:    []db.Driver{sqlite.Driver},
		Packages:   []laravel.Package{cross.New(configure...)},
		Migrations: migrations,
		Env:        config.NewEnv(vars),
	}
}

func newApp(t *testing.T, env map[string]string, configure ...func(*cross.Config)) context.Context {
	t.Helper()
	return laraveltest.New(t, options(env, configure...), laraveltest.RefreshDatabase, laraveltest.Env(env)).Context()
}

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

// seeded creates, with the update time that decides the default order:
//
//	post 1  "Laravel tips"        body "eloquent and blade"   published  2024-01-01
//	post 2  "PHP news"            body "laravel 12 released"  published  2024-01-03
//	post 3  "Draft laravel"       body "laravel laravel"      draft      2024-01-05
//	video 1 "Laravel video"       description "intro"                    2024-01-02
//	video 2 "Cooking"             description "pasta"                    2024-01-04
//	comment on post 2: "great laravel post"; on post 1: "thanks"
func seeded(t *testing.T) context.Context {
	t.Helper()
	ctx := newApp(t, nil)
	posts := []Post{
		{Title: "Laravel tips", Body: "eloquent and blade", Published: true, UpdatedAt: ts("2024-01-01 10:00:00")},
		{Title: "PHP news", Body: "laravel 12 released", Published: true, UpdatedAt: ts("2024-01-03 10:00:00")},
		{Title: "Draft laravel", Body: "laravel laravel", Published: false, UpdatedAt: ts("2024-01-05 10:00:00")},
	}
	for i := range posts {
		posts[i].CreatedAt = posts[i].UpdatedAt
		must(t, model.Create(ctx, &posts[i]))
	}
	videos := []Video{
		{Title: "Laravel video", Description: "intro", UpdatedAt: ts("2024-01-02 10:00:00")},
		{Title: "Cooking", Description: "pasta", UpdatedAt: ts("2024-01-04 10:00:00")},
	}
	for i := range videos {
		videos[i].CreatedAt = videos[i].UpdatedAt
		must(t, model.Create(ctx, &videos[i]))
	}
	for _, c := range []Comment{{PostID: 2, Body: "great laravel post"}, {PostID: 1, Body: "thanks"}} {
		c.CreatedAt, c.UpdatedAt = ts("2024-01-01 00:00:00"), ts("2024-01-01 00:00:00")
		must(t, model.Create(ctx, &c))
	}
	return ctx
}

func standard() *cross.Search {
	return cross.NewSearch().
		Add(model.Query[Post](), "title", "body").
		Add(model.Query[Video](), "title", "description")
}

// summary renders results as "Type:Key" for comparing.
func summary(results []cross.Result) []string {
	out := make([]string, len(results))
	for i, r := range results {
		out[i] = r.Type + ":" + strings.TrimSpace(strings.Join([]string{keyText(r.Key)}, ""))
	}
	return out
}

func keyText(k any) string {
	switch v := k.(type) {
	case int64:
		return string(rune('0' + v))
	}
	return "?"
}

func check(t *testing.T, got []cross.Result, err error, want ...string) {
	t.Helper()
	must(t, err)
	if s := summary(got); !reflect.DeepEqual(s, want) && !(len(s) == 0 && len(want) == 0) {
		t.Errorf("got %v, want %v", s, want)
	}
}

func TestSearchesSeveralModelsInOrderOfUpdate(t *testing.T) {
	ctx := seeded(t)
	got, err := standard().Search(ctx, "laravel")
	check(t, got, err, "Post:1", "clip:1", "Post:2", "Post:3")

	post, ok := cross.As[Post](got[0])
	if !ok || post.Title != "Laravel tips" {
		t.Errorf("post = %+v %v", post, ok)
	}
	if _, ok := cross.As[Video](got[0]); ok {
		t.Error("a post is not a video")
	}
	if v := cross.Models[Video](got); len(v) != 1 || v[0].Title != "Laravel video" {
		t.Errorf("videos = %+v", v)
	}
	if got[1].Type != "clip" || got[1].Source != 1 {
		t.Errorf("result = %+v", got[1])
	}

	got, err = standard().OrderByDesc().Search(ctx, "laravel")
	check(t, got, err, "Post:3", "Post:2", "clip:1", "Post:1")
}

func TestScopesAndEmptyTerms(t *testing.T) {
	ctx := seeded(t)
	s := cross.NewSearch().
		Add(model.Query[Post]().WhereEq("published", true), "title", "body").
		Add(model.Query[Video](), "title")
	got, err := s.Search(ctx, "laravel")
	check(t, got, err, "Post:1", "clip:1", "Post:2")

	got, err = s.Search(ctx, "")
	check(t, got, err, "Post:1", "clip:1", "Post:2", "clip:2")
	got, err = s.Search(ctx, "   ")
	check(t, got, err, "Post:1", "clip:1", "Post:2", "clip:2")
}

func TestOrderByColumnAndModel(t *testing.T) {
	ctx := seeded(t)
	got, err := cross.NewSearch().
		Add(model.Query[Post](), "title").OrderBy("id").
		Add(model.Query[Video](), "title").OrderBy("id").
		Search(ctx, "laravel")
	// ordered by key: post 1 and video 1 tie and are split by their position
	check(t, got, err, "Post:1", "clip:1")

	got, err = standard().OrderByModel("clip", "Post").Search(ctx, "laravel")
	check(t, got, err, "clip:1", "Post:1", "Post:2", "Post:3")
	got, err = standard().OrderByModel("Post").Search(ctx, "laravel")
	check(t, got, err, "Post:1", "Post:2", "Post:3", "clip:1")
}

func TestOrderByRelevance(t *testing.T) {
	ctx := seeded(t)
	// post 3 has "laravel" three times, posts 1 and 2 and the video once
	got, err := standard().OrderByRelevance().Search(ctx, "laravel")
	must(t, err)
	if got[0].Type != "Post" || got[0].Key != int64(3) {
		t.Errorf("first = %s %v", got[0].Type, got[0].Key)
	}
	if len(got) != 4 {
		t.Errorf("len = %d", len(got))
	}
}

func TestMatchModes(t *testing.T) {
	ctx := seeded(t)
	// exact
	got, err := cross.NewSearch().Add(model.Query[Post](), "title").ExactMatch().Search(ctx, "PHP news")
	check(t, got, err)
	got, err = cross.NewSearch().Add(model.Query[Post](), "title").ExactMatch().Search(ctx, `"PHP news"`)
	check(t, got, err, "Post:2")
	// begin wildcard
	got, err = cross.NewSearch().Add(model.Query[Video](), "title").BeginWithWildcard(true).EndWithWildcard(false).Search(ctx, "video")
	check(t, got, err, "clip:1")
	got, err = cross.NewSearch().Add(model.Query[Video](), "title").EndWithWildcard(false).Search(ctx, "video")
	check(t, got, err)
	// ignore case on a column that LIKE would find anyway, and the lowering of the term
	got, err = cross.NewSearch().Add(model.Query[Video](), "title").IgnoreCase(true).Search(ctx, "LARAVEL")
	check(t, got, err, "clip:1")
	// don't parse: the whole input is one term
	got, err = cross.NewSearch().Add(model.Query[Post](), "title").DontParseTerm().Search(ctx, "php news")
	check(t, got, err, "Post:2")
	got, err = cross.NewSearch().Add(model.Query[Post](), "title").Search(ctx, "php news")
	check(t, got, err, "Post:2")
	got, err = cross.NewSearch().Add(model.Query[Post](), "title").DontParseTerm().Search(ctx, "news php")
	check(t, got, err)
	got, err = cross.NewSearch().Add(model.Query[Post](), "title").Search(ctx, "news php")
	check(t, got, err, "Post:2")
}

func TestEscapeLike(t *testing.T) {
	ctx := newApp(t, nil)
	for i, title := range []string{"100% sure", "100 percent"} {
		p := Post{Title: title, UpdatedAt: ts("2024-01-01 10:00:00").Add(time.Duration(i) * time.Hour)}
		must(t, model.Create(ctx, &p))
	}
	got, err := cross.Add(model.Query[Post](), "title").Search(ctx, "100%")
	check(t, got, err, "Post:1", "Post:2")
	got, err = cross.Add(model.Query[Post](), "title").EscapeLike(true).Search(ctx, "100%")
	check(t, got, err, "Post:1")
}

func TestSoundsLikeOnSQLite(t *testing.T) {
	ctx := seeded(t)
	got, err := cross.Add(model.Query[Post](), "title").SoundsLike(true).Search(ctx, "Larvel")
	// the first three letters (lar) and the last two (el) are matched
	check(t, got, err, "Post:1", "Post:3")
	_, err = cross.Add(model.Query[Post](), "comments.body").SoundsLike(true).Search(ctx, "x")
	if !errors.Is(err, cross.ErrUnsupported) {
		t.Errorf("err = %v", err)
	}
}

func TestRelationColumns(t *testing.T) {
	ctx := seeded(t)
	got, err := cross.NewSearch().Add(model.Query[Post](), "title", "comments.body").Search(ctx, "thanks")
	check(t, got, err, "Post:1")
	got, err = cross.NewSearch().Add(model.Query[Post](), "comments.body").Search(ctx, "great")
	check(t, got, err, "Post:2")
	// a model matched through its own column and a relation is listed once
	got, err = cross.NewSearch().Add(model.Query[Post](), "title", "comments.body").BeginWithWildcard(true).Search(ctx, "laravel")
	check(t, got, err, "Post:1", "Post:2", "Post:3")

	_, err = cross.NewSearch().Add(model.Query[Post](), "comments.body").OrderByRelevance().Search(ctx, "great")
	if !errors.Is(err, cross.ErrRelevanceRelation) {
		t.Errorf("relevance err = %v", err)
	}
	_, err = cross.NewSearch().Add(model.Query[Post](), "nothing.body").Search(ctx, "great")
	if err == nil || !strings.Contains(err.Error(), "Post") {
		t.Errorf("unknown relation err = %v", err)
	}
	_, err = cross.NewSearch().Add(model.Query[Post](), "comments.body").ExactMatch().IgnoreCase(true).Search(ctx, "x")
	if !errors.Is(err, cross.ErrUnsupported) {
		t.Errorf("err = %v", err)
	}
}

func TestFullTextOnSQLite(t *testing.T) {
	ctx := seeded(t)
	s := func() *cross.Search {
		return cross.NewSearch().AddFullText(model.Query[Post](), []string{"title", "body"}, cross.FullTextOptions{})
	}
	got, err := s().Search(ctx, "laravel +released")
	check(t, got, err, "Post:2")
	got, err = s().Search(ctx, "laravel -released")
	check(t, got, err, "Post:1", "Post:3")
	got, err = s().Search(ctx, "eloquent blade")
	check(t, got, err, "Post:1")
	_, err = cross.NewSearch().AddFullText(model.Query[Post](), []string{"comments.body"}, cross.FullTextOptions{}).Search(ctx, "x")
	if !errors.Is(err, cross.ErrUnsupported) {
		t.Errorf("err = %v", err)
	}
}

func TestPaginationAndCounts(t *testing.T) {
	ctx := seeded(t)
	page, err := standard().Paginate(ctx, pagination.Page{Number: 1, Size: 3}, "laravel")
	must(t, err)
	check(t, page.Items(), nil, "Post:1", "clip:1", "Post:2")
	if page.Total() != 4 || page.LastPage() != 2 || page.CurrentPage() != 1 {
		t.Errorf("total %d last %d current %d", page.Total(), page.LastPage(), page.CurrentPage())
	}
	page, err = standard().Paginate(ctx, pagination.Page{Number: 2, Size: 3}, "laravel")
	must(t, err)
	check(t, page.Items(), nil, "Post:3")

	simple, err := standard().SimplePaginate(ctx, pagination.Page{Number: 1, Size: 3}, "laravel")
	must(t, err)
	check(t, simple.Items(), nil, "Post:1", "clip:1", "Post:2")
	if !simple.HasMorePages() {
		t.Error("expected more pages")
	}

	n, err := standard().Count(ctx, "laravel")
	if err != nil || n != 4 {
		t.Errorf("count = %d, %v", n, err)
	}
	by, err := standard().CountBySource(ctx, "laravel")
	if err != nil || !reflect.DeepEqual(by, map[string]int{"Post": 3, "clip": 1}) {
		t.Errorf("by = %v, %v", by, err)
	}
	by, _ = standard().CountBySource(ctx, "pasta")
	if !reflect.DeepEqual(by, map[string]int{"Post": 0, "clip": 1}) {
		t.Errorf("by = %v", by)
	}
}

func TestAddManyNamedAndClone(t *testing.T) {
	ctx := seeded(t)
	s := cross.NewSearch().AddMany(
		cross.Of(model.Query[Post](), "title"),
		cross.Of(model.Query[Video](), "title").Named("movie").OrderBy("updated_at"),
	).BeginWithWildcard(true)
	got, err := s.Search(ctx, "laravel")
	must(t, err)
	types := []string{}
	for _, r := range got {
		types = append(types, r.Type)
	}
	// posts 1 and 3 and the video, by update time: 01-01, 01-02, 01-05
	if !reflect.DeepEqual(types, []string{"Post", "movie", "Post"}) {
		t.Errorf("types = %v", types)
	}

	c := s.Clone().OrderByDesc()
	c.Add(model.Query[Comment](), "body").BeginWithWildcard(true)
	if n, _ := s.Count(ctx, "laravel"); n != 3 {
		t.Errorf("original count = %d", n)
	}
	if n, _ := c.Count(ctx, "laravel"); n != 4 {
		t.Errorf("clone count = %d", n)
	}
	if got := s.ParseTerms(`a "b c"`); !reflect.DeepEqual(got, []string{"a", "b c"}) {
		t.Errorf("terms = %q", got)
	}
	if got := cross.TypeName[Video](); got != "clip" {
		t.Errorf("type = %q", got)
	}
}

func TestValidation(t *testing.T) {
	ctx := seeded(t)
	if _, err := cross.NewSearch().Search(ctx, "x"); !errors.Is(err, cross.ErrNoSources) {
		t.Errorf("err = %v", err)
	}
	if _, err := cross.NewSearch().Add(model.Query[Post]()).Search(ctx, "x"); !errors.Is(err, cross.ErrNoColumns) {
		t.Errorf("err = %v", err)
	}
	if _, err := cross.NewSearch().Add(model.Query[Post](), "title; drop").Search(ctx, "x"); !errors.Is(err, cross.ErrInvalidIdentifier) {
		t.Errorf("err = %v", err)
	}
	if _, err := standard().KeyCast("text); --").Search(ctx, "x"); !errors.Is(err, cross.ErrInvalidOption) {
		t.Errorf("err = %v", err)
	}
	if _, err := standard().Search(context.Background(), "x"); !errors.Is(err, cross.ErrUnsupportedDriver) {
		t.Errorf("no connection err = %v", err)
	}
}

func TestToSQL(t *testing.T) {
	ctx := seeded(t)
	sql, args, err := standard().OrderByRelevance().ToSQL(ctx, "laravel")
	must(t, err)
	for _, part := range []string{"union all", "cs_terms", "cs_union", `LIKE ?`} {
		if !strings.Contains(sql, part) {
			t.Errorf("missing %q in %s", part, sql)
		}
	}
	if len(args) == 0 {
		t.Error("no args")
	}
}

func TestTheCoreSQLRunsOnSQLite(t *testing.T) {
	ctx := seeded(t)
	type hit struct {
		Source int   `db:"cs_source"`
		Key    int64 `db:"cs_key"`
	}
	src := []core.Source{
		{Name: "post", Table: "posts", Columns: []string{"title", "body", "comments.body"}, OrderColumn: "updated_at",
			Relations: map[string]core.Relation{"comments": {Table: "comments", ForeignKey: "post_id"}}},
		{Name: "video", Table: "videos", Columns: []string{"title"}, OrderColumn: "updated_at", Where: "id > ?", Args: []any{0}},
	}
	run := func(s *core.Searcher, terms string) []hit {
		t.Helper()
		sql, args, err := s.SQL(terms)
		must(t, err)
		rows, err := db.Select[hit](ctx, sql, args...)
		if err != nil {
			t.Fatalf("%v\n%s", err, sql)
		}
		return rows
	}
	got := run(core.New(core.SQLite).AddMany(src...), "laravel")
	want := []hit{{0, 1}, {1, 1}, {0, 2}, {0, 3}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %v want %v", got, want)
	}
	// relation only
	rel := core.New(core.SQLite).Add(core.Source{Name: "post", Table: "posts", Columns: []string{"comments.body"}, Relations: src[0].Relations})
	if got := run(rel, "thanks"); !reflect.DeepEqual(got, []hit{{0, 1}}) {
		t.Errorf("relation got %v", got)
	}
	// relevance, model order and paging
	rel = core.New(core.SQLite).AddMany(src[1], core.Source{Name: "post", Table: "posts", Columns: []string{"title", "body"}, OrderColumn: "updated_at"}).
		OrderByRelevance().Paginate(2, 1)
	if got := run(rel, "laravel"); len(got) != 2 || got[0] != (hit{1, 3}) {
		t.Errorf("relevance got %v", got)
	}
	rel = core.New(core.SQLite).AddMany(src...).OrderByModel("video", "post")
	if got := run(rel, "laravel"); got[0].Source != 1 {
		t.Errorf("model order got %v", got)
	}
}

func TestConfigFromTheEnvironment(t *testing.T) {
	ctx := newApp(t, map[string]string{"CROSS_SEARCH_IGNORE_CASE": "true", "CROSS_SEARCH_PER_PAGE": "2"})
	cfg := cross.From(ctx).Config
	if !cfg.IgnoreCase || cfg.PerPage != 2 || !cfg.EndWildcard || !cfg.ParseTerms || cfg.BeginWildcard || cfg.EscapeLike {
		t.Errorf("config = %+v", cfg)
	}
	for i := range 3 {
		p := Post{Title: "Laravel " + string(rune('a'+i)), UpdatedAt: ts("2024-01-01 10:00:00").Add(time.Duration(i) * time.Hour)}
		must(t, model.Create(ctx, &p))
	}
	got, err := cross.Add(model.Query[Post](), "title").Search(ctx, "LARAVEL")
	must(t, err)
	if len(got) != 3 {
		t.Errorf("ignore case from env: %d", len(got))
	}
	// a page without a size uses the configured size
	page, err := cross.Add(model.Query[Post](), "title").Paginate(ctx, pagination.Page{}, "laravel")
	must(t, err)
	if page.PerPage() != 2 || len(page.Items()) != 2 || page.Total() != 3 {
		t.Errorf("page = %d %d %d", page.PerPage(), len(page.Items()), page.Total())
	}
	// the search can turn the default off again
	got, err = cross.Add(model.Query[Post](), "title").IgnoreCase(false).Search(ctx, "LARAVEL")
	must(t, err)
	if len(got) != 3 { // SQLite LIKE ignores ASCII case anyway
		t.Errorf("len = %d", len(got))
	}
}

func TestConfigErrorsAndCustomisation(t *testing.T) {
	for name, env := range map[string]map[string]string{
		"page size zero":   {"CROSS_SEARCH_PER_PAGE": "0"},
		"not a number":     {"CROSS_SEARCH_PER_PAGE": "many"},
		"not a bool":       {"CROSS_SEARCH_IGNORE_CASE": "maybe"},
		"bool as a number": {"CROSS_SEARCH_BEGIN_WILDCARD": "2"},
	} {
		app, err := laravel.New(options(env))
		if err == nil {
			if r, ok := any(app).(interface{ Close() error }); ok {
				_ = r.Close()
			}
			t.Errorf("%s: expected an error", name)
		}
	}

	ctx := newApp(t, nil, func(c *cross.Config) { c.BeginWildcard = true; c.EndWildcard = false })
	p := Post{Title: "xx laravel", UpdatedAt: ts("2024-01-01 10:00:00")}
	must(t, model.Create(ctx, &p))
	got, err := cross.Add(model.Query[Post](), "title").Search(ctx, "laravel")
	check(t, got, err, "Post:1")
}

func TestWorksWithoutThePackage(t *testing.T) {
	opts := options(nil)
	opts.Packages = nil
	ctx := laraveltest.New(t, opts, laraveltest.RefreshDatabase).Context()
	p := Post{Title: "Laravel", UpdatedAt: ts("2024-01-01 10:00:00")}
	must(t, model.Create(ctx, &p))
	got, err := cross.Add(model.Query[Post](), "title").Search(ctx, "lara")
	check(t, got, err, "Post:1")
}
