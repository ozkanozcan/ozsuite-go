package holidays_test

import (
	"encoding/json"
	"errors"
	"slices"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/ozkanozcan/ozsuite-go/holidays"
)

var d = holidays.Date

func mustCalendar(t *testing.T, country holidays.Country, opts ...holidays.Option) *holidays.Calendar {
	t.Helper()
	cal, err := holidays.New(country, opts...)
	if err != nil {
		t.Fatalf("New(%s): %v", country, err)
	}
	return cal
}

func render(h holidays.Holiday) string {
	s := h.Date.Format(time.DateOnly) + " " + h.Name
	switch h.Kind {
	case holidays.Bank:
		s += " [bank]"
	case holidays.Observance:
		s += " [observance]"
	case holidays.HalfDay:
		s += " [half day]"
	}
	if h.IsObserved() {
		s += " (for " + h.ObservedFrom.Format(time.DateOnly) + ")"
	}
	return s
}

func keysOn(t *testing.T, cal *holidays.Calendar, day time.Time) []string {
	t.Helper()
	on, err := cal.HolidaysOn(day)
	if err != nil {
		t.Fatalf("HolidaysOn(%v): %v", day, err)
	}
	keys := make([]string, len(on))
	for i, h := range on {
		keys[i] = h.Key
	}
	return keys
}

func equalStrings(t *testing.T, got, want []string, what string) {
	t.Helper()
	if !slices.Equal(got, want) {
		t.Errorf("%s:\n got %q\nwant %q", what, got, want)
	}
}

func TestGoldenHolidayLists(t *testing.T) {
	for _, c := range goldenCases() {
		name := string(c.country) + "-" + c.region + "-" + time.Date(c.year, 1, 1, 0, 0, 0, 0, time.UTC).Format("2006")
		t.Run(name, func(t *testing.T) {
			var opts []holidays.Option
			if c.region != "" {
				opts = append(opts, holidays.WithRegion(c.region))
			}
			cal := mustCalendar(t, c.country, opts...)
			list, err := cal.Holidays(c.year)
			if err != nil {
				t.Fatal(err)
			}
			got := make([]string, len(list))
			for i, h := range list {
				got[i] = render(h)
			}
			equalStrings(t, got, c.want, name)
		})
	}
}

func TestGoldenCoversEveryCountryTwice(t *testing.T) {
	seen := map[holidays.Country]int{}
	for _, c := range goldenCases() {
		if c.region == "" {
			seen[c.country]++
		}
	}
	for _, country := range holidays.Countries() {
		if seen[country] != 2 {
			t.Errorf("%s has %d national golden lists, want 2", country, seen[country])
		}
	}
	if got := len(holidays.Countries()); got != 26 {
		t.Errorf("Countries() = %d, want 26", got)
	}
}

func TestWesternEaster(t *testing.T) {
	for _, c := range []struct {
		year  int
		month time.Month
		day   int
	}{
		{2008, 3, 23}, {2011, 4, 24}, {2019, 4, 21}, {2024, 3, 31},
		{2025, 4, 20}, {2026, 4, 5}, {2027, 3, 28}, {2038, 4, 25},
	} {
		if got := holidays.Easter(c.year); !got.Equal(d(c.year, c.month, c.day)) {
			t.Errorf("Easter(%d) = %v", c.year, got)
		}
	}
}

func TestOrthodoxEaster(t *testing.T) {
	for _, c := range []struct {
		year  int
		month time.Month
		day   int
	}{
		{2018, 4, 8}, {2021, 5, 2}, {2023, 4, 16}, {2024, 5, 5},
		{2025, 4, 20}, {2026, 4, 12}, {2027, 5, 2},
	} {
		if got := holidays.OrthodoxEaster(c.year); !got.Equal(d(c.year, c.month, c.day)) {
			t.Errorf("OrthodoxEaster(%d) = %v", c.year, got)
		}
	}
}

func TestEasterCoincidenceAndGreeceUsesOrthodox(t *testing.T) {
	if !holidays.Easter(2025).Equal(holidays.OrthodoxEaster(2025)) {
		t.Error("2025 Easters should coincide")
	}
	greece := mustCalendar(t, holidays.Greece)
	equalStrings(t, keysOn(t, greece, d(2026, 4, 10)), []string{"good_friday"}, "Orthodox Good Friday 2026")
	if ok, _ := greece.IsHoliday(d(2026, 4, 3)); ok {
		t.Error("Western Good Friday 2026 is not a Greek holiday")
	}
}

func TestGreekLabourDayMovesOutOfEasterWeek(t *testing.T) {
	greece := mustCalendar(t, holidays.Greece)
	equalStrings(t, keysOn(t, greece, d(2024, 5, 7)), []string{"labour_day"}, "2024-05-07")
	equalStrings(t, keysOn(t, greece, d(2024, 5, 1)), nil, "2024-05-01")
	equalStrings(t, keysOn(t, greece, d(2021, 5, 4)), []string{"labour_day"}, "2021-05-04")
}

