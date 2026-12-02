package holidays

import "time"

// Greece: public holidays, with the movable feasts computed from Orthodox Easter.
//
// When Labour Day (1 May) falls in Holy Week or on Easter Monday it is moved to the Tuesday after
// Easter, as the government decided in 2021 and 2024. The move is announced each time, so treat
// the moved date as a forecast.
func grRules() []rule {
	return []rule{
		newRule("new_years_day", "New Year's Day", "Πρωτοχρονιά", whenFixed(time.January, 1)),
		newRule("epiphany", "Epiphany", "Θεοφάνεια", whenFixed(time.January, 6)),
		newRule("clean_monday", "Clean Monday", "Καθαρά Δευτέρα", whenOrthodox(-48)),
		newRule("independence_day", "Independence Day and Annunciation", "Επέτειος της Επανάστασης του 1821 και Ευαγγελισμός της Θεοτόκου", whenFixed(time.March, 25)),
		newRule("good_friday", "Good Friday", "Μεγάλη Παρασκευή", whenOrthodox(-2)),
		newRule("easter_sunday", "Easter Sunday", "Κυριακή του Πάσχα", whenOrthodox(0)),
		newRule("easter_monday", "Easter Monday", "Δευτέρα του Πάσχα", whenOrthodox(1)),
		newRule("labour_day", "Labour Day", "Πρωτομαγιά", whenCustom(labourDay)),
		newRule("whit_monday", "Whit Monday", "Αγίου Πνεύματος", whenOrthodox(50)),
		newRule("assumption_day", "Assumption Day", "Κοίμηση της Θεοτόκου", whenFixed(time.August, 15)),
		newRule("ochi_day", "Ochi Day", "Επέτειος του Όχι", whenFixed(time.October, 28)),
		newRule("christmas_day", "Christmas Day", "Χριστούγεννα", whenFixed(time.December, 25)),
		newRule("synaxis_of_the_theotokos", "Synaxis of the Theotokos", "Σύναξη της Θεοτόκου", whenFixed(time.December, 26)),
	}
}

func grDefinition() definition {
	return national("GR", "Greece", "Ελλάδα", "el", grRules())
}

func labourDay(year int) (time.Time, bool) {
	mayDay := Date(year, time.May, 1)
	easter := OrthodoxEaster(year)
	if !mayDay.Before(addDays(easter, -6)) && !mayDay.After(addDays(easter, 1)) {
		return addDays(easter, 2), true
	}
	return mayDay, true
}
