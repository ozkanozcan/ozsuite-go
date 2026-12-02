package holidays

import (
	"slices"
	"strings"
)

// Region is a region with its own holidays, such as a German Land or
// Scotland.
type Region struct {
	// Code is the code without the country prefix, such as "BY" for "DE-BY".
	Code string
	// Name is the English name.
	Name string
	// Aliases are other codes accepted for the region, such as "WLS" for
	// England and Wales.
	Aliases []string
}

// definition is everything the engine needs to know about a country.
type definition struct {
	code, name, localName, language string
	weekend                         Weekend
	regions                         []Region
	rules                           []rule
	post                            postFunc
	minYear, maxYear                int
}

// Years every country's rules cover by default.
const (
	// MinYear is the first year the rule engine supports by default.
	MinYear = 1980
	// MaxYear is the last year the rule engine supports by default.
	MaxYear = 2099
)

// Country is a supported country, identified by its ISO 3166-1 alpha-2 code.
// Use the constants or [ParseCountry]; an unsupported value makes the
// constructors and methods fail with an error matching ErrUnknownCountry (the
// descriptive methods return empty values).
type Country string

// Supported countries.
const (
	// Australia (AU): national holidays; state holidays are not modelled.
	Australia Country = "AU"
	// Austria (AT).
	Austria Country = "AT"
	// Belgium (BE): the ten legal holidays.
	Belgium Country = "BE"
	// Brazil (BR): national holidays; Carnival and Corpus Christi as bank days.
	Brazil Country = "BR"
	// Canada (CA): federal general holidays of the Canada Labour Code.
	Canada Country = "CA"
	// Czechia (CZ).
	Czechia Country = "CZ"
	// Denmark (DK).
	Denmark Country = "DK"
	// Finland (FI).
	Finland Country = "FI"
	// France (FR): national holidays, with Alsace-Moselle as a region.
	France Country = "FR"
	// Germany (DE), with the 16 Laender as regions.
	Germany Country = "DE"
	// Greece (GR): Orthodox Easter based.
	Greece Country = "GR"
	// India (IN): the three fixed national holidays only.
	India Country = "IN"
	// Ireland (IE).
	Ireland Country = "IE"
	// Italy (IT).
	Italy Country = "IT"
	// Japan (JP), with substitute and sandwiched holidays.
	Japan Country = "JP"
	// Mexico (MX): Ley Federal del Trabajo rest days, plus bank days.
	Mexico Country = "MX"
	// Netherlands (NL).
	Netherlands Country = "NL"
	// Norway (NO).
	Norway Country = "NO"
	// Poland (PL).
	Poland Country = "PL"
	// Portugal (PT).
	Portugal Country = "PT"
	// Spain (ES): national holidays; regional holidays are not modelled.
	Spain Country = "ES"
	// Sweden (SE).
	Sweden Country = "SE"
	// Switzerland (CH): holidays observed in every canton.
	Switzerland Country = "CH"
	// Turkiye (TR), including half-day eves and the Diyanet feast table.
	Turkiye Country = "TR"
	// UnitedKingdom (GB), with England and Wales, Scotland and Northern
	// Ireland as regions.
	UnitedKingdom Country = "GB"
	// UnitedStates (US): federal holidays.
	UnitedStates Country = "US"
)

// Countries returns every supported country, in alphabetical order of their
// English names.
func Countries() []Country {
	return []Country{
		Australia, Austria, Belgium, Brazil, Canada, Czechia, Denmark, Finland, France, Germany,
		Greece, India, Ireland, Italy, Japan, Mexico, Netherlands, Norway, Poland, Portugal,
		Spain, Sweden, Switzerland, Turkiye, UnitedKingdom, UnitedStates,
	}
}

// ParseCountry finds a country by its ISO 3166-1 alpha-2 code, ignoring case
// and surrounding spaces. "UK" is accepted for "GB". An unsupported code fails
// with an error matching ErrUnknownCountry.
func ParseCountry(code string) (Country, error) {
	trimmed := strings.TrimSpace(code)
	upper := strings.ToUpper(trimmed)
	if upper == "UK" {
		upper = "GB"
	}
	c := Country(upper)
	if _, ok := lookup(c); !ok {
		return "", &UnknownCountryError{Code: trimmed}
	}
	return c, nil
}

