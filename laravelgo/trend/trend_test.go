package trend_test

import (
	"context"
	"errors"
	"reflect"
	"testing"
	"time"

	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/db"
	"go.laravel.com/db/sqlite"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"
	"go.laravel.com/schema"

	"github.com/ozkanozcan/ozsuite-go/laravelgo/trend"
)

// Order is the model the tests trend.
type Order struct {
	ID        int64      `json:"id"`
	Name      string     `json:"name"`
	Amount    float64    `json:"amount"`
	Paid      bool       `json:"paid"`
	Note      *string    `json:"note"`
	PaidAt    *time.Time `json:"paid_at"`
	CreatedAt time.Time  `json:"created_at"`
	UpdatedAt time.Time  `json:"updated_at"`
}

var migrations = []db.Migration{
	{Name: "2026_01_01_000000_create_orders", Run: func(ctx context.Context) error {
		return schema.Create(ctx, "orders", func(t *db.Blueprint) {
			t.ID()
			t.String("name").Default("")
			t.Float("amount").Default(0)
			t.Boolean("paid").Default(false)
			t.String("note").Nullable()
			t.Timestamp("paid_at").Nullable()
			t.Timestamps()
		})
	}},
}

func ts(text string) time.Time {
	v, err := time.Parse("2006-01-02 15:04:05", text)
	if err != nil {
		panic(err)
	}
	return v
}

func options(env map[string]string, configure ...func(*trend.Config)) laravel.Options {
	vars := map[string]string{"DATABASE_URL": "sqlite::memory:"}
	for k, v := range env {
		vars[k] = v
	}
	return laravel.Options{
		Drivers:    []db.Driver{sqlite.Driver},
		Packages:   []laravel.Package{trend.New(configure...)},
		Migrations: migrations,
		Env:        config.NewEnv(vars),
	}
}

func newApp(t *testing.T, env map[string]string, configure ...func(*trend.Config)) context.Context {
	t.Helper()
	return laraveltest.New(t, options(env, configure...), laraveltest.RefreshDatabase, laraveltest.Env(env)).Context()
}

// seeded creates these orders:
//
//	2024-01-05 18:30:00  amount 10   paid     note "a"  paid_at 2024-02-01 09:00:00
//	2024-01-20 08:00:00  amount 20   unpaid   no note
//	2024-03-09 12:00:00  amount 42   paid     note "b"  paid_at 2024-03-09 12:00:00
//	2023-06-15 00:00:00  amount 1000 paid     no note
//	2025-02-02 10:15:00  amount 2000 unpaid   note "c"
func seeded(t *testing.T) context.Context {
	t.Helper()
	ctx := newApp(t, nil)
	note := func(s string) *string { return &s }
	paidAt := func(s string) *time.Time { v := ts(s); return &v }
	rows := []Order{
		{Name: "a", Amount: 10, Paid: true, Note: note("a"), PaidAt: paidAt("2024-02-01 09:00:00"), CreatedAt: ts("2024-01-05 18:30:00")},
		{Name: "b", Amount: 20, CreatedAt: ts("2024-01-20 08:00:00")},
		{Name: "c", Amount: 42, Paid: true, Note: note("b"), PaidAt: paidAt("2024-03-09 12:00:00"), CreatedAt: ts("2024-03-09 12:00:00")},
		{Name: "d", Amount: 1000, Paid: true, CreatedAt: ts("2023-06-15 00:00:00")},
		{Name: "e", Amount: 2000, Note: note("c"), CreatedAt: ts("2025-02-02 10:15:00")},
	}
	for i := range rows {
		rows[i].UpdatedAt = rows[i].CreatedAt
		if err := model.Create(ctx, &rows[i]); err != nil {
			t.Fatal(err)
		}
	}
	return ctx
}

func pairs(values []trend.Value) [][2]any {
	out := make([][2]any, len(values))
	for i, v := range values {
		out[i] = [2]any{v.Date, v.Aggregate}
	}
	return out
}

func want(pairs ...any) [][2]any {
	var out [][2]any
	for i := 0; i < len(pairs); i += 2 {
		out = append(out, [2]any{pairs[i], pairs[i+1]})
	}
	return out
}

