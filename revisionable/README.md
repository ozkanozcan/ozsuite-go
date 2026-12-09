# revisionable

The framework-free core of a model revision history for Go: decide which changes of a model are stored, apply
history limits and cleanup, and format stored values for display. Standard library only, no database. Part of
OzSuite for Go. It is the Go counterpart of the `laravel-revisionable` Rust crate.

**Laravel Go counterpart of [venturecraft/revisionable](https://github.com/VentureCraft/revisionable)** (created by
Chris Duell and Venture Craft, MIT licensed). A community package, not an official Laravel package. The adapter that
stores revisions for Laravel Go models is [laravelgo/revisionable](../laravelgo/revisionable).

**Laravel Go compatibility:** the adapter module [laravelgo/revisionable](../laravelgo/revisionable) requires Laravel Go v0.3.0
since v0.1.1.

## Install

```shell
go get github.com/ozkanozcan/ozsuite-go/revisionable
```

Requires Go 1.24 or newer.

## Usage

```go
opts := revisionable.Options{
	DontKeep:        []string{"views"},
	HistoryLimit:    500,
	Cleanup:         true,
	FormattedFields: map[string]string{"public": "boolean:No|Yes"},
}.WithDefaults()

changes := []revisionable.FieldChange{
	{Key: "title", Old: revisionable.Str("Something"), New: revisionable.Str("Something else")},
	{Key: "views", Old: revisionable.Str("1"), New: revisionable.Str("2")},
}
userID := int64(7)
plan := opts.PlanUpdate(changes, existing, &userID, nil)
// delete the plan.Prune oldest revisions, then store plan.Revisions

name := revisionable.FieldName("plan_id", opts) // "plan"
text := revisionable.FormatValue("public", revisionable.Str("1"), opts.FormattedFields) // "Yes"
```

### Options

| PHP property | `Options` field | Default |
| --- | --- | --- |
| `$revisionEnabled` | `Disabled` | revisions on |
| `$revisionCreationsEnabled` | `CreationsEnabled` | false |
| `$revisionForceDeleteEnabled` | `ForceDeleteEnabled` | false |
| `$keepRevisionOf` | `Keep` (wins over `DontKeep`) | all columns |
| `$dontKeepRevisionOf` | `DontKeep` | none |
| `$historyLimit` | `HistoryLimit` (`HasLimit` for 0) | unlimited |
| `$revisionCleanup` | `Cleanup` | false |
| `$revisionFormattedFields` | `FormattedFields` | none |
| `$revisionFormattedFieldNames` | `FormattedFieldNames` | none |
| `$revisionNullString` / `$revisionUnknownString` | `NullString` / `UnknownString` | `nothing` / `unknown` |

### Formatters

`string:<strong>%s</strong>`, `boolean:No|Yes`, `options:search.On the search|network.In networks`,
`datetime:m/d/Y g:i A` (PHP date format: `d D j l N S w z F m M n t L Y y a A g G h H i s u v e T P p O Z c r U`),
`isEmpty:Nothing|%s`.

## Coverage of venturecraft/revisionable

| Feature | Status |
| --- | --- |
| Revision on update, only changed columns | done |
| keep / dont keep with precedence, disable a field | done |
| enabled, creations, force delete switches | done (planning; storing is in the adapter) |
| historyLimit and revisionCleanup | done |
| JSON key-order normalization | done |
| additional fields | done (carried in the plan) |
| Field formatters and field names, null and unknown strings | done |
| Database table, model events, user id, history queries, events | the adapter |
| Soft delete revision, legacy base class, vendor:publish | not applicable |

About 45% of the package on its own (the decision and display logic); with the adapter about 90%.

## Support and custom work

This package is built and maintained by [Özkan Özcan](https://ozkanozcan.com). See it running in the
[live demo](https://godemo.ozkanozcan.com).

Need a fix sooner, a custom feature, a port of another Laravel package, or a project moved to Laravel Go?
[Hire me](https://ozkanozcan.com/laravel-rust/?utm_source=github&utm_medium=readme&utm_campaign=ozsuite-go-revisionable): I reply within one working day.

## License

MIT. See [LICENSE](LICENSE). The API mirrors venturecraft/revisionable (MIT, Copyright (c) 2014 Davis Peixoto);
its notice is in [NOTICE](NOTICE).
