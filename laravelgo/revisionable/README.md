# laravelgo/revisionable

A revision history for Laravel Go models: every changed column becomes a row in a `revisions` table with the old and
new value and the user who changed it. Part of OzSuite for Go. The Go counterpart of the `laravel-revisionable`
Rust crate, built on the [core module](../../revisionable).

**Laravel Go counterpart of [venturecraft/revisionable](https://github.com/VentureCraft/revisionable)** (created by
Chris Duell and Venture Craft, MIT licensed). A community package, not an official Laravel package.

## Install

```shell
go get github.com/ozkanozcan/ozsuite-go/laravelgo/revisionable
```

Install the package with the models to track in `bootstrap/app.go`; it registers the `revisions` migration, the
configuration and the model event listeners:

```go
Packages: []laravel.Package{
	revisionable.New(revisionable.Track[Article](), revisionable.Track[Comment]()),
},
```

Then run `laravel migrate`.

## Usage

Models need nothing to be tracked. They choose options and display behavior by implementing optional interfaces:

```go
func (Article) RevisionOptions() revisionable.Options {
	return revisionable.Options{
		DontKeep:         []string{"views"},
		CreationsEnabled: true,
		HistoryLimit:     500,
		Cleanup:          true,
		FormattedFields:  map[string]string{"public": "boolean:No|Yes"},
	}
}

func (c Category) IdentifiableName() string { return c.Name }

func (Article) RevisionRelations() []revisionable.Relation {
	return []revisionable.Relation{revisionable.RelatedModel[Category]("category_id", nil)}
}
```

`model.Create`, `model.Update`, `model.Save` and `model.Delete` then store revisions. Show the history:

```go
revisions, err := revisionable.History(article).OrderBy("id").Get(ctx)
for _, r := range revisions {
	user, _ := revisionable.UserResponsible[User](ctx, r)
	fmt.Println(user.Name, "changed", revisionable.FieldName[Article](r),
		"from", *revisionable.OldValue[Article](ctx, r), "to", *revisionable.NewValue[Article](ctx, r))
}
```

`revisionable.ClassHistory[Article](100)` lists the latest revisions of all articles, `HistoryOf[Article](ctx, r)`
loads the revised model. The options table and formatters are described in the [core module](../../revisionable).

### Who made the change

`CurrentUserID(ctx)` is the authenticated user of `go.laravel.com/auth` (an integer id), or what `WithUser(ctx, &id)`
set. `Without(ctx)` skips revisions for a block (imports, seeders).

### Events

`RevisionsSaved[M]`, `RevisionCreated[M]` and `RevisionDeleted[M]` are the counterparts of `revisionable.saved`,
`.created` and `.deleted`; listen with `laravel.Listen`.

### Environment

| Variable | PHP key | Default | Meaning |
| --- | --- | --- | --- |
| `REVISIONABLE_ENABLED` | | `true` | Turn revisions off for the application. |
| `REVISIONABLE_ADDITIONAL_FIELDS` | `additional_fields` | none | Comma separated model columns copied into each revision; add them, nullable, to `revisions`. |

## Differences from the PHP package

- Models are registered with `Track[M]()` instead of a trait that boots itself. Revisions are stored by the listeners
  of the framework's `Created`, `Updated` and `Deleted` events, so writes that dispatch none (query writes,
  `event.Muted`) store no revisions.
- The user comes from the authenticated context (no Sentry, Sentinel, Backpack or SleepingOwl lookups).
- Soft deletes are updates of `deleted_at` and are stored like any other update.
- Keys must be integers. `revisionable_type` holds the morph name, not a class name.
- Related names are declared in `RevisionRelations`; the `model` config key has no counterpart.

## Coverage of venturecraft/revisionable

About 90% of the package, including its Laravel integration: migration, update, creation and force-delete revisions,
keep and dont-keep, history limit and cleanup, additional fields, user id, identifiable names, formatters, history
accessors (`revisionHistory`, `classRevisionHistory`, `userResponsible`, `historyOf`) and events. Not applicable:
`vendor:publish`, the legacy base class, Laravel 4 migrate, Ardent, and the separate soft-delete revision.

## License

MIT. See [LICENSE](LICENSE). The API mirrors venturecraft/revisionable (MIT, Copyright (c) 2014 Davis Peixoto);
its notice is in [NOTICE](NOTICE).
