package trend_test

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"io"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/ozkanozcan/ozsuite-go/trend"
)

// fake is a database/sql driver that records the query and returns canned rows.
type fake struct {
	mu    sync.Mutex
	query string
	args  []driver.NamedValue
	rows  [][]driver.Value
	err   error
}

func (f *fake) Open(string) (driver.Conn, error) { return f, nil }
func (f *fake) Prepare(string) (driver.Stmt, error) {
	return nil, errors.New("not supported")
}
func (f *fake) Close() error              { return nil }
func (f *fake) Begin() (driver.Tx, error) { return nil, errors.New("not supported") }
func (f *fake) QueryContext(_ context.Context, q string, a []driver.NamedValue) (driver.Rows, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.query, f.args = q, a
	if f.err != nil {
		return nil, f.err
	}
	return &fakeRows{rows: f.rows}, nil
}

type fakeRows struct {
	rows [][]driver.Value
	n    int
}

func (r *fakeRows) Columns() []string { return []string{"date", "aggregate"} }
func (r *fakeRows) Close() error      { return nil }
func (r *fakeRows) Next(dest []driver.Value) error {
	if r.n >= len(r.rows) {
		return io.EOF
	}
	copy(dest, r.rows[r.n])
	r.n++
	return nil
}

func open(t *testing.T, f *fake) *sql.DB {
	t.Helper()
	db := sql.OpenDB(connector{f})
	t.Cleanup(func() { db.Close() })
	return db
}

type connector struct{ f *fake }

func (c connector) Connect(context.Context) (driver.Conn, error) { return c.f, nil }
func (c connector) Driver() driver.Driver                        { return c.f }

func day(y int, m time.Month, d int) time.Time { return time.Date(y, m, d, 0, 0, 0, 0, time.UTC) }

func TestStatementPerDialect(t *testing.T) {
	start, end := day(2024, 1, 1), time.Date(2024, 12, 31, 23, 59, 59, 0, time.UTC)
	for _, c := range []struct {
		d    trend.Dialect
		sql  string
		args []any
	}{
		{trend.SQLite,
			`select strftime('%Y-%m', "created_at") as "date", count(*) as "aggregate" from "orders" where "created_at" between ? and ? group by strftime('%Y-%m', "created_at") order by strftime('%Y-%m', "created_at")`,
			[]any{"2024-01-01 00:00:00", "2024-12-31 23:59:59"}},
		{trend.MySQL,
			"select date_format(`created_at`, '%Y-%m') as `date`, count(*) as `aggregate` from `orders` where `created_at` between ? and ? group by date_format(`created_at`, '%Y-%m') order by date_format(`created_at`, '%Y-%m')",
			[]any{start, end}},
		{trend.Postgres,
			`select to_char("created_at", 'YYYY-MM') as "date", count(*) as "aggregate" from "orders" where "created_at" between $1 and $2 group by to_char("created_at", 'YYYY-MM') order by to_char("created_at", 'YYYY-MM')`,
			[]any{start, end}},
	} {
		sqlText, args, err := trend.New(c.d, "orders").Between(start, end).PerMonth().Statement(trend.Count, "*")
		if err != nil {
			t.Fatal(err)
		}
		if sqlText != c.sql {
			t.Errorf("%s sql:\n got %s\nwant %s", c.d, sqlText, c.sql)
		}
		if !reflect.DeepEqual(args, c.args) {
			t.Errorf("%s args: %v", c.d, args)
		}
	}
}

