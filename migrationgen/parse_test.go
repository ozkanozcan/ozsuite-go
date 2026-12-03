package migrationgen_test

import (
	"errors"
	"reflect"
	"testing"
	"time"

	m "github.com/ozkanozcan/ozsuite-go/migrationgen"
)

func TestRowsReadTextFlagsAndNulls(t *testing.T) {
	row := m.NewRow("Name", "id", "nullable", "t", "comment", nil, "count", 7)
	if got, ok := row.Get("name"); !ok || got != "id" {
		t.Errorf("name %q %v", got, ok)
	}
	if !row.Flag("NULLABLE") || row.Flag("comment") || row.Flag("missing") {
		t.Error("flags")
	}
	if _, ok := row.Get("comment"); ok {
		t.Error("NULL is a value")
	}
	if _, err := row.Text("comment"); !errors.Is(err, m.ErrMissingColumn) {
		t.Errorf("error %v", err)
	}
	if row.Str("count") != "7" || row.NonEmpty("missing") != "" {
		t.Errorf("count %q", row.Str("count"))
	}
}

func TestIntrospectOptionsSelectTables(t *testing.T) {
	options := m.DefaultIntrospectOptions()
	if !options.Selects("users") || options.Selects("migrations") {
		t.Error("defaults")
	}
	options.Ignore = []string{"logs"}
	options.Tables = []string{"users", "logs"}
	if !options.Selects("users") || options.Selects("logs") || options.Selects("posts") {
		t.Error("filters")
	}
	options = m.IntrospectOptions{MigrationsTable: "schema_history"}
	if options.Selects("schema_history") || !options.Selects("migrations") {
		t.Error("a custom migrations table")
	}
}

func TestRebindNumbersPostgresPlaceholdersOnly(t *testing.T) {
	query := "select 1 where a = ? and b = '?' and c = ?"
	if got := m.Rebind(m.Postgres, query); got != "select 1 where a = $1 and b = '?' and c = $2" {
		t.Errorf("postgres: %s", got)
	}
	for _, driver := range []m.Driver{m.SQLite, m.MySQL, m.MariaDB} {
		if got := m.Rebind(driver, query); got != query {
			t.Errorf("%v: %s", driver, got)
		}
	}
}

func TestDriversQuoteIdentifiers(t *testing.T) {
	if got := m.MySQL.Quote("a`b"); got != "`a``b`" {
		t.Error(got)
	}
	if got := m.Postgres.QuoteQualified(`analytics.ev"ents`); got != `"analytics"."ev""ents"` {
		t.Error(got)
	}
	if m.MariaDB.String() != "mariadb" || m.Postgres.String() != "pgsql" || !m.MariaDB.IsMySQL() || m.SQLite.SupportsUnsigned() {
		t.Error("driver properties")
	}
}

func TestReferentialActions(t *testing.T) {
	cases := map[string]m.ReferentialAction{
		"CASCADE": m.Cascade, "c": m.Cascade, "RESTRICT": m.Restrict, "r": m.Restrict,
		"SET NULL": m.SetNull, "n": m.SetNull, "set default": m.SetDefault, "d": m.SetDefault,
		"NO ACTION": m.NoAction, "a": m.NoAction, "": m.NoAction,
	}
	for text, want := range cases {
		if got, ok := m.ParseReferentialAction(text); !ok || got != want {
			t.Errorf("%q: %v %v", text, got, ok)
		}
	}
	if _, ok := m.ParseReferentialAction("explode"); ok {
		t.Error("explode is an action")
	}
	if m.SetNull.SQL() != "SET NULL" || m.NoAction.SQL() != "NO ACTION" {
		t.Error("SQL")
	}
}

func TestConventionalNames(t *testing.T) {
	if got := m.ConventionalName("Analytics.Events", []string{"account-id", "at"}, "index"); got != "analytics_events_account_id_at_index" {
		t.Error(got)
	}
}

