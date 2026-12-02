package holidays

import "time"

// Norway: public holidays (Lov om helligdager og helligdagsfred, and 1 and 17 May). Christmas
// Eve is a bank closing day.
func noRules() []rule {
	return []rule{
		newRule("new_years_day", "New Year's Day", "Første nyttårsdag", whenFixed(time.January, 1)),
		newRule("maundy_thursday", "Maundy Thursday", "Skjærtorsdag", whenEaster(-3)),
		newRule("good_friday", "Good Friday", "Langfredag", whenEaster(-2)),
		newRule("easter_sunday", "Easter Sunday", "Første påskedag", whenEaster(0)),
		newRule("easter_monday", "Easter Monday", "Andre påskedag", whenEaster(1)),
		newRule("labour_day", "Labour Day", "Første mai", whenFixed(time.May, 1)),
		newRule("constitution_day", "Constitution Day", "Grunnlovsdag", whenFixed(time.May, 17)),
		newRule("ascension_day", "Ascension Day", "Kristi himmelfartsdag", whenEaster(39)),
		newRule("whit_sunday", "Whit Sunday", "Første pinsedag", whenEaster(49)),
		newRule("whit_monday", "Whit Monday", "Andre pinsedag", whenEaster(50)),
		newRule("christmas_eve", "Christmas Eve", "Julaften", whenFixed(time.December, 24)).bank(),
		newRule("christmas_day", "Christmas Day", "Første juledag", whenFixed(time.December, 25)),
		newRule("st_stephens_day", "Second Day of Christmas", "Andre juledag", whenFixed(time.December, 26)),
	}
}

func noDefinition() definition {
	return national("NO", "Norway", "Norge", "nb", noRules())
}
