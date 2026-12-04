# laravelgo/columnsortable

Column sorting for Laravel Go: sort `model.Builder` queries by the request's `sort` and `direction`, sort by relation
columns, and render sortable table header links in templates. Part of OzSuite for Go.

Laravel Go counterpart of [kyslik/column-sortable](https://github.com/Kyslik/column-sortable) (created by Martin Kiesel,
MIT licensed). A community package, not an official Laravel package. It is a thin adapter over the framework-free core
[`columnsortable`](../../columnsortable).

## Install

```shell
go get github.com/ozkanozcan/ozsuite-go/laravelgo/columnsortable
```

In `bootstrap/app.go`:

```go
Packages: []laravel.Package{columnsortable.New()},
```

It reads the `COLUMNSORTABLE_*` settings, registers the package as a service (`columnsortable.From(ctx)`), a web
middleware that keeps the current request for the view functions, and the template functions. `New` accepts functions that
change the settings after the environment was read.

## Make a model sortable

```go
var userSorter = columnsortable.Sorter[User]{
	Spec: columnsortable.NewSpec("users").
		Sortable("id", "name", "email").
		SortableAs("posts_count").
		Relation(columnsortable.HasOne("detail", "user_details", "user_id", "id").Sortable("address", "phone_number")),
	Hooks: map[string]columnsortable.HookFunc[User]{
		"address": func(b *model.Builder[User], d columnsortable.Direction) *model.Builder[User] { /* own joins */ return b },
	},
	Default: &columnsortable.DefaultSort{Column: "name"},
}

func index(r *web.Request) *web.Response {
	query, err := userSorter.Apply(r, model.Query[User]())
	if err != nil {
		return web.Fail(web.Errorf(400, "invalid sort")) // user input
	}
	users, err := query.Get(r)
	// ...
}
```

`?sort=detail.phone_number` adds a left join (`COLUMNSORTABLE_JOIN_TYPE=inner` for an inner join) and orders by the joined
column. A column outside the allowlist is ignored. Laravel Go's `model` package keeps its relation definitions private, so
relations are declared in the spec (this is the PHP `$sortableRelations`) and so are the sortable columns (there is no
schema look-up). Aliases must be plain identifiers.

Pagination: `columnsortable.QueryAppends(r)` is the current query without `page`, for a paginator's query-string append.

## Templates

```html
<th>{{ sortablelink "name" }}</th>
<th>{{ sortablelink "name" "Username" (sortableQuery "filter" "active") (sortableAttrs "rel" "nofollow" "class" "btn") }}</th>
<th>{{ sortablelink "detail.phone_number" "Phone" nil (sortableAttrs "href" "/people#list") }}</th>
<option value="{{ sortableurl "name" (sortableQuery "direction" "desc") }}">Name Z-A</option>
```

`sortablelink column [title [query [attributes]]]` returns safe markup; a title of type `template.HTML` is written
unescaped. `sortableurl column [query [href]]` returns the plain URL. `sortableQuery` and `sortableAttrs` build the map
arguments (Go templates have no map literals). Pages outside the `web` middleware group render nothing for these functions.

## Configuration

| Variable | Default | Meaning |
| --- | --- | --- |
| `COLUMNSORTABLE_ALPHA_ROWS` / `_CLASS` | `description,email,name,slug` / `fa fa-sort-alpha` | Column type `alpha` |
| `COLUMNSORTABLE_AMOUNT_ROWS` / `_CLASS` | `amount,price` / `fa fa-sort-amount` | Column type `amount` |
| `COLUMNSORTABLE_NUMERIC_ROWS` / `_CLASS` | `created_at,updated_at,level,id,phone_number` / `fa fa-sort-numeric` | Column type `numeric` |
| `COLUMNSORTABLE_ENABLE_ICONS` | `true` | Render icons |
| `COLUMNSORTABLE_DEFAULT_ICON_SET` | `fa fa-sort` | Sorted column of no type |
| `COLUMNSORTABLE_SORTABLE_ICON` | `fa fa-sort` | Column that is not sorted |
| `COLUMNSORTABLE_CLICKABLE_ICON` | `false` | Icon inside the anchor |
| `COLUMNSORTABLE_ICON_TEXT_SEPARATOR` | space | Between link and icon |
| `COLUMNSORTABLE_ASC_SUFFIX` / `_DESC_SUFFIX` | `-asc` / `-desc` | Font Awesome 5: `-up` / `-down` |
| `COLUMNSORTABLE_ANCHOR_CLASS`, `_ACTIVE_ANCHOR_CLASS`, `_DIRECTION_ANCHOR_CLASS_PREFIX` | unset | Anchor classes |
| `COLUMNSORTABLE_URI_RELATION_COLUMN_SEPARATOR` | `.` | `relation.column` separator |
| `COLUMNSORTABLE_FORMATTING_FUNCTION` | `ucfirst` | `ucfirst`, `lcfirst`, `ucwords`, `strtolower`, `strtoupper`, `none` |
| `COLUMNSORTABLE_FORMAT_CUSTOM_TITLES` | `true` | Format custom titles too |
| `COLUMNSORTABLE_INJECT_TITLE_AS` | unset | Add the title to the query string under this key |
| `COLUMNSORTABLE_ALLOW_REQUEST_MODIFICATION` | `true` | Default sort visible to the links |
| `COLUMNSORTABLE_DEFAULT_DIRECTION`, `_DEFAULT_DIRECTION_UNSORTED` | `asc` | Default and first-click direction |
| `COLUMNSORTABLE_DEFAULT_FIRST_COLUMN` | `false` | Sort by the first sortable column by default |
| `COLUMNSORTABLE_JOIN_TYPE` | `left` | `left` or `inner` |
| `COLUMNSORTABLE_OVERRIDE_QUERY_STRING` | `false` | The link's parameters win over the current query string |

An invalid value stops the application from starting. More column types: `Config.ExtraColumns` in a `New` function.

## Coverage

About 85% of kyslik/column-sortable including its Laravel integration; see the table in the
[core README](../../columnsortable/README.md). Not done: model-derived column lists and relation keys (Laravel Go's model
metadata is private), hooks on a related model.

## License

MIT. See [LICENSE](LICENSE). The package mirrors `kyslik/column-sortable` (MIT, Copyright (c) 2017 Martin Kiesel); its
notice is in [NOTICE](NOTICE).
