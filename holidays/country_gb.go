package holidays

import "time"

// United Kingdom: bank holidays as GOV.UK publishes them, for England and Wales (`ENG`),
// Scotland (`SCT`) and Northern Ireland (`NIR`).
//
// A bank holiday on a weekend moves to the next weekday that is not already a bank holiday
// (the substitute day). One-off bank holidays since 2020 are included. Without a region only the
// holidays shared by all three are listed.
func gbRules() []rule {
	return []rule{
		newRule("new_years_day", "New Year's Day", "New Year's Day", whenFixed(time.January, 1)).observed(observeSubstitute),
		newRule("second_january", "2nd January", "2nd January", whenFixed(time.January, 2)).observed(observeSubstitute).inRegions("SCT"),
		newRule("st_patricks_day", "St Patrick's Day", "St Patrick's Day", whenFixed(time.March, 17)).observed(observeSubstitute).inRegions("NIR"),
		newRule("good_friday", "Good Friday", "Good Friday", whenEaster(-2)),
		newRule("easter_monday", "Easter Monday", "Easter Monday", whenEaster(1)).inRegions("ENG", "NIR"),
		newRule("early_may_bank_holiday", "Early May bank holiday", "Early May bank holiday", whenCustom(earlyMay)),
		newRule("spring_bank_holiday", "Spring bank holiday", "Spring bank holiday", whenCustom(spring)),
		newRule("platinum_jubilee", "Platinum Jubilee bank holiday", "Platinum Jubilee bank holiday", whenDates(Date(2022, time.June, 3))),
		newRule("state_funeral", "Bank Holiday for the State Funeral of Queen Elizabeth II", "Bank Holiday for the State Funeral of Queen Elizabeth II", whenDates(Date(2022, time.September, 19))),
		newRule("coronation", "Bank holiday for the coronation of King Charles III", "Bank holiday for the coronation of King Charles III", whenDates(Date(2023, time.May, 8))),
		newRule("world_cup_bank_holiday", "World Cup bank holiday", "World Cup bank holiday", whenDates(Date(2026, time.June, 15))).inRegions("SCT"),
		newRule("battle_of_the_boyne", "Battle of the Boyne (Orangemen's Day)", "Battle of the Boyne (Orangemen's Day)", whenFixed(time.July, 12)).observed(observeSubstitute).inRegions("NIR"),
		newRule("summer_bank_holiday", "Summer bank holiday", "Summer bank holiday", whenNth(time.August, 1, time.Monday)).inRegions("SCT"),
		newRule("summer_bank_holiday", "Summer bank holiday", "Summer bank holiday", whenNth(time.August, -1, time.Monday)).inRegions("ENG", "NIR"),
		newRule("st_andrews_day", "St Andrew's Day", "St Andrew's Day", whenFixed(time.November, 30)).observed(observeSubstitute).inRegions("SCT"),
		newRule("christmas_day", "Christmas Day", "Christmas Day", whenFixed(time.December, 25)).observed(observeSubstitute),
		newRule("boxing_day", "Boxing Day", "Boxing Day", whenFixed(time.December, 26)).observed(observeSubstitute),
	}
}

func gbDefinition() definition {
	def := national("GB", "United Kingdom", "United Kingdom", "en", gbRules())
	def.regions = []Region{
		{Code: "ENG", Name: "England and Wales", Aliases: []string{"EAW", "WLS", "ENGLAND", "WALES", "ENGLAND-AND-WALES"}},
		{Code: "SCT", Name: "Scotland", Aliases: []string{"SCOTLAND"}},
		{Code: "NIR", Name: "Northern Ireland", Aliases: []string{"NI", "NORTHERN-IRELAND"}},
	}
	return def
}

func earlyMay(year int) (time.Time, bool) {
	// Moved to Friday 8 May for the 75th anniversary of VE Day.
	if year == 2020 {
		return Date(2020, time.May, 8), true
	}
	return nthWeekday(year, time.May, 1, time.Monday)
}

func spring(year int) (time.Time, bool) {
	// Moved to Thursday 2 June for the Platinum Jubilee.
	if year == 2022 {
		return Date(2022, time.June, 2), true
	}
	return nthWeekday(year, time.May, -1, time.Monday)
}
