package holidays

import "time"

// Switzerland: the holidays observed in every canton. Only 1 August is federal law; New Year's
// Day, Ascension Day and Christmas Day are holidays in all 26 cantons.
//
// Every other holiday (Good Friday, Easter Monday, Whit Monday, 2 January, 26 December, Catholic
// feasts, Geneva's and Neuchâtel's days and more) is cantonal and not modelled in this version.
func chRules() []rule {
	return []rule{
		newRule("new_years_day", "New Year's Day", "Neujahr", whenFixed(time.January, 1)),
		newRule("ascension_day", "Ascension Day", "Auffahrt", whenEaster(39)),
		newRule("national_day", "Swiss National Day", "Bundesfeier", whenFixed(time.August, 1)),
		newRule("christmas_day", "Christmas Day", "Weihnachten", whenFixed(time.December, 25)),
	}
}

func chDefinition() definition {
	return national("CH", "Switzerland", "Schweiz", "de", chRules())
}