func TestParsesDates(t *testing.T) {
	want := time.Date(2026, 12, 2, 10, 30, 0, 0, time.UTC)
	for _, text := range []string{"2026-12-02 10:30:00", "2026-12-02T10:30:00", "2026-12-02T12:30:00+02:00", "2026-12-02T10:30:00Z", " 2026-12-02 10:30 "} {
		got, err := m.ParseDate(text)
		if err != nil || !got.Equal(want) || got.Location() != time.UTC {
			t.Errorf("%q: %v %v", text, got, err)
		}
	}
	if got, err := m.ParseDate("2026-12-02"); err != nil || !got.Equal(time.Date(2026, 12, 2, 0, 0, 0, 0, time.UTC)) {
		t.Errorf("a date: %v %v", got, err)
	}
	if _, err := m.ParseDate("next tuesday"); !errors.Is(err, m.ErrInvalidDate) {
		t.Errorf("error %v", err)
	}
}

func TestMySQLDefaults(t *testing.T) {
	type tc struct {
		raw, extra string
		mariadb    bool
		want       *m.DefaultValue
	}
	cases := []tc{
		{"NULL", "", true, nil},
		{"'it''s'", "", true, m.TextDefault("it's")},
		{`'line\nbreak'`, "", true, m.TextDefault("line\nbreak")},
		{"current_timestamp()", "", true, m.CurrentTimestampDefault()},
		{"5", "", true, m.IntegerDefault("5")},
		{"lower('X')", "", true, m.ExpressionDefault("lower('X')")},
		{"new", "", false, m.TextDefault("new")},
		{"CURRENT_TIMESTAMP(3)", "DEFAULT_GENERATED", false, m.CurrentTimestampDefault()},
		{`lower(_utf8mb4\'ABC\')`, "DEFAULT_GENERATED", false, m.ExpressionDefault("lower(_utf8mb4'ABC')")},
	}
	for _, c := range cases {
		if got := m.ParseMySQLDefault(c.raw, c.extra, c.mariadb); !reflect.DeepEqual(got, c.want) {
			t.Errorf("%s (mariadb %v): got %+v want %+v", c.raw, c.mariadb, got, c.want)
		}
	}
}

func mysqlColumnRow(name, typ, nullable string, def any, extra string) m.Row {
	return m.NewRow("name", name, "column_type", typ, "is_nullable", nullable, "column_default", def, "extra", extra,
		"comment", "", "collation", nil, "charset", nil, "generation_expression", "")
}

func TestMariaDBReadsJSONFromCheckConstraints(t *testing.T) {
	table, err := m.MySQLTable(m.NewRow("name", "users"), true,
		[]m.Row{mysqlColumnRow("settings", "longtext", "YES", "NULL", ""), mysqlColumnRow("bio", "longtext", "YES", "NULL", "")},
		nil, nil, []m.Row{m.NewRow("name", "settings", "clause", "json_valid(`settings`)")})
	if err != nil {
		t.Fatal(err)
	}
	settings := table.Column("settings")
	if settings.Type.Kind != m.KindJSON || settings.Default != nil {
		t.Errorf("settings %+v", settings)
	}
	if bio := table.Column("bio"); bio.Type.Kind != m.KindText || bio.Type.Size != m.SizeLong {
		t.Errorf("bio %+v", bio.Type)
	}
}

func TestMySQLReadsGeneratedColumns(t *testing.T) {
	row := mysqlColumnRow("full_name", "varchar(255)", "YES", nil, "VIRTUAL GENERATED")
	row["generation_expression"] = ptr("concat(`first`,_utf8mb4\\' \\',`last`)")
	column, err := m.MySQLColumn(row, false)
	if err != nil {
		t.Fatal(err)
	}
	want := &m.Generated{Expression: "concat(`first`,_utf8mb4' ',`last`)"}
	if !reflect.DeepEqual(column.Generated, want) {
		t.Errorf("generated %+v", column.Generated)
	}
}

func ptr(s string) *string { return &s }

func TestMySQLViewsAndProceduresAreCleaned(t *testing.T) {
	view := m.MySQLView("active", "select `shop`.`users`.`id` AS `id` from `shop`.`users`", "shop")
	if view.Definition != "CREATE VIEW `active` AS select `users`.`id` AS `id` from `users`" {
		t.Error(view.Definition)
	}
	got := m.WithoutDefiner("CREATE DEFINER=`root`@`%` PROCEDURE `touch`()\nBEGIN SELECT 1; END")
	if got != "CREATE PROCEDURE `touch`()\nBEGIN SELECT 1; END" {
		t.Error(got)
	}
	if got := m.WithoutDefiner("CREATE PROCEDURE `x`() SELECT 1"); got != "CREATE PROCEDURE `x`() SELECT 1" {
		t.Error(got)
	}
}