func TestUSObservedOnNearestWeekday(t *testing.T) {
	us := mustCalendar(t, holidays.UnitedStates)
	h, ok, err := us.Holiday(d(2026, 7, 3))
	if err != nil || !ok {
		t.Fatalf("Holiday: %v %v", ok, err)
	}
	if h.Key != "independence_day" || !h.ObservedFrom.Equal(d(2026, 7, 4)) {
		t.Errorf("got %+v", h)
	}
	if on, _ := us.HolidaysOn(d(2026, 7, 4)); len(on) != 0 {
		t.Errorf("4 July 2026 should have no holiday, got %v", on)
	}
	equalStrings(t, keysOn(t, us, d(2022, 12, 26)), []string{"christmas_day"}, "2022-12-26")
}

func TestUSNewYearsDayObservedTheYearBefore(t *testing.T) {
	us := mustCalendar(t, holidays.UnitedStates)
	list, err := us.Holidays(2021)
	if err != nil {
		t.Fatal(err)
	}
	last := list[len(list)-1]
	if !last.Date.Equal(d(2021, 12, 31)) || last.Key != "new_years_day" || !last.ObservedFrom.Equal(d(2022, 1, 1)) {
		t.Errorf("last holiday of 2021 = %+v", last)
	}
	list, _ = us.Holidays(2022)
	for _, h := range list {
		if h.Key == "new_years_day" {
			t.Errorf("2022 should not list New Year's Day, got %v", h)
		}
	}
}

func TestUKSubstituteDaysSkipDaysAlreadyTaken(t *testing.T) {
	england := mustCalendar(t, holidays.UnitedKingdom, holidays.WithRegion("ENG"))
	equalStrings(t, keysOn(t, england, d(2022, 12, 26)), []string{"boxing_day"}, "2022-12-26")
	equalStrings(t, keysOn(t, england, d(2022, 12, 27)), []string{"christmas_day"}, "2022-12-27")
	equalStrings(t, keysOn(t, england, d(2027, 12, 27)), []string{"christmas_day"}, "2027-12-27")
	equalStrings(t, keysOn(t, england, d(2027, 12, 28)), []string{"boxing_day"}, "2027-12-28")

	scotland := mustCalendar(t, holidays.UnitedKingdom, holidays.WithRegion("GB-SCT"))
	equalStrings(t, keysOn(t, scotland, d(2027, 1, 4)), []string{"second_january"}, "2027-01-04")
}

func TestUKRegionsDiffer(t *testing.T) {
	uk := mustCalendar(t, holidays.UnitedKingdom)
	scotland, err := uk.With(holidays.WithRegion("scotland"))
	if err != nil {
		t.Fatal(err)
	}
	ni, _ := uk.With(holidays.WithRegion("NI"))
	wales, _ := uk.With(holidays.WithRegion("WLS"))

	check := func(name string, cal *holidays.Calendar, day time.Time, want bool) {
		t.Helper()
		got, err := cal.IsHoliday(day)
		if err != nil || got != want {
			t.Errorf("%s %v = %v, %v; want %v", name, day.Format(time.DateOnly), got, err, want)
		}
	}
	check("uk", uk, d(2026, 4, 6), false)
	check("scotland", scotland, d(2026, 4, 6), false)
	check("wales", wales, d(2026, 4, 6), true)
	check("ni", ni, d(2026, 7, 13), true)
	check("scotland", scotland, d(2026, 8, 3), true)
	check("scotland", scotland, d(2026, 8, 31), false)
}

func TestJapanSubstituteAndCitizensHolidays(t *testing.T) {
	japan := mustCalendar(t, holidays.Japan)
	h, ok, err := japan.Holiday(d(2026, 5, 6))
	if err != nil || !ok {
		t.Fatalf("Holiday: %v %v", ok, err)
	}
	if h.LocalName != "振替休日" || !h.ObservedFrom.Equal(d(2026, 5, 3)) {
		t.Errorf("got %+v", h)
	}
	equalStrings(t, keysOn(t, japan, d(2026, 9, 22)), []string{"citizens_holiday"}, "2026-09-22")
	equalStrings(t, keysOn(t, japan, d(2025, 2, 24)), []string{"substitute_holiday"}, "2025-02-24")
}

func TestJapanKnownDatesAcrossYears(t *testing.T) {
	japan := mustCalendar(t, holidays.Japan)
	for _, c := range []struct {
		day time.Time
		key string
	}{
		{d(1990, 3, 21), "vernal_equinox_day"},
		{d(2000, 3, 20), "vernal_equinox_day"},
		{d(2023, 3, 21), "vernal_equinox_day"},
		{d(2024, 3, 20), "vernal_equinox_day"},
		{d(2025, 3, 20), "vernal_equinox_day"},
		{d(2024, 9, 22), "autumnal_equinox_day"},
		{d(2025, 9, 23), "autumnal_equinox_day"},
		{d(2026, 9, 23), "autumnal_equinox_day"},
		{d(2024, 1, 8), "coming_of_age_day"},
		{d(2024, 7, 15), "marine_day"},
		{d(2021, 7, 22), "marine_day"},
		{d(2021, 7, 23), "sports_day"},
		{d(2020, 7, 24), "sports_day"},
		{d(2020, 8, 10), "mountain_day"},
		{d(2018, 12, 23), "emperors_birthday"},
		{d(2020, 2, 23), "emperors_birthday"},
		{d(2024, 10, 14), "sports_day"},
		{d(2019, 10, 14), "health_and_sports_day"},
		{d(2025, 5, 6), "substitute_holiday"},
	} {
		got := keysOn(t, japan, c.day)
		if !slices.Contains(got, c.key) {
			t.Errorf("%s: want %s, got %v", c.day.Format(time.DateOnly), c.key, got)
		}
	}
}