func check(t *testing.T, got []trend.Value, err error, expected [][2]any) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(pairs(got), expected) {
		t.Errorf("got  %v\nwant %v", pairs(got), expected)
	}
}

func year2024() (time.Time, time.Time) { return ts("2024-01-01 00:00:00"), ts("2024-12-31 23:59:59") }

func TestCountPerMonthFillsEmptyMonthsWithZero(t *testing.T) {
	ctx := seeded(t)
	start, end := year2024()
	got, err := trend.Model(model.Query[Order]()).Between(start, end).PerMonth().Count(ctx)
	check(t, got, err, want(
		"2024-01", 2.0, "2024-02", 0.0, "2024-03", 1.0, "2024-04", 0.0, "2024-05", 0.0, "2024-06", 0.0,
		"2024-07", 0.0, "2024-08", 0.0, "2024-09", 0.0, "2024-10", 0.0, "2024-11", 0.0, "2024-12", 0.0))
}

func TestAModelQueryKeepsItsFilters(t *testing.T) {
	ctx := seeded(t)
	start, end := year2024()
	got, err := trend.Model(model.Query[Order]().WhereEq("paid", true)).Between(start, end).PerMonth().Count(ctx)
	check(t, got[:3], err, want("2024-01", 1.0, "2024-02", 0.0, "2024-03", 1.0))
}

func TestATableQueryKeepsItsFilters(t *testing.T) {
	ctx := seeded(t)
	start, end := year2024()
	got, err := trend.Query(db.Table("orders").WhereEq("paid", false)).Between(start, end).PerMonth().Count(ctx)
	check(t, got[:3], err, want("2024-01", 1.0, "2024-02", 0.0, "2024-03", 0.0))

	got, err = trend.Table("orders").Between(start, end).PerYear().Count(ctx)
	check(t, got, err, want("2024", 3.0))
}

func TestSumAverageMinAndMaxPerDay(t *testing.T) {
	ctx := newApp(t, nil)
	for _, o := range []Order{
		{Amount: 10, CreatedAt: ts("2024-02-01 10:00:00")},
		{Amount: 20, CreatedAt: ts("2024-02-01 11:00:00")},
		{Amount: 5.5, CreatedAt: ts("2024-02-03 09:00:00")},
	} {
		o := o
		o.UpdatedAt = o.CreatedAt
		if err := model.Create(ctx, &o); err != nil {
			t.Fatal(err)
		}
	}
	tr := trend.Table("orders").Between(ts("2024-02-01 00:00:00"), ts("2024-02-03 23:59:59")).PerDay()

	got, err := tr.Sum(ctx, "amount")
	check(t, got, err, want("2024-02-01", 30.0, "2024-02-02", 0.0, "2024-02-03", 5.5))
	got, err = tr.Average(ctx, "amount")
	check(t, got, err, want("2024-02-01", 15.0, "2024-02-02", 0.0, "2024-02-03", 5.5))
	got, err = tr.Min(ctx, "amount")
	check(t, got, err, want("2024-02-01", 10.0, "2024-02-02", 0.0, "2024-02-03", 5.5))
	got, err = tr.Max(ctx, "amount")
	check(t, got, err, want("2024-02-01", 20.0, "2024-02-02", 0.0, "2024-02-03", 5.5))
	got, err = tr.Aggregate(ctx, trend.Sum, "orders.amount")
	check(t, got, err, want("2024-02-01", 30.0, "2024-02-02", 0.0, "2024-02-03", 5.5))
}

func TestAveragesKeepTheirFraction(t *testing.T) {
	ctx := newApp(t, nil)
	for _, a := range []float64{1, 2} {
		o := Order{Amount: a, CreatedAt: ts("2024-02-01 10:00:00"), UpdatedAt: ts("2024-02-01 10:00:00")}
		if err := model.Create(ctx, &o); err != nil {
			t.Fatal(err)
		}
	}
	got, err := trend.Table("orders").Between(ts("2024-02-01 00:00:00"), ts("2024-02-01 23:59:59")).PerDay().Average(ctx, "amount")
	check(t, got, err, want("2024-02-01", 1.5))
}

