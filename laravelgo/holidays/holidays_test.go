package holidays_test

import (
	"context"
	"errors"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/date"
	"go.laravel.com/laraveltest"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/view"

	"github.com/ozkanozcan/ozsuite-go/laravelgo/holidays"
)

func app(t *testing.T, vars map[string]string, configure ...func(*holidays.Config)) *laraveltest.Client {
	t.Helper()
	return laraveltest.New(t,
		laravel.Options{Packages: []laravel.Package{holidays.New(configure...)}},
		laraveltest.Env(vars))
}

func turkiye(t *testing.T) *laraveltest.Client {
	t.Helper()
	return app(t, map[string]string{"HOLIDAYS_COUNTRY": "TR"})
}

func TestRegisterDefaults(t *testing.T) {
	cal := holidays.From(app(t, nil).Context())
	if cal.Country() != holidays.UnitedStates || cal.Locale() != "en" {
		t.Errorf("default calendar = %v %q", cal.Country(), cal.Locale())
	}
	if _, ok := cal.Region(); ok {
		t.Error("default calendar has a region")
	}
	if cal.Weekend() != holidays.WeekendSaturdaySunday {
		t.Errorf("weekend = %v", cal.Weekend())
	}
}

func TestRegisterReadsTheEnvironment(t *testing.T) {
	client := app(t, map[string]string{
		"HOLIDAYS_COUNTRY": "gb",
		"HOLIDAYS_REGION":  "SCT",
		"HOLIDAYS_WEEKEND": "fri,sat",
		"HOLIDAYS_LOCALE":  "en-GB",
	})
	cal := holidays.From(client.Context())

	if cal.Country() != holidays.UnitedKingdom {
		t.Errorf("country = %v", cal.Country())
	}
	if region, ok := cal.Region(); !ok || region.Code != "SCT" {
		t.Errorf("region = %v, %v", region, ok)
	}
	if cal.Weekend() != holidays.WeekendFridaySaturday || cal.Locale() != "en" {
		t.Errorf("weekend %v, locale %q", cal.Weekend(), cal.Locale())
	}
	if ok, err := cal.IsHoliday(holidays.Date(2026, time.January, 2)); err != nil || !ok {
		t.Errorf("2 January in Scotland = %v, %v", ok, err)
	}
}

func TestRegisterFailsOnBadSettings(t *testing.T) {
	for name, c := range map[string]struct {
		vars map[string]string
		want error
	}{
		"country": {map[string]string{"HOLIDAYS_COUNTRY": "XX"}, holidays.ErrUnknownCountry},
		"region":  {map[string]string{"HOLIDAYS_COUNTRY": "DE", "HOLIDAYS_REGION": "ZZ"}, holidays.ErrUnknownRegion},
		"weekend": {map[string]string{"HOLIDAYS_WEEKEND": "someday"}, holidays.ErrInvalidWeekend},
	} {
		t.Run(name, func(t *testing.T) {
			_, err := laravel.New(laravel.Options{
				Packages: []laravel.Package{holidays.New()},
				Env:      config.NewEnv(c.vars),
			})
			if err == nil {
				t.Fatal("expected the application to refuse to start")
			}
			if !errors.Is(err, c.want) || !strings.Contains(err.Error(), "HOLIDAYS_") {
				t.Errorf("error = %v", err)
			}
		})
	}
}

func TestConfigureFunctionsOverrideTheEnvironment(t *testing.T) {
	client := app(t, map[string]string{"HOLIDAYS_COUNTRY": "TR"},
		func(c *holidays.Config) { c.Country = "DE"; c.Region = "BY" },
		func(c *holidays.Config) { c.Locale = "de" })
	cal := holidays.From(client.Context())

	if cal.Country() != holidays.Germany || cal.Locale() != "de" {
		t.Errorf("calendar = %v %q", cal.Country(), cal.Locale())
	}
	name, ok, err := cal.HolidayName(holidays.Date(2026, time.January, 6))
	if err != nil || !ok || name != "Heilige Drei Könige" {
		t.Errorf("Epiphany in Bavaria = %q, %v, %v", name, ok, err)
	}
}

func TestRegisterIsRepeatable(t *testing.T) {
	pkg := holidays.New()
	for range 2 {
		client := laraveltest.New(t, laravel.Options{Packages: []laravel.Package{pkg}},
			laraveltest.Env(map[string]string{"HOLIDAYS_COUNTRY": "TR"}))
		if holidays.From(client.Context()).Country() != holidays.Turkiye {
			t.Fatal("wrong calendar after Register")
		}
	}
}

func TestFromPanicsWithoutTheApplication(t *testing.T) {
	defer func() {
		if recover() == nil {
			t.Error("From should panic without an application")
		}
	}()
	holidays.From(context.Background())
}

