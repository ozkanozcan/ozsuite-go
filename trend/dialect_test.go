package trend

import (
	"errors"
	"testing"
)

func expr(t *testing.T, d Dialect, i Interval) string {
	t.Helper()
	q, err := d.Quote("created_at")
	if err != nil {
		t.Fatal(err)
	}
	s, err := d.Expression(q, i)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func TestSQLiteExpressionsMatchThePHPAdapter(t *testing.T) {
	want := map[Interval]string{
		Minute: `strftime('%Y-%m-%d %H:%M:00', "created_at")`,
		Hour:   `strftime('%Y-%m-%d %H:00', "created_at")`,
		Day:    `strftime('%Y-%m-%d', "created_at")`,
		Week:   `strftime('%Y-%W', "created_at")`,
		Month:  `strftime('%Y-%m', "created_at")`,
		Year:   `strftime('%Y', "created_at")`,
	}
	for i, w := range want {
		if got := expr(t, SQLite, i); got != w {
			t.Errorf("%s: %s", i, got)
		}
	}
}

func TestMySQLExpressionsMatchThePHPAdapter(t *testing.T) {
	want := map[Interval]string{
		Minute: "date_format(`created_at`, '%Y-%m-%d %H:%i:00')",
		Hour:   "date_format(`created_at`, '%Y-%m-%d %H:00')",
		Day:    "date_format(`created_at`, '%Y-%m-%d')",
		Week:   "date_format(`created_at`, '%Y-%u')",
		Month:  "date_format(`created_at`, '%Y-%m')",
		Year:   "date_format(`created_at`, '%Y')",
	}
	for i, w := range want {
		if got := expr(t, MySQL, i); got != w {
			t.Errorf("%s: %s", i, got)
		}
	}
}

func TestPostgresExpressionsMatchThePHPAdapterExceptForTheHour(t *testing.T) {
	want := map[Interval]string{
		Minute: `to_char("created_at", 'YYYY-MM-DD HH24:MI:00')`,
		Hour:   `to_char("created_at", 'YYYY-MM-DD HH24:00')`, // PHP: HH24:00:00
		Day:    `to_char("created_at", 'YYYY-MM-DD')`,
		Week:   `to_char("created_at", 'IYYY-IW')`,
		Month:  `to_char("created_at", 'YYYY-MM')`,
		Year:   `to_char("created_at", 'YYYY')`,
	}
	for i, w := range want {
		if got := expr(t, Postgres, i); got != w {
			t.Errorf("%s: %s", i, got)
		}
	}
}

func TestColumnsAreValidatedAndQuotedPerDialect(t *testing.T) {
	if q, _ := SQLite.Quote("orders.paid_at"); q != `"orders"."paid_at"` {
		t.Errorf("got %s", q)
	}
	if q, _ := MySQL.Quote("orders.paid_at"); q != "`orders`.`paid_at`" {
		t.Errorf("got %s", q)
	}
	for _, bad := range []string{"", "a b", "1a", "a;drop", "a.b.c.d", "a..b", `a"b`, "a-b", "é", "a.", ".a", "*"} {
		if IsIdentifierPath(bad) {
			t.Errorf("%q accepted", bad)
		}
		if _, err := Postgres.Quote(bad); !errors.Is(err, ErrInvalidColumn) {
			t.Errorf("%q: %v", bad, err)
		}
	}
	for _, good := range []string{"a", "_a", "created_at", "t.c", "db.t.c", "A1_b"} {
		if !IsIdentifierPath(good) {
			t.Errorf("%q refused", good)
		}
	}
}

func TestDialectNamesAreTheLaravelDriverNames(t *testing.T) {
	for name, want := range map[string]Dialect{
		"sqlite": SQLite, "mysql": MySQL, "mariadb": MySQL, "pgsql": Postgres, "postgres": Postgres, "PostgreSQL": Postgres,
	} {
		got, err := ParseDialect(name)
		if err != nil || got != want {
			t.Errorf("%s: %v %v", name, got, err)
		}
	}
	if SQLite.String() != "sqlite" || MySQL.String() != "mysql" || Postgres.String() != "pgsql" {
		t.Error("names")
	}
	if _, err := ParseDialect("oracle"); !errors.Is(err, ErrUnsupportedDriver) {
		t.Errorf("err = %v", err)
	}
	if Dialect(0).FormatString(Day) != "" || SQLite.FormatString(0) != "" {
		t.Error("invalid input must give an empty format")
	}
	if _, err := Dialect(0).Expression("x", Day); err == nil {
		t.Error("expected an error")
	}
}
