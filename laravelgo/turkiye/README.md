# laravelgo/turkiye

Laravel Go adapter for [turkiye](../../turkiye): Turkish provinces and districts as an application service, plus validation rules.

This is a community package, not an official Laravel package. The core module has no Laravel dependency and works in any Go program.

## Install

```sh
go get github.com/ozkanozcan/ozsuite-go/laravelgo/turkiye
```

In `bootstrap/app.go`:

```go
import turkiye "github.com/ozkanozcan/ozsuite-go/laravelgo/turkiye"

laravel.Options{
	Packages: []laravel.Package{turkiye.New()},
}
```

The package needs no environment variables and no `.env` keys (so there is no `.env.example`).

## The service

```go
ds := turkiye.From(ctx) // *turkiye.Dataset, the core dataset
p, err := ds.FindProvince("istanbul")
districts := ds.DistrictsOf(p.ID)
```

`From` panics if the package is not installed, like `laravel.ServicesOf`. `Register` is idempotent. `Dataset`, `District` and `Region` are aliases of the core types; the core `Province` is `core.Province` from `github.com/ozkanozcan/ozsuite-go/turkiye` because `Province` is the validation rule here.

## Validation rules

Use them with `rule.Field` like any custom rule. All of them accept an empty value, so add `rule.Required` when the field is mandatory. They do not need the package to be installed; they read the embedded dataset directly.

| Rule | Passes when |
| --- | --- |
| `turkiye.Province{}` | the value is a province name or plate code (`"Ankara"`, `"06"`, `6`), case and accents ignored |
| `turkiye.PlateCode{}` | the value is a plate code from 1 to 81 (number or text) |
| `turkiye.DistrictOf{ProvinceField: "province"}` | the value is a district of the province in the sibling field. Passes when that field is empty or not a province (its own rules report that) |
| `turkiye.PostalCode{}` | five digits, the first two a plate code. `PostalCode{ProvinceField: "province"}` also checks the province |

```go
func (a *Address) Rules() validation.Rules {
	return validation.For(a,
		rule.Field(&a.Province, rule.Required, turkiye.Province{}),
		rule.Field(&a.District, rule.Required, turkiye.DistrictOf{ProvinceField: "province"}),
		rule.Field(&a.PostalCode, rule.Required, turkiye.PostalCode{ProvinceField: "province"}),
	)
}
```

## Errors

`ErrProvinceNotFound`, `ErrDistrictNotFound`, `ErrRegionNotFound` and `ErrInvalidPostalCode` are re-exported from the core.

## Not ported

Database migrations, seeders, the `turkiye:seed` and `turkiye:install` commands and the PTT postal code import of the Rust crate.

## Testing

Tests use `validation.Validate` and `laraveltest`. No network. In the OzSuite workspace the adapter needs `replace` lines in `go.work` for the unpublished core modules (see the repository notes).