func TestConfigBuildsCalendars(t *testing.T) {
	cal, err := holidays.Config{Country: " tr ", Locale: "tr"}.Calendar()
	if err != nil {
		t.Fatal(err)
	}
	name, ok, _ := cal.HolidayName(holidays.Date(2026, time.October, 29))
	if !ok || name != "Cumhuriyet Bayramı" {
		t.Errorf("name = %q", name)
	}
	if _, err := (holidays.Config{}).Calendar(); !errors.Is(err, holidays.ErrUnknownCountry) {
		t.Errorf("empty country error = %v", err)
	}
}

func TestCoreReExports(t *testing.T) {
	cal, err := holidays.NewCalendar(holidays.Germany, holidays.WithRegion("BY"), holidays.WithWeekend(holidays.WeekendSunday), holidays.WithLocale("de"))
	if err != nil {
		t.Fatal(err)
	}
	if cal.Weekend() != holidays.WeekendSunday {
		t.Errorf("weekend = %v", cal.Weekend())
	}
	if c, err := holidays.ParseCountry("uk"); err != nil || c != holidays.UnitedKingdom {
		t.Errorf("ParseCountry = %v, %v", c, err)
	}
	if w, err := holidays.ParseWeekend("fri,sat"); err != nil || w != holidays.WeekendFridaySaturday {
		t.Errorf("ParseWeekend = %v, %v", w, err)
	}
	if !holidays.Day(time.Date(2026, 1, 1, 23, 0, 0, 0, time.FixedZone("x", 3600))).Equal(holidays.Date(2026, 1, 1)) {
		t.Error("Day wrong")
	}
	var perr *holidays.YearOutOfRangeError
	if _, err := cal.Holidays(1900); !errors.As(err, &perr) || !errors.Is(err, holidays.ErrYearOutOfRange) {
		t.Errorf("error = %v", err)
	}
}

type delivery struct {
	On       any `json:"on"`
	Reviewed any `json:"reviewed"`
}

func check(t *testing.T, ctx context.Context, d delivery, fields ...func(*delivery) validation.FieldRules) validation.Errors {
	t.Helper()
	rules := make([]validation.FieldRules, len(fields))
	for i, f := range fields {
		rules[i] = f(&d)
	}
	errs, err := validation.Validate(ctx, &d, rules...)
	if err != nil {
		t.Fatal(err)
	}
	return errs
}

func onBusinessDay(d *delivery) validation.FieldRules {
	return rule.Field(&d.On, holidays.BusinessDay{})
}

func onNotHoliday(d *delivery) validation.FieldRules {
	return rule.Field(&d.On, holidays.NotHoliday{})
}

func TestBusinessDayRuleUsesTheConfiguredCalendar(t *testing.T) {
	ctx := turkiye(t).Context()
	for name, c := range map[string]struct {
		value any
		want  string // empty means valid
	}{
		"working day":   {"2026-10-28", ""},
		"republic day":  {"2026-10-29", "must be a business day"},
		"saturday":      {"2026-10-31", "must be a business day"},
		"feast day":     {"2026-05-27", "must be a business day"},
		"timestamp":     {"2026-10-29T09:00:00Z", "must be a business day"},
		"time value":    {time.Date(2026, 10, 28, 23, 0, 0, 0, time.UTC), ""},
		"date value":    {date.Date{Year: 2026, Month: time.October, Day: 29}, "must be a business day"},
		"not a date":    {"next week", "must be a valid date"},
		"outside range": {"2040-01-02", "from 2020 to 2035"},
		"empty":         {"", ""},
		"nil":           {nil, ""},
	} {
		t.Run(name, func(t *testing.T) {
			msgs := check(t, ctx, delivery{On: c.value}, onBusinessDay).Messages("on")
			switch {
			case c.want == "" && len(msgs) != 0:
				t.Errorf("unexpected errors %v", msgs)
			case c.want != "" && (len(msgs) != 1 || !strings.Contains(msgs[0], c.want)):
				t.Errorf("messages = %v, want %q", msgs, c.want)
			}
		})
	}
}

func TestNotHolidayRuleAcceptsWeekends(t *testing.T) {
	ctx := turkiye(t).Context()
	for value, want := range map[string]string{
		"2026-10-31": "", // Saturday, not a holiday
		"2026-10-28": "", // half day
		"2026-10-29": "must not be a public holiday",
		"2026-03-20": "must not be a public holiday",
		"garbage":    "must be a valid date",
	} {
		msgs := check(t, ctx, delivery{On: value}, onNotHoliday).Messages("on")
		switch {
		case want == "" && len(msgs) != 0:
			t.Errorf("%s: unexpected errors %v", value, msgs)
		case want != "" && (len(msgs) != 1 || !strings.Contains(msgs[0], want)):
			t.Errorf("%s: messages = %v, want %q", value, msgs, want)
		}
	}
}

