// Package turkiye provides Turkish administrative address data: the 81
// provinces (il) with plate code, region and telephone area codes, and the 973
// districts (ilçe). The data is embedded in the binary.
//
// Lookups ignore Turkish case and accents, so "istanbul", "İSTANBUL" and
// "Istanbul" all find İstanbul. The package also has Turkish text helpers
// (UpperTR, LowerTR, TitleCaseTR, ASCIISlug, CompareTR) and offline postal code
// helpers. Neighbourhoods and postal code lists are PTT data and are not
// included.
//
//	ds, err := turkiye.Load()
//	if err != nil { ... }
//	p, _ := ds.FindProvince("ISTANBUL")
//	fmt.Println(p.ID, len(ds.DistrictsOf(p.ID))) // 34 39
package turkiye
