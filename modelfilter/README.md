# modelfilter

Map the keys of a query string to filter methods that narrow a query. Framework-free core of the OzSuite model filter,
the Go counterpart of the `laravel-model-filter` Rust crate. Part of OzSuite for Go. This is a community package, not an
official Laravel package.

**Laravel Go counterpart of [tucker-eric/eloquentfilter](https://github.com/Tucker-Eric/EloquentFilter)** (by Eric Tucker,
MIT). Written from the package's public behavior; no code was copied. For Laravel Go models, relation filters,
pagination and the `model:filter` command use [laravelgo/modelfilter](../laravelgo/modelfilter).

**Laravel Go compatibility:** the adapter module [laravelgo/modelfilter](../laravelgo/modelfilter) requires Laravel Go v0.3.0
since v0.1.1.

## Install

```shell
go get github.com/ozkanozcan/ozsuite-go/modelfilter
```

Requires Go 1.24 or newer.

## Usage

`Filter[Q]` works on any query type `Q`. A method is registered under the name an input key maps to: a trailing `_id` is
dropped (`company_id` is `company`) and the key is camel cased (`first_name` is `firstName`).

```go
filter := modelfilter.New[[]string]().
	Method("company", func(q []string, v any) []string { return append(q, fmt.Sprint("company_id = ", v)) }).
	BlacklistMethod("secret")

input := modelfilter.NewInput().Set("company_id", 7).Set("name", "") // or InputFromValues(r.URL.Query())
applied := filter.Handle(nil, input)
// applied.Query == []string{"company_id = 7"}; empty values never reach a method
```

Options: `DropIDSuffix`, `ConvertToCamelCasedMethods`, `AllowEmptyFilters`, `IncludeInput`, `Setup` (global constraints,
may add input), `MethodWithInput`, `Relation` (input aliases), `DisableRelations`.

## Coverage of tucker-eric/eloquentfilter

Core: input to method mapping, empty input handling, `setup`/`push`/`input`, blacklist, relation input aliases and the
relation introspection methods, naming helpers and generator naming/stub rendering: done. Model scopes, `whereHas`
relation filters, pagination and the command live in the adapter. Estimated coverage of the whole package pair:
about 85 percent (see the adapter README for the table).

## Support and custom work

This package is built and maintained by [Özkan Özcan](https://ozkanozcan.com). See it running in the
[live demo](https://godemo.ozkanozcan.com).

Need a fix sooner, a custom feature, a port of another Laravel package, or a project moved to Laravel Go?
[Hire me](https://ozkanozcan.com/laravel-rust/?utm_source=github&utm_medium=readme&utm_campaign=ozsuite-go-modelfilter): I reply within one working day.

## License

MIT. See [LICENSE](LICENSE); the original's notice is in [NOTICE](NOTICE).
