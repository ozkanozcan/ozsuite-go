package turkiye

import (
	"bufio"
	_ "embed" // for the embedded TSV data
	"fmt"
	"sort"
	"strconv"
	"strings"
	"sync"
)

//go:embed data/provinces.tsv
var provincesTSV string

//go:embed data/districts.tsv
var districtsTSV string

// Province is one of the 81 provinces (il) of Türkiye.
type Province struct {
	// ID is the plate code, 1 to 81. It is the province's identity.
	ID int `json:"id"`
	// Name is the name with Turkish letters, for example "İstanbul".
	Name string `json:"name"`
	// Slug is the ASCII slug of the name, for example "istanbul".
	Slug string `json:"slug"`
	// Region is the geographical region.
	Region Region `json:"region"`
	// AreaCodes are the telephone area codes without the leading zero.
	// İstanbul has two (212 Europe, 216 Asia).
	AreaCodes []int `json:"area_codes"`
}

// PlateCode returns the plate code as two-digit text: "01", "34".
func (p Province) PlateCode() string { return fmt.Sprintf("%02d", p.ID) }

// District is a district (ilçe) of a province.
type District struct {
	// ID is the plate code times 1000 plus the position (from 1) of the
	// district in the province's Turkish alphabetical list, so Adalar of
	// İstanbul is 34001. A new district can shift the ids after it.
	ID int `json:"id"`
	// Name is the name with Turkish letters. "Merkez" is the central district
	// of a province that is not a metropolitan municipality.
	Name string `json:"name"`
	// Slug is the ASCII slug of the name.
	Slug string `json:"slug"`
	// ProvinceID is the plate code of the province.
	ProvinceID int `json:"province_id"`
}

// Dataset is the immutable province and district data. It is safe for
// concurrent use; its methods return copies, never the internal slices.
type Dataset struct {
	provinces    []Province
	districts    []District
	ranges       map[int][2]int // plate -> [start, end) into districts
	provinceKeys map[string]int // search key -> plate
}

var loadEmbedded = sync.OnceValues(func() (*Dataset, error) {
	return Parse(provincesTSV, districtsTSV)
})

// Load returns the dataset built from the embedded TSV files. It is parsed once
// and the same read-only *Dataset is returned on every call.
func Load() (*Dataset, error) { return loadEmbedded() }

func dataLines(source string) []string {
	var out []string
	sc := bufio.NewScanner(strings.NewReader(source))
	sc.Buffer(make([]byte, 0, 64*1024), 1024*1024)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		out = append(out, line)
	}
	return out
}

// Parse builds a Dataset from the two TSV formats used by the embedded files:
// provinces as "plate<TAB>name<TAB>region<TAB>area codes" and districts as
// "plate<TAB>comma separated names". Lines starting with # are comments.
// Malformed lines return an error wrapping ErrInvalidData.
func Parse(provincesData, districtsData string) (*Dataset, error) {
	ds := &Dataset{ranges: map[int][2]int{}, provinceKeys: map[string]int{}}
	seen := map[int]bool{}

	for _, line := range dataLines(provincesData) {
		f := strings.Split(line, "\t")
		if len(f) < 4 {
			return nil, fmt.Errorf("%w: province line %q", ErrInvalidData, line)
		}
		id, err := strconv.Atoi(strings.TrimSpace(f[0]))
		if err != nil || id < 1 || id > 99 || seen[id] {
			return nil, fmt.Errorf("%w: province plate %q", ErrInvalidData, f[0])
		}
		region, err := FindRegion(f[2])
		if err != nil {
			return nil, fmt.Errorf("%w: province %q region %q", ErrInvalidData, f[1], f[2])
		}
		var codes []int
		for _, c := range strings.Split(f[3], ",") {
			if n, err := strconv.Atoi(strings.TrimSpace(c)); err == nil {
				codes = append(codes, n)
			}
		}
		seen[id] = true
		name := strings.TrimSpace(f[1])
		ds.provinces = append(ds.provinces, Province{ID: id, Name: name, Slug: ASCIISlug(name), Region: region, AreaCodes: codes})
	}
	sort.Slice(ds.provinces, func(i, j int) bool { return ds.provinces[i].ID < ds.provinces[j].ID })

	names := map[int][]string{}
	for _, line := range dataLines(districtsData) {
		plate, list, ok := strings.Cut(line, "\t")
		if !ok {
			return nil, fmt.Errorf("%w: district line %q", ErrInvalidData, line)
		}
		id, err := strconv.Atoi(strings.TrimSpace(plate))
		if err != nil || !seen[id] {
			return nil, fmt.Errorf("%w: district plate %q", ErrInvalidData, plate)
		}
		for _, n := range strings.Split(list, ",") {
			if n = strings.TrimSpace(n); n != "" {
				names[id] = append(names[id], n)
			}
		}
	}

	for _, p := range ds.provinces {
		list := names[p.ID]
		sort.SliceStable(list, func(i, j int) bool { return CompareTR(list[i], list[j]) < 0 })
		start := len(ds.districts)
		for i, n := range list {
			if i > 0 && list[i-1] == n {
				continue
			}
			ds.districts = append(ds.districts, District{
				ID: p.ID*1000 + len(ds.districts) - start + 1, Name: n, Slug: ASCIISlug(n), ProvinceID: p.ID,
			})
		}
		ds.ranges[p.ID] = [2]int{start, len(ds.districts)}
		ds.provinceKeys[SearchKey(p.Name)] = p.ID
	}
	return ds, nil
}

