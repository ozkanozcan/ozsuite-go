package trend

import (
	"errors"
	"reflect"
	"testing"
	"time"
)

func at(y int, m time.Month, d, h, min, s int) time.Time {
	return time.Date(y, m, d, h, min, s, 0, time.UTC)
}

func labels(t *testing.T, i Interval, start, end time.Time) []string {
	t.Helper()
	l, err := i.Labels(start, end)
	if err != nil {
		t.Fatal(err)
	}
	return l
}

func TestLabelsUseThePHPFormats(t *testing.T) {
	d := at(2024, time.March, 9, 7, 5, 33)
	for _, c := range []struct {
		i    Interval
		want string
	}{
		{Minute, "2024-03-09 07:05:00"},
		{Hour, "2024-03-09 07:00"},
		{Day, "2024-03-09"},
		{Week, "2024-10"},
		{Month, "2024-03"},
		{Year, "2024"},
	} {
		if got := c.i.Format(d); got != c.want {
			t.Errorf("%s: %q, want %q", c.i, got, c.want)
		}
	}
}

func TestWeekLabelIsCalendarYearAndISOWeekLikePHP(t *testing.T) {
	// ISO week 1 of 2025 starts on 2024-12-30; PHP's Y-W prints 2024-01.
	if got := Week.Format(at(2024, time.December, 30, 0, 0, 0)); got != "2024-01" {
		t.Errorf("got %q, want 2024-01", got)
	}
	if got := Week.Format(at(2021, time.January, 3, 0, 0, 0)); got != "2021-53" {
		t.Errorf("got %q, want 2021-53", got)
	}
}

func TestShortYearsArePadded(t *testing.T) {
	if got := Year.Format(at(99, time.June, 1, 0, 0, 0)); got != "0099" {
		t.Errorf("got %q", got)
	}
}

func TestFormatReadsUTC(t *testing.T) {
	zone := time.FixedZone("x", 3*3600)
	d := time.Date(2024, 1, 1, 2, 0, 0, 0, zone) // 2023-12-31 23:00 UTC
	if got := Day.Format(d); got != "2023-12-31" {
		t.Errorf("got %q", got)
	}
}

func TestIntervalNamesRoundTrip(t *testing.T) {
	for _, i := range []Interval{Minute, Hour, Day, Week, Month, Year} {
		got, err := ParseInterval(i.String())
		if err != nil || got != i {
			t.Errorf("%s: %v %v", i, got, err)
		}
	}
	if got, _ := ParseInterval(" Month "); got != Month {
		t.Errorf("not case and space tolerant")
	}
	if _, err := ParseInterval("decade"); !errors.Is(err, ErrInvalidInterval) {
		t.Errorf("err = %v", err)
	}
	if Interval(0).Valid() || Interval(7).Valid() {
		t.Error("zero and 7 are not intervals")
	}
}

func TestPeriodsStartAtTheBeginningOfThePeriod(t *testing.T) {
	got := labels(t, Month, at(2024, 1, 31, 12, 0, 0), at(2024, 4, 2, 0, 0, 0))
	want := []string{"2024-01", "2024-02", "2024-03", "2024-04"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %v", got)
	}
}

func TestAWeekStartsOnMonday(t *testing.T) {
	// 2024-03-09 is a Saturday, 2024-03-11 a Monday.
	if got := Week.StartOfPeriod(at(2024, 3, 9, 15, 0, 0)); !got.Equal(at(2024, 3, 4, 0, 0, 0)) {
		t.Errorf("got %v", got)
	}
	if got := Week.StartOfPeriod(at(2024, 3, 11, 0, 0, 0)); !got.Equal(at(2024, 3, 11, 0, 0, 0)) {
		t.Errorf("got %v", got)
	}
	if got := Week.StartOfPeriod(at(2024, 3, 10, 23, 59, 59)); !got.Equal(at(2024, 3, 4, 0, 0, 0)) {
		t.Errorf("sunday: %v", got)
	}
}

