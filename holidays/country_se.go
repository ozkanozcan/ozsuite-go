package holidays

import "time"

// Sweden: public holidays (Lag om allmänna helgdagar). Midsummer Eve, Christmas Eve and New
// Year's Eve are not public holidays but are days off for most employers and banks, so they are
// bank days.
func seRules() []rule {
	return []rule{
		newRule("new_years_day", "New Year's Day", "Nyårsdagen", whenFixed(time.January, 1)),
		newRule("epiphany", "Epiphany", "Trettondedag jul", whenFixed(time.January, 6)),
		newRule("good_friday", "Good Friday", "Långfredagen", whenEaster(-2)),
		newRule("easter_sunday", "Easter Sunday", "Påskdagen", whenEaster(0)),
		newRule("easter_monday", "Easter Monday", "Annandag påsk", whenEaster(1)),
		newRule("may_day", "May Day", "Första maj", whenFixed(time.May, 1)),
		newRule("ascension_day", "Ascension Day", "Kristi himmelsfärdsdag", whenEaster(39)),
		newRule("national_day", "National Day of Sweden", "Sveriges nationaldag", whenFixed(time.June, 6)).from(2005),
		newRule("whit_sunday", "Whit Sunday", "Pingstdagen", whenEaster(49)),
		newRule("midsummer_eve", "Midsummer Eve", "Midsommarafton", whenOnOrAfter(time.June, 19, time.Friday)).bank(),
		newRule("midsummer_day", "Midsummer Day", "Midsommardagen", whenOnOrAfter(time.June, 20, time.Saturday)),
		newRule("all_saints_day", "All Saints' Day", "Alla helgons dag", whenOnOrAfter(time.October, 31, time.Saturday)),
		newRule("christmas_eve", "Christmas Eve", "Julafton", whenFixed(time.December, 24)).bank(),
		newRule("christmas_day", "Christmas Day", "Juldagen", whenFixed(time.December, 25)),
		newRule("st_stephens_day", "Second Day of Christmas", "Annandag jul", whenFixed(time.December, 26)),
		newRule("new_years_eve", "New Year's Eve", "Nyårsafton", whenFixed(time.December, 31)).bank(),
	}
}

func seDefinition() definition {
	return national("SE", "Sweden", "Sverige", "sv", seRules())
}
