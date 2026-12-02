package holidays

import "time"

// Italy: national holidays (Law 260/1949 and later amendments), including St Francis of Assisi
// on 4 October from 2026.
//
// Patron saints' days of each city are not included.
func itRules() []rule {
	return []rule{
		newRule("new_years_day", "New Year's Day", "Capodanno", whenFixed(time.January, 1)),
		newRule("epiphany", "Epiphany", "Epifania", whenFixed(time.January, 6)),
		newRule("easter_sunday", "Easter Sunday", "Pasqua", whenEaster(0)),
		newRule("easter_monday", "Easter Monday", "Lunedì dell'Angelo", whenEaster(1)),
		newRule("liberation_day", "Liberation Day", "Festa della Liberazione", whenFixed(time.April, 25)),
		newRule("labour_day", "Labour Day", "Festa del Lavoro", whenFixed(time.May, 1)),
		newRule("republic_day", "Republic Day", "Festa della Repubblica", whenFixed(time.June, 2)),
		newRule("assumption_day", "Assumption Day", "Ferragosto", whenFixed(time.August, 15)),
		newRule("st_francis_day", "St. Francis of Assisi's Day", "San Francesco d'Assisi", whenFixed(time.October, 4)).from(2026),
		newRule("all_saints_day", "All Saints' Day", "Tutti i Santi", whenFixed(time.November, 1)),
		newRule("immaculate_conception", "Immaculate Conception", "Immacolata Concezione", whenFixed(time.December, 8)),
		newRule("christmas_day", "Christmas Day", "Natale", whenFixed(time.December, 25)),
		newRule("st_stephens_day", "St. Stephen's Day", "Santo Stefano", whenFixed(time.December, 26)),
	}
}

func itDefinition() definition {
	return national("IT", "Italy", "Italia", "it", itRules())
}
