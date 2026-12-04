# laravelgo/crosssearch

Laravel Go adapter for [crosssearch](../../crosssearch): search several models at once and get one combined, ordered and
paginated list of models, run through the framework's query builder. Part of OzSuite for Go.

**Laravel Go counterpart of [protonemedia/laravel-cross-eloquent-search](https://github.com/protonemedia/laravel-cross-eloquent-search).**
The API and behavior follow that package; credit goes to its author, Pascal Baljet, and its contributors. The original MIT
notice is in [NOTICE](NOTICE).

A community package, not an official Laravel package. Laravel Go is pre-1.0, so its API may change; all framework code
lives in this module, the core does not depend on it.

## Install

```shell
go get github.com/ozkanozcan/ozsuite-go/laravelgo/crosssearch
```

Requires Go 1.27 or newer, as Laravel Go does. In `bootstrap/app.go`:

```go
import crosssearch "github.com/ozkanozcan/ozsuite-go/laravelgo/crosssearch"

laravel.Options{
	Packages: []laravel.Package{crosssearch.New()},
}
```

The package only registers defaults (see below); searches work without it too.

## Usage

```go
results, err := crosssearch.NewSearch().
	Add(model.Query[Post]().WhereEq("published", true), "title", "body").
	Add(model.Query[Video](), "title", "comments.body").
	OrderByRelevance().
	Search(ctx, "laravel eloquent")

for _, r := range results {
	switch r.Type { // "Post", "Video" (or the model's SearchType())
	case "Post":
		post, _ := crosssearch.As[Post](r)
	}
}
videos := crosssearch.Models[Video](results)
```

`crosssearch.Add(...)` is shorthand for `NewSearch().Add(...)`. Every query keeps its scopes; models are loaded with one
extra query per model type, in the order of the hits. A model deleted between the two queries is skipped.

```go
page, err := search.Paginate(ctx, r.Page(15), r.Query("q"))      // *pagination.Paginator[Result], total count
simple, err := search.SimplePaginate(ctx, r.Page(15), "laravel") // no total, knows if there is a next page
n, err := search.Count(ctx, "laravel")
perType, err := search.CountBySource(ctx, "laravel")              // map[Post:3 Video:1]
```

Call `WithQueryString()` on the paginator to keep the search term in the page links, as `withQueryString()` does in PHP.
A page without a size uses `CROSS_SEARCH_PER_PAGE`.

| PHP | Go |
| --- | --- |
| `Search::add(Post::class, ['title'])` | `crosssearch.Add(model.Query[Post](), "title")` |
| `->add($builder->where(..), 'title')` | `.Add(model.Query[Post]().Where(..), "title")` |
| `->add(..., 'col', 'order_col')` | `.Add(..).OrderBy("order_col")` |
| `->addFullText(Post::class, ['title', 'body'], ['mode' => 'boolean'])` | `.AddFullText(builder, []string{"title", "body"}, crosssearch.FullTextOptions{Mode: crosssearch.FullTextBoolean})` |
| `->addMany([[..], [..]])` | `.AddMany(crosssearch.Of(..), crosssearch.Of(..))` |
| `->orderByAsc()`, `orderByDesc()`, `orderByRelevance()` | same names |
| `->orderByModel([Video::class, Post::class])` | `.OrderByModel("Video", "Post")` (type names, see `TypeName`) |
| `->beginWithWildcard()`, `->endWithWildcard(false)` | `.BeginWithWildcard(true)`, `.EndWithWildcard(false)` |
| `->exactMatch()`, `->soundsLike()`, `->ignoreCase()` | `.ExactMatch()`, `.SoundsLike(true)`, `.IgnoreCase(true)` |
| `->dontParseTerm()`, `->parseTerms($input)` | `.DontParseTerm()`, `.ParseTerms(input)` |
| `->includeModelType('type')` | `Result.Type` (always set) |
| `->paginate(15)`, `->simplePaginate(15)` | `.Paginate(ctx, page, terms)`, `.SimplePaginate(ctx, page, terms)` |
| `->count($terms)`, `->get($terms)` | `.Count(ctx, terms)`, `.Search(ctx, terms)` |

### Columns through relations

`"comments.body"` searches the `body` of the model's `comments` relation, `"comments.author.name"` goes through two. The
relations are the ones declared on the model with `model:"has_many"`, `belongs_to`, and so on, and are filtered with
the framework's own `OrWhereRelation`. Through a relation these work: LIKE with wildcards, `ExactMatch`, `IgnoreCase`
(not on PostgreSQL, whose LIKE is case-sensitive). `SoundsLike`, `EscapeLike`, full-text search and ordering by relevance
return an error (`ErrUnsupported`, `ErrRelevanceRelation`) instead of a wrong result; the core module supports them with
explicit relation definitions.

### Columns and joins

Own columns are not qualified by the table. If a query has joins, add it with `Of(...).WithTable("posts")` so the model's
columns, key and order column are qualified.

### Ordering

The default order column is `updated_at` when the model has that field, else the key; change it with `.OrderBy("column")`
after the `Add`. Ties are broken by query position and key, so pages are stable. PostgreSQL refuses to union columns of
different types, so order columns are cast to text there; use `OrderCast("timestamp")` and `KeyCast` when your models agree.

### Full-text search

`AddFullText` uses `MATCH ... AGAINST` on MySQL and MariaDB, `to_tsvector @@ to_tsquery` on PostgreSQL and a LIKE based
simulation on SQLite, with `+word` and `-word` terms. See the core README for details.

## Configuration

All keys are optional (see [.env.example](.env.example)).

| Variable | Default | Meaning |
| --- | --- | --- |
| `CROSS_SEARCH_PER_PAGE` | `15` | Page size when a page does not say. |
| `CROSS_SEARCH_BEGIN_WILDCARD` | `false` | `%` before every term. |
| `CROSS_SEARCH_END_WILDCARD` | `true` | `%` after every term. |
| `CROSS_SEARCH_IGNORE_CASE` | `false` | Compare case-insensitively. |
| `CROSS_SEARCH_ESCAPE_LIKE` | `false` | `%` and `_` typed in a term are plain characters. |
| `CROSS_SEARCH_PARSE_TERMS` | `true` | Split the input into terms. |

The PHP package has no configuration; these are conveniences. A search overrides them with its own methods. An invalid value
makes the application refuse to start. Change settings in code by passing functions to `New`:

```go
crosssearch.New(func(c *crosssearch.Config) { c.IgnoreCase = true })
```

`crosssearch.From(ctx)` returns the installed `Service` (its `Config`) and panics if the package is not installed, like
`laravel.ServicesOf`. `Register` is idempotent.

## Differences from the PHP package

See the core README for the SQL differences (one `UNION ALL`, stable ties, term parsing). In addition:

- Results are `Result` values (`Type`, `Key`, `Model`) read with `As[M]` and `Models[M]`, because Go has no heterogeneous
  collection of models. `Type` replaces `includeModelType`.
- Pagination takes the framework's `pagination.Page`; the page and its size come from the request, not from a global.
- Only SQLite is run in the tests. The MySQL and PostgreSQL statements are generated by the same code and checked as text in
  the core tests, not against live servers.

## Coverage of laravel-cross-eloquent-search

| Feature | Status |
| --- | --- |
| Search several models, one or many columns, scoped queries | done |
| Per-model order column (default `updated_at`/key) | done |
| Order asc, desc, relevance, by model | done |
| Begin/end wildcard, exact match, ignore case | done |
| Sounds like | done (SQLite run in tests; MySQL, PostgreSQL SQL only checked as text) |
| Full-text search | done (same note); not through relations |
| Columns through relations, nested | done for LIKE, exact and ignore case; not for sounds like, full text, relevance |
| Parse terms, `dontParseTerm`, `parseTerms` | done |
| Paginate, simple paginate, query string, count | done (plus `CountBySource`) |
| Model type in results | done (`Result.Type`; not an attribute on the model) |
| `addMany` | done |
| Service provider, facade | done (`Package`, `NewSearch`/`Add`) |
| Eager loads of the added query | applied by the framework's `Get`, not covered by a test |
| `when`, `tap` (Conditionable) | not applicable, use `if` |

Estimated coverage of the PHP package including its Laravel integration: about 85%.
