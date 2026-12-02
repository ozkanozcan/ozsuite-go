package holidays

import "time"

// Denmark: public holidays (helligdage). Great Prayer Day was abolished from 2024. Danmarks
// Nationalbank's closing days (the day after Ascension, Constitution Day, Christmas Eve and New
// Year's Eve) are bank days.
func dkRules() []rule {
	return []rule{
		newRule("new_years_day", "New Year's Day", "Nytårsdag", whenFixed(time.January, 1)),
		newRule("maundy_thursday", "Maundy Thursday", "Skærtorsdag", whenEaster(-3)),
		newRule("good_friday", "Good Friday", "Langfredag", whenEaster(-2)),
		newRule("easter_sunday", "Easter Sunday", "Påskedag", whenEaster(0)),
		newRule("easter_monday", "Easter Monday", "2. påskedag", whenEaster(1)),
		newRule("great_prayer_day", "Great Prayer Day", "Store bededag", whenEaster(26)).to(2023),
		newRule("ascension_day", "Ascension Day", "Kristi himmelfartsdag", whenEaster(39)),
		newRule("day_after_ascension", "Bank Closing Day", "Banklukkedag", whenEaster(40)).bank(),
		newRule("constitution_day", "Constitution Day", "Grundlovsdag", whenFixed(time.June, 5)).bank(),
		newRule("whit_sunday", "Whit Sunday", "Pinsedag", whenEaster(49)),
		newRule("whit_monday", "Whit Monday", "2. pinsedag", whenEaster(50)),
		newRule("christmas_eve", "Christmas Eve", "Juleaftensdag", whenFixed(time.December, 24)).bank(),
		newRule("christmas_day", "Christmas Day", "Juledag", whenFixed(time.December, 25)),
		newRule("st_stephens_day", "Second Day of Christmas", "2. juledag", whenFixed(time.December, 26)),
		newRule("new_years_eve", "New Year's Eve", "Nytårsaftensdag", whenFixed(time.December, 31)).bank(),
	}
}

func dkDefinition() definition {
	return national("DK", "Denmark", "Danmark", "da", dkRules())
}