func TestTurkiyeFeastsFromTheDiyanetTable(t *testing.T) {
	table := holidays.Diyanet()
	if table.MinYear != 2020 || table.MaxYear != 2035 {
		t.Errorf("table years %d to %d", table.MinYear, table.MaxYear)
	}
	if n := len(table.FirstDays(holidays.EidAlFitr)); n != 17 {
		t.Errorf("Eid al-Fitr first days = %d, want 17", n)
	}
	turkiye := mustCalendar(t, holidays.Turkiye)
	list, err := turkiye.Holidays(2033)
	if err != nil {
		t.Fatal(err)
	}
	var firsts []time.Time
	for _, h := range list {
		if h.Key == "ramazan_bayrami_1" {
			firsts = append(firsts, h.Date)
		}
	}
	if len(firsts) != 2 || !firsts[0].Equal(d(2033, 1, 2)) || !firsts[1].Equal(d(2033, 12, 23)) {
		t.Errorf("2033 Ramazan Bayrami first days = %v", firsts)
	}
	equalStrings(t, keysOn(t, turkiye, d(2033, 1, 1)), []string{"new_years_day", "ramazan_bayrami_arife"}, "2033-01-01")
}

func TestDiyanetTableIsACopy(t *testing.T) {
	a := holidays.Diyanet()
	a.Dates[0].Feast = 0
	b := holidays.Diyanet()
	if b.Dates[0].Feast != holidays.EidAlFitr {
		t.Error("mutating a returned table changed the next one")
	}
}

// TestTurkiyeReligiousHolidaysEveryYear checks the feast days of every
// supported year against the Diyanet table: the half-day eve, the days of
// Ramazan Bayrami (three) and of Kurban Bayrami (four). Gregorian years that
// hold two Ramazan Bayrami (2033) list both.
func TestTurkiyeReligiousHolidaysEveryYear(t *testing.T) {
	type feast struct{ fitr, adha time.Time }
	firstDays := []feast{
		{d(2020, 5, 24), d(2020, 7, 31)}, {d(2021, 5, 13), d(2021, 7, 20)},
		{d(2022, 5, 2), d(2022, 7, 9)}, {d(2023, 4, 21), d(2023, 6, 28)},
		{d(2024, 4, 10), d(2024, 6, 16)}, {d(2025, 3, 30), d(2025, 6, 6)},
		{d(2026, 3, 20), d(2026, 5, 27)}, {d(2027, 3, 9), d(2027, 5, 16)},
		{d(2028, 2, 26), d(2028, 5, 5)}, {d(2029, 2, 14), d(2029, 4, 24)},
		{d(2030, 2, 4), d(2030, 4, 13)}, {d(2031, 1, 24), d(2031, 4, 2)},
		{d(2032, 1, 14), d(2032, 3, 22)}, {d(2033, 1, 2), d(2033, 3, 11)},
		{d(2033, 12, 23), d(2034, 3, 1)}, {d(2034, 12, 12), d(2035, 2, 18)},
		{d(2035, 12, 1), time.Time{}},
	}
	type dated struct {
		key  string
		date time.Time
	}
	want := map[int][]dated{}
	add := func(key string, day time.Time) {
		want[day.Year()] = append(want[day.Year()], dated{key, day})
	}
	for _, f := range firstDays {
		add("ramazan_bayrami_arife", f.fitr.AddDate(0, 0, -1))
		for i := 0; i < 3; i++ {
			add("ramazan_bayrami_"+string(rune('1'+i)), f.fitr.AddDate(0, 0, i))
		}
		if f.adha.IsZero() {
			continue
		}
		add("kurban_bayrami_arife", f.adha.AddDate(0, 0, -1))
		for i := 0; i < 4; i++ {
			add("kurban_bayrami_"+string(rune('1'+i)), f.adha.AddDate(0, 0, i))
		}
	}

	turkiye := mustCalendar(t, holidays.Turkiye)
	for year := 2020; year <= 2035; year++ {
		list, err := turkiye.Holidays(year)
		if err != nil {
			t.Fatal(err)
		}
		var got []dated
		for _, h := range list {
			if strings.HasPrefix(h.Key, "ramazan_") || strings.HasPrefix(h.Key, "kurban_") {
				got = append(got, dated{h.Key, h.Date})
			}
		}
		wantYear := want[year]
		sort.SliceStable(wantYear, func(i, j int) bool { return wantYear[i].date.Before(wantYear[j].date) })
		if len(got) != len(wantYear) {
			t.Errorf("%d: %d religious holidays, want %d", year, len(got), len(wantYear))
			continue
		}
		for i := range got {
			if got[i].key != wantYear[i].key || !got[i].date.Equal(wantYear[i].date) {
				t.Errorf("%d: got %s %s, want %s %s", year, got[i].key, got[i].date.Format(time.DateOnly),
					wantYear[i].key, wantYear[i].date.Format(time.DateOnly))
			}
		}
	}
}