func TestCountColumnSkipsNulls(t *testing.T) {
	ctx := seeded(t)
	start, end := year2024()
	got, err := trend.Table("orders").Between(start, end).PerMonth().CountColumn(ctx, "note")
	check(t, got[:3], err, want("2024-01", 1.0, "2024-02", 0.0, "2024-03", 1.0))
}

func TestTheRangeIncludesBothEnds(t *testing.T) {
	ctx := seeded(t)
	got, err := trend.Table("orders").
		Between(ts("2024-01-20 08:00:00"), ts("2024-03-09 12:00:00")).PerYear().Count(ctx)
	check(t, got, err, want("2024", 2.0))
	got, err = trend.Table("orders").
		Between(ts("2024-01-20 08:00:01"), ts("2024-03-09 11:59:59")).PerYear().Count(ctx)
	check(t, got, err, want("2024", 0.0))
}

func TestARangeWithoutRowsIsAllZeros(t *testing.T) {
	ctx := seeded(t)
	got, err := trend.Table("orders").Between(ts("2022-01-01 00:00:00"), ts("2022-01-03 23:00:00")).PerDay().Count(ctx)
	check(t, got, err, want("2022-01-01", 0.0, "2022-01-02", 0.0, "2022-01-03", 0.0))
}

func TestPerHourAndPerMinuteUseThePHPLabels(t *testing.T) {
	ctx := seeded(t)
	got, err := trend.Table("orders").Between(ts("2024-01-05 17:00:00"), ts("2024-01-05 19:59:59")).PerHour().Count(ctx)
	check(t, got, err, want("2024-01-05 17:00", 0.0, "2024-01-05 18:00", 1.0, "2024-01-05 19:00", 0.0))

	got, err = trend.Table("orders").Between(ts("2024-01-05 18:29:00"), ts("2024-01-05 18:31:00")).PerMinute().Count(ctx)
	check(t, got, err, want("2024-01-05 18:29:00", 0.0, "2024-01-05 18:30:00", 1.0, "2024-01-05 18:31:00", 0.0))
}

func TestPerWeekGroupsMondayWeeks(t *testing.T) {
	// 2024-01-01 is a Monday, so SQLite's %W and the ISO week agree for 2024.
	ctx := seeded(t)
	got, err := trend.Table("orders").Between(ts("2024-01-01 00:00:00"), ts("2024-01-28 23:59:59")).PerWeek().Count(ctx)
	check(t, got, err, want("2024-01", 1.0, "2024-02", 0.0, "2024-03", 1.0, "2024-04", 0.0))
}

func TestPerYearGroupsByCalendarYear(t *testing.T) {
	ctx := seeded(t)
	got, err := trend.Table("orders").Between(ts("2023-01-01 00:00:00"), ts("2025-12-31 23:59:59")).PerYear().Sum(ctx, "amount")
	check(t, got, err, want("2023", 1000.0, "2024", 72.0, "2025", 2000.0))
}

func TestACustomDateColumn(t *testing.T) {
	ctx := seeded(t)
	got, err := trend.Table("orders").DateColumn("paid_at").
		Between(ts("2024-01-01 00:00:00"), ts("2024-04-30 23:59:59")).PerMonth().Count(ctx)
	check(t, got, err, want("2024-01", 0.0, "2024-02", 1.0, "2024-03", 1.0, "2024-04", 0.0))

	got, err = trend.Table("orders").DateColumn("orders.paid_at").
		Between(ts("2024-01-01 00:00:00"), ts("2024-02-28 23:59:59")).PerMonth().Count(ctx)
	check(t, got, err, want("2024-01", 0.0, "2024-02", 1.0))
}

func TestTheDateColumnDefaultComesFromTheEnvironment(t *testing.T) {
	ctx := newApp(t, map[string]string{"TREND_DATE_COLUMN": "paid_at"})
	seedPaid(t, ctx)
	got, err := trend.Table("orders").Between(ts("2024-02-01 00:00:00"), ts("2024-02-28 23:59:59")).PerMonth().Count(ctx)
	check(t, got, err, want("2024-02", 1.0))
	// An explicit column wins over the environment.
	got, err = trend.Table("orders").DateColumn("created_at").
		Between(ts("2024-01-01 00:00:00"), ts("2024-01-31 23:59:59")).PerMonth().Count(ctx)
	check(t, got, err, want("2024-01", 1.0))
}

