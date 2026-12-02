package holidays

import "time"

// India: the three national holidays fixed by the central government: Republic Day,
// Independence Day and Gandhi Jayanti.
//
// Every other holiday is declared yearly by the central government (for its offices) or by each
// state, and most follow lunar calendars, so they are not modelled in this version.
func inRules() []rule {
	return []rule{
		newRule("republic_day", "Republic Day", "गणतंत्र दिवस", whenFixed(time.January, 26)),
		newRule("independence_day", "Independence Day", "स्वतंत्रता दिवस", whenFixed(time.August, 15)),
		newRule("gandhi_jayanti", "Gandhi Jayanti", "गांधी जयंती", whenFixed(time.October, 2)),
	}
}

func inDefinition() definition {
	return national("IN", "India", "भारत", "hi", inRules())
}