func TestTurkiyeOutsideTheTableIsAnError(t *testing.T) {
	turkiye := mustCalendar(t, holidays.Turkiye)
	for _, year := range []int{2019, 2036} {
		_, err := turkiye.Holidays(year)
		var yerr *holidays.YearOutOfRangeError
		if !errors.Is(err, holidays.ErrYearOutOfRange) || !errors.As(err, &yerr) {
			t.Fatalf("Holidays(%d) error = %v", year, err)
		}
		if yerr.Country != "TR" || yerr.Year != year || yerr.Min != 2020 || yerr.Max != 2035 {
			t.Errorf("error details = %+v", yerr)
		}
		if !strings.Contains(err.Error(), "2020 to 2035") {
			t.Errorf("message = %q", err)
		}
	}
	if _, err := turkiye.IsHoliday(d(2036, 1, 1)); err == nil {
		t.Error("IsHoliday(2036) should fail")
	}
	if first, last := holidays.Turkiye.SupportedYears(); first != 2020 || last != 2035 {
		t.Errorf("SupportedYears = %d, %d", first, last)
	}
}

func TestTurkishHalfDaysAreBusinessDaysAndFeastsAreNot(t *testing.T) {
	turkiye := mustCalendar(t, holidays.Turkiye)
	eve, err := turkiye.HolidaysOn(d(2026, 10, 28))
	if err != nil || len(eve) != 1 {
		t.Fatalf("HolidaysOn: %v %v", eve, err)
	}
	if eve[0].Kind != holidays.HalfDay || eve[0].LocalName != "Cumhuriyet Bayramı Arifesi" {
		t.Errorf("eve = %+v", eve[0])
	}
	for _, c := range []struct {
		day                 time.Time
		isHoliday, business bool
	}{
		{d(2026, 10, 28), false, true},
		{d(2026, 10, 29), true, false},
		{d(2026, 5, 27), true, false},
		{d(2026, 10, 31), false, false},
	} {
		h, err := turkiye.IsHoliday(c.day)
		if err != nil || h != c.isHoliday {
			t.Errorf("IsHoliday(%v) = %v, %v", c.day, h, err)
		}
		b, err := turkiye.IsBusinessDay(c.day)
		if err != nil || b != c.business {
			t.Errorf("IsBusinessDay(%v) = %v, %v", c.day, b, err)
		}
	}
}

func TestEveryCountryComputesItsSupportedRangeEdges(t *testing.T) {
	for _, country := range holidays.Countries() {
		first, last := country.SupportedYears()
		for _, year := range []int{first, 2025, 2026, last} {
			list, err := country.Holidays(year)
			if err != nil {
				t.Fatalf("%s %d: %v", country, year, err)
			}
			if len(list) == 0 {
				t.Errorf("%s %d: no holidays", country, year)
			}
			for i, h := range list {
				if h.Date.Year() != year {
					t.Errorf("%s %d: %v outside the year", country, year, h)
				}
				if i > 0 && h.Date.Before(list[i-1].Date) {
					t.Errorf("%s %d: not in date order at %v", country, year, h)
				}
				if h.Key == "" || h.Name == "" || h.LocalName == "" || h.Kind == 0 {
					t.Errorf("%s %d: incomplete %+v", country, year, h)
				}
			}
		}
		if _, err := country.Holidays(last + 1); !errors.Is(err, holidays.ErrYearOutOfRange) {
			t.Errorf("%s %d: error = %v", country, last+1, err)
		}
	}
}

func TestCountriesAndRegionsAreFoundByCode(t *testing.T) {
	for in, want := range map[string]holidays.Country{
		"tr": holidays.Turkiye, " TR ": holidays.Turkiye, "UK": holidays.UnitedKingdom, "gb": holidays.UnitedKingdom, "De": holidays.Germany,
	} {
		got, err := holidays.ParseCountry(in)
		if err != nil || got != want {
			t.Errorf("ParseCountry(%q) = %v, %v", in, got, err)
		}
	}
	if holidays.Germany.Code() != "DE" || holidays.Germany.LocalName() != "Deutschland" || holidays.Germany.Language() != "de" {
		t.Error("Germany description wrong")
	}
	if holidays.Turkiye.Name() != "Türkiye" || len(holidays.Germany.Regions()) != 16 {
		t.Error("Name or Regions wrong")
	}
	if r, err := holidays.Germany.Region("de-by"); err != nil || r.Name != "Bavaria" {
		t.Errorf("Region(de-by) = %v, %v", r, err)
	}

	_, err := holidays.ParseCountry("XX")
	var cerr *holidays.UnknownCountryError
	if !errors.Is(err, holidays.ErrUnknownCountry) || !errors.As(err, &cerr) || cerr.Code != "XX" {
		t.Errorf("ParseCountry(XX) error = %v", err)
	}
	if _, err := holidays.New("ZZ"); !errors.Is(err, holidays.ErrUnknownCountry) {
		t.Errorf("New(ZZ) error = %v", err)
	}
	if _, err := holidays.Holidays("ZZ", 2026); !errors.Is(err, holidays.ErrUnknownCountry) {
		t.Errorf("Holidays(ZZ) error = %v", err)
	}
	if holidays.Country("ZZ").Valid() || holidays.Country("ZZ").Name() != "" {
		t.Error("unsupported country should be invalid and nameless")
	}

	_, err = holidays.New(holidays.Germany, holidays.WithRegion("ZZ"))
	var rerr *holidays.UnknownRegionError
	if !errors.Is(err, holidays.ErrUnknownRegion) || !errors.As(err, &rerr) || rerr.Country != "DE" || rerr.Region != "ZZ" {
		t.Errorf("WithRegion(ZZ) error = %v", err)
	}
	if _, err := holidays.UnitedStates.Region("CA"); !errors.Is(err, holidays.ErrUnknownRegion) {
		t.Errorf("US has no regions, got %v", err)
	}
}