func TestPostgresDefaults(t *testing.T) {
	cases := map[string]*m.DefaultValue{
		"'it''s'::text":                m.TextDefault("it's"),
		"(-1)":                         m.IntegerDefault("-1"),
		"0.5::numeric":                 m.FloatDefault("0.5"),
		"true":                         m.BoolDefault(true),
		"NULL::character varying":      nil,
		"nextval('s'::regclass)":       nil,
		"CURRENT_TIMESTAMP":            m.CurrentTimestampDefault(),
		"timezone('UTC'::text, now())": m.ExpressionDefault("timezone('UTC'::text, now())"),
		"gen_random_uuid()":            m.ExpressionDefault("gen_random_uuid()"),
		"'{}'::jsonb":                  m.TextDefault("{}"),
		"'a'::character varying(10)":   m.ExpressionDefault("'a'::character varying(10)"),
		"now()":                        m.CurrentTimestampDefault(),
		"'2020-01-01'::date":           m.TextDefault("2020-01-01"),
	}
	for raw, want := range cases {
		if got := m.ParsePostgresDefault(raw); !reflect.DeepEqual(got, want) {
			t.Errorf("%s: got %+v want %+v", raw, got, want)
		}
	}
}

func TestPostgresEnumValues(t *testing.T) {
	got := m.PostgresEnumValues("kind", "CHECK ((kind = ANY (ARRAY['a'::text, 'b'::text])))")
	if !reflect.DeepEqual(got, []string{"a", "b"}) {
		t.Errorf("values %v", got)
	}
	if got := m.PostgresEnumValues("kind", `CHECK ("kind" IN ('x', 'y'))`); !reflect.DeepEqual(got, []string{"x", "y"}) {
		t.Errorf("values %v", got)
	}
	if got := m.PostgresEnumValues("other", "CHECK ((kind = ANY (ARRAY['a'::text])))"); got != nil {
		t.Errorf("another column's values %v", got)
	}
	if got := m.PostgresEnumValues("n", "CHECK ((n > 0))"); got != nil {
		t.Errorf("a range check %v", got)
	}
}

func TestPostgresViewsAndSchemas(t *testing.T) {
	if got := m.PostgresView("active_users", " SELECT users.id\n   FROM users;").Definition; got != "CREATE VIEW \"active_users\" AS SELECT users.id\n   FROM users" {
		t.Error(got)
	}
	if got := m.PostgresView("analytics.v", "select 1").Definition; got != `CREATE VIEW "analytics"."v" AS select 1` {
		t.Error(got)
	}
}

func TestPostgresIdentityColumnsAreAutoIncrement(t *testing.T) {
	row := m.NewRow("name", "id", "type_name", "bigint", "typtype", "b", "nullable", "false", "default_value", nil,
		"generation", nil, "generated_kind", "", "identity", "d", "comment", nil, "collation", nil)
	column, err := m.PostgresColumn(row)
	if err != nil || !column.AutoIncrement {
		t.Errorf("%+v %v", column, err)
	}
}

func TestPostgresSpatialIndexesAndNotes(t *testing.T) {
	columns := []m.Row{
		m.NewRow("name", "area", "type_name", "geometry", "typtype", "b", "nullable", "false", "default_value", nil,
			"generation", nil, "generated_kind", "", "identity", "", "comment", nil, "collation", nil),
	}
	indexes := []m.Row{
		m.NewRow("name", "areas_area_spatialindex", "columns", "area", "is_unique", "false", "is_primary", "false",
			"method", "gist", "has_expressions", "false", "is_partial", "false", "definition", nil),
	}
	table, err := m.PostgresTable("areas", columns, indexes, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	if index := table.Indexes[0]; index.Kind != m.IndexSpatial || index.Algorithm != "" {
		t.Errorf("index %+v", index)
	}
}
