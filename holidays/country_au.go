package holidays

import "time"

// Australia: the national public holidays observed in every state and territory. A weekend New
// Year's Day, Australia Day, Christmas Day or Boxing Day moves to the next weekday that is not
// already a holiday. Anzac Day does not move nationally.
//
// State holidays (Labour Day, the King's Birthday, Easter Saturday, Melbourne Cup and others)
// are not included.
func auRules() []rule {
	return []rule{
		newRule("new_years_day", "New Year's Day", "New Year's Day", whenFixed(time.January, 1)).observed(observeSubstitute),
		newRule("australia_day", "Australia Day", "Australia Day", whenFixed(time.January, 26)).observed(observeSubstitute),
		newRule("good_friday", "Good Friday", "Good Friday", whenEaster(-2)),
		newRule("easter_monday", "Easter Monday", "Easter Monday", whenEaster(1)),
		newRule("anzac_day", "Anzac Day", "Anzac Day", whenFixed(time.April, 25)),
		newRule("christmas_day", "Christmas Day", "Christmas Day", whenFixed(time.December, 25)).observed(observeSubstitute),
		newRule("boxing_day", "Boxing Day", "Boxing Day", whenFixed(time.December, 26)).observed(observeSubstitute),
	}
}

func auDefinition() definition {
	return national("AU", "Australia", "Australia", "en", auRules())
}
