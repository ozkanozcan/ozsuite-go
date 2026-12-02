package turkiye

import (
	"encoding/json"
	"errors"
	"strings"
	"sync"
	"testing"
)

func mustLoad(t *testing.T) *Dataset {
	t.Helper()
	ds, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	return ds
}

func TestLoadCounts(t *testing.T) {
	ds := mustLoad(t)
	ps := ds.Provinces()
	if len(ps) != 81 {
		t.Fatalf("provinces = %d, want 81", len(ps))
	}
	for i, p := range ps {
		if p.ID != i+1 {
			t.Errorf("province %d has plate %d", i, p.ID)
		}
		if len(ds.DistrictsOf(p.ID)) == 0 || len(p.AreaCodes) == 0 || !p.Region.Valid() {
			t.Errorf("province %d incomplete: %+v", p.ID, p)
		}
	}
	if n := len(ds.Districts()); n != 973 {
		t.Errorf("districts = %d, want 973", n)
	}
	// The TSV is the source of truth for the total.
	total := 0
	for _, line := range dataLines(districtsTSV) {
		_, list, _ := strings.Cut(line, "\t")
		total += len(strings.Split(list, ","))
	}
	if total != len(ds.Districts()) {
		t.Errorf("TSV has %d names, dataset %d", total, len(ds.Districts()))
	}
	metro, other := 0, 0
	for _, p := range ps {
		if _, err := ds.FindDistrict(p.ID, "Merkez"); err == nil {
			other += len(ds.DistrictsOf(p.ID))
		} else {
			metro += len(ds.DistrictsOf(p.ID))
		}
	}
	if metro != 519 || other != 454 {
		t.Errorf("metro=%d other=%d, want 519 and 454", metro, other)
	}
}

func TestLoadIsShared(t *testing.T) {
	a, b := mustLoad(t), mustLoad(t)
	if a != b {
		t.Error("Load should return the same dataset")
	}
}

func TestKnownDistrictCounts(t *testing.T) {
	ds := mustLoad(t)
	for plate, want := range map[int]int{34: 39, 6: 25, 35: 30, 42: 31} {
		if got := len(ds.DistrictsOf(plate)); got != want {
			t.Errorf("plate %d: %d districts, want %d", plate, got, want)
		}
	}
	if ds.DistrictsOf(99) != nil {
		t.Error("unknown plate should give nil")
	}
}

func TestFindProvince(t *testing.T) {
	ds := mustLoad(t)
	for query, want := range map[string]int{
		"istanbul": 34, "İSTANBUL": 34, "Istanbul": 34, "ISTANBUL": 34, "IĞDIR": 76, "ığdır": 76,
		"06": 6, "6": 6, " 34 ": 34, "Afyon Karahisar": 3, "diyarbakir": 21, "ŞANLIURFA": 63,
	} {
		p, err := ds.FindProvince(query)
		if err != nil || p.ID != want {
			t.Errorf("FindProvince(%q) = %v, %v; want %d", query, p.ID, err, want)
		}
	}
	for _, q := range []string{"", "Atlantis", "00", "82", "123"} {
		if _, err := ds.FindProvince(q); !errors.Is(err, ErrProvinceNotFound) {
			t.Errorf("FindProvince(%q) err = %v", q, err)
		}
	}
}

func TestDistricts(t *testing.T) {
	ds := mustLoad(t)
	d, err := ds.FindDistrict(6, "CANKAYA")
	if err != nil || d.Name != "Çankaya" || d.ProvinceID != 6 {
		t.Fatalf("got %+v, %v", d, err)
	}
	if got, err := ds.District(d.ID); err != nil || got != d {
		t.Errorf("District(%d) = %+v, %v", d.ID, got, err)
	}
	first := ds.DistrictsOf(34)[0]
	if first.Name != "Adalar" || first.ID != 34001 {
		t.Errorf("first of 34 = %+v", first)
	}
	if _, err := ds.FindDistrict(6, "Kadıköy"); !errors.Is(err, ErrDistrictNotFound) {
		t.Errorf("err = %v", err)
	}
	if _, err := ds.FindDistrict(99, "x"); !errors.Is(err, ErrProvinceNotFound) {
		t.Errorf("err = %v", err)
	}
	if _, err := ds.District(34999); !errors.Is(err, ErrDistrictNotFound) {
		t.Errorf("err = %v", err)
	}
	if n := len(ds.FindDistricts("merkez")); n < 40 {
		t.Errorf("Merkez count = %d", n)
	}
	if p, err := ds.ProvinceOf(d); err != nil || p.Name != "Ankara" {
		t.Errorf("ProvinceOf = %+v, %v", p, err)
	}
}

