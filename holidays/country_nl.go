package holidays

import "time"

// The Netherlands: the official public holidays (Algemene termijnenwet).
//
// Good Friday and Liberation Day are listed as observances: whether they are days off depends on
// the collective labour agreement.
func nlRules() []rule {
	return []rule{
		newRule("new_years_day", "New Year's Day", "Nieuwjaarsdag", whenFixed(time.January, 1)),
		newRule("good_friday", "Good Friday", "Goede Vrijdag", whenEaster(-2)).observance(),
		newRule("easter_sunday", "Easter Sunday", "Eerste Paasdag", whenEaster(0)),
		newRule("easter_monday", "Easter Monday", "Tweede Paasdag", whenEaster(1)),
		newRule("kings_day", "King's Day", "Koningsdag", whenCustom(kingsDay)),
		newRule("liberation_day", "Liberation Day", "Bevrijdingsdag", whenFixed(time.May, 5)).observance(),
		newRule("ascension_day", "Ascension Day", "Hemelvaartsdag", whenEaster(39)),
		newRule("whit_sunday", "Whit Sunday", "Eerste Pinksterdag", whenEaster(49)),
		newRule("whit_monday", "Whit Monday", "Tweede Pinksterdag", whenEaster(50)),
		newRule("christmas_day", "Christmas Day", "Eerste Kerstdag", whenFixed(time.December, 25)),
		newRule("st_stephens_day", "Second Day of Christmas", "Tweede Kerstdag", whenFixed(time.December, 26)),
	}
}

func nlDefinition() definition {
	return national("NL", "Netherlands", "Nederland", "nl", nlRules())
}

func kingsDay(year int) (time.Time, bool) {
	// Queen's Day on 30 April until 2013; King's Day on 27 April since 2014.
	// Both move to the Saturday before when they fall on a Sunday.
	day := 30
	if year >= 2014 {
		day = 27
	}
	d := Date(year, time.April, day)
	if d.Weekday() == time.Sunday {
		d = addDays(d, -1)
	}
	return d, true
}
