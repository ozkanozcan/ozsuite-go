package holidays

import "time"

// Austria: public holidays of the Arbeitsruhegesetz (section 7). Patron saints' days of the
// Laender are school holidays only and are not included.
func atRules() []rule {
	return []rule{
		newRule("new_years_day", "New Year's Day", "Neujahr", whenFixed(time.January, 1)),
		newRule("epiphany", "Epiphany", "Heilige Drei Könige", whenFixed(time.January, 6)),
		newRule("easter_sunday", "Easter Sunday", "Ostersonntag", whenEaster(0)),
		newRule("easter_monday", "Easter Monday", "Ostermontag", whenEaster(1)),
		newRule("labour_day", "National Holiday", "Staatsfeiertag", whenFixed(time.May, 1)),
		newRule("ascension_day", "Ascension Day", "Christi Himmelfahrt", whenEaster(39)),
		newRule("whit_sunday", "Whit Sunday", "Pfingstsonntag", whenEaster(49)),
		newRule("whit_monday", "Whit Monday", "Pfingstmontag", whenEaster(50)),
		newRule("corpus_christi", "Corpus Christi", "Fronleichnam", whenEaster(60)),
		newRule("assumption_day", "Assumption Day", "Mariä Himmelfahrt", whenFixed(time.August, 15)),
		newRule("national_day", "National Day", "Nationalfeiertag", whenFixed(time.October, 26)),
		newRule("all_saints_day", "All Saints' Day", "Allerheiligen", whenFixed(time.November, 1)),
		newRule("immaculate_conception", "Immaculate Conception", "Mariä Empfängnis", whenFixed(time.December, 8)),
		newRule("christmas_day", "Christmas Day", "Christtag", whenFixed(time.December, 25)),
		newRule("st_stephens_day", "St. Stephen's Day", "Stefanitag", whenFixed(time.December, 26)),
	}
}

func atDefinition() definition {
	return national("AT", "Austria", "Österreich", "de", atRules())
}