func TestRulesWithAnExplicitCalendarNeedNoPackage(t *testing.T) {
	bavaria, err := holidays.NewCalendar(holidays.Germany, holidays.WithRegion("BY"))
	if err != nil {
		t.Fatal(err)
	}
	// The context carries no application at all.
	ctx := context.Background()
	explicit := func(d *delivery) validation.FieldRules {
		return rule.Field(&d.On, holidays.BusinessDay{Calendar: bavaria})
	}

	if msgs := check(t, ctx, delivery{On: "2026-01-06"}, explicit).Messages("on"); len(msgs) != 1 {
		t.Errorf("Epiphany in Bavaria should fail, got %v", msgs)
	}
	if msgs := check(t, ctx, delivery{On: "2026-01-07"}, explicit).Messages("on"); len(msgs) != 0 {
		t.Errorf("7 January should pass, got %v", msgs)
	}
}

func TestRulesWithoutPackageOrCalendarReturnAnError(t *testing.T) {
	d := delivery{On: "2026-01-07"}
	_, err := validation.Validate(context.Background(), &d, rule.Field(&d.On, holidays.BusinessDay{}))
	if err == nil || !strings.Contains(err.Error(), "installed") {
		t.Errorf("error = %v", err)
	}
}

func TestRulesInsideTheApplicationWithRequired(t *testing.T) {
	ctx := turkiye(t).Context()
	d := delivery{}
	errs, err := validation.Validate(ctx, &d, rule.Field(&d.On, rule.Required, holidays.BusinessDay{}))
	if err != nil {
		t.Fatal(err)
	}
	if len(errs.Messages("on")) != 1 {
		t.Errorf("a missing required field should fail once, got %v", errs)
	}
}

func TestListCommandPrintsTheConfiguredCalendar(t *testing.T) {
	client := turkiye(t)
	client.Command("holidays:list 2026").
		AssertSuccessful().
		AssertErrorOutputContains("Holidays in Türkiye, 2026").
		AssertOutputContains("2026-10-29  Thu  Republic Day / Cumhuriyet Bayramı [public]").
		AssertOutputContains("2026-03-19  Thu  Eve of Ramadan Feast / Ramazan Bayramı Arifesi [half_day]")
}

func TestListCommandAcceptsAnotherCountryAndRegion(t *testing.T) {
	client := turkiye(t)
	client.Command("holidays:list 2026 --country=GB --region=SCT").
		AssertSuccessful().
		AssertErrorOutputContains("Holidays in United Kingdom (Scotland), 2026").
		AssertOutputContains("2026-12-28  Mon  Boxing Day [public, observed for 2026-12-26]")
}

func TestListCommandDefaultsToTheCurrentYear(t *testing.T) {
	client := app(t, map[string]string{"HOLIDAYS_COUNTRY": "DE"}).TravelTo(time.Date(2027, 6, 1, 12, 0, 0, 0, time.UTC))
	client.Command("holidays:list").
		AssertSuccessful().
		AssertOutputContains("2027-10-03  Sun  Day of German Unity / Tag der Deutschen Einheit [public]")
}

func TestListCommandFailures(t *testing.T) {
	client := turkiye(t)
	client.Command("holidays:list 2040").AssertFailed().AssertErrorOutputContains("2020 to 2035")
	client.Command("holidays:list 2026 --country=XX").AssertFailed().AssertErrorOutputContains("unknown or unsupported country")
	client.Command("holidays:list 2026 --region=ZZ").AssertFailed().AssertErrorOutputContains("unknown region")
	client.Command("holidays:list soon").AssertFailed().AssertExitCode(2)
}

func TestViewFunctions(t *testing.T) {
	views := fstest.MapFS{
		"shipping.html": {Data: []byte(
			`{{if isHoliday .On}}Closed for {{holidayName .On}}{{else if isBusinessDay .On}}Open{{else}}Weekend{{end}}`)},
	}
	client := laraveltest.New(t,
		laravel.Options{Packages: []laravel.Package{holidays.New()}, Views: views},
		laraveltest.Env(map[string]string{"HOLIDAYS_COUNTRY": "TR", "HOLIDAYS_LOCALE": "tr"}))

	render := func(on any) (string, error) {
		html, err := view.Render(client.Context(), "shipping", struct{ On any }{on})
		return string(html), err
	}
	for _, c := range []struct {
		on   any
		want string
	}{
		{"2026-10-29", "Closed for Cumhuriyet Bayramı"},
		{time.Date(2026, 10, 28, 8, 0, 0, 0, time.UTC), "Open"},
		{date.Date{Year: 2026, Month: time.October, Day: 31}, "Weekend"},
	} {
		got, err := render(c.on)
		if err != nil || got != c.want {
			t.Errorf("render(%v) = %q, %v; want %q", c.on, got, err, c.want)
		}
	}
	if _, err := render("soon"); err == nil {
		t.Error("a non-date should fail the render")
	}
}
