# laravelgo/slug

URL slugs for [Laravel Go](https://laravel.com/go) models: a slug is filled in when a row is created (and
optionally when it is updated), it is unique, and it is correct for Turkish, German and Cyrillic text. A thin adapter
over the framework-independent [slug](../../slug) core module. Part of OzSuite for Go.

This is a community package, not an official Laravel package. Laravel Go is pre-1.0, so its API may change; all
framework code lives in this module, the core does not depend on it.

**PHP counterparts:** [spatie/laravel-sluggable](https://github.com/spatie/laravel-sluggable) and
[cviebrock/eloquent-sluggable](https://github.com/cviebrock/eloquent-sluggable). Covered: slug generation from one
or several columns, unique suffixes, uniqueness per scope (tenant), soft-deleted rows, regeneration on update,
reserved slugs, maximum length, custom separator, finding a row by slug. Not covered: several slug columns on one
model, translatable (JSON) slugs, a route-binding trait (use `model:` route keys of the framework with your slug
column), a slug history table.

## Install

```shell
go get github.com/ozkanozcan/ozsuite-go/laravelgo/slug
```

Requires Go 1.27 and Laravel Go v0.1.0 or newer; tested with v0.3.0. Installing the package is optional, it only reads the `SLUG_*` defaults
from the environment. List it in `bootstrap/app.go`:

```go
import (
	laravel "go.laravel.com"

	"github.com/ozkanozcan/ozsuite-go/laravelgo/slug"
)

func Options() laravel.Options {
	return laravel.Options{
		Packages: []laravel.Package{slug.New()},
	}
}
```

`slug.New` accepts functions that change the settings after they are read from the environment:

```go
slug.New(func(c *slug.Config) { c.Locale = slug.LocaleTurkish })
```

Without the package the hooks below still work, with the defaults of `slug.DefaultSettings()`.

## Configuration

Put the settings in `.env` (see [.env.example](.env.example)). `Register` returns an error, so the application
refuses to start, when a value is invalid (an unknown locale, a bad number, a negative length). The names are the
same as in the Rust crate.

| Variable | Default | Meaning |
| --- | --- | --- |
| `SLUG_SEPARATOR` | `-` | Word and suffix separator. |
| `SLUG_MAX_LENGTH` | none | Longest slug in characters, before the unique suffix. |
| `SLUG_MAX_LENGTH_KEEP_WORDS` | `true` | Cut on a word boundary. |
| `SLUG_LOWERCASE` | `true` | Lowercase slugs. |
| `SLUG_TRANSLITERATE` | `true` | ASCII output. `false` keeps letters of any script. |
| `SLUG_LOCALE` | `default` | `default`, `tr`, `de`, `da` (also `nb`, `nn`, `no`) or `uk`. |
| `SLUG_RESERVED` | none | Comma-separated reserved slugs, for example `create,edit,admin`. |
| `SLUG_FIRST_SUFFIX` | `2` | First unique suffix. |
| `SLUG_UNIQUE` | `true` | Make slugs unique. |
| `SLUG_ON_UPDATE` | `false` | Regenerate when a source column changes on update. |
| `SLUG_INCLUDE_TRASHED` | `false` | Count soft-deleted rows for uniqueness. |

## A model with a slug

Laravel Go runs a model's `Creating` and `Updating` [hooks](https://laravel.com/go) inside every single-model write,
in the same transaction. That is the extension point this package uses: implement `slug.Sluggable` on the pointer
receiver and forward the two hooks.

```go
// models/post.go
type Post struct {
	ID        int64      `json:"id"`
	TenantID  int64      `json:"tenant_id"`
	Title     string     `json:"title"`
	Slug      string     `json:"slug" db:",default"` // lets the hook leave it empty; keep a database default
	DeletedAt *time.Time `json:"deleted_at"`
	CreatedAt time.Time  `json:"created_at"`
	UpdatedAt time.Time  `json:"updated_at"`
}

func (p *Post) SlugField() *string { return &p.Slug }

func (p *Post) SlugSources() []slug.Source {
	return []slug.Source{slug.Column("title", p.Title)}
}

// Optional: unique per tenant instead of in the whole table.
func (p *Post) SlugScope() []slug.Scope {
	return []slug.Scope{{Column: "tenant_id", Value: p.TenantID}}
}

// Optional: soft-deleted rows are ignored for uniqueness (unless SLUG_INCLUDE_TRASHED).
func (p *Post) SlugTrashedColumn() string { return "deleted_at" }

func (p *Post) Creating(ctx context.Context) error { return slug.Creating(ctx, p) }

func (p *Post) Updating(ctx context.Context, values db.Values) error {
	return slug.Updating(ctx, p, values)
}
```

Now `model.Create(ctx, &Post{TenantID: 1, Title: "Hello, World!"})` stores `hello-world`; the second one in the same
tenant stores `hello-world-2`; another tenant gets `hello-world` again.

- **Sources.** `SlugSources` may list several columns, joined with a space (`first_name last_name`).
  `slug.Column(name, value)` takes strings, `*string`, `fmt.Stringer`, numbers and bools; empty values contribute
  nothing. `slug.Text(value)` is a computed source that is not a column.
- **Create.** A slug already set is kept as it is. When the sources produce nothing (empty title, punctuation only)
  no slug is set, so keep a database default on the column.
- **Update.** By default an update never changes a non-empty slug. To regenerate one, update it to an empty string
  with the other changes: `model.Update(ctx, &post, db.Values{"title": "New", "slug": ""})`. With
  `SLUG_ON_UPDATE=true` (or `Settings.OnUpdate`) the slug follows its source columns. The row itself is ignored when
  checking uniqueness, so an unchanged title never turns `post` into `post-2`. A non-empty slug set explicitly in an
  update is kept. `OnUpdate` needs `model.Update`: with `model.Save` the receiver already holds the new values, so
  a change cannot be detected there; set the slug field to `""` before `Save` to regenerate.
- **Per-model settings.** Implement `SlugSettings(defaults slug.Settings) slug.Settings` and change what the model
  needs (`Options.MaxLength`, `Options.Reserved`, `Unique`, `OnUpdate`, `IncludeTrashed`, a full `Options`).
- **Another column name.** Implement `SlugColumn() string` (default `slug`).
- **Finding by slug.** `slug.FindBySlug[Post](ctx, "hello-world")` returns the model or `*db.NotFoundError`, which
  the framework answers with 404 (`db.IsNotFound(err)` to handle it yourself). Soft-deleted rows are skipped.
- **One slug column per model.** The PHP packages allow several; here a model has one.

### Hooks and writes that skip them

Hooks run for single-model writes (`model.Create`, `model.Update`, `model.Save`, `model.UpdateOrCreate`,
`model.FirstOrCreate`). The framework does not run them for `model.InsertMany`, `model.Upsert` or query `Update`.
For those, and to preview a slug, call `Generate`:

```go
s, err := slug.Generate(ctx, &Post{TenantID: 7}, "Hello World") // hello-world-2 when taken in tenant 7
```

`Generate` uses the model's settings, scope and soft-delete column, and ignores the row itself when the model has
a primary key. Because the framework's hooks are interface methods and not automatic, you must add the two
forwarding methods yourself; there is no struct tag or embedded type that does it for you in Laravel Go v0.1.0.

Uniqueness is checked with one query, then the suffix is picked in memory, like the PHP packages. Two concurrent
requests can still pick the same slug: keep a unique index on the column and retry on a violation.

## Validation rule

`slug.Format` checks that a field looks like a slug the way this package builds them (single separators, no leading
or trailing separator, lowercase ASCII by default, not reserved). It follows `SLUG_SEPARATOR`, `SLUG_LOWERCASE`,
`SLUG_TRANSLITERATE` and `SLUG_RESERVED`. It accepts an empty value, like the framework's own optional rules:

```go
rule.Field(&f.Slug, rule.Required, rule.Max(100), slug.Format{}, model.Unique[models.Post]())
```

## Error handling

The core errors are re-exported for `errors.Is`: `slug.ErrEmptySlug` (from `Generate`), `slug.ErrLookup` (a failed
uniqueness query; the database error is wrapped too), `slug.ErrSuffixTaken`, `slug.ErrInvalidOptions`,
`slug.ErrUnknownLocale`. A hook error aborts the write and rolls back its transaction.

## Testing

The package tests run against the framework's in-memory SQLite with `laraveltest`; no external service is used.

```shell
go test ./...
```

In your own tests, `laraveltest.New` with `slug.New()` in `Packages` and your migrations gives the hooks a database.

## License

MIT. See [LICENSE](LICENSE).
