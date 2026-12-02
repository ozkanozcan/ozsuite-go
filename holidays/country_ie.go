package holidays

import "time"

// Ireland: public holidays (Organisation of Working Time Act 1997, Schedule 2). Names are in
// Irish. Good Friday is not a public holiday but banks close, so it is a bank day.
//
// Irish law gives no automatic substitute day when a public holiday falls on a weekend, so
// none is added.
func ieRules() []rule {
	return []rule{
		newRule("new_years_day", "New Year's Day", "Lá Caille", whenFixed(time.January, 1)),
		newRule("st_brigids_day", "Saint Brigid's Day", "Lá Fhéile Bríde", whenCustom(stBrigidsDay)).from(2023),
		newRule("st_patricks_day", "Saint Patrick's Day", "Lá Fhéile Pádraig", whenFixed(time.March, 17)),
		newRule("good_friday", "Good Friday", "Aoine an Chéasta", whenEaster(-2)).bank(),
		newRule("easter_monday", "Easter Monday", "Luan Cásca", whenEaster(1)),
		newRule("may_day", "May Day", "Lá Bealtaine", whenNth(time.May, 1, time.Monday)),
		newRule("june_holiday", "June Holiday", "Lá Saoire i mí an Mheithimh", whenNth(time.June, 1, time.Monday)),
		newRule("august_holiday", "August Holiday", "Lá Saoire i mí Lúnasa", whenNth(time.August, 1, time.Monday)),
		newRule("october_holiday", "October Holiday", "Lá Saoire i mí Dheireadh Fómhair", whenNth(time.October, -1, time.Monday)),
		newRule("christmas_day", "Christmas Day", "Lá Nollag", whenFixed(time.December, 25)),
		newRule("st_stephens_day", "Saint Stephen's Day", "Lá Fhéile Stiofáin", whenFixed(time.December, 26)),
	}
}

func ieDefinition() definition {
	return national("IE", "Ireland", "Éire", "ga", ieRules())
}

func stBrigidsDay(year int) (time.Time, bool) {
	// The first Monday in February, or 1 February when that is a Friday.
	first := Date(year, time.February, 1)
	if first.Weekday() == time.Friday {
		return first, true
	}
	return onOrAfter(first, time.Monday), true
}