func TestLeapYearsHaveFebruary29(t *testing.T) {
	got := labels(t, Day, at(2024, 2, 27, 0, 0, 0), at(2024, 3, 1, 0, 0, 0))
	want := []string{"2024-02-27", "2024-02-28", "2024-02-29", "2024-03-01"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %v", got)
	}
	if got := labels(t, Day, at(2023, 2, 27, 0, 0, 0), at(2023, 3, 1, 0, 0, 0)); len(got) != 3 {
		t.Errorf("2023: %v", got)
	}
}

func TestMonthStepsDoNotOverflowAtTheEndOfAMonth(t *testing.T) {
	got := labels(t, Month, at(2023, 1, 31, 0, 0, 0), at(2023, 3, 31, 0, 0, 0))
	want := []string{"2023-01", "2023-02", "2023-03"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %v", got)
	}
}

func TestRangesCrossYearBoundaries(t *testing.T) {
	got := labels(t, Month, at(2023, 11, 15, 0, 0, 0), at(2024, 2, 1, 0, 0, 0))
	want := []string{"2023-11", "2023-12", "2024-01", "2024-02"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %v", got)
	}
	got = labels(t, Year, at(2022, 5, 1, 0, 0, 0), at(2024, 5, 1, 0, 0, 0))
	if !reflect.DeepEqual(got, []string{"2022", "2023", "2024"}) {
		t.Errorf("years: %v", got)
	}
}

func TestHoursAndMinutes(t *testing.T) {
	got := labels(t, Hour, at(2024, 1, 5, 22, 30, 0), at(2024, 1, 6, 1, 0, 0))
	want := []string{"2024-01-05 22:00", "2024-01-05 23:00", "2024-01-06 00:00", "2024-01-06 01:00"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %v", got)
	}
	got = labels(t, Minute, at(2024, 1, 5, 18, 29, 10), at(2024, 1, 5, 18, 31, 0))
	want = []string{"2024-01-05 18:29:00", "2024-01-05 18:30:00", "2024-01-05 18:31:00"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %v", got)
	}
}

func TestAPartialLastPeriodIsIncluded(t *testing.T) {
	got := labels(t, Month, at(2024, 1, 1, 0, 0, 0), at(2024, 3, 10, 0, 0, 0))
	if len(got) != 3 || got[2] != "2024-03" {
		t.Errorf("got %v", got)
	}
}

func TestASingleInstantIsOnePeriod(t *testing.T) {
	d := at(2024, 6, 1, 12, 0, 0)
	if got := labels(t, Day, d, d); len(got) != 1 {
		t.Errorf("got %v", got)
	}
}

func TestAnEndBeforeTheStartGivesNoPeriods(t *testing.T) {
	if got := labels(t, Day, at(2024, 6, 2, 0, 0, 0), at(2024, 6, 1, 0, 0, 0)); len(got) != 0 {
		t.Errorf("got %v", got)
	}
}

func TestTooManyPeriodsAreRefused(t *testing.T) {
	_, err := Minute.Periods(at(2000, 1, 1, 0, 0, 0), at(2030, 1, 1, 0, 0, 0))
	if !errors.Is(err, ErrTooManyPeriods) {
		t.Errorf("err = %v", err)
	}
	_, err = Day.PeriodsMax(at(2024, 1, 1, 0, 0, 0), at(2024, 1, 11, 0, 0, 0), 5)
	if !errors.Is(err, ErrTooManyPeriods) {
		t.Errorf("limit 5: %v", err)
	}
	if p, err := Day.PeriodsMax(at(2024, 1, 1, 0, 0, 0), at(2024, 1, 5, 0, 0, 0), 5); err != nil || len(p) != 5 {
		t.Errorf("exact limit: %d %v", len(p), err)
	}
}

func TestAnInvalidIntervalHasNoPeriods(t *testing.T) {
	if _, err := Interval(0).Periods(at(2024, 1, 1, 0, 0, 0), at(2024, 1, 2, 0, 0, 0)); !errors.Is(err, ErrInvalidInterval) {
		t.Errorf("err = %v", err)
	}
}