func TestEveryRegionOfEveryCountryComputes(t *testing.T) {
	for _, country := range holidays.Countries() {
		for _, region := range country.Regions() {
			cal, err := holidays.New(country, holidays.WithRegion(region.Code))
			if err != nil {
				t.Fatalf("%s %s: %v", country, region.Code, err)
			}
			if _, err := cal.Holidays(2026); err != nil {
				t.Errorf("%s %s: %v", country, region.Code, err)
			}
			got, ok := cal.Region()
			if !ok || got.Code != region.Code {
				t.Errorf("Region() = %v, %v", got, ok)
			}
		}
	}
}

func TestRegionalHolidaysAreFlagged(t *testing.T) {
	bavaria := mustCalendar(t, holidays.Germany, holidays.WithRegion("BY"))
	list, _ := bavaria.Holidays(2026)
	regional := 0
	for _, h := range list {
		if h.Regional {
			regional++
		}
	}
	national, _ := mustCalendar(t, holidays.Germany).Holidays(2026)
	if regional == 0 || len(list) <= len(national) {
		t.Errorf("Bavaria has %d regional holidays, %d vs %d total", regional, len(list), len(national))
	}
}

func TestNamesFollowTheLocale(t *testing.T) {
	en := mustCalendar(t, holidays.Turkiye)
	tr := mustCalendar(t, holidays.Turkiye, holidays.WithLocale("tr_TR"))
	de := mustCalendar(t, holidays.Turkiye, holidays.WithLocale("DE"))

	day := d(2026, 10, 29)
	for _, c := range []struct {
		cal  *holidays.Calendar
		want string
	}{
		{en, "Republic Day"}, {tr, "Cumhuriyet Bayramı"}, {de, "Republic Day"},
	} {
		name, ok, err := c.cal.HolidayName(day)
		if err != nil || !ok || name != c.want {
			t.Errorf("locale %q: %q, %v, %v; want %q", c.cal.Locale(), name, ok, err, c.want)
		}
	}
	if _, ok, _ := tr.HolidayName(d(2026, 10, 27)); ok {
		t.Error("27 October is not a holiday")
	}
	h, _, _ := en.Holiday(day)
	if got := en.NameIn(h, "tr-TR"); got != "Cumhuriyet Bayramı" {
		t.Errorf("NameIn(tr-TR) = %q", got)
	}
	if got := en.NameIn(h, "fr"); got != "Republic Day" {
		t.Errorf("NameIn(fr) = %q", got)
	}
}

func TestNextHolidayAndBetween(t *testing.T) {
	next, ok, err := holidays.NextHoliday(holidays.Turkiye, d(2026, 10, 28))
	if err != nil || !ok || !next.Date.Equal(d(2026, 10, 29)) {
		t.Errorf("NextHoliday = %v, %v, %v", next, ok, err)
	}

	// Across the year boundary.
	next, ok, err = holidays.NextHoliday(holidays.Germany, d(2025, 12, 26))
	if err != nil || !ok || !next.Date.Equal(d(2026, 1, 1)) {
		t.Errorf("NextHoliday across the year = %v, %v, %v", next, ok, err)
	}

	// Nothing after the last supported day.
	if _, ok, err := holidays.NextHoliday(holidays.Turkiye, d(2035, 12, 31)); ok || err != nil {
		t.Errorf("NextHoliday at the end = %v, %v", ok, err)
	}

	list, err := holidays.Between(holidays.Germany, d(2025, 12, 1), d(2026, 1, 1))
	if err != nil {
		t.Fatal(err)
	}
	var days []string
	for _, h := range list {
		days = append(days, h.Date.Format(time.DateOnly))
	}
	equalStrings(t, days, []string{"2025-12-25", "2025-12-26", "2026-01-01"}, "Between")

	if empty, err := holidays.Between(holidays.Germany, d(2026, 1, 2), d(2026, 1, 1)); err != nil || len(empty) != 0 {
		t.Errorf("inverted range = %v, %v", empty, err)
	}
	if _, err := holidays.Between(holidays.Turkiye, d(2035, 12, 1), d(2036, 1, 1)); !errors.Is(err, holidays.ErrYearOutOfRange) {
		t.Errorf("range past the table = %v", err)
	}

	if ok, _ := holidays.IsHoliday(holidays.Italy, d(2026, 10, 4)); !ok {
		t.Error("St Francis 2026 should be a holiday")
	}
	if ok, _ := holidays.IsHoliday(holidays.Italy, d(2025, 10, 4)); ok {
		t.Error("St Francis 2025 should not be a holiday")
	}
	if list, _ := holidays.Holidays(holidays.India, 2026); len(list) != 3 {
		t.Errorf("India has %d holidays", len(list))
	}
}

