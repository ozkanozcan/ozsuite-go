# crosssearch

Search several tables (models) at once and get one combined, sorted and paginated list of hits. Each model brings its
own columns, scope, order column and relations. Standard library only; it compiles one `UNION ALL` query for SQLite,
MySQL/MariaDB or PostgreSQL and runs it over `database/sql`. Part of OzSuite for Go.

**Laravel Go counterpart of [protonemedia/laravel-cross-eloquent-search](https://github.com/protonemedia/laravel-cross-eloquent-search).**
The behavior follows that package; credit goes to its author, Pascal Baljet, and its contributors. The original MIT
notice is in [NOTICE](NOTICE).

A community package, not an official Laravel package. For Laravel Go models, scopes, relations and the framework's
paginator use the adapter module [`laravelgo/crosssearch`](../laravelgo/crosssearch).

**Laravel Go compatibility:** the adapter module [laravelgo/crosssearch](../laravelgo/crosssearch) requires Laravel Go v0.3.0
since v0.1.1.

## Install

```shell
go get github.com/ozkanozcan/ozsuite-go/crosssearch
```

Requires Go 1.24 or newer.

## Usage

```go
s := crosssearch.New(crosssearch.SQLite).
	Add(crosssearch.Source{Name: "post", Table: "posts", Columns: []string{"title", "body"}, OrderColumn: "updated_at",
		Where: "published = ?", Args: []any{true}}).
	Add(crosssearch.Source{Name: "video", Table: "videos", Columns: []string{"title", "comments.body"},
		Relations: map[string]crosssearch.Relation{"comments": {Table: "comments", ForeignKey: "video_id"}}}).
	OrderByRelevance().
	Paginate(15, 1)

page, err := s.SearchPage(ctx, sqlDB, `laravel "full text"`)
for _, hit := range page.Hits {
	fmt.Println(hit.Type, hit.Key) // "post 12"; load the row yourself
}
counts, err := s.CountBySource(ctx, sqlDB, "laravel") // map[post:3 video:1]
```

`Search`, `SearchPage`, `Count` and `CountBySource` take any `Querier` (`*sql.DB`, `*sql.Tx`, `*sql.Conn`). `s.SQL(terms)`
returns the query and its arguments (`?` on SQLite and MySQL, `$1` on PostgreSQL).

| PHP | Go |
| --- | --- |
| `add(Post::class, ['title'])` | `Add(Source{Table: "posts", Columns: ...})` |
| `add($scopedQuery, ...)` | `Source.Where` and `Source.Args` |
| `addFullText(...)` | `AddFullText(source, FullTextOptions{...})` |
| `addMany([...])` | `AddMany(sources...)` |
| `orderBy('col')` | `OrderBy("col")` (the source added last) |
| `orderByAsc/Desc/Relevance/Model` | `OrderByAsc/Desc/Relevance/Model` |
| `beginWithWildcard/endWithWildcard` | `BeginWithWildcard(bool)` / `EndWithWildcard(bool)` |
| `exactMatch()`, `soundsLike()`, `ignoreCase()` | `ExactMatch()`, `SoundsLike(bool)`, `IgnoreCase(bool)` |
| `dontParseTerm()`, `parseTerms()` | `DontParseTerm()`, `ParseTerms(input)` |
| `includeModelType()` | `Hit.Type` is always set (`Source.Name`) |
| `paginate()` / `simplePaginate()` | `Paginate(perPage, page)` / `SimplePaginate(perPage, page)`, `SearchPage` |
| `count()` | `Count`, and `CountBySource` per model |

### Relations

A column `comments.body` searches the related table through an `EXISTS` subquery; `comments.author.name` goes through two.
Relations are described on the source:

```go
// has many: comments.post_id = posts.id
"comments": {Table: "comments", ForeignKey: "post_id"}
// belongs to: users.id = posts.user_id
"author": {Table: "users", ForeignKey: "id", OwnerKey: "user_id"}
// many to many through a pivot table
"tags": {Table: "tags", Pivot: &crosssearch.Pivot{Table: "post_tag", ParentKey: "post_id", RelatedKey: "tag_id"}}
```

Relevance ordering does not work with relation columns (`ErrRelevanceRelation`, as in the PHP package).

### Matching

- Default: `LIKE 'term%'` for every term, any column (OR). `BeginWithWildcard` adds `%` in front.
- `ExactMatch`: `=`. `IgnoreCase`: `LOWER(col) LIKE lower(term)`. `EscapeLike`: `%` and `_` in the input are literal.
- `SoundsLike`: `SOUNDS LIKE` on MySQL, `similarity(col, term) > 0.3` on PostgreSQL (needs the `pg_trgm` extension), phonetic LIKE
  patterns on SQLite (term, ph/f, c/k and s/z swaps, first three letters, last two).
- Full text: `MATCH ... AGAINST` on MySQL (natural, boolean or expanded), `to_tsvector @@ to_tsquery` on PostgreSQL
  (`+word`, `-word`, prefix matching), and a LIKE simulation on SQLite.

### Ordering

Results are sorted by each source's order column (default its key; the adapter uses `updated_at` when the model has one),
then by source position and key, so pages are stable. `OrderByModel("video", "post")` puts videos first. PostgreSQL refuses
to union columns of different types, so order columns are cast to `text` there by default; set `OrderCast("timestamp")`
(or the key type with `KeyCast`) when all sources agree on a type.

### Differences from the PHP package

- Hits carry the model name and key; loading models is the caller's (or the adapter's) job.
- One `UNION ALL` with a single key, sort and model column instead of one set of null columns per model.
- The PHP package splits terms with `str_getcsv` and drops a term `0`; here any white space separates terms and `0` is kept.
- The SQLite sound-alike swaps (ph/f, c/k, s/z) are applied at once; PHP applies them one after the other, which turns the
  ph/f swap back into the original term.
- PostgreSQL full text sanitizes `&|!():*<>'` out of the terms instead of failing on them. NULL columns are treated as empty.
- Pages are tie-broken by source and key.

## Coverage of laravel-cross-eloquent-search

| Feature | Status |
| --- | --- |
| Add models with one or many columns, per-model order column | done |
| Scoped queries | done (`Where`/`Args`; the adapter takes model queries) |
| Order asc, desc, relevance, by model | done |
| Begin/end wildcard, exact match, ignore case, sounds like | done (SoundsLike on MySQL/PostgreSQL not run against a live server) |
| Full-text search, also through relations | done (MySQL/PostgreSQL SQL not run against a live server) |
| Columns through (nested) relations | done, with explicit relation definitions |
| Parse terms, quoted phrases, `dontParseTerm`, `parseTerms` | done |
| Paginate, simple paginate, count | done (plus `CountBySource`) |
| Model type in results | done (`Hit.Type`) |
| `addMany` | done |
| Service provider, facade | adapter (`Package`, `NewSearch`) |
| Eloquent models, eager loading, route query string | adapter |
| `when`, `tap` (Conditionable) | not applicable, use `if` |

Estimated coverage of the PHP package including its Laravel integration: about 90% for this module with the adapter.

## Support and custom work

This package is built and maintained by [Özkan Özcan](https://ozkanozcan.com). See it running in the
[live demo](https://godemo.ozkanozcan.com).

Need a fix sooner, a custom feature, a port of another Laravel package, or a project moved to Laravel Go?
[Hire me](https://ozkanozcan.com/laravel-rust/?utm_source=github&utm_medium=readme&utm_campaign=ozsuite-go-crosssearch): I reply within one working day.
