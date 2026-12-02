package holidays

import "time"

// Poland: public holidays (Ustawa o dniach wolnych od pracy). Christmas Eve is a holiday from
// 2025.
func plRules() []rule {
	return []rule{
		newRule("new_years_day", "New Year's Day", "Nowy Rok", whenFixed(time.January, 1)),
		newRule("epiphany", "Epiphany", "Święto Trzech Króli", whenFixed(time.January, 6)).from(2011),
		newRule("easter_sunday", "Easter Sunday", "Wielkanoc", whenEaster(0)),
		newRule("easter_monday", "Easter Monday", "Poniedziałek Wielkanocny", whenEaster(1)),
		newRule("labour_day", "Labour Day", "Święto Pracy", whenFixed(time.May, 1)),
		newRule("constitution_day", "Constitution Day", "Święto Konstytucji 3 Maja", whenFixed(time.May, 3)),
		newRule("whit_sunday", "Whit Sunday", "Zielone Świątki", whenEaster(49)),
		newRule("corpus_christi", "Corpus Christi", "Boże Ciało", whenEaster(60)),
		newRule("assumption_day", "Assumption Day", "Wniebowzięcie Najświętszej Maryi Panny", whenFixed(time.August, 15)),
		newRule("all_saints_day", "All Saints' Day", "Wszystkich Świętych", whenFixed(time.November, 1)),
		newRule("independence_day", "Independence Day", "Narodowe Święto Niepodległości", whenFixed(time.November, 11)),
		newRule("christmas_eve", "Christmas Eve", "Wigilia Bożego Narodzenia", whenFixed(time.December, 24)).from(2025),
		newRule("christmas_day", "Christmas Day", "Boże Narodzenie (pierwszy dzień)", whenFixed(time.December, 25)),
		newRule("st_stephens_day", "Second Day of Christmas", "Boże Narodzenie (drugi dzień)", whenFixed(time.December, 26)),
	}
}

func plDefinition() definition {
	return national("PL", "Poland", "Polska", "pl", plRules())
}