func TestDatesAreReadAsCalendarDays(t *testing.T) {
	istanbul := time.FixedZone("TRT", 3*3600)
	turkiye := mustCalendar(t, holidays.Turkiye)

	// 23:30 local on 29 October is still 29 October, though it is 20:30 UTC.
	late := time.Date(2026, 10, 29, 23, 30, 0, 0, istanbul)
	if ok, err := turkiye.IsHoliday(late); err != nil || !ok {
		t.Errorf("IsHoliday(%v) = %v, %v", late, ok, err)
	}
	// 01:00 local on 30 October is 22:00 UTC on the 29th, but the day is the 30th.
	early := time.Date(2026, 10, 30, 1, 0, 0, 0, istanbul)
	if ok, _ := turkiye.IsHoliday(early); ok {
		t.Error("30 October is not a holiday")
	}
	if got := holidays.Day(late); !got.Equal(d(2026, 10, 29)) || got.Location() != time.UTC {
		t.Errorf("Day = %v", got)
	}
	list, _ := turkiye.Holidays(2026)
	for _, h := range list {
		if h.Date.Hour() != 0 || h.Date.Location() != time.UTC {
			t.Errorf("%v is not UTC midnight", h.Date)
		}
	}
}

func TestBusinessDaysSkipWeekendsAndHolidays(t *testing.T) {
	germany := mustCalendar(t, holidays.Germany)

	// Wednesday 24 December 2025 + 1 business day skips Christmas, St Stephen's and the weekend.
	for _, c := range []struct {
		from time.Time
		n    int
		want time.Time
	}{
		{d(2025, 12, 24), 1, d(2025, 12, 29)},
		{d(2025, 12, 29), -1, d(2025, 12, 24)},
		{d(2025, 12, 27), 0, d(2025, 12, 27)},
		{d(2025, 12, 31), 1, d(2026, 1, 2)},
		{d(2026, 1, 2), 5, d(2026, 1, 9)},
	} {
		got, err := germany.AddBusinessDays(c.from, c.n)
		if err != nil || !got.Equal(c.want) {
			t.Errorf("AddBusinessDays(%v, %d) = %v, %v; want %v", c.from, c.n, got, err, c.want)
		}
	}
	if got, _ := germany.NextBusinessDay(d(2025, 12, 31)); !got.Equal(d(2026, 1, 2)) {
		t.Errorf("NextBusinessDay = %v", got)
	}

	// December 2025 in Germany: 23 weekdays minus Christmas Day and St Stephen's Day.
	for _, c := range []struct {
		from, to time.Time
		want     int
	}{
		{d(2025, 12, 1), d(2026, 1, 1), 21},
		{d(2026, 1, 1), d(2025, 12, 1), -21},
		{d(2025, 12, 1), d(2025, 12, 1), 0},
	} {
		got, err := germany.BusinessDaysBetween(c.from, c.to)
		if err != nil || got != c.want {
			t.Errorf("BusinessDaysBetween(%v, %v) = %d, %v; want %d", c.from, c.to, got, err, c.want)
		}
	}

	// A Bavarian calendar also skips Epiphany.
	bavaria, _ := germany.With(holidays.WithRegion("BY"))
	if got, _ := bavaria.AddBusinessDays(d(2026, 1, 5), 1); !got.Equal(d(2026, 1, 7)) {
		t.Errorf("Bavaria AddBusinessDays = %v", got)
	}
}

func TestBusinessDaysRespectACustomWeekend(t *testing.T) {
	weekend, err := holidays.ParseWeekend("fri,sat")
	if err != nil || weekend != holidays.WeekendFridaySaturday {
		t.Fatalf("ParseWeekend = %v, %v", weekend, err)
	}
	cal := mustCalendar(t, holidays.Turkiye, holidays.WithWeekend(weekend))

	if got := cal.Weekend().Days(); !slices.Equal(got, []time.Weekday{time.Friday, time.Saturday}) {
		t.Errorf("Days = %v", got)
	}
	if ok, _ := cal.IsBusinessDay(d(2026, 1, 4)); !ok { // Sunday
		t.Error("Sunday should be a business day")
	}
	if ok, _ := cal.IsBusinessDay(d(2026, 1, 2)); ok { // Friday
		t.Error("Friday should not be a business day")
	}
	if got, _ := cal.AddBusinessDays(d(2026, 1, 1), 1); !got.Equal(d(2026, 1, 4)) {
		t.Errorf("AddBusinessDays = %v", got)
	}
	if !cal.IsWeekend(d(2026, 1, 3)) || cal.IsWeekend(d(2026, 1, 4)) {
		t.Error("IsWeekend wrong")
	}
}

