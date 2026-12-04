# laravelgo/modelfilter

Model filters for Laravel Go: map a request's query string to model query methods, filter by relations, paginate with
the filters kept in the page links, and generate filters with `model:filter`. Adapter of
[modelfilter](../../modelfilter). This is a community package, not an official Laravel package.

**Laravel Go counterpart of [tucker-eric/eloquentfilter](https://github.com/Tucker-Eric/EloquentFilter)**, created by
Eric Tucker (MIT). Written from its public behavior; no code was copied. Also the counterpart of the `laravel-model-filter`
Rust crate.

## Install

```shell
go get github.com/ozkanozcan/ozsuite-go/laravelgo/modelfilter
```

Optional: install the package to read the config and get the command.

```go
Packages: []laravel.Package{modelfilter.New()},
```

## Usage

A model returns its filter from a `ModelFilter` method (PHP guesses a class name; Go is explicit):

```go
func (*User) ModelFilter() *modelfilter.Filter[User] {
	f := modelfilter.NewFilter[User]().
		Method("name", func(q *model.Builder[User], v any) *model.Builder[User] {
			text, _ := modelfilter.String(v)
			return modelfilter.WhereLike(q, "name", text) // ?name=ada
		}).
		Method("company", func(q *model.Builder[User], v any) *model.Builder[User] {
			return q.WhereEq("company_id", v) // ?company_id=7
		}).
		BlacklistMethod("secret")

	// ?post_title=engine&votes=10 become an EXISTS subquery on "posts".
	return modelfilter.WhereHas(f, "posts", "posts",
		modelfilter.NewRelationSpec[Post]().Key("post_title", "title").Keys("votes").Filter(postFilter()))
}

filtered, err := modelfilter.Of[User](modelfilter.InputFromValues(r.URL.Query()))
users, err := filtered.Get(ctx)
page, err := filtered.PaginateFilter(ctx, r.Page(0)) // size 0 uses PAGINATION_LIMIT_DEFAULT
```

`modelfilter.Using(otherFilter, input)` is the "dynamic filters" form, `ApplyTo(query, filter, input)` filters an
existing query, `Filtered.Scope` adds clauses. All keys of one `RelationSpec` land on the same related row; `Setup`,
`Related` and `AddRelated` are `{relation}Setup()`, `related()` and `addRelated()`. A dotted path such as
`"posts.comments"` works as in the framework's `WhereHas`.

## Configuration

| Variable | Default | Meaning |
| --- | --- | --- |
| `PAGINATION_LIMIT_DEFAULT` | `15` | Page size when none is given (`paginate_limit`). |
| `ELOQUENTFILTER_PATH` | `app/filters` | Where `model:filter` writes, relative to the base path. |
| `ELOQUENTFILTER_MODEL_IMPORT` | go.mod module + `/app/models` | Import path of the models, for the stub. |
| `ELOQUENTFILTER_STUB` | built in | A custom stub (`generator.stub`). |

```shell
laravel model:filter User          # app/filters/user_filter.go
laravel model:filter Admin/User --force
```

Stub placeholders: `{{class}}`, `{{function}}`, `{{model}}`, `{{package}}`, `{{model_import}}`, `{{model_package}}`.

## Coverage of tucker-eric/eloquentfilter

| PHP feature | Status |
| --- | --- |
| Input key to method (`drop_id`, camel case), empty input, `allowedEmptyFilters`, `includeFilterInput` | done |
| `setup()`, `push()`, `input()` | done |
| Blacklist | done |
| `filter()` scope, `modelFilter()` | done (`Of`, `ModelFilter` method; no class-name guessing) |
| Dynamic filters | done (`Using`) |
| `$relations` with aliases, `related()`, `addRelated()`, `{relation}Setup()` | done (`WhereHas`, `Related`, `RelationSpec`) |
| Nested relation names (`clients.locations`) | done (framework dotted paths) |
| `disableRelations`/`enableRelations`, relation introspection | done |
| `paginateFilter`, `simplePaginateFilter` | done |
| `whereLike`, `whereBeginsWith`, `whereEndsWith` | done (values are not escaped, as in PHP) |
| Config (`namespace`, `paginate_limit`, `generator.stub`), provider, `model:filter` | done |
| Joined-table handling, `__call` forwarding, relation pagination macros, config publishing, Lumen | not applicable |

Estimated coverage: about 85 percent of the PHP package, 100 percent of what applies to Go.

## License

MIT. See [LICENSE](LICENSE); the original's notice is in [NOTICE](NOTICE).
