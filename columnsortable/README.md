# columnsortable

Column sorting for Go: allowlisted sortable columns, `hasOne`, `belongsTo` and `morphOne` relation sorting, default
sorts and sortable table header links with icons that keep the rest of the query string. Part of OzSuite for Go.

Laravel Go counterpart of [kyslik/column-sortable](https://github.com/Kyslik/column-sortable) (created by Martin Kiesel,
MIT licensed; and of the Rust crate `laravel-column-sortable`). A community package, not an official Laravel package.
The core needs only the standard library; for Laravel Go use [laravelgo/columnsortable](../laravelgo/columnsortable).

**Laravel Go compatibility:** the adapter module [laravelgo/columnsortable](../laravelgo/columnsortable) requires Laravel Go v0.3.0
since v0.1.1.

## Install

```shell
go get github.com/ozkanozcan/ozsuite-go/columnsortable
```

## Usage

A `Spec` says what a model lets requests sort by (the PHP `$sortable`, `$sortableAs`, `$sortableRelations` and
`{column}Sortable` hooks). Nothing is sortable until it is listed: there is no schema look-up.

```go
users := columnsortable.NewSpec("users").
	Sortable("id", "name", "email").
	SortableAs("posts_count").
	Relation(columnsortable.HasOne("detail", "user_details", "user_id", "id").Sortable("phone_number"))

req := columnsortable.NewRequestState("/users", "sort=detail.phone_number&direction=desc&tab=staff")
plan, err := users.Resolve(req, &columnsortable.DefaultSort{Column: "name"}, columnsortable.DefaultOptions())
// plan.Join:  left join user_details on users.id = user_details.user_id
// plan.Order: user_details.phone_number desc
```

`Resolve` is the `sortable()` scope. A column outside the allowlist plans nothing, a direction that is not `asc` or
`desc` becomes `DefaultDirection`, and the default sort applies only when the request has no usable `sort` and
`direction` (and is merged into the request when `AllowRequestModification` is on). Errors wrap `ErrMalformedSort`
(code 0), `ErrUnknownRelation` (1) or `ErrNotJoinable` (2); `Code(err)` returns the PHP code.

A relation to the model's own table joins the alias `sortable_<table>`. `Unsupported("posts", "has_many")` declares a
relation that cannot be sorted by (code 2 instead of 1). `Spec.Hook("address")` marks a parameter as handled by a hook:
the plan names it and plans no ORDER BY.

### Links

```go
html, err := columnsortable.NewLink("name").Title("User name").Render(req, opts)
// <a href="/users?tab=staff&amp;sort=name&amp;direction=asc">User name</a> <i class="fa fa-sort"></i>
url, err := columnsortable.NewLink("name").QueryParam("direction", "desc").Href("/people#list").URL(req, opts)
```

The link toggles `asc` and `desc`, keeps the current query string without `sort`, `direction` and `page`, lets a
`direction` query parameter fix the direction, appends to `Href` with `?` or `&` and keeps a `#fragment` last, formats and
escapes the title (`HTMLTitle` writes markup as it is), and adds the icon by column type (`alpha`, `amount`, `numeric`).
Differences from the PHP package: `href` and attribute values are HTML-escaped (`&` is `&amp;`) and attribute names with
unusual characters are dropped. `RequestState.WithBaseURL` makes links absolute.

## Configuration

`DefaultOptions()` has the defaults of `config/columnsortable.php`: columns, `EnableIcons`, `DefaultIconSet`,
`SortableIcon`, `ClickableIcon`, `IconTextSeparator`, `AscSuffix`, `DescSuffix`, `AnchorClass`, `ActiveAnchorClass`,
`DirectionAnchorClassPrefix`, `URIRelationColumnSeparator`, `FormattingFunction` (`Ucfirst`, `Lcfirst`, `Ucwords`,
`Lower`, `Upper`, nil or any function), `FormatCustomTitles`, `InjectTitleAs`, `AllowRequestModification`,
`DefaultDirection`, `DefaultDirectionUnsorted`, `DefaultFirstColumn`, `JoinType` and `OverrideQueryString`.

## Coverage of kyslik/column-sortable

| PHP feature | Status |
| --- | --- |
| `Sortable` trait, `sortable()` scope, `?sort` and `?direction` | Done: `Spec.Resolve`, applied by the Laravel Go adapter |
| `$sortable` allowlist | Done (a list or a predicate); the schema look-up when unset is not applicable |
| `$sortableAs` aliases and `withCount()` columns | Done |
| hasOne, belongsTo, morphOne relation sorting, `join_type`, self-join alias | Done, relations declared in the spec |
| `$sortableRelations`, relation detection by reflection | Done as the relation list; reflection is not applicable |
| hasMany, morphMany, morphTo rejected | Done (code 2) |
| `ColumnSortableException` codes 0, 1, 2 | Done: `Code` |
| `{column}Sortable` hook | Done for the queried model; hooks of the related model are not applicable |
| Default sort, `default_direction`, `default_first_column`, `allow_request_modification` | Done |
| `@sortablelink` options: title, query, attributes, `href`, classes, icons, fixed direction, formatting, `inject_title_as`, `override_query_string` | Done: `Link` |
| `@sortableurl` | Done: `Link.URL` |
| Config file (21 keys) | Done: `Options`, read from `COLUMNSORTABLE_*` by the adapter |
| `formatting_function` as any PHP function | Partly: named formats or any `func(string) string` |
| Blade directives, auto-discovery, `vendor:publish`, `allFilled` macro | Not applicable |

Estimated coverage of the package, including its Laravel integration (with the adapter): about 85%.

## Support and custom work

This package is built and maintained by [Özkan Özcan](https://ozkanozcan.com). See it running in the
[live demo](https://godemo.ozkanozcan.com).

Need a fix sooner, a custom feature, a port of another Laravel package, or a project moved to Laravel Go?
[Hire me](https://ozkanozcan.com/laravel-rust/?utm_source=github&utm_medium=readme&utm_campaign=ozsuite-go-columnsortable): I reply within one working day.

## License

MIT. See [LICENSE](LICENSE). The package mirrors `kyslik/column-sortable` (MIT, Copyright (c) 2017 Martin Kiesel); its
notice is in [NOTICE](NOTICE).
