package turkiye

import "fmt"

// Region is one of the seven geographical regions (coğrafi bölge) of Türkiye.
type Region int

// The seven regions, in the conventional order. The zero Region is invalid.
const (
	// Marmara is the Marmara Bölgesi.
	Marmara Region = iota + 1
	// Aegean is the Ege Bölgesi.
	Aegean
	// Mediterranean is the Akdeniz Bölgesi.
	Mediterranean
	// CentralAnatolia is the İç Anadolu Bölgesi.
	CentralAnatolia
	// BlackSea is the Karadeniz Bölgesi.
	BlackSea
	// EasternAnatolia is the Doğu Anadolu Bölgesi.
	EasternAnatolia
	// SoutheasternAnatolia is the Güneydoğu Anadolu Bölgesi.
	SoutheasternAnatolia
)

var regionNames = [...]string{
	Marmara:              "Marmara",
	Aegean:               "Ege",
	Mediterranean:        "Akdeniz",
	CentralAnatolia:      "İç Anadolu",
	BlackSea:             "Karadeniz",
	EasternAnatolia:      "Doğu Anadolu",
	SoutheasternAnatolia: "Güneydoğu Anadolu",
}

// Regions returns all seven regions in the conventional order.
func Regions() []Region {
	return []Region{Marmara, Aegean, Mediterranean, CentralAnatolia, BlackSea, EasternAnatolia, SoutheasternAnatolia}
}

// Valid reports whether r is one of the seven regions.
func (r Region) Valid() bool { return r >= Marmara && r <= SoutheasternAnatolia }

// Name returns the Turkish name without the word "Bölgesi", for example
// "İç Anadolu". It returns "" for an invalid Region.
func (r Region) Name() string {
	if !r.Valid() {
		return ""
	}
	return regionNames[r]
}

// String implements fmt.Stringer and returns Name.
func (r Region) String() string {
	if !r.Valid() {
		return fmt.Sprintf("Region(%d)", int(r))
	}
	return regionNames[r]
}

// Slug returns the ASCII slug of the name, for example "ic-anadolu".
func (r Region) Slug() string { return ASCIISlug(r.Name()) }

// MarshalText implements encoding.TextMarshaler (JSON uses the Turkish name).
func (r Region) MarshalText() ([]byte, error) {
	if !r.Valid() {
		return nil, ErrRegionNotFound
	}
	return []byte(regionNames[r]), nil
}

// UnmarshalText implements encoding.TextUnmarshaler using FindRegion.
func (r *Region) UnmarshalText(text []byte) error {
	found, err := FindRegion(string(text))
	if err != nil {
		return err
	}
	*r = found
	return nil
}

// FindRegion finds a region by its Turkish name or slug, ignoring case and
// accents: "ic anadolu", "İç Anadolu" and "IC-ANADOLU" all match. It returns
// ErrRegionNotFound when nothing matches.
func FindRegion(name string) (Region, error) {
	key := SearchKey(name)
	for _, r := range Regions() {
		if SearchKey(regionNames[r]) == key {
			return r, nil
		}
	}
	return 0, ErrRegionNotFound
}