func seedPaid(t *testing.T, ctx context.Context) {
	t.Helper()
	paid := ts("2024-02-01 09:00:00")
	o := Order{Paid: true, PaidAt: &paid, CreatedAt: ts("2024-01-05 18:30:00"), UpdatedAt: ts("2024-01-05 18:30:00")}
	if err := model.Create(ctx, &o); err != nil {
		t.Fatal(err)
	}
}

func TestAJoinedTableWithADateColumnDoesNotClash(t *testing.T) {
	ctx := seeded(t)
	if err := schema.Create(ctx, "events", func(b *db.Blueprint) {
		b.ID()
		b.BigInteger("order_id")
		b.String("date") // a column named like the default alias
	}); err != nil {
		t.Fatal(err)
	}
	if err := db.Table("events").Insert(ctx, db.Values{"order_id": 1, "date": "zzz"}); err != nil {
		t.Fatal(err)
	}
	q := db.Table("orders").Join("events", "events.order_id", "=", "orders.id")
	got, err := trend.Query(q).DateColumn("orders.created_at").
		Between(ts("2024-01-01 00:00:00"), ts("2024-01-31 23:59:59")).PerMonth().Count(ctx)
	check(t, got, err, want("2024-01", 1.0))
}

func TestTheIntervalCanBeSetDirectlyOrParsed(t *testing.T) {
	ctx := seeded(t)
	start, end := year2024()
	a, err := trend.Table("orders").Between(start, end).Interval(trend.Month).Count(ctx)
	if err != nil {
		t.Fatal(err)
	}
	i, err := trend.ParseInterval("month")
	if err != nil {
		t.Fatal(err)
	}
	b, err := trend.Table("orders").Between(start, end).Interval(i).Count(ctx)
	if err != nil || !reflect.DeepEqual(a, b) || len(a) != 12 {
		t.Errorf("%v %v %v", a, b, err)
	}
}

func TestAMissingRangeOrIntervalIsAnError(t *testing.T) {
	ctx := seeded(t)
	start, end := year2024()
	if _, err := trend.Table("orders").PerDay().Count(ctx); !errors.Is(err, trend.ErrMissingRange) {
		t.Errorf("err = %v", err)
	}
	if _, err := trend.Table("orders").Between(start, end).Count(ctx); !errors.Is(err, trend.ErrMissingInterval) {
		t.Errorf("err = %v", err)
	}
}

func TestColumnsThatAreNotIdentifiersAreRefusedBeforeAnySQLRuns(t *testing.T) {
	ctx := seeded(t)
	start, end := year2024()
	tr := trend.Table("orders").Between(start, end).PerDay()
	for name, run := range map[string]func() error{
		"measure":     func() error { _, err := tr.Sum(ctx, "amount); drop table orders; --"); return err },
		"star on sum": func() error { _, err := tr.Sum(ctx, "*"); return err },
		"date column": func() error { _, err := tr.DateColumn("created_at; --").Count(ctx); return err },
	} {
		if err := run(); !errors.Is(err, trend.ErrInvalidColumn) {
			t.Errorf("%s: err = %v", name, err)
		}
	}
	if n, err := db.Table("orders").Count(ctx); err != nil || n != 5 {
		t.Errorf("orders = %d, %v", n, err)
	}
	if _, err := tr.Aggregate(ctx, trend.Aggregate(0), "amount"); !errors.Is(err, trend.ErrInvalidAggregate) {
		t.Errorf("aggregate: %v", err)
	}
}

func TestARangeWithTooManyPeriodsIsRefusedBeforeTheQuery(t *testing.T) {
	ctx := seeded(t)
	_, err := trend.Table("orders").Between(ts("2000-01-01 00:00:00"), ts("2030-01-01 00:00:00")).PerMinute().Count(ctx)
	if !errors.Is(err, trend.ErrTooManyPeriods) {
		t.Errorf("err = %v", err)
	}
	_, err = trend.Table("orders").Between(ts("2024-01-01 00:00:00"), ts("2024-03-01 00:00:00")).PerDay().MaxPeriods(10).Count(ctx)
	if !errors.Is(err, trend.ErrTooManyPeriods) {
		t.Errorf("explicit limit: %v", err)
	}
}