func TestParseWeekend(t *testing.T) {
	for in, want := range map[string]holidays.Weekend{
		"Saturday Sunday": holidays.WeekendSaturdaySunday,
		"sat-sun":         holidays.WeekendSaturdaySunday,
		"SUN":             holidays.WeekendSunday,
		"none":            holidays.WeekendNone,
		"":                holidays.WeekendNone,
	} {
		got, err := holidays.ParseWeekend(in)
		if err != nil || got != want {
			t.Errorf("ParseWeekend(%q) = %v, %v; want %v", in, got, err, want)
		}
	}
	for _, in := range []string{"mon,tue,wed,thu,fri,sat,sun", "someday"} {
		if _, err := holidays.ParseWeekend(in); !errors.Is(err, holidays.ErrInvalidWeekend) {
			t.Errorf("ParseWeekend(%q) error = %v", in, err)
		}
	}
	if s := holidays.WeekendFridaySaturday.String(); s != "fri,sat" {
		t.Errorf("String = %q", s)
	}
	if s := holidays.WeekendNone.String(); s != "none" {
		t.Errorf("String = %q", s)
	}
	every := holidays.NewWeekend(time.Monday, time.Tuesday, time.Wednesday, time.Thursday, time.Friday, time.Saturday, time.Sunday)
	if _, err := holidays.New(holidays.Germany, holidays.WithWeekend(every)); !errors.Is(err, holidays.ErrInvalidWeekend) {
		t.Errorf("every-day weekend error = %v", err)
	}
}

func TestBusinessDaysFailOutsideTheSupportedYears(t *testing.T) {
	turkiye := mustCalendar(t, holidays.Turkiye)
	if _, err := turkiye.AddBusinessDays(d(2035, 12, 28), 10); !errors.Is(err, holidays.ErrYearOutOfRange) {
		t.Errorf("AddBusinessDays error = %v", err)
	}
	if _, err := turkiye.BusinessDaysBetween(d(2035, 12, 1), d(2036, 1, 10)); !errors.Is(err, holidays.ErrYearOutOfRange) {
		t.Errorf("BusinessDaysBetween error = %v", err)
	}
}

func TestForCodeAndWith(t *testing.T) {
	cal, err := holidays.ForCode("gb", holidays.WithRegion("SCT"), holidays.WithLocale("en-GB"))
	if err != nil {
		t.Fatal(err)
	}
	if cal.Country() != holidays.UnitedKingdom || cal.Locale() != "en" {
		t.Errorf("calendar = %v %q", cal.Country(), cal.Locale())
	}
	if _, err := holidays.ForCode("nope"); !errors.Is(err, holidays.ErrUnknownCountry) {
		t.Errorf("ForCode error = %v", err)
	}
	base := mustCalendar(t, holidays.UnitedKingdom)
	narrowed, err := base.With(holidays.WithRegion("SCT"))
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := base.Region(); ok {
		t.Error("With must not change the original calendar")
	}
	if r, ok := narrowed.Region(); !ok || r.Code != "SCT" {
		t.Errorf("narrowed region = %v, %v", r, ok)
	}
	if _, err := base.With(holidays.WithRegion("ZZ")); !errors.Is(err, holidays.ErrUnknownRegion) {
		t.Errorf("With error = %v", err)
	}
}

func TestHolidayJSONAndString(t *testing.T) {
	us := mustCalendar(t, holidays.UnitedStates)
	h, ok, err := us.Holiday(d(2026, 7, 3))
	if err != nil || !ok {
		t.Fatal(err, ok)
	}
	raw, err := json.Marshal(h)
	if err != nil {
		t.Fatal(err)
	}
	var got map[string]any
	if err := json.Unmarshal(raw, &got); err != nil {
		t.Fatal(err)
	}
	want := map[string]any{
		"date": "2026-07-03", "key": "independence_day", "name": "Independence Day",
		"local_name": "Independence Day", "kind": "public", "observed_from": "2026-07-04", "regional": false,
	}
	if len(got) != len(want) {
		t.Errorf("json = %s", raw)
	}
	for k, v := range want {
		if got[k] != v {
			t.Errorf("json[%s] = %v, want %v", k, got[k], v)
		}
	}
	if h.String() != "2026-07-03 Independence Day" {
		t.Errorf("String = %q", h)
	}

	plain, _, _ := us.Holiday(d(2026, 12, 25))
	raw, _ = json.Marshal(plain)
	if strings.Contains(string(raw), "observed_from") {
		t.Errorf("unobserved holiday has observed_from: %s", raw)
	}
}

func TestHolidayKind(t *testing.T) {
	for kind, c := range map[holidays.HolidayKind]struct {
		name   string
		dayOff bool
	}{
		holidays.Public: {"public", true}, holidays.Bank: {"bank", true},
		holidays.Observance: {"observance", false}, holidays.HalfDay: {"half_day", false},
	} {
		if kind.String() != c.name || kind.IsDayOff() != c.dayOff {
			t.Errorf("%v: %q %v", kind, kind.String(), kind.IsDayOff())
		}
		text, _ := kind.MarshalText()
		var back holidays.HolidayKind
		if err := back.UnmarshalText(text); err != nil || back != kind {
			t.Errorf("round trip of %s: %v, %v", c.name, back, err)
		}
	}
	var k holidays.HolidayKind
	if err := k.UnmarshalText([]byte("nonsense")); err == nil {
		t.Error("UnmarshalText(nonsense) should fail")
	}
}

