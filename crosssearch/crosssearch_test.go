package crosssearch_test

import (
	"context"
	"database/sql/driver"
	"errors"
	"reflect"
	"strings"
	"testing"

	cs "github.com/ozkanozcan/ozsuite-go/crosssearch"
)

func TestParseTerms(t *testing.T) {
	cases := map[string][]string{
		`laravel php`:           {"laravel", "php"},
		`  a   b `:              {"a", "b"},
		`"full text" search`:    {"full text", "search"},
		`"say ""hi"""`:          {`say "hi"`},
		`"unterminated quote`:   {"unterminated quote"},
		`0 a`:                   {"0", "a"},
		`""`:                    nil,
		``:                      nil,
		"tab\tsplit\nnewline x": {"tab", "split", "newline", "x"},
		`a"b c`:                 {`a"b`, "c"},
	}
	for in, want := range cases {
		if got := cs.ParseTerms(in); !reflect.DeepEqual(got, want) {
			t.Errorf("ParseTerms(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestDialects(t *testing.T) {
	for name, want := range map[string]cs.Dialect{"sqlite": cs.SQLite, "MariaDB": cs.MySQL, "postgres": cs.Postgres, "pgsql": cs.Postgres} {
		got, err := cs.ParseDialect(name)
		if err != nil || got != want {
			t.Errorf("ParseDialect(%q) = %v, %v", name, got, err)
		}
	}
	if _, err := cs.ParseDialect("oracle"); !errors.Is(err, cs.ErrUnsupportedDriver) {
		t.Errorf("err = %v", err)
	}
	if q, _ := cs.MySQL.Quote("posts.title"); q != "`posts`.`title`" {
		t.Errorf("quote = %s", q)
	}
	if _, err := cs.SQLite.Quote(`a"b`); !errors.Is(err, cs.ErrInvalidIdentifier) {
		t.Errorf("err = %v", err)
	}
}

func prep(t *testing.T, o cs.Options, d cs.Dialect, terms string) *cs.Prepared {
	t.Helper()
	p, err := o.Prepare(d, terms)
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func cond(t *testing.T, p *cs.Prepared, col string) cs.Fragment {
	t.Helper()
	f, ok, err := p.Condition(col)
	if err != nil || !ok {
		t.Fatalf("condition: %v %v", ok, err)
	}
	return f
}

func TestConditions(t *testing.T) {
	def := cs.DefaultOptions()
	f := cond(t, prep(t, def, cs.SQLite, "ab cd"), "title")
	if f.SQL != `("title" LIKE ? OR "title" LIKE ?)` || !reflect.DeepEqual(f.Args, []any{"ab%", "cd%"}) {
		t.Errorf("like: %+v", f)
	}

	o := def
	o.BeginWildcard, o.IgnoreCase = true, true
	f = cond(t, prep(t, o, cs.Postgres, "AB"), "title")
	if f.SQL != `LOWER("title") LIKE ?` || !reflect.DeepEqual(f.Args, []any{"%ab%"}) {
		t.Errorf("ignore case: %+v", f)
	}

	o = def
	o.Match = cs.MatchExact
	o.EndWildcard = false
	f = cond(t, prep(t, o, cs.MySQL, "ab"), "title")
	if f.SQL != "`title` = ?" || f.Args[0] != "ab" {
		t.Errorf("exact: %+v", f)
	}

	o = def
	o.EscapeLike = true
	f = cond(t, prep(t, o, cs.SQLite, "50%_x!"), "title")
	if f.SQL != `"title" LIKE ? ESCAPE '!'` || f.Args[0] != "50!%!_x!!%" {
		t.Errorf("escape: %+v", f)
	}

	if _, ok, _ := prep(t, def, cs.SQLite, "  ").Condition("title"); ok {
		t.Error("empty terms must give no condition")
	}
	if _, _, err := prep(t, def, cs.SQLite, "a").Condition("a;b"); !errors.Is(err, cs.ErrInvalidIdentifier) {
		t.Errorf("err = %v", err)
	}
	o = def
	o.DontParseTerm = true
	if w := prep(t, o, cs.SQLite, "two words").Words(); !reflect.DeepEqual(w, []string{"two words"}) {
		t.Errorf("words = %q", w)
	}
}

func TestSoundsLike(t *testing.T) {
	o := cs.DefaultOptions()
	o.Match = cs.MatchSounds
	if f := cond(t, prep(t, o, cs.MySQL, "smith"), "name"); f.SQL != "`name` SOUNDS LIKE ?" {
		t.Errorf("mysql: %+v", f)
	}
	if f := cond(t, prep(t, o, cs.Postgres, "smith"), "name"); f.SQL != `similarity("name", ?) > 0.3` {
		t.Errorf("pg: %+v", f)
	}
	f := cond(t, prep(t, o, cs.SQLite, "Phil"), "name")
	// the c/k and s/z swaps give the term again and are dropped as duplicates
	want := []any{"phil", "fil", "%phi%", "%il%"}
	if !reflect.DeepEqual(f.Args, want) || !strings.Contains(f.SQL, `LOWER("name") LIKE ?`) {
		t.Errorf("sqlite: %+v", f)
	}
}

func TestRelevance(t *testing.T) {
	f, ok, err := prep(t, cs.DefaultOptions(), cs.SQLite, "Ab").Relevance([]string{"title"})
	if err != nil || !ok {
		t.Fatal(err)
	}
	want := `COALESCE(LENGTH(LOWER("title")) - LENGTH(REPLACE(LOWER("title"), ?, ?)), 0)`
	if f.SQL != want || !reflect.DeepEqual(f.Args, []any{"ab", "b"}) {
		t.Errorf("%+v", f)
	}
	f, _, _ = prep(t, cs.DefaultOptions(), cs.Postgres, "x").Relevance([]string{"a", "b"})
	if !strings.Contains(f.SQL, "CHAR_LENGTH") || !strings.Contains(f.SQL, " + ") {
		t.Errorf("%s", f.SQL)
	}
}

func TestFullTextConditions(t *testing.T) {
	ft := func(d cs.Dialect, terms string, o cs.FullTextOptions) (cs.Fragment, bool, error) {
		return prep(t, cs.DefaultOptions(), d, terms).FullText([]string{"title", "body"}, o)
	}
	f, ok, _ := ft(cs.MySQL, "+a -b", cs.FullTextOptions{Mode: cs.FullTextBoolean})
	if !ok || f.SQL != "MATCH (`title`, `body`) AGAINST (? IN BOOLEAN MODE)" || f.Args[0] != "+a -b" {
		t.Errorf("mysql: %+v", f)
	}
	f, _, _ = ft(cs.MySQL, "a", cs.FullTextOptions{Expanded: true})
	if !strings.HasSuffix(f.SQL, "IN NATURAL LANGUAGE MODE WITH QUERY EXPANSION)") {
		t.Errorf("mysql expanded: %s", f.SQL)
	}
	if _, _, err := ft(cs.MySQL, "a", cs.FullTextOptions{Mode: cs.FullTextBoolean, Expanded: true}); !errors.Is(err, cs.ErrUnsupported) {
		t.Errorf("err = %v", err)
	}
	f, ok, _ = ft(cs.Postgres, "foo -bar b&d", cs.FullTextOptions{Language: "dutch"})
	if !ok || !strings.Contains(f.SQL, "to_tsvector('dutch', COALESCE(\"title\", '') || ' ' || COALESCE(\"body\", ''))") ||
		f.Args[0] != "foo:* & bd:* & !bar:*" {
		t.Errorf("pg: %+v", f)
	}
	if _, _, err := ft(cs.Postgres, "a", cs.FullTextOptions{Language: "x'y"}); !errors.Is(err, cs.ErrInvalidOption) {
		t.Errorf("err = %v", err)
	}
	if _, ok, _ := ft(cs.Postgres, "&&", cs.FullTextOptions{}); ok {
		t.Error("no usable word must give no condition")
	}
	f, ok, _ = ft(cs.SQLite, "+foo -bar", cs.FullTextOptions{})
	want := `(("title" LIKE ? OR "body" LIKE ?) AND COALESCE("title", '') NOT LIKE ? AND COALESCE("body", '') NOT LIKE ?)`
	if !ok || f.SQL != want || !reflect.DeepEqual(f.Args, []any{"%foo%", "%foo%", "%bar%", "%bar%"}) {
		t.Errorf("sqlite: %+v", f)
	}
}

func twoSources() *cs.Searcher {
	return cs.New(cs.SQLite).
		Add(cs.Source{Name: "post", Table: "posts", Columns: []string{"title", "body"}, OrderColumn: "updated_at"}).
		Add(cs.Source{Name: "video", Table: "videos", Columns: []string{"title"}, Where: "published = ?", Args: []any{1}})
}

func TestSQLShape(t *testing.T) {
	sql, args, err := twoSources().SQL("foo")
	if err != nil {
		t.Fatal(err)
	}
	want := `SELECT "cs_source", "cs_key", "cs_sort", "cs_model" FROM (` +
		`SELECT 0 AS "cs_source", "posts"."id" AS "cs_key", "posts"."updated_at" AS "cs_sort", 0 AS "cs_model" FROM "posts" WHERE ("posts"."title" LIKE ? OR "posts"."body" LIKE ?)` +
		` UNION ALL ` +
		`SELECT 1 AS "cs_source", "videos"."id" AS "cs_key", "videos"."id" AS "cs_sort", 0 AS "cs_model" FROM "videos" WHERE "videos"."title" LIKE ? AND (published = ?)` +
		`) AS "cs_union" ORDER BY "cs_sort" ASC, "cs_source" ASC, "cs_key" ASC`
	if sql != want {
		t.Errorf("sql:\n%s\nwant:\n%s", sql, want)
	}
	if !reflect.DeepEqual(args, []any{"foo%", "foo%", "foo%", 1}) {
		t.Errorf("args = %v", args)
	}
}

func TestEmptyTermsMatchEverything(t *testing.T) {
	sql, args, err := twoSources().OrderByDesc().SQL("")
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(sql, "LIKE") || !strings.Contains(sql, `"cs_sort" DESC`) || len(args) != 1 {
		t.Errorf("%s %v", sql, args)
	}
}

func TestPostgresPlaceholdersAndCasts(t *testing.T) {
	s := cs.New(cs.Postgres).
		Add(cs.Source{Table: "posts", Columns: []string{"title"}, Where: "note <> '?' AND x = ?", Args: []any{1}}).
		Paginate(10, 3)
	sql, args, err := s.SQL("a")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(sql, `CAST("posts"."id" AS text) AS "cs_sort"`) || strings.Contains(sql, "CAST(\"posts\".\"id\" AS text) AS \"cs_key\"") {
		t.Errorf("casts: %s", sql)
	}
	if !strings.Contains(sql, `LIKE $1`) || !strings.Contains(sql, `note <> '?' AND x = $2`) || !strings.HasSuffix(sql, "LIMIT 10 OFFSET 20") {
		t.Errorf("sql: %s", sql)
	}
	if len(args) != 2 {
		t.Errorf("args = %v", args)
	}
	s.KeyCast("text").OrderCast("timestamp")
	sql, _, _ = s.SQL("a")
	if !strings.Contains(sql, `CAST("posts"."id" AS text) AS "cs_key"`) || !strings.Contains(sql, `AS timestamp) AS "cs_sort"`) {
		t.Errorf("sql: %s", sql)
	}
	if _, _, err := s.KeyCast("text); drop").SQL("a"); !errors.Is(err, cs.ErrInvalidOption) {
		t.Errorf("err = %v", err)
	}
}

func TestOrderByModelAndRelevance(t *testing.T) {
	s := twoSources().OrderByModel("video", "post")
	sql, _, err := s.SQL("x")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(sql, `1 AS "cs_model" FROM "posts"`) || !strings.Contains(sql, `0 AS "cs_model" FROM "videos"`) ||
		!strings.Contains(sql, `ORDER BY "cs_model" ASC, "cs_sort" ASC`) {
		t.Errorf("sql: %s", sql)
	}
	s = twoSources().OrderByRelevance()
	sql, args, err := s.SQL("x y")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(sql, `AS "cs_terms"`) || !strings.Contains(sql, `ORDER BY "cs_terms" DESC, "cs_source" ASC`) {
		t.Errorf("sql: %s", sql)
	}
	// relevance args come before the where args of the same select
	if args[0] != "x" || args[1] != "" || args[2] != "y" {
		t.Errorf("args = %v", args)
	}
	// no terms: relevance falls back to the sort column
	sql, _, _ = s.SQL("")
	if strings.Contains(sql, "cs_terms") || !strings.Contains(sql, `ORDER BY "cs_sort" ASC`) {
		t.Errorf("sql: %s", sql)
	}
}

func relSource() cs.Source {
	return cs.Source{
		Name: "post", Table: "posts", Columns: []string{"title", "comments.body", "comments.author.name", "tags.name"},
		Relations: map[string]cs.Relation{
			"comments": {Table: "comments", ForeignKey: "post_id", Relations: map[string]cs.Relation{
				"author": {Table: "users", ForeignKey: "id", OwnerKey: "user_id"},
			}},
			"tags": {Table: "tags", Pivot: &cs.Pivot{Table: "post_tag", ParentKey: "post_id", RelatedKey: "tag_id"}},
		},
	}
}

func TestRelationConditions(t *testing.T) {
	sql, args, err := cs.New(cs.SQLite).Add(relSource()).SQL("x")
	if err != nil {
		t.Fatal(err)
	}
	for _, part := range []string{
		`EXISTS (SELECT 1 FROM "comments" AS "cs_r1" WHERE "cs_r1"."post_id" = "posts"."id" AND "cs_r1"."body" LIKE ?)`,
		`EXISTS (SELECT 1 FROM "comments" AS "cs_r1" WHERE "cs_r1"."post_id" = "posts"."id" AND EXISTS (SELECT 1 FROM "users" AS "cs_r2" WHERE "cs_r2"."id" = "cs_r1"."user_id" AND "cs_r2"."name" LIKE ?))`,
		`EXISTS (SELECT 1 FROM "tags" AS "cs_r1" INNER JOIN "post_tag" AS "cs_p1" ON "cs_p1"."tag_id" = "cs_r1"."id" WHERE "cs_p1"."post_id" = "posts"."id" AND "cs_r1"."name" LIKE ?)`,
	} {
		if !strings.Contains(sql, part) {
			t.Errorf("missing %s in\n%s", part, sql)
		}
	}
	if len(args) != 4 {
		t.Errorf("args = %v", args)
	}
	if _, _, err := cs.New(cs.SQLite).Add(cs.Source{Table: "posts", Columns: []string{"nope.x"}}).SQL("x"); !errors.Is(err, cs.ErrUnknownRelation) {
		t.Errorf("err = %v", err)
	}
	if _, _, err := cs.New(cs.SQLite).Add(relSource()).OrderByRelevance().SQL("x"); !errors.Is(err, cs.ErrRelevanceRelation) {
		t.Errorf("err = %v", err)
	}
	// without terms there is nothing to match, so relevance is not asked for
	if _, _, err := cs.New(cs.SQLite).Add(relSource()).OrderByRelevance().SQL(""); err != nil {
		t.Errorf("err = %v", err)
	}
}

func TestFullTextSourceThroughRelation(t *testing.T) {
	src := cs.Source{Table: "posts", Columns: []string{"title", "body", "comments.body"},
		Relations: map[string]cs.Relation{"comments": {Table: "comments", ForeignKey: "post_id"}}}
	sql, _, err := cs.New(cs.MySQL).AddFullText(src, cs.FullTextOptions{}).SQL("x")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(sql, "MATCH (`posts`.`title`, `posts`.`body`) AGAINST") || !strings.Contains(sql, "MATCH (`cs_r1`.`body`) AGAINST") {
		t.Errorf("sql: %s", sql)
	}
}

func TestValidation(t *testing.T) {
	if _, _, err := cs.New(cs.SQLite).SQL("x"); !errors.Is(err, cs.ErrNoSources) {
		t.Errorf("err = %v", err)
	}
	if _, _, err := cs.New(cs.SQLite).Add(cs.Source{Table: "posts"}).SQL("x"); !errors.Is(err, cs.ErrNoColumns) {
		t.Errorf("err = %v", err)
	}
	if _, _, err := cs.New(cs.SQLite).Add(cs.Source{Table: "posts; drop", Columns: []string{"a"}}).SQL("x"); !errors.Is(err, cs.ErrInvalidIdentifier) {
		t.Errorf("err = %v", err)
	}
	if _, _, err := cs.New(cs.SQLite).Add(cs.Source{Table: "posts", Columns: []string{"a b"}}).SQL("x"); !errors.Is(err, cs.ErrInvalidIdentifier) {
		t.Errorf("err = %v", err)
	}
	if _, _, err := cs.New(0).Add(cs.Source{Table: "p", Columns: []string{"a"}}).SQL("x"); !errors.Is(err, cs.ErrUnsupportedDriver) {
		t.Errorf("err = %v", err)
	}
}

func TestSettersAndClone(t *testing.T) {
	s := cs.New(cs.SQLite).ExactMatch()
	if o := s.Options(); o.Match != cs.MatchExact || o.EndWildcard {
		t.Errorf("%+v", o)
	}
	s.SoundsLike(true)
	if s.Options().Match != cs.MatchSounds {
		t.Error("sounds")
	}
	s.SoundsLike(false)
	if s.Options().Match != cs.MatchLike {
		t.Error("like")
	}
	c := s.Add(cs.Source{Table: "a", Columns: []string{"x"}}).OrderBy("y").OrderByModel("a").Clone()
	c.Add(cs.Source{Table: "b", Columns: []string{"x"}})
	if len(s.Sources()) != 1 || len(c.Sources()) != 2 || s.Sources()[0].OrderColumn != "y" {
		t.Errorf("clone: %d %d", len(s.Sources()), len(c.Sources()))
	}
	if got := s.DontParseTerm().ParseTerms(`a b`); !reflect.DeepEqual(got, []string{"a b"}) {
		t.Errorf("got %q", got)
	}
}

func TestRunsOverDatabaseSQL(t *testing.T) {
	f := &fake{rows: func(q string) ([]string, [][]driver.Value) {
		switch {
		case strings.Contains(q, "GROUP BY"):
			return []string{"a", "b"}, [][]driver.Value{{int64(0), int64(2)}, {int64(1), int64(1)}}
		case strings.HasPrefix(q, "SELECT COUNT(*)"):
			return []string{"n"}, [][]driver.Value{{int64(25)}}
		}
		return []string{"s", "k", "o", "m"}, [][]driver.Value{
			{int64(1), int64(7), []byte("2024-01-01"), int64(0)},
			{int64(0), []byte("uuid-1"), int64(3), int64(0)},
			{int64(0), int64(9), int64(4), int64(0)},
		}
	}}
	db := newFakeDB(f)
	defer db.Close()
	ctx := context.Background()

	hits, err := twoSources().Search(ctx, db, "x")
	if err != nil {
		t.Fatal(err)
	}
	want := []cs.Hit{
		{Source: 1, Type: "video", Key: int64(7), Sort: "2024-01-01"},
		{Source: 0, Type: "post", Key: "uuid-1", Sort: int64(3)},
		{Source: 0, Type: "post", Key: int64(9), Sort: int64(4)},
	}
	if !reflect.DeepEqual(hits, want) {
		t.Errorf("hits = %+v", hits)
	}

	n, err := twoSources().Count(ctx, db, "x")
	if err != nil || n != 25 {
		t.Errorf("count = %d, %v", n, err)
	}
	by, err := twoSources().CountBySource(ctx, db, "x")
	if err != nil || !reflect.DeepEqual(by, map[string]int{"post": 2, "video": 1}) {
		t.Errorf("by = %v, %v", by, err)
	}

	// page: 3 rows returned for a window of 2, so a simple page trims and flags
	page, err := twoSources().SimplePaginate(2, 1).SearchPage(ctx, db, "x")
	if err != nil || len(page.Hits) != 2 || !page.HasMore || !page.Simple {
		t.Errorf("simple page = %+v, %v", page, err)
	}
	last := f.queries[len(f.queries)-1]
	if !strings.HasSuffix(last, "LIMIT 3 OFFSET 0") {
		t.Errorf("query = %s", last)
	}
	page, err = twoSources().Paginate(10, 2).SearchPage(ctx, db, "x")
	if err != nil || page.Total != 25 || page.LastPage != 3 || !page.HasMore || page.CurrentPage != 2 || len(page.Hits) != 3 {
		t.Errorf("page = %+v, %v", page, err)
	}
	page, _ = twoSources().SearchPage(ctx, db, "x")
	if page.Total != 3 || page.LastPage != 1 || page.HasMore {
		t.Errorf("unpaginated = %+v", page)
	}
	if _, err := cs.New(cs.SQLite).Search(ctx, db, "x"); !errors.Is(err, cs.ErrNoSources) {
		t.Errorf("err = %v", err)
	}
}