func TestTheMaxPeriodsDefaultComesFromTheEnvironment(t *testing.T) {
	ctx := newApp(t, map[string]string{"TREND_MAX_PERIODS": "5"})
	_, err := trend.Table("orders").Between(ts("2024-01-01 00:00:00"), ts("2024-03-01 00:00:00")).PerDay().Count(ctx)
	if !errors.Is(err, trend.ErrTooManyPeriods) {
		t.Errorf("err = %v", err)
	}
	got, err := trend.Table("orders").Between(ts("2024-01-01 00:00:00"), ts("2024-01-03 00:00:00")).PerDay().Count(ctx)
	if err != nil || len(got) != 3 {
		t.Errorf("%v %v", got, err)
	}
}

func TestADatabaseErrorIsReported(t *testing.T) {
	ctx := seeded(t)
	start, end := year2024()
	_, err := trend.Table("no_such_table").Between(start, end).PerDay().Count(ctx)
	if err == nil {
		t.Fatal("expected an error")
	}
	_, err = trend.Table("orders").Between(start, end).PerDay().Sum(ctx, "no_such_column")
	if err == nil {
		t.Fatal("expected an error")
	}
}

func TestATrendRunsOnTheGivenConnection(t *testing.T) {
	ctx := seeded(t)
	start, end := year2024()
	got, err := trend.Table("orders").On(db.From(ctx)).Between(start, end).PerYear().Count(ctx)
	check(t, got, err, want("2024", 3.0))
}

func TestWorksWithoutThePackageInstalled(t *testing.T) {
	opts := options(nil)
	opts.Packages = nil
	ctx := laraveltest.New(t, opts, laraveltest.RefreshDatabase).Context()
	start, end := year2024()
	got, err := trend.Table("orders").Between(start, end).PerYear().Count(ctx)
	check(t, got, err, want("2024", 0.0))
}

func TestARunWithoutAnApplicationIsAnErrorNotAPanic(t *testing.T) {
	start, end := year2024()
	_, err := trend.Table("orders").Between(start, end).PerYear().Count(context.Background())
	if !errors.Is(err, trend.ErrUnsupportedDriver) {
		t.Errorf("err = %v", err)
	}
}

func TestTheServiceHoldsTheConfiguration(t *testing.T) {
	ctx := newApp(t, map[string]string{"TREND_DATE_COLUMN": "paid_at", "TREND_MAX_PERIODS": "7"})
	cfg := trend.From(ctx).Config
	if cfg.DateColumn != "paid_at" || cfg.MaxPeriods != 7 {
		t.Errorf("config = %+v", cfg)
	}
	ctx = newApp(t, nil, func(c *trend.Config) { c.DateColumn = "occurred_at" })
	if got := trend.From(ctx).Config.DateColumn; got != "occurred_at" {
		t.Errorf("configure function ignored: %q", got)
	}
	if def := trend.DefaultConfig(); def.DateColumn != "created_at" || def.MaxPeriods != 1_000_000 {
		t.Errorf("defaults = %+v", def)
	}
}

func TestInvalidConfigurationStopsTheApplication(t *testing.T) {
	for name, env := range map[string]map[string]string{
		"column":   {"TREND_DATE_COLUMN": "created_at; drop"},
		"zero":     {"TREND_MAX_PERIODS": "0"},
		"number":   {"TREND_MAX_PERIODS": "many"},
		"negative": {"TREND_MAX_PERIODS": "-3"},
	} {
		if app, err := laravel.New(options(env)); err == nil {
			t.Errorf("%s: the application started", name)
			_ = app
		}
	}
	if _, err := laravel.New(options(nil, func(c *trend.Config) { c.MaxPeriods = 0 })); err == nil {
		t.Error("configure function: the application started")
	}
}

func TestSeriesSplitsLabelsAndData(t *testing.T) {
	l, d := trend.Series([]trend.Value{{Date: "2024-01", Aggregate: 3}, {Date: "2024-02"}})
	if !reflect.DeepEqual(l, []string{"2024-01", "2024-02"}) || !reflect.DeepEqual(d, []float64{3, 0}) {
		t.Errorf("%v %v", l, d)
	}
}
