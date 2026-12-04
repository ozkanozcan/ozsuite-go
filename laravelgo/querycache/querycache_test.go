package querycache_test

import (
	"context"
	"strings"
	"testing"
	"time"

	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/db"
	"go.laravel.com/db/sqlite"
	"go.laravel.com/event"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"
	"go.laravel.com/pagination"
	"go.laravel.com/schema"

	qc "github.com/ozkanozcan/ozsuite-go/laravelgo/querycache"
)

// Post has no settings: only the base tag (its name) is there.
type Post struct {
	ID        int64     `json:"id"`
	Title     string    `json:"title"`
	Views     int64     `json:"views"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

// Page has every setting: a lifetime, tags, a prefix, a store and plain keys.
type Page struct {
	ID        int64     `json:"id"`
	Title     string    `json:"title"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

func (Page) QueryCache() qc.Settings {
	return qc.Settings{
		For:      qc.Minutes(10),
		Tags:     []string{"pages"},
		Prefix:   "page",
		Store:    "memory",
		PlainKey: true,
	}
}

func (p Page) CacheTagsToInvalidateOnUpdate(string) []string {
	return []string{"Page", "page:" + string(rune('0'+p.ID))}
}

// Ghost names no tag to flush.
type Ghost struct {
	ID        int64     `json:"id"`
	Name      string    `json:"name"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

func (Ghost) CacheTagsToInvalidateOnUpdate(string) []string { return nil }

var migrations = []db.Migration{
	{Name: "2026_01_01_000000_create_querycache_tables", Run: func(ctx context.Context) error {
		if err := schema.Create(ctx, "posts", func(t *db.Blueprint) {
			t.ID()
			t.String("title")
			t.BigInteger("views").Default(0)
			t.Timestamps()
		}); err != nil {
			return err
		}
		if err := schema.Create(ctx, "pages", func(t *db.Blueprint) {
			t.ID()
			t.String("title")
			t.Timestamps()
		}); err != nil {
			return err
		}
		return schema.Create(ctx, "ghosts", func(t *db.Blueprint) {
			t.ID()
			t.String("name")
			t.Timestamps()
		})
	}},
}

func client(t *testing.T, env map[string]string, options ...qc.Option) *laraveltest.Client {
	t.Helper()
	vars := map[string]string{"DATABASE_URL": "sqlite::memory:"}
	for k, v := range env {
		vars[k] = v
	}
	options = append(options, qc.Observe[Post](), qc.Observe[Page](), qc.Observe[Ghost]())
	return laraveltest.New(t, laravel.Options{
		Drivers:    []db.Driver{sqlite.Driver},
		Packages:   []laravel.Package{qc.New(options...)},
		Migrations: migrations,
		Env:        config.NewEnv(vars),
	}, laraveltest.RefreshDatabase, laraveltest.Env(env))
}

func app(t *testing.T, env map[string]string, options ...qc.Option) context.Context {
	return client(t, env, options...).Context()
}

// quiet writes a post without dispatching events, so nothing flushes.
func quiet(t *testing.T, ctx context.Context, title string, views int64) Post {
	t.Helper()
	p := Post{Title: title, Views: views}
	if err := model.Create(event.Muted(ctx), &p); err != nil {
		t.Fatal(err)
	}
	return p
}

func wipe(t *testing.T, ctx context.Context) {
	t.Helper()
	if _, err := db.Table("posts").Delete(ctx); err != nil {
		t.Fatal(err)
	}
}

func posts() *model.Builder[Post] { return model.Query[Post]().OrderBy("id") }

func titles(p []Post) string {
	var out []string
	for _, x := range p {
		out = append(out, x.Title)
	}
	return strings.Join(out, ",")
}

func must[T any](t *testing.T) func(T, error) T {
	return func(v T, err error) T {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
		return v
	}
}

func TestCachedQueryDoesNotSeeLaterWrites(t *testing.T) {
	ctx := app(t, nil)
	quiet(t, ctx, "first", 1)
	get := must[[]Post](t)

	if got := titles(get(qc.From(posts()).CacheFor(qc.Seconds(60)).Get(ctx))); got != "first" {
		t.Fatal(got)
	}
	quiet(t, ctx, "second", 2)
	if got := titles(get(qc.From(posts()).CacheFor(qc.Seconds(60)).Get(ctx))); got != "first" {
		t.Fatalf("not served from the cache: %q", got)
	}
	if got := titles(get(posts().Get(ctx))); got != "first,second" {
		t.Fatalf("plain query: %q", got)
	}
	if got := titles(get(qc.From(posts()).CacheFor(qc.Seconds(60)).DontCache().Get(ctx))); got != "first,second" {
		t.Fatalf("DontCache: %q", got)
	}
}

func TestQueryWithoutALifetimeRunsEveryTime(t *testing.T) {
	ctx := app(t, nil)
	quiet(t, ctx, "first", 1)
	q := qc.From(posts())
	if !q.ShouldAvoidCache(ctx) {
		t.Fatal("should avoid")
	}
	if n := must[int](t)(q.Count(ctx)); n != 1 {
		t.Fatal(n)
	}
	quiet(t, ctx, "second", 2)
	if n := must[int](t)(q.Count(ctx)); n != 2 {
		t.Fatal(n)
	}
	if qc.From(posts()).CacheFor(qc.Seconds(10)).ShouldAvoidCache(ctx) || qc.From(posts()).CacheForever().ShouldAvoidCache(ctx) {
		t.Fatal("should cache")
	}
}

func TestDifferentQueriesAreDifferentEntries(t *testing.T) {
	ctx := app(t, nil)
	a := quiet(t, ctx, "a", 1)
	b := quiet(t, ctx, "b", 2)
	get := must[[]Post](t)
	onlyA := get(qc.From(posts().WhereEq("id", a.ID)).CacheFor(qc.Seconds(60)).Get(ctx))
	onlyB := get(qc.From(posts().WhereEq("id", b.ID)).CacheFor(qc.Seconds(60)).Get(ctx))
	if titles(onlyA) != "a" || titles(onlyB) != "b" {
		t.Fatal(titles(onlyA), titles(onlyB))
	}
}

func TestFlushingATagRefreshesTheCache(t *testing.T) {
	ctx := app(t, nil)
	quiet(t, ctx, "first", 1)
	query := func() *qc.Query[Post] {
		return qc.From(posts()).CacheFor(qc.Seconds(60)).CacheTags("homepage")
	}
	count := func() int { return must[int](t)(query().Count(ctx)) }

	if count() != 1 {
		t.Fatal("first")
	}
	quiet(t, ctx, "second", 2)
	if count() != 1 {
		t.Fatal("not cached")
	}
	if err := qc.FlushTag(ctx, "unrelated"); err != nil || count() != 1 {
		t.Fatal("unrelated tag flushed the entry", err)
	}
	if n, err := qc.Flush(ctx, "homepage"); err != nil || n != 1 {
		t.Fatal(n, err)
	}
	if count() != 2 {
		t.Fatal("homepage flush")
	}
	quiet(t, ctx, "third", 3)
	if count() != 2 {
		t.Fatal("cached again")
	}
	if err := qc.FlushTag(ctx, "Post"); err != nil || count() != 3 {
		t.Fatal("base tag flush", err)
	}
}

func TestAQueryCanFlushItsOwnTags(t *testing.T) {
	ctx := app(t, nil)
	quiet(t, ctx, "first", 1)
	q := qc.From(posts()).CacheFor(qc.Seconds(60)).AppendCacheTags("a").AppendCacheTags("b")
	if must[int](t)(q.Count(ctx)) != 1 {
		t.Fatal("first")
	}
	quiet(t, ctx, "second", 2)
	if must[int](t)(q.Count(ctx)) != 1 {
		t.Fatal("cached")
	}
	if n := must[int](t)(q.FlushQueryCache(ctx)); n != 3 {
		t.Fatalf("flushed %d tags, want a, b and the base tag", n)
	}
	if must[int](t)(q.Count(ctx)) != 2 {
		t.Fatal("after flush")
	}
}

func TestModelEventsFlushTheModelCache(t *testing.T) {
	ctx := app(t, nil)
	get := func() string {
		return titles(must[[]Post](t)(qc.From(posts()).CacheFor(qc.Seconds(60)).Get(ctx)))
	}
	first := Post{Title: "first", Views: 1}
	if err := model.Create(ctx, &first); err != nil {
		t.Fatal(err)
	}
	if get() != "first" {
		t.Fatal("seed")
	}

	second := Post{Title: "second", Views: 2}
	if err := model.Create(ctx, &second); err != nil { // Created.
		t.Fatal(err)
	}
	if got := get(); got != "first,second" {
		t.Fatalf("created: %q", got)
	}

	if err := model.Update(ctx, &second, db.Values{"title": "renamed"}); err != nil { // Updated.
		t.Fatal(err)
	}
	if got := get(); got != "first,renamed" {
		t.Fatalf("updated: %q", got)
	}

	if err := model.Delete(ctx, &first); err != nil { // Deleted.
		t.Fatal(err)
	}
	if got := get(); got != "renamed" {
		t.Fatalf("deleted: %q", got)
	}
}

func TestWritesWithoutEventsFlushOnlyWhenAsked(t *testing.T) {
	ctx := app(t, nil)
	post := quiet(t, ctx, "first", 1)
	count := func() int { return must[int](t)(qc.From(posts()).CacheFor(qc.Seconds(60)).Count(ctx)) }
	if count() != 1 {
		t.Fatal("seed")
	}
	quiet(t, ctx, "second", 2)
	if count() != 1 {
		t.Fatal("cached")
	}
	if n, err := qc.FlushModel(ctx, post); err != nil || n != 1 {
		t.Fatal(n, err)
	}
	if count() != 2 {
		t.Fatal("after FlushModel")
	}
}

func TestFirstFindAndFindManyAreCached(t *testing.T) {
	ctx := app(t, nil)
	a := quiet(t, ctx, "a", 1)
	b := quiet(t, ctx, "b", 2)
	q := func() *qc.Query[Post] { return qc.From(posts()).CacheFor(qc.Seconds(60)) }

	if must[Post](t)(q().First(ctx)).Title != "a" || must[Post](t)(q().Find(ctx, b.ID)).Title != "b" {
		t.Fatal("first and find")
	}
	if _, err := q().Find(ctx, int64(999)); !db.IsNotFound(err) {
		t.Fatalf("missing: %v", err)
	}
	if titles(must[[]Post](t)(q().FindMany(ctx, []int64{a.ID, b.ID}))) != "a,b" {
		t.Fatal("find many")
	}

	wipe(t, ctx)
	if must[Post](t)(q().First(ctx)).Title != "a" || must[Post](t)(q().Find(ctx, b.ID)).Title != "b" {
		t.Fatal("hits were not cached")
	}
	if _, err := q().Find(ctx, int64(999)); !db.IsNotFound(err) {
		t.Fatalf("cached miss: %v", err)
	}
	if len(must[[]Post](t)(q().FindMany(ctx, []int64{a.ID, b.ID}))) != 2 {
		t.Fatal("find many not cached")
	}
	// A key never asked is a different entry, so it sees the empty table.
	if _, err := q().Find(ctx, a.ID+1000); !db.IsNotFound(err) {
		t.Fatal(err)
	}
}

func TestAggregatesAndColumnsAreCached(t *testing.T) {
	ctx := app(t, nil)
	quiet(t, ctx, "a", 10)
	quiet(t, ctx, "b", 30)
	q := func() *qc.Query[Post] { return qc.From(posts()).CacheFor(qc.Seconds(60)) }

	check := func() {
		t.Helper()
		if must[int](t)(q().Count(ctx)) != 2 || !must[bool](t)(q().Exists(ctx)) {
			t.Fatal("count/exists")
		}
		if must[int64](t)(q().Sum[int64](ctx, "views")) != 40 ||
			must[int64](t)(q().Min[int64](ctx, "views")) != 10 ||
			must[int64](t)(q().Max[int64](ctx, "views")) != 30 ||
			must[float64](t)(q().Avg[float64](ctx, "views")) != 20 {
			t.Fatal("aggregates")
		}
		if strings.Join(must[[]string](t)(q().Pluck[string](ctx, "title")), ",") != "a,b" ||
			must[string](t)(q().Value[string](ctx, "title")) != "a" {
			t.Fatal("pluck/value")
		}
	}
	check()
	wipe(t, ctx)
	if must[int](t)(posts().Count(ctx)) != 0 {
		t.Fatal("wipe")
	}
	check() // all from the cache
}

func TestPaginateAndSimplePaginateAreCached(t *testing.T) {
	ctx := app(t, nil)
	for i := range 5 {
		quiet(t, ctx, "post "+string(rune('a'+i)), int64(i))
	}
	page := pagination.Page{Number: 1, Size: 2}
	q := func() *qc.Query[Post] { return qc.From(posts()).CacheFor(qc.Seconds(60)) }

	p := must[*pagination.Paginator[Post]](t)(q().Paginate(ctx, page))
	s := must[*pagination.SimplePaginator[Post]](t)(q().SimplePaginate(ctx, page))
	if len(p.Items()) != 2 || p.Total() != 5 || !s.HasMorePages() || len(s.Items()) != 2 {
		t.Fatal("first read", len(p.Items()), p.Total())
	}
	wipe(t, ctx)
	p = must[*pagination.Paginator[Post]](t)(q().Paginate(ctx, page))
	s = must[*pagination.SimplePaginator[Post]](t)(q().SimplePaginate(ctx, page))
	if len(p.Items()) != 2 || p.Total() != 5 || len(s.Items()) != 2 {
		t.Fatal("not cached")
	}
	// An uncached page 9 sees the empty table.
	empty := must[*pagination.Paginator[Post]](t)(q().Paginate(ctx, pagination.Page{Number: 9, Size: 2}))
	if len(empty.Items()) != 0 || empty.Total() != 0 {
		t.Fatal("page 9")
	}
}

func TestCachedUsesTheModelSettings(t *testing.T) {
	ctx := app(t, nil)
	if err := model.Create(event.Muted(ctx), &Page{Title: "about"}); err != nil {
		t.Fatal(err)
	}
	q := qc.From(model.Query[Page]()).Cached()
	opts := must[*qc.Cache](t)(q.Options(ctx))
	if opts.GetCacheFor() != qc.Minutes(10) || strings.Join(opts.GetCacheTags(), ",") != "pages" ||
		strings.Join(opts.GetCacheBaseTags(), ",") != "Page" || opts.GetCachePrefix() != "page" || !opts.ShouldUsePlainKey() {
		t.Fatalf("options: %+v", opts)
	}
	key := must[string](t)(q.CacheKey(ctx, "get"))
	if !strings.HasPrefix(key, "page:|get||select ") {
		t.Fatalf("key = %q", key)
	}
	if n := must[int](t)(q.Count(ctx)); n != 1 {
		t.Fatal(n)
	}
	if err := model.Create(event.Muted(ctx), &Page{Title: "contact"}); err != nil {
		t.Fatal(err)
	}
	if must[int](t)(qc.From(model.Query[Page]()).Cached().Count(ctx)) != 1 {
		t.Fatal("not cached")
	}
	// Observer: CacheTagsToInvalidateOnUpdate names the tags to flush.
	if err := model.Create(ctx, &Page{Title: "faq"}); err != nil {
		t.Fatal(err)
	}
	if n := must[int](t)(qc.From(model.Query[Page]()).Cached().Count(ctx)); n != 3 {
		t.Fatalf("after create: %d", n)
	}
}

func TestCachedWithoutAnyLifetimeDoesNotCache(t *testing.T) {
	ctx := app(t, nil)
	quiet(t, ctx, "first", 1)
	if !qc.From(posts()).Cached().ShouldAvoidCache(ctx) {
		t.Fatal("should avoid")
	}
	if must[int](t)(qc.From(posts()).Cached().Count(ctx)) != 1 {
		t.Fatal("seed")
	}
	quiet(t, ctx, "second", 2)
	if must[int](t)(qc.From(posts()).Cached().Count(ctx)) != 2 {
		t.Fatal("cached")
	}
}

func TestTTLVariableIsTheDefaultLifetime(t *testing.T) {
	ctx := app(t, map[string]string{"QUERY_CACHE_TTL": "120"})
	quiet(t, ctx, "first", 1)
	opts := must[*qc.Cache](t)(qc.From(posts()).Cached().Options(ctx))
	if opts.GetCacheFor() != qc.Seconds(120) {
		t.Fatal(opts.GetCacheFor())
	}
	if must[int](t)(qc.From(posts()).Cached().Count(ctx)) != 1 {
		t.Fatal("seed")
	}
	quiet(t, ctx, "second", 2)
	if must[int](t)(qc.From(posts()).Cached().Count(ctx)) != 1 {
		t.Fatal("not cached")
	}
}

func TestConfigReadsTheEnvironment(t *testing.T) {
	ctx := app(t, map[string]string{
		"QUERY_CACHE_STORE": "memory", "QUERY_CACHE_PREFIX": "app", "QUERY_CACHE_PLAIN_KEY": "true",
	})
	cfg := qc.ServiceOf(ctx).Config
	if cfg.Store != "memory" || cfg.Prefix != "app" || !cfg.PlainKey || !cfg.Enabled || cfg.TTL != 0 {
		t.Fatalf("%+v", cfg)
	}
	key := must[string](t)(qc.From(posts()).CacheFor(qc.Seconds(60)).CacheKey(ctx, "get"))
	if !strings.HasPrefix(key, "app:|get||select ") {
		t.Fatal(key)
	}
}

func TestInvalidConfigurationRefusesToStart(t *testing.T) {
	_, err := laravel.New(laravel.Options{
		Drivers:  []db.Driver{sqlite.Driver},
		Packages: []laravel.Package{qc.New(qc.Configure(func(c *qc.Config) { c.TTL = -time.Second }))},
		Env:      config.NewEnv(map[string]string{"DATABASE_URL": "sqlite::memory:"}),
	})
	if err == nil || !strings.Contains(err.Error(), "QUERY_CACHE_TTL") {
		t.Fatalf("err = %v", err)
	}
}

func TestWithoutThePackageTheDefaultsApply(t *testing.T) {
	c := laraveltest.New(t, laravel.Options{
		Drivers:    []db.Driver{sqlite.Driver},
		Migrations: migrations,
		Env:        config.NewEnv(map[string]string{"DATABASE_URL": "sqlite::memory:"}),
	}, laraveltest.RefreshDatabase)
	ctx := c.Context()
	quiet(t, ctx, "first", 1)
	q := func() *qc.Query[Post] { return qc.From(posts()).CacheFor(qc.Seconds(60)) }
	if must[int](t)(q().Count(ctx)) != 1 {
		t.Fatal("seed")
	}
	quiet(t, ctx, "second", 2)
	if must[int](t)(q().Count(ctx)) != 1 {
		t.Fatal("not cached")
	}
	key := must[string](t)(q().CacheKey(ctx, "count"))
	if !strings.HasPrefix(key, qc.DefaultPrefix+":") || len(key) != len("leqc:")+64 {
		t.Fatal(key)
	}
}

func TestCachingCanBeTurnedOff(t *testing.T) {
	ctx := app(t, map[string]string{"QUERY_CACHE_ENABLED": "false"})
	quiet(t, ctx, "first", 1)
	q := func() *qc.Query[Post] { return qc.From(posts()).CacheFor(qc.Seconds(60)) }
	if !q().ShouldAvoidCache(ctx) || must[int](t)(q().Count(ctx)) != 1 {
		t.Fatal("seed")
	}
	quiet(t, ctx, "second", 2)
	if must[int](t)(q().Count(ctx)) != 2 {
		t.Fatal("cached while disabled")
	}
}

func TestNamedStoresKeepEntriesApart(t *testing.T) {
	ctx := app(t, nil)
	quiet(t, ctx, "first", 1)
	q := func(store string) *qc.Query[Post] {
		return qc.From(posts()).CacheFor(qc.Seconds(60)).CacheDriver(store)
	}
	if must[int](t)(q("memory").Count(ctx)) != 1 {
		t.Fatal("seed")
	}
	quiet(t, ctx, "second", 2)
	if must[int](t)(q("memory").Count(ctx)) != 1 {
		t.Fatal("memory did not cache")
	}
	if must[int](t)(q("discard").Count(ctx)) != 2 {
		t.Fatal("the discard store cached something")
	}
	if _, err := q("nowhere").Count(ctx); err == nil || !strings.Contains(err.Error(), "nowhere") {
		t.Fatalf("err = %v", err)
	}
}

func TestPrefixesAndPlainKeysChangeTheEntries(t *testing.T) {
	ctx := app(t, nil)
	quiet(t, ctx, "first", 1)
	q := func() *qc.Query[Post] { return qc.From(posts()).CacheFor(qc.Seconds(60)) }
	count := func(q *qc.Query[Post]) int { return must[int](t)(q.Count(ctx)) }

	if count(q().CachePrefix("one")) != 1 {
		t.Fatal("seed")
	}
	quiet(t, ctx, "second", 2)
	if count(q().CachePrefix("one")) != 1 || count(q().CachePrefix("two")) != 2 || count(q().WithPlainKey(true)) != 2 {
		t.Fatal("prefix or plain key did not separate entries")
	}
}

func TestForgetRemovesOneEntry(t *testing.T) {
	ctx := app(t, nil)
	quiet(t, ctx, "first", 1)
	q := func() *qc.Query[Post] { return qc.From(posts()).CacheFor(qc.Seconds(60)) }
	if must[int](t)(q().Count(ctx)) != 1 {
		t.Fatal("seed")
	}
	quiet(t, ctx, "second", 2)
	if must[int](t)(q().Count(ctx)) != 1 {
		t.Fatal("cached")
	}
	if !must[bool](t)(q().Forget(ctx, "count")) || must[bool](t)(q().Forget(ctx, "count")) {
		t.Fatal("forget results")
	}
	if must[int](t)(q().Count(ctx)) != 2 {
		t.Fatal("after forget")
	}
}

func TestModelWithoutTagsCannotBeInvalidated(t *testing.T) {
	ctx := app(t, nil)
	err := model.Create(ctx, &Ghost{Name: "boo"})
	if err == nil || !strings.Contains(err.Error(), "at least one tag") {
		t.Fatalf("err = %v", err)
	}
	if _, err := qc.FlushModel(ctx, Ghost{}); err == nil {
		t.Fatal("FlushModel succeeded")
	}
}

func TestFlushCommand(t *testing.T) {
	c := client(t, nil)
	ctx := c.Context()
	quiet(t, ctx, "first", 1)
	count := func() int { return must[int](t)(qc.From(posts()).CacheFor(qc.Seconds(60)).Count(ctx)) }
	if count() != 1 {
		t.Fatal("seed")
	}
	quiet(t, ctx, "second", 2)
	if count() != 1 {
		t.Fatal("cached")
	}

	c.Command("query-cache:flush Post User").
		AssertSuccessful().
		AssertErrorOutputContains("Flushed 2 query cache tag(s): Post, User.")
	if count() != 2 {
		t.Fatal("command did not flush")
	}
	c.Command("query-cache:flush Post --store=nowhere").AssertFailed()
	c.Command("query-cache:flush").AssertFailed()
}