func lookup(c Country) (definition, bool) {
	switch c {
	case Australia:
		return auDefinition(), true
	case Austria:
		return atDefinition(), true
	case Belgium:
		return beDefinition(), true
	case Brazil:
		return brDefinition(), true
	case Canada:
		return caDefinition(), true
	case Czechia:
		return czDefinition(), true
	case Denmark:
		return dkDefinition(), true
	case Finland:
		return fiDefinition(), true
	case France:
		return frDefinition(), true
	case Germany:
		return deDefinition(), true
	case Greece:
		return grDefinition(), true
	case India:
		return inDefinition(), true
	case Ireland:
		return ieDefinition(), true
	case Italy:
		return itDefinition(), true
	case Japan:
		return jpDefinition(), true
	case Mexico:
		return mxDefinition(), true
	case Netherlands:
		return nlDefinition(), true
	case Norway:
		return noDefinition(), true
	case Poland:
		return plDefinition(), true
	case Portugal:
		return ptDefinition(), true
	case Spain:
		return esDefinition(), true
	case Sweden:
		return seDefinition(), true
	case Switzerland:
		return chDefinition(), true
	case Turkiye:
		return trDefinition(), true
	case UnitedKingdom:
		return gbDefinition(), true
	case UnitedStates:
		return usDefinition(), true
	}
	return definition{}, false
}

func (c Country) definition() (definition, error) {
	def, ok := lookup(c)
	if !ok {
		return definition{}, &UnknownCountryError{Code: string(c)}
	}
	return def, nil
}

// national is a country with a Saturday-Sunday weekend, no regions and the
// default year range.
func national(code, name, localName, language string, rules []rule) definition {
	return definition{
		code:      code,
		name:      name,
		localName: localName,
		language:  language,
		weekend:   WeekendSaturdaySunday,
		rules:     rules,
		minYear:   MinYear,
		maxYear:   MaxYear,
	}
}

// Valid reports whether c is a supported country.
func (c Country) Valid() bool {
	_, ok := lookup(c)
	return ok
}

// Code returns the ISO 3166-1 alpha-2 code, such as "TR".
func (c Country) Code() string { return string(c) }

// String returns the ISO code.
func (c Country) String() string { return string(c) }

// Name returns the English name, such as "Türkiye". It is empty for an
// unsupported country.
func (c Country) Name() string {
	def, _ := lookup(c)
	return def.name
}

// LocalName returns the name in the country's language, such as "Türkiye" or
// "Deutschland".
func (c Country) LocalName() string {
	def, _ := lookup(c)
	return def.localName
}

// Language returns the ISO 639-1 code of the language used for
// [Holiday.LocalName].
func (c Country) Language() string {
	def, _ := lookup(c)
	return def.language
}

// Weekend returns the country's usual weekend.
func (c Country) Weekend() Weekend {
	def, _ := lookup(c)
	return def.weekend
}

// Regions returns the regions with holidays of their own. It is empty for
// countries modelled only nationally.
func (c Country) Regions() []Region {
	def, _ := lookup(c)
	return slices.Clone(def.regions)
}

// SupportedYears returns the first and last year this package can compute for
// the country. The rule engine covers 1980 to 2099; Turkiye is limited to the
// years of the embedded Diyanet table of Islamic feasts.
func (c Country) SupportedYears() (first, last int) {
	def, _ := lookup(c)
	return def.minYear, def.maxYear
}

// Region finds one of the country's regions by code ("SCT", "GB-SCT",
// "gb-sct") or alias. It fails with an error matching ErrUnknownRegion when
// the country has no such region.
func (c Country) Region(code string) (Region, error) {
	def, err := c.definition()
	if err != nil {
		return Region{}, err
	}
	return def.region(code)
}

func (d definition) region(code string) (Region, error) {
	trimmed := strings.TrimSpace(code)
	bare := trimmed
	if prefix, rest, ok := strings.Cut(trimmed, "-"); ok && strings.EqualFold(prefix, d.code) {
		bare = rest
	}
	for _, r := range d.regions {
		if strings.EqualFold(r.Code, bare) ||
			slices.ContainsFunc(r.Aliases, func(a string) bool { return strings.EqualFold(a, bare) }) {
			r.Aliases = slices.Clone(r.Aliases)
			return r, nil
		}
	}
	return Region{}, &UnknownRegionError{Country: d.code, Region: code}
}

// Holidays returns the national holidays in year. It is shorthand for
// New(c) followed by Calendar.Holidays.
func (c Country) Holidays(year int) ([]Holiday, error) {
	cal, err := New(c)
	if err != nil {
		return nil, err
	}
	return cal.Holidays(year)
}
