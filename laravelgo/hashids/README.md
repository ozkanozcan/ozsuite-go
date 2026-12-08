# laravelgo/hashids

[Hashids](https://hashids.org) for [Laravel Go](https://laravel.com/go). A thin adapter over the framework-independent
[hashids](../../hashids) core module. Part of OzSuite for Go.

It is the Go counterpart of the PHP package [`vinkla/hashids`](https://github.com/vinkla/hashids) and its Laravel wrapper
`vinkla/laravel-hashids`, so an application moving from PHP keeps its ids and URLs: the same salt, minimum length and
alphabet give the same ids.

This is a community package, not an official Laravel package. Laravel Go is pre-1.0, so its API may change; all
framework code lives in this module, the core does not depend on it.

## Install

```shell
go get github.com/ozkanozcan/ozsuite-go/laravelgo/hashids
```

Requires Go 1.27 and Laravel Go v0.1.0 or newer; tested with v0.3.0. List the package in `bootstrap/app.go`:

```go
import (
	laravel "go.laravel.com"

	"github.com/ozkanozcan/ozsuite-go/laravelgo/hashids"
)

func Options() laravel.Options {
	return laravel.Options{
		Packages: []laravel.Package{hashids.New()},
	}
}
```

`hashids.New` accepts functions that change the settings after they are read from the environment, which is how more
named connections are added (the `connections` array of `config/hashids.php`):

```go
hashids.New(func(cfg *hashids.Config) {
	cfg.Connections = map[string]hashids.ConnectionConfig{
		"alternative": {Salt: "another salt", Length: 10},
	}
})
```

An entry named `main` replaces the one built from the environment.

## Configuration

Put the settings in `.env` (see [.env.example](.env.example)). They describe the `main` connection.

| Variable | Default | Meaning |
| --- | --- | --- |
| `HASHIDS_SALT` | empty | Salt of the `main` connection. Use the PHP application's value to keep its ids. |
| `HASHIDS_LENGTH` | `0` | Minimum id length (`length` in PHP). |
| `HASHIDS_ALPHABET` | Hashids default | Custom alphabet: at least 16 unique characters, no spaces. |
| `HASHIDS_CONNECTION` | `main` | Name of the default connection. |

`Register` returns an error, so the application refuses to start, when `HASHIDS_LENGTH` is not a non-negative integer,
an alphabet is invalid or the default connection is not configured. The salt is a secret: keep it in `.env`. It is
never logged, never part of an error message and redacted from `fmt` output of `Config`.

## Encoding and decoding

`hashids.From(ctx)` returns the `*hashids.Manager` of the application, like the `Hashids` facade in PHP:

```go
m := hashids.From(r)

id := m.EncodeOne(42)                    // default connection
id, err := m.Encode([]uint64{1, 2, 3})
n, err := m.DecodeOne("jR")              // 1
numbers, err := m.Decode(id)
hex, err := m.EncodeHex("507f1f77bcf86cd799439011")

alt, err := m.Connection("alternative")  // like Hashids::connection('alternative')
alt.EncodeOne(42)
```

Like `laravel.ServicesOf`, `From` panics when the package is not installed.

## Validation rule

`hashids.Valid` accepts a string that decodes to exactly one number on the connection. An empty value passes, so combine
it with `rule.Required` when the field is mandatory:

```go
func (f *UpdatePost) Rules() []validation.FieldRules {
	return []validation.FieldRules{
		rule.Field(&f.Post, rule.Required, hashids.Valid{}),
		rule.Field(&f.Author, hashids.Valid{Connection: "alternative"}),
	}
}
```

## Route parameters

Laravel Go finds a model from a route parameter by a table column (`model.FromRoute`, `RouteKeyName`) and has no hook
for a custom route key, so there is no Laravel-style implicit binding by encoded id. These helpers decode the
parameter and look the model up by the decoded primary key:

```go
route.Get("/posts/{post}", posts.Show).Name("posts.show")

func Show(r *web.Request) *web.Response {
	post, err := hashids.FindFromRoute[models.Post](r, "post") // GET /posts/jR
	if err != nil {
		return web.Fail(err)
	}

	return web.JSON(post)
}
```

- `hashids.RouteID(r, "post")` returns the decoded number, for when you query yourself.
- `hashids.Encode(ctx, post.ID)` builds the id for links: `urls.Route(r, "posts.show", "post", id)`.
- `hashids.OnConnection("alternative")` is an option for all three that picks a named connection.

An id that does not decode (a plain number, another salt, tampering) gives a `*hashids.NotFoundError`, and a missing row
gives the framework's `*db.NotFoundError`; both answer `404`. `FindFromRoute` needs the model's `ID` field to be an
unsigned integer type.

## Error handling

The core sentinels are re-exported: `ErrInvalidConfig`, `ErrAlphabetTooShort`, `ErrAlphabetHasSpace`,
`ErrNegativeLength`, `ErrUnknownConnection`, `ErrInvalidID`, `ErrNotSingle`, `ErrNoNumbers`, `ErrInvalidHex`. Match them
with `errors.Is`. See the core README for details and the PHP differences (numbers are `uint64`, invalid input returns
an error).

Hashids is obfuscation, not encryption. Do not use it to protect sensitive data.

## Testing

Tests run the real package through `laraveltest`, including a SQLite-backed route test:

```go
client := laraveltest.New(t,
	laravel.Options{Packages: []laravel.Package{hashids.New()}},
	laraveltest.Env(map[string]string{"HASHIDS_SALT": "this is my salt"}),
)
id := hashids.From(client.Context()).EncodeOne(42)
client.Get("/posts/" + id).AssertOK()
```

## License

MIT.
