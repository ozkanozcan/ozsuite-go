# turkiye

Turkish administrative address data for Go: the 81 provinces (il) with plate code, region and telephone area codes, and the 973 districts (ilçe). Pure Go, standard library only, data embedded with `go:embed`. Go port of the core of the Rust crate `laravel-turkiye`, part of OzSuite.

This is a community package, not an official Laravel package. It is not affiliated with PTT.

**Laravel Go compatibility:** the adapter module [laravelgo/turkiye](../laravelgo/turkiye) requires Laravel Go v0.3.0
since v0.1.1.

## Install

```sh
go get github.com/ozkanozcan/ozsuite-go/turkiye
```

## Usage

```go
ds, err := turkiye.Load() // parsed once, read-only, safe for concurrent use
if err != nil { /* the embedded data is broken */ }

p, err := ds.FindProvince("ISTANBUL") // also "istanbul", "İstanbul", "34", "6"
fmt.Println(p.ID, p.Name, p.Region, p.AreaCodes) // 34 İstanbul Marmara [212 216]
fmt.Println(len(ds.DistrictsOf(p.ID)))           // 39

d, _ := ds.FindDistrict(6, "CANKAYA") // Çankaya, ID 6xxx
fmt.Println(d.Name, d.Slug)

for _, p := range ds.ProvincesIn(turkiye.Marmara) { /* 11 provinces */ }

turkiye.IsValidPostalCode("34710")                 // true: 5 digits, first two = plate code
ds.PostalCodeMatchesProvince("06420", "Ankara")    // true
ds.DistrictInProvince("ankara", "CANKAYA")         // true
```

Turkish text helpers: `UpperTR`, `LowerTR`, `TitleCaseTR`, `ASCIIFold`, `ASCIISlug`, `SearchKey` and `CompareTR` handle the dotted and dotless i (`İ`/`i`, `I`/`ı`) correctly. Lookups compare `SearchKey` values, so case, accents and spaces are ignored.

`District.ID` is the plate code times 1000 plus the position in the province's Turkish alphabetical list (`34001` is Adalar). A new district can shift later ids, so store plate code and name if you must survive data updates.

`Province` and `District` have JSON tags, so `json.Marshal` gives dropdown-ready objects. `Parse(provincesTSV, districtsTSV)` builds a dataset from your own data in the same TSV format.

## Immutability

`Load` returns one shared `*Dataset`. Every method returns copies, so callers cannot change the data.

## Errors

Sentinel errors, test with `errors.Is`: `ErrProvinceNotFound`, `ErrDistrictNotFound`, `ErrRegionNotFound`, `ErrInvalidPostalCode`, `ErrInvalidData`.

## Not included

- Neighbourhoods (mahalle) and the PTT postal code list. That is PTT data and is not redistributed. The Rust crate downloads it at install time and imports it into a database; that network and spreadsheet work is out of scope here. The pure helpers `NormalizePostalCode` and `SourceDateFromName` are ported.
- Database models and seeders.

## Data and licenses

Provinces and districts were compiled from public administrative facts and checked against PTT's lookup page and Wikidata (CC0). See [data/SOURCES.md](data/SOURCES.md). The code is MIT licensed.

## Laravel Go

See [laravelgo/turkiye](../laravelgo/turkiye) for the Laravel Go adapter (service and validation rules).

## Testing

`go test ./...`. No network access is used. The tests pin 81 provinces, 973 districts (519 in the 30 metropolitan provinces, 454 elsewhere) and known counts (İstanbul 39, Ankara 25, İzmir 30, Konya 31).

## Support and custom work

This package is built and maintained by [Özkan Özcan](https://ozkanozcan.com). See it running in the
[live demo](https://godemo.ozkanozcan.com).

Need a fix sooner, a custom feature, a port of another Laravel package, or a project moved to Laravel Go?
[Hire me](https://ozkanozcan.com/laravel-rust/?utm_source=github&utm_medium=readme&utm_campaign=ozsuite-go-turkiye): I reply within one working day.
