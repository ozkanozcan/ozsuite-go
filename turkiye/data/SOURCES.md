# How the embedded data was built

The crate embeds only the 81 provinces (il) and the 973 districts (ilçe). These are public administrative facts
(plate codes, names, regions, telephone area codes). No third-party dataset, in particular no unlicensed or GPL
dataset from GitHub, was copied.

## Files

- `provinces.tsv`: plate code, name, geographical region, area code(s). Written by the author.
- `districts.tsv`: plate code and the district names of the province. Written by the author.

## Compilation

1. Provinces, plate codes, regions and area codes were written from the author's own knowledge of the administrative
   structure of Türkiye (81 provinces, 7 regions).
2. Districts were written province by province, using the official names with Turkish letters. The central district of
   a province that is not a metropolitan municipality is called `Merkez`.

## Checks (done on 2026-12-02)

- **Plate codes and names against PTT's own lookup page** (https://www.ptt.gov.tr/posta-kodu, which lists the 81
  provinces with plate codes in its page data): all 81 pairs agree.
- **Wikidata (CC0)** through the SPARQL endpoint https://query.wikidata.org/:
  - Provinces: instances of Q48336 (province of Turkey) with country Q43 return exactly 81 items. Wikidata's licence
    plate property (P395) is incomplete (no value for Konya, duplicated values for Rize and Uşak/Tunceli), so plate
    codes were taken from the PTT list above instead.
  - Districts: instances of Q1147395 (district of Turkey) located in one of the provinces return 1039 items. This
    is more than the real number because Wikidata holds duplicate items, items labelled with suffixes such as
    `(ilçe)` or `ilçesi`, disambiguation-style labels and unlabelled items. Labels were normalized (suffixes removed,
    Turkish letters folded to ASCII) and compared with `districts.tsv` per province. The comparison found two real
    districts missing from the first draft: Kemalpaşa (Artvin) and Derecik (Hakkari). All other differences were
    Wikidata noise (duplicates, unlabelled items, items that are not districts) and were checked by hand.
- **Totals**: 973 districts. The sum for the 30 metropolitan municipalities is 519 and for the 51 other provinces 454
  (each with a `Merkez` district), which matches the official figures (519 + 454 = 973).
- **Known counts**: İstanbul 39, Ankara 25, İzmir 30, Konya 31. They are asserted by the crate's tests.

## Wikidata items used for the check

Provinces: İstanbul Q534799, Ankara Q2297724, İzmir Q344490, Konya Q81551, Antalya Q40249, Adana Q40549 (all 81 were
read by the query `?p wdt:P31 wd:Q48336; wdt:P17 wd:Q43`). District class: Q1147395.

## Not embedded

Neighbourhoods (mahalle, semt, bucak, belde, köy) and postal codes are PTT's data. They are not in this crate and not
redistributed. `turkiye:install` imports the list the user downloads from https://www.ptt.gov.tr/posta-kodu.
At the time of writing that page offered an interactive lookup only (a JSON endpoint per province and district) and no
downloadable file, so the live download could not be verified; see the README.

## Updating

Districts change a few times per decade (new districts by law). Edit `districts.tsv`, run the tests (they pin the
total and the known counts, so update those too) and note the legal basis in the commit message.