func TestDistrictOrderIsTurkishAlphabetical(t *testing.T) {
	ds := mustLoad(t)
	for _, p := range ds.Provinces() {
		list := ds.DistrictsOf(p.ID)
		for i, d := range list {
			if d.ID != p.ID*1000+i+1 {
				t.Errorf("%s: id %d at position %d", d.Name, d.ID, i)
			}
			if i > 0 && CompareTR(list[i-1].Name, d.Name) > 0 {
				t.Errorf("plate %d: %s before %s", p.ID, list[i-1].Name, d.Name)
			}
		}
	}
}

func TestDatasetIsImmutable(t *testing.T) {
	ds := mustLoad(t)
	ps := ds.Provinces()
	ps[0].Name = "X"
	ps[0].AreaCodes[0] = 1
	ds.DistrictsOf(34)[0].Name = "X"
	ds.Districts()[0].Name = "X"
	p, _ := ds.Province(1)
	if p.Name != "Adana" || p.AreaCodes[0] != 322 || ds.DistrictsOf(34)[0].Name != "Adalar" {
		t.Error("mutating a returned copy changed the dataset")
	}
}

func TestConcurrentUse(t *testing.T) {
	var wg sync.WaitGroup
	for i := 0; i < 16; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			ds, _ := Load()
			_, _ = ds.FindProvince("istanbul")
			_ = ds.DistrictsOf(34)
		}()
	}
	wg.Wait()
}

func TestRegions(t *testing.T) {
	ds := mustLoad(t)
	if n := len(ds.ProvincesIn(Marmara)); n != 11 {
		t.Errorf("Marmara = %d, want 11", n)
	}
	sum := 0
	for _, r := range Regions() {
		sum += len(ds.ProvincesIn(r))
	}
	if sum != 81 {
		t.Errorf("sum = %d", sum)
	}
	for _, in := range []string{"ic anadolu", "İç Anadolu", "IC-ANADOLU"} {
		if r, err := FindRegion(in); err != nil || r != CentralAnatolia {
			t.Errorf("FindRegion(%q) = %v, %v", in, r, err)
		}
	}
	if _, err := FindRegion("Nowhere"); !errors.Is(err, ErrRegionNotFound) {
		t.Errorf("err = %v", err)
	}
	if CentralAnatolia.Slug() != "ic-anadolu" || CentralAnatolia.String() != "İç Anadolu" || Region(0).Name() != "" {
		t.Error("region names")
	}
	b, _ := json.Marshal(Province{ID: 34, Region: Marmara})
	if !strings.Contains(string(b), `"region":"Marmara"`) {
		t.Errorf("json = %s", b)
	}
	var r Region
	if err := json.Unmarshal([]byte(`"Ege"`), &r); err != nil || r != Aegean {
		t.Errorf("unmarshal = %v, %v", r, err)
	}
}

func TestParseErrors(t *testing.T) {
	for name, c := range map[string][2]string{
		"short province": {"1\tAdana", ""},
		"bad plate":      {"x\tAdana\tAkdeniz\t322", ""},
		"bad region":     {"1\tAdana\tMars\t322", ""},
		"duplicate":      {"1\tA\tEge\t1\n1\tB\tEge\t2", ""},
		"unknown plate":  {"1\tAdana\tAkdeniz\t322", "2\tX"},
		"no tab":         {"1\tAdana\tAkdeniz\t322", "1 X"},
	} {
		if _, err := Parse(c[0], c[1]); !errors.Is(err, ErrInvalidData) {
			t.Errorf("%s: err = %v", name, err)
		}
	}
	ds, err := Parse("# c\n1\tAdana\tAkdeniz\t322\n", "1\tSeyhan,Seyhan,Çukurova\n")
	if err != nil || len(ds.Districts()) != 2 {
		t.Errorf("dedupe: %v %v", ds, err)
	}
}