func TestStatementWhereAndColumns(t *testing.T) {
	tr := trend.New(trend.Postgres, "shop.orders").
		Between(day(2024, 1, 1), day(2024, 1, 31)).
		PerDay().
		DateColumn("orders.paid_at").
		DateAlias("d").
		Where("status = ? and total > ?", "paid", 10)
	s, args, err := tr.Statement(trend.Sum, "orders.total")
	if err != nil {
		t.Fatal(err)
	}
	want := `select to_char("orders"."paid_at", 'YYYY-MM-DD') as "d", sum("orders"."total") as "aggregate" from "shop"."orders" where "orders"."paid_at" between $1 and $2 and (status = $3 and total > $4) group by to_char("orders"."paid_at", 'YYYY-MM-DD') order by to_char("orders"."paid_at", 'YYYY-MM-DD')`
	if s != want {
		t.Errorf("got %s", s)
	}
	if len(args) != 4 || args[2] != "paid" || args[3] != 10 {
		t.Errorf("args = %v", args)
	}
}

func TestStatementRefusesBadInput(t *testing.T) {
	base := trend.New(trend.SQLite, "orders").Between(day(2024, 1, 1), day(2024, 1, 2)).PerDay()
	for name, c := range map[string]struct {
		t    trend.Trend
		agg  trend.Aggregate
		col  string
		want error
	}{
		"no interval":         {trend.New(trend.SQLite, "o").Between(day(2024, 1, 1), day(2024, 1, 2)), trend.Count, "*", trend.ErrMissingInterval},
		"no range":            {trend.New(trend.SQLite, "o").PerDay(), trend.Count, "*", trend.ErrMissingRange},
		"column injection":    {base, trend.Sum, "total); drop table orders; --", trend.ErrInvalidColumn},
		"star only for count": {base, trend.Sum, "*", trend.ErrInvalidColumn},
		"date column":         {base.DateColumn("a b"), trend.Count, "*", trend.ErrInvalidColumn},
		"alias":               {base.DateAlias("d.x"), trend.Count, "*", trend.ErrInvalidColumn},
		"table":               {trend.New(trend.SQLite, "o;x").Between(day(2024, 1, 1), day(2024, 1, 2)).PerDay(), trend.Count, "*", trend.ErrInvalidColumn},
		"dialect":             {trend.New(0, "o").Between(day(2024, 1, 1), day(2024, 1, 2)).PerDay(), trend.Count, "*", trend.ErrUnsupportedDriver},
		"aggregate":           {base, trend.Aggregate(0), "*", trend.ErrInvalidAggregate},
		"too many periods":    {trend.New(trend.SQLite, "o").Between(day(2000, 1, 1), day(2030, 1, 1)).PerMinute(), trend.Count, "*", trend.ErrTooManyPeriods},
		"small limit":         {base.Between(day(2024, 1, 1), day(2024, 3, 1)).MaxPeriods(3), trend.Count, "*", trend.ErrTooManyPeriods},
	} {
		if _, _, err := c.t.Statement(c.agg, c.col); !errors.Is(err, c.want) {
			t.Errorf("%s: err = %v, want %v", name, err, c.want)
		}
	}
}

func TestTrendIsAValue(t *testing.T) {
	a := trend.New(trend.SQLite, "orders").Between(day(2024, 1, 1), day(2024, 1, 2))
	_ = a.PerMonth()
	if _, _, err := a.Statement(trend.Count, "*"); !errors.Is(err, trend.ErrMissingInterval) {
		t.Errorf("a was changed: %v", err)
	}
}

func TestCountFillsGapsAndKeepsRows(t *testing.T) {
	f := &fake{rows: [][]driver.Value{{"2024-02", int64(7)}, {"2024-04", []byte("2")}}}
	got, err := trend.New(trend.SQLite, "orders").
		Between(day(2024, 1, 1), day(2024, 4, 30)).PerMonth().
		Count(context.Background(), open(t, f))
	if err != nil {
		t.Fatal(err)
	}
	want := []trend.Value{{Date: "2024-01"}, {Date: "2024-02", Aggregate: 7}, {Date: "2024-03"}, {Date: "2024-04", Aggregate: 2}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %v", got)
	}
}

