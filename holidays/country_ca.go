package holidays

import "time"

// Canada: the federal general holidays of the Canada Labour Code (section 166). Names in the
// local language are the federal French names.
//
// Fixed-date holidays on a weekend move to the next weekday that is not already a holiday, as in
// the federal public service. Provincial holidays (Family Day, Civic Holiday, Saint-Jean-Baptiste
// and others) are not included.
func caRules() []rule {
	return []rule{
		newRule("new_years_day", "New Year's Day", "Jour de l'An", whenFixed(time.January, 1)).observed(observeSubstitute),
		newRule("good_friday", "Good Friday", "Vendredi saint", whenEaster(-2)),
		newRule("victoria_day", "Victoria Day", "Fête de Victoria", whenOnOrAfter(time.May, 18, time.Monday)),
		newRule("canada_day", "Canada Day", "Fête du Canada", whenFixed(time.July, 1)).observed(observeSubstitute),
		newRule("labour_day", "Labour Day", "Fête du Travail", whenNth(time.September, 1, time.Monday)),
		newRule("truth_and_reconciliation_day", "National Day for Truth and Reconciliation", "Journée nationale de la vérité et de la réconciliation", whenFixed(time.September, 30)).observed(observeSubstitute).from(2021),
		newRule("thanksgiving_day", "Thanksgiving Day", "Action de grâces", whenNth(time.October, 2, time.Monday)),
		newRule("remembrance_day", "Remembrance Day", "Jour du Souvenir", whenFixed(time.November, 11)).observed(observeSubstitute),
		newRule("christmas_day", "Christmas Day", "Noël", whenFixed(time.December, 25)).observed(observeSubstitute),
		newRule("boxing_day", "Boxing Day", "Lendemain de Noël", whenFixed(time.December, 26)).observed(observeSubstitute),
	}
}

func caDefinition() definition {
	return national("CA", "Canada", "Canada", "fr", caRules())
}
