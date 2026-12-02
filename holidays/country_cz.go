package holidays

import "time"

// Czechia: public holidays (Act No. 245/2000 Coll.). Good Friday is a holiday from 2016.
func czRules() []rule {
	return []rule{
		newRule("new_years_day", "Restoration Day of the Independent Czech State; New Year's Day", "Den obnovy samostatného českého státu; Nový rok", whenFixed(time.January, 1)),
		newRule("good_friday", "Good Friday", "Velký pátek", whenEaster(-2)).from(2016),
		newRule("easter_monday", "Easter Monday", "Velikonoční pondělí", whenEaster(1)),
		newRule("labour_day", "Labour Day", "Svátek práce", whenFixed(time.May, 1)),
		newRule("victory_day", "Victory Day", "Den vítězství", whenFixed(time.May, 8)),
		newRule("saints_cyril_and_methodius_day", "Saints Cyril and Methodius Day", "Den slovanských věrozvěstů Cyrila a Metoděje", whenFixed(time.July, 5)),
		newRule("jan_hus_day", "Jan Hus Day", "Den upálení mistra Jana Husa", whenFixed(time.July, 6)),
		newRule("statehood_day", "St. Wenceslas Day (Czech Statehood Day)", "Den české státnosti", whenFixed(time.September, 28)),
		newRule("independence_day", "Independent Czechoslovak State Day", "Den vzniku samostatného československého státu", whenFixed(time.October, 28)),
		newRule("freedom_and_democracy_day", "Struggle for Freedom and Democracy Day", "Den boje za svobodu a demokracii", whenFixed(time.November, 17)),
		newRule("christmas_eve", "Christmas Eve", "Štědrý den", whenFixed(time.December, 24)),
		newRule("christmas_day", "Christmas Day", "1. svátek vánoční", whenFixed(time.December, 25)),
		newRule("st_stephens_day", "St. Stephen's Day", "2. svátek vánoční", whenFixed(time.December, 26)),
	}
}

func czDefinition() definition {
	return national("CZ", "Czechia", "Česko", "cs", czRules())
}