func TestAggregatesUseTheirFunction(t *testing.T) {
	ctx := context.Background()
	tr := trend.New(trend.SQLite, "orders").Between(day(2024, 1, 1), day(2024, 1, 1)).PerDay()
	for fn, run := range map[string]func(q trend.Querier) ([]trend.Value, error){
		"sum":   func(q trend.Querier) ([]trend.Value, error) { return tr.Sum(ctx, q, "amount") },
		"avg":   func(q trend.Querier) ([]trend.Value, error) { return tr.Average(ctx, q, "amount") },
		"min":   func(q trend.Querier) ([]trend.Value, error) { return tr.Min(ctx, q, "amount") },
		"max":   func(q trend.Querier) ([]trend.Value, error) { return tr.Max(ctx, q, "amount") },
		"count": func(q trend.Querier) ([]trend.Value, error) { return tr.CountColumn(ctx, q, "amount") },
	} {
		f := &fake{rows: [][]driver.Value{{"2024-01-01", 2.5}}}
		got, err := run(open(t, f))
		if err != nil {
			t.Fatal(err)
		}
		if got[0].Aggregate != 2.5 {
			t.Errorf("%s: %v", fn, got)
		}
		if want := fn + `("amount") as "aggregate"`; !strings.Contains(f.query, want) {
			t.Errorf("%s: %s", fn, f.query)
		}
	}
}

func TestNullAggregateIsZero(t *testing.T) {
	f := &fake{rows: [][]driver.Value{{"2024-01-01", nil}}}
	got, err := trend.New(trend.SQLite, "o").Between(day(2024, 1, 1), day(2024, 1, 1)).PerDay().
		Min(context.Background(), open(t, f), "x")
	if err != nil || len(got) != 1 || got[0].Aggregate != 0 {
		t.Errorf("got %v %v", got, err)
	}
}

func TestDatabaseErrorsAreWrapped(t *testing.T) {
	boom := errors.New("boom")
	f := &fake{err: boom}
	_, err := trend.New(trend.SQLite, "o").Between(day(2024, 1, 1), day(2024, 1, 1)).PerDay().
		Count(context.Background(), open(t, f))
	if !errors.Is(err, boom) {
		t.Errorf("err = %v", err)
	}
}

func TestNothingRunsWhenTheStatementIsInvalid(t *testing.T) {
	f := &fake{}
	_, err := trend.New(trend.SQLite, "o").PerDay().Count(context.Background(), open(t, f))
	if !errors.Is(err, trend.ErrMissingRange) || f.query != "" {
		t.Errorf("err = %v, query = %q", err, f.query)
	}
}

func TestAnUnreadableAggregateIsAnError(t *testing.T) {
	f := &fake{rows: [][]driver.Value{{"2024-01-01", "abc"}}}
	_, err := trend.New(trend.SQLite, "o").Between(day(2024, 1, 1), day(2024, 1, 1)).PerDay().
		Count(context.Background(), open(t, f))
	if err == nil {
		t.Error("expected an error")
	}
}

func TestParseAggregate(t *testing.T) {
	for in, want := range map[string]trend.Aggregate{"count": trend.Count, "SUM": trend.Sum, "avg": trend.Average, "average": trend.Average, "min": trend.Min, "max": trend.Max} {
		got, err := trend.ParseAggregate(in)
		if err != nil || got != want {
			t.Errorf("%s: %v %v", in, got, err)
		}
	}
	if _, err := trend.ParseAggregate("median"); !errors.Is(err, trend.ErrInvalidAggregate) {
		t.Errorf("err = %v", err)
	}
}

func TestBoundsAreReadInUTC(t *testing.T) {
	zone := time.FixedZone("x", 3*3600)
	start := time.Date(2024, 1, 1, 2, 0, 0, 0, zone) // 2023-12-31 23:00 UTC
	_, args, err := trend.New(trend.SQLite, "o").Between(start, start.Add(time.Hour)).PerDay().Statement(trend.Count, "*")
	if err != nil {
		t.Fatal(err)
	}
	if args[0] != "2023-12-31 23:00:00" || args[1] != "2024-01-01 00:00:00" {
		t.Errorf("args = %v", args)
	}
}