func TestText(t *testing.T) {
	eq := func(got, want string) {
		t.Helper()
		if got != want {
			t.Errorf("got %q, want %q", got, want)
		}
	}
	eq(UpperTR("ışık istanbul"), "IŞIK İSTANBUL")
	eq(LowerTR("IŞIK İSTANBUL"), "ışık istanbul")
	eq(UpperTR("diyarbakır"), "DİYARBAKIR")
	eq(LowerTR("DİYARBAKIR"), "diyarbakır")
	eq(TitleCaseTR("IĞDIR"), "Iğdır")
	eq(TitleCaseTR("İZMİR"), "İzmir")
	eq(TitleCaseTR("ÇANKAYA MAHALLESİ"), "Çankaya Mahallesi")
	eq(TitleCaseTR("ATATÜRK MAH."), "Atatürk Mah.")
	eq(TitleCaseTR("19 MAYIS MAHALLESİ"), "19 Mayıs Mahallesi")
	eq(TitleCaseTR("KARA'NIN KÖYÜ"), "Kara'nın Köyü")
	eq(TitleCaseTR("ADA-1/İÇ"), "Ada-1/İç")
	eq(ASCIISlug("İstanbul"), "istanbul")
	eq(ASCIISlug("Iğdır"), "igdir")
	eq(ASCIISlug("Şanlıurfa"), "sanliurfa")
	eq(ASCIISlug("  19 Mayıs / Merkez "), "19-mayis-merkez")
	eq(SearchKey("İSTANBUL"), "istanbul")
	eq(SearchKey("Istanbul"), "istanbul")
	eq(SearchKey("Afyon Karahisar"), SearchKey("AFYONKARAHİSAR"))
	eq(SearchKey("ISPARTA"), "isparta")
}

func TestCompareTR(t *testing.T) {
	names := []string{"Şişli", "Sarıyer", "Çatalca", "Cide", "Işık", "İnebolu", "Ilgaz", "Ümraniye", "Ulus"}
	// insertion sort using CompareTR
	for i := 1; i < len(names); i++ {
		for j := i; j > 0 && CompareTR(names[j-1], names[j]) > 0; j-- {
			names[j-1], names[j] = names[j], names[j-1]
		}
	}
	want := "Cide Çatalca Ilgaz Işık İnebolu Sarıyer Şişli Ulus Ümraniye"
	if got := strings.Join(names, " "); got != want {
		t.Errorf("got %s", got)
	}
	if CompareTR("a", "a") != 0 || CompareTR("a", "ab") >= 0 || CompareTR("1", "a") >= 0 {
		t.Error("compare basics")
	}
}

func TestPostal(t *testing.T) {
	ds := mustLoad(t)
	for code, want := range map[string]bool{"34010": true, "01100": true, "81000": true, "3401": false, "00100": false, "82000": false, "34 10": false, " 34010": false, "3401a": false, "340100": false} {
		if IsValidPostalCode(code) != want {
			t.Errorf("IsValidPostalCode(%q) != %v", code, want)
		}
	}
	if p, err := ds.PostalCodeProvince("06420"); err != nil || p.Name != "Ankara" {
		t.Errorf("got %+v, %v", p, err)
	}
	if _, err := ds.PostalCodeProvince("123"); !errors.Is(err, ErrInvalidPostalCode) {
		t.Errorf("err = %v", err)
	}
	if !ds.PostalCodeMatchesProvince("06420", "Ankara") || !ds.PostalCodeMatchesProvince("06420", "6") ||
		ds.PostalCodeMatchesProvince("34420", "Ankara") || ds.PostalCodeMatchesProvince("06420", "Atlantis") ||
		ds.PostalCodeMatchesProvince("bad", "Ankara") {
		t.Error("PostalCodeMatchesProvince")
	}
	if !ds.DistrictInProvince("ankara", "CANKAYA") || ds.DistrictInProvince("İzmir", "Çankaya") || ds.DistrictInProvince("x", "Çankaya") {
		t.Error("DistrictInProvince")
	}
}

func TestNormalizePostalCode(t *testing.T) {
	for in, want := range map[string]string{"1100": "01100", "01100": "01100", " 34710 ": "34710", "1100.0": "01100", "6": "00006"} {
		if got, err := NormalizePostalCode(in); err != nil || got != want {
			t.Errorf("%q = %q, %v; want %q", in, got, err, want)
		}
	}
	for _, in := range []string{"", "123456", "12a45", "1.5"} {
		if _, err := NormalizePostalCode(in); !errors.Is(err, ErrInvalidPostalCode) {
			t.Errorf("%q err = %v", in, err)
		}
	}
}

func TestSourceDateFromName(t *testing.T) {
	cases := map[string]string{"pk_20241031.xlsx": "2024-10-31", "x_19990101": "", "pk_202410311.xlsx": "", "pk_20241331": "", "noname": ""}
	for in, want := range cases {
		got, ok := SourceDateFromName(in)
		if got != want || ok != (want != "") {
			t.Errorf("%q = %q, %v", in, got, ok)
		}
	}
}