func TestNetherlandsKingsDayMovesBeforeSunday(t *testing.T) {
	nl := mustCalendar(t, holidays.Netherlands)
	// 27 April 2025 is a Sunday: King's Day is on Saturday 26 April.
	equalStrings(t, keysOn(t, nl, d(2025, 4, 26)), []string{"kings_day"}, "2025-04-26")
	equalStrings(t, keysOn(t, nl, d(2024, 4, 27)), []string{"kings_day"}, "2024-04-27")
	equalStrings(t, keysOn(t, nl, d(2013, 4, 30)), []string{"kings_day"}, "2013-04-30")
}

func TestKnownDatesAcrossYears(t *testing.T) {
	for _, c := range []struct {
		country holidays.Country
		region  string
		day     time.Time
		key     string
	}{
		{holidays.Germany, "", d(2024, 4, 1), "easter_monday"},
		{holidays.Germany, "", d(2024, 5, 9), "ascension_day"},
		{holidays.Germany, "SN", d(2024, 11, 20), "repentance_and_prayer_day"},
		{holidays.Germany, "BE", d(2025, 5, 8), "liberation_day"},
		{holidays.Germany, "NI", d(2018, 10, 31), "reformation_day"},
		{holidays.UnitedKingdom, "", d(2024, 5, 27), "spring_bank_holiday"},
		{holidays.UnitedKingdom, "", d(2022, 6, 2), "spring_bank_holiday"},
		{holidays.UnitedKingdom, "", d(2022, 9, 19), "state_funeral"},
		{holidays.UnitedKingdom, "", d(2023, 5, 8), "coronation"},
		{holidays.UnitedStates, "", d(2024, 11, 28), "thanksgiving_day"},
		{holidays.UnitedStates, "", d(2024, 5, 27), "memorial_day"},
		{holidays.UnitedStates, "", d(2021, 6, 18), "juneteenth"},
		{holidays.Ireland, "", d(2024, 2, 5), "st_brigids_day"},
		{holidays.Ireland, "", d(2025, 2, 3), "st_brigids_day"},
		{holidays.Ireland, "", d(2025, 10, 27), "october_holiday"},
		{holidays.Mexico, "", d(2024, 10, 1), "transfer_of_power"},
		{holidays.Mexico, "", d(2018, 12, 1), "transfer_of_power"},
		{holidays.Mexico, "", d(2026, 2, 2), "constitution_day"},
		{holidays.Canada, "", d(2025, 5, 19), "victoria_day"},
		{holidays.Canada, "", d(2025, 9, 30), "truth_and_reconciliation_day"},
		{holidays.Poland, "", d(2025, 12, 24), "christmas_eve"},
		{holidays.Portugal, "", d(2014, 4, 25), "freedom_day"},
		{holidays.Sweden, "", d(2025, 6, 20), "midsummer_eve"},
		{holidays.Finland, "", d(2025, 6, 20), "midsummer_eve"},
		{holidays.Denmark, "", d(2023, 5, 5), "great_prayer_day"},
		{holidays.Brazil, "", d(2024, 11, 20), "black_consciousness_day"},
		{holidays.France, "AM", d(2026, 4, 3), "good_friday"},
		{holidays.Czechia, "", d(2016, 3, 25), "good_friday"},
		{holidays.Greece, "", d(2026, 2, 23), "clean_monday"},
	} {
		var opts []holidays.Option
		if c.region != "" {
			opts = append(opts, holidays.WithRegion(c.region))
		}
		cal := mustCalendar(t, c.country, opts...)
		if got := keysOn(t, cal, c.day); !slices.Contains(got, c.key) {
			t.Errorf("%s %s: want %s, got %v", c.country, c.day.Format(time.DateOnly), c.key, got)
		}
	}
}

func TestAbsentHolidays(t *testing.T) {
	for _, c := range []struct {
		country holidays.Country
		day     time.Time
	}{
		{holidays.Denmark, d(2024, 5, 24)},      // Great Prayer Day abolished
		{holidays.Czechia, d(2015, 4, 3)},       // Good Friday only from 2016
		{holidays.Brazil, d(2023, 11, 20)},      // Black Consciousness Day from 2024
		{holidays.Portugal, d(2014, 10, 5)},     // suspended 2013 to 2015
		{holidays.UnitedStates, d(2020, 6, 19)}, // Juneteenth from 2021
		{holidays.Ireland, d(2022, 2, 7)},       // St Brigid's Day from 2023
		{holidays.Mexico, d(2025, 10, 1)},       // transfer of power every six years
	} {
		if ok, err := mustCalendar(t, c.country).IsHoliday(c.day); err != nil || ok {
			t.Errorf("%s %s should not be a holiday (%v)", c.country, c.day.Format(time.DateOnly), err)
		}
	}
}

func TestCalendarIsSafeForConcurrentUse(t *testing.T) {
	cal := mustCalendar(t, holidays.Germany, holidays.WithRegion("BY"))
	done := make(chan error, 8)
	for i := 0; i < 8; i++ {
		go func() {
			_, err := cal.AddBusinessDays(d(2025, 12, 1), 40)
			done <- err
		}()
	}
	for i := 0; i < 8; i++ {
		if err := <-done; err != nil {
			t.Error(err)
		}
	}
}
