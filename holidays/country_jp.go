package holidays

import "time"

// Japan: national holidays (Act on National Holidays), with substitute holidays (振替休日) for
// holidays on a Sunday and citizens' holidays (国民の休日) for days between two holidays.
//
// The equinox days are set each February by the Cabinet Office from astronomical observation;
// this module uses the standard approximation valid from 1980 to 2099, which matches every
// published date in that range so far. The 2020 and 2021 Olympic moves and the one-off imperial
// ceremony days (1989, 1990, 1993, 2019) are included.
func jpRules() []rule {
	return []rule{
		newRule("new_years_day", "New Year's Day", "元日", whenFixed(time.January, 1)),
		newRule("coming_of_age_day", "Coming of Age Day", "成人の日", whenCustom(comingOfAgeDay)),
		newRule("foundation_day", "National Foundation Day", "建国記念の日", whenFixed(time.February, 11)),
		newRule("emperors_birthday", "The Emperor's Birthday", "天皇誕生日", whenCustom(emperorsBirthday)),
		newRule("vernal_equinox_day", "Vernal Equinox Day", "春分の日", whenCustom(vernalEquinox)),
		newRule("greenery_day", "Greenery Day", "みどりの日", whenFixed(time.April, 29)).from(1989).to(2006),
		newRule("showa_day", "Showa Day", "昭和の日", whenFixed(time.April, 29)).from(2007),
		newRule("enthronement_day", "Day of the Emperor's Enthronement", "天皇の即位の日", whenDates(Date(2019, time.May, 1))),
		newRule("constitution_day", "Constitution Memorial Day", "憲法記念日", whenFixed(time.May, 3)),
		newRule("greenery_day", "Greenery Day", "みどりの日", whenFixed(time.May, 4)).from(2007),
		newRule("childrens_day", "Children's Day", "こどもの日", whenFixed(time.May, 5)),
		newRule("marine_day", "Marine Day", "海の日", whenCustom(marineDay)),
		newRule("mountain_day", "Mountain Day", "山の日", whenCustom(mountainDay)),
		newRule("respect_for_the_aged_day", "Respect for the Aged Day", "敬老の日", whenCustom(respectForTheAgedDay)),
		newRule("autumnal_equinox_day", "Autumnal Equinox Day", "秋分の日", whenCustom(autumnalEquinox)),
		newRule("health_and_sports_day", "Health and Sports Day", "体育の日", whenCustom(healthAndSportsDay)).to(2019),
		newRule("sports_day", "Sports Day", "スポーツの日", whenCustom(sportsDay)).from(2020),
		newRule("enthronement_ceremony", "Enthronement Ceremony Day", "即位礼正殿の儀の行われる日", whenDates(Date(2019, time.October, 22))),
		newRule("imperial_ceremony", "Imperial Ceremony", "皇室の儀式", whenDates(Date(1989, time.February, 24), Date(1990, time.November, 12), Date(1993, time.June, 9))),
		newRule("culture_day", "Culture Day", "文化の日", whenFixed(time.November, 3)),
		newRule("labour_thanksgiving_day", "Labour Thanksgiving Day", "勤労感謝の日", whenFixed(time.November, 23)),
	}
}

func jpDefinition() definition {
	def := national("JP", "Japan", "日本", "ja", jpRules())
	def.post = jpExtras
	return def
}

// equinoxDay is the day of March (vernal) or September (autumnal) of the
// equinox, 1980 to 2099.
func equinoxDay(year int, baseMicroDays int) int {
	n := year - 1980
	return floorDiv(baseMicroDays+242_194*n, 1_000_000) - floorDiv(n, 4)
}

func vernalEquinox(year int) (time.Time, bool) {
	return Date(year, time.March, equinoxDay(year, 20_843_100)), true
}

func autumnalEquinox(year int) (time.Time, bool) {
	return Date(year, time.September, equinoxDay(year, 23_248_800)), true
}

func emperorsBirthday(year int) (time.Time, bool) {
	switch {
	case year <= 1988:
		return Date(year, time.April, 29), true
	case year <= 2018:
		return Date(year, time.December, 23), true
	case year == 2019:
		return time.Time{}, false
	}
	return Date(year, time.February, 23), true
}

func comingOfAgeDay(year int) (time.Time, bool) {
	if year >= 2000 {
		return nthWeekday(year, time.January, 2, time.Monday)
	}
	return Date(year, time.January, 15), true
}

func marineDay(year int) (time.Time, bool) {
	switch {
	case year <= 1995:
		return time.Time{}, false
	case year <= 2002:
		return Date(year, time.July, 20), true
	case year == 2020:
		return Date(2020, time.July, 23), true
	case year == 2021:
		return Date(2021, time.July, 22), true
	}
	return nthWeekday(year, time.July, 3, time.Monday)
}

func mountainDay(year int) (time.Time, bool) {
	switch {
	case year <= 2015:
		return time.Time{}, false
	case year == 2020:
		return Date(2020, time.August, 10), true
	case year == 2021:
		return Date(2021, time.August, 8), true
	}
	return Date(year, time.August, 11), true
}

func respectForTheAgedDay(year int) (time.Time, bool) {
	if year >= 2003 {
		return nthWeekday(year, time.September, 3, time.Monday)
	}
	return Date(year, time.September, 15), true
}

func healthAndSportsDay(year int) (time.Time, bool) {
	if year >= 2000 {
		return nthWeekday(year, time.October, 2, time.Monday)
	}
	return Date(year, time.October, 10), true
}

func sportsDay(year int) (time.Time, bool) {
	switch year {
	case 2020:
		return Date(2020, time.July, 24), true
	case 2021:
		return Date(2021, time.July, 23), true
	}
	return nthWeekday(year, time.October, 2, time.Monday)
}

// jpExtras adds substitute holidays (a holiday on Sunday moves its day off to
// the next day that is not a holiday) and citizens' holidays (a weekday
// between two national holidays).
func jpExtras(holidays []Holiday, year int) []Holiday {
	national := make(map[int64]struct{}, len(holidays))
	taken := make(map[int64]struct{}, len(holidays))
	for _, h := range holidays {
		national[h.Date.Unix()] = struct{}{}
		taken[h.Date.Unix()] = struct{}{}
	}
	var extra []Holiday

	for _, h := range holidays {
		if h.Date.Weekday() != time.Sunday {
			continue
		}
		d := addDays(h.Date, 1)
		for {
			if _, used := taken[d.Unix()]; !used {
				break
			}
			d = addDays(d, 1)
		}
		taken[d.Unix()] = struct{}{}
		extra = append(extra, jpEntry(d, "substitute_holiday", "Substitute Holiday", "振替休日", h.Date))
	}

	// Citizens' holidays exist since the 1985 amendment. The loop runs over
	// the national holidays in date order, as the list is sorted.
	if year >= 1986 {
		for _, h := range holidays {
			between := addDays(h.Date, 1)
			_, isTaken := taken[between.Unix()]
			_, nextIsNational := national[addDays(h.Date, 2).Unix()]
			if !isTaken && nextIsNational && between.Weekday() != time.Sunday {
				taken[between.Unix()] = struct{}{}
				extra = append(extra, jpEntry(between, "citizens_holiday", "Citizens' Holiday", "国民の休日", time.Time{}))
			}
		}
	}
	return append(holidays, extra...)
}

func jpEntry(date time.Time, key, name, localName string, observedFrom time.Time) Holiday {
	return Holiday{
		Date:         date,
		Key:          key,
		Name:         name,
		LocalName:    localName,
		Kind:         Public,
		ObservedFrom: observedFrom,
	}
}
