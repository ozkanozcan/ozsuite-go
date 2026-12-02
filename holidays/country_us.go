package holidays

import "time"

// United States: federal holidays (5 U.S.C. 6103), observed on the Friday before a Saturday and
// the Monday after a Sunday, as the Office of Personnel Management lists them.
//
// Inauguration Day (Washington, DC area only) is not included.
func usRules() []rule {
	return []rule{
		newRule("new_years_day", "New Year's Day", "New Year's Day", whenFixed(time.January, 1)).observed(observeNearestWeekday),
		newRule("martin_luther_king_jr_day", "Birthday of Martin Luther King, Jr.", "Birthday of Martin Luther King, Jr.", whenNth(time.January, 3, time.Monday)),
		newRule("washingtons_birthday", "Washington's Birthday", "Washington's Birthday", whenNth(time.February, 3, time.Monday)),
		newRule("memorial_day", "Memorial Day", "Memorial Day", whenNth(time.May, -1, time.Monday)),
		newRule("juneteenth", "Juneteenth National Independence Day", "Juneteenth National Independence Day", whenFixed(time.June, 19)).observed(observeNearestWeekday).from(2021),
		newRule("independence_day", "Independence Day", "Independence Day", whenFixed(time.July, 4)).observed(observeNearestWeekday),
		newRule("labor_day", "Labor Day", "Labor Day", whenNth(time.September, 1, time.Monday)),
		newRule("columbus_day", "Columbus Day", "Columbus Day", whenNth(time.October, 2, time.Monday)),
		newRule("veterans_day", "Veterans Day", "Veterans Day", whenFixed(time.November, 11)).observed(observeNearestWeekday),
		newRule("thanksgiving_day", "Thanksgiving Day", "Thanksgiving Day", whenNth(time.November, 4, time.Thursday)),
		newRule("christmas_day", "Christmas Day", "Christmas Day", whenFixed(time.December, 25)).observed(observeNearestWeekday),
	}
}

func usDefinition() definition {
	return national("US", "United States", "United States", "en", usRules())
}
