package holidays

import "time"

// Finland: public holidays. Midsummer Eve and Christmas Eve are not statutory but are days off
// by custom and collective agreements, so they are bank days.
func fiRules() []rule {
	return []rule{
		newRule("new_years_day", "New Year's Day", "Uudenvuodenpäivä", whenFixed(time.January, 1)),
		newRule("epiphany", "Epiphany", "Loppiainen", whenFixed(time.January, 6)),
		newRule("good_friday", "Good Friday", "Pitkäperjantai", whenEaster(-2)),
		newRule("easter_sunday", "Easter Sunday", "Pääsiäispäivä", whenEaster(0)),
		newRule("easter_monday", "Easter Monday", "Toinen pääsiäispäivä", whenEaster(1)),
		newRule("may_day", "May Day", "Vappu", whenFixed(time.May, 1)),
		newRule("ascension_day", "Ascension Day", "Helatorstai", whenEaster(39)),
		newRule("whit_sunday", "Whit Sunday", "Helluntaipäivä", whenEaster(49)),
		newRule("midsummer_eve", "Midsummer Eve", "Juhannusaatto", whenOnOrAfter(time.June, 19, time.Friday)).bank(),
		newRule("midsummer_day", "Midsummer Day", "Juhannuspäivä", whenOnOrAfter(time.June, 20, time.Saturday)),
		newRule("all_saints_day", "All Saints' Day", "Pyhäinpäivä", whenOnOrAfter(time.October, 31, time.Saturday)),
		newRule("independence_day", "Independence Day", "Itsenäisyyspäivä", whenFixed(time.December, 6)),
		newRule("christmas_eve", "Christmas Eve", "Jouluaatto", whenFixed(time.December, 24)).bank(),
		newRule("christmas_day", "Christmas Day", "Joulupäivä", whenFixed(time.December, 25)),
		newRule("st_stephens_day", "St. Stephen's Day", "Tapaninpäivä", whenFixed(time.December, 26)),
	}
}

func fiDefinition() definition {
	return national("FI", "Finland", "Suomi", "fi", fiRules())
}