func cloneProvince(p Province) Province {
	p.AreaCodes = append([]int(nil), p.AreaCodes...)
	return p
}

// Provinces returns all provinces ordered by plate code.
func (d *Dataset) Provinces() []Province {
	out := make([]Province, len(d.provinces))
	for i, p := range d.provinces {
		out[i] = cloneProvince(p)
	}
	return out
}

// Districts returns all districts ordered by plate code, then Turkish
// alphabetically.
func (d *Dataset) Districts() []District { return append([]District(nil), d.districts...) }

// Province returns the province with this plate code, or ErrProvinceNotFound.
func (d *Dataset) Province(plate int) (Province, error) {
	for _, p := range d.provinces {
		if p.ID == plate {
			return cloneProvince(p), nil
		}
	}
	return Province{}, ErrProvinceNotFound
}

// FindProvince finds a province by name or plate code. Names are compared
// ignoring case and accents, so "istanbul", "İSTANBUL" and "Istanbul" all find
// İstanbul. A plate code may be given as text: "34", "06" or "6". It returns
// ErrProvinceNotFound when nothing matches.
func (d *Dataset) FindProvince(query string) (Province, error) {
	query = strings.TrimSpace(query)
	if query != "" && len(query) <= 2 && allDigits(query) {
		n, _ := strconv.Atoi(query)
		return d.Province(n)
	}
	if id, ok := d.provinceKeys[SearchKey(query)]; ok {
		return d.Province(id)
	}
	return Province{}, ErrProvinceNotFound
}

func allDigits(s string) bool {
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
}

// ProvincesIn returns the provinces of a region ordered by plate code.
func (d *Dataset) ProvincesIn(r Region) []Province {
	var out []Province
	for _, p := range d.provinces {
		if p.Region == r {
			out = append(out, cloneProvince(p))
		}
	}
	return out
}

// DistrictsOf returns the districts of the province with this plate code in
// Turkish alphabetical order, or nil when there is no such province.
func (d *Dataset) DistrictsOf(plate int) []District {
	r, ok := d.ranges[plate]
	if !ok {
		return nil
	}
	return append([]District(nil), d.districts[r[0]:r[1]]...)
}

// District returns the district with this id (see District.ID), or
// ErrDistrictNotFound.
func (d *Dataset) District(id int) (District, error) {
	for _, dist := range d.DistrictsOf(id / 1000) {
		if dist.ID == id {
			return dist, nil
		}
	}
	return District{}, ErrDistrictNotFound
}

// FindDistrict finds a district of the province with this plate code by name,
// ignoring case and accents. It returns ErrProvinceNotFound for an unknown
// province and ErrDistrictNotFound for an unknown district.
func (d *Dataset) FindDistrict(plate int, name string) (District, error) {
	if _, err := d.Province(plate); err != nil {
		return District{}, err
	}
	key := SearchKey(name)
	for _, dist := range d.DistrictsOf(plate) {
		if SearchKey(dist.Name) == key {
			return dist, nil
		}
	}
	return District{}, ErrDistrictNotFound
}

// FindDistricts returns every district with this name across all provinces.
// District names repeat (Merkez, Gölbaşı, Yenişehir), so there can be several.
func (d *Dataset) FindDistricts(name string) []District {
	key := SearchKey(name)
	var out []District
	for _, dist := range d.districts {
		if SearchKey(dist.Name) == key {
			out = append(out, dist)
		}
	}
	return out
}

// ProvinceOf returns the province a district belongs to.
func (d *Dataset) ProvinceOf(dist District) (Province, error) { return d.Province(dist.ProvinceID) }
