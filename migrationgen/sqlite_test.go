package migrationgen_test

import (
	"context"
	"reflect"
	"testing"

	m "github.com/ozkanozcan/ozsuite-go/migrationgen"
)

const postsSQL = `CREATE TABLE "posts" ("id" integer primary key autoincrement not null, ` +
	`"status" varchar check ("status" in ('draft', 'it''s')) not null default 'draft', ` +
	`"title" varchar(100) collate nocase not null, ` +
	`"total" numeric generated always as (price * 2) stored, "price" numeric not null default '9.50', ` +
	`CONSTRAINT "kind_check" CHECK (kind IN ('a', 'b')), "kind" varchar)`

func TestSplitsCreateTable(t *testing.T) {
	definitions := m.ColumnDefinitions(postsSQL)
	if !definitions.Columns["id"].Autoincrement || definitions.Columns["status"].Autoincrement {
		t.Errorf("autoincrement: %+v", definitions.Columns)
	}
	if !reflect.DeepEqual(definitions.Enums["status"], []string{"draft", "it's"}) {
		t.Errorf("status values %v", definitions.Enums["status"])
	}
	if !reflect.DeepEqual(definitions.Enums["kind"], []string{"a", "b"}) {
		t.Errorf("kind values %v", definitions.Enums["kind"])
	}
	if got := definitions.Columns["title"].Collation; got != "nocase" {
		t.Errorf("collation %q", got)
	}
	if got := definitions.Columns["total"].Generated; got != "price * 2" {
		t.Errorf("generated %q", got)
	}
	if got := definitions.Columns["price"].Generated; got != "" {
		t.Errorf("price is generated: %q", got)
	}
}

func TestMalformedCreateTableYieldsNothing(t *testing.T) {
	for _, sql := range []string{"", "create table x", "create table x )("} {
		if definitions := m.ColumnDefinitions(sql); len(definitions.Columns) != 0 {
			t.Errorf("%q: %+v", sql, definitions)
		}
	}
}

func sqliteColumn(name, typ, notnull string, def any, pk, hidden string) m.Row {
	return m.NewRow("name", name, "type", typ, "notnull", notnull, "dflt_value", def, "pk", pk, "hidden", hidden)
}

func TestBuildsASQLiteTableFromRows(t *testing.T) {
	columns := []m.Row{
		sqliteColumn("id", "integer", "1", nil, "1", "0"),
		sqliteColumn("status", "varchar", "1", "'draft'", "0", "0"),
		sqliteColumn("total", "numeric", "0", nil, "0", "3"),
		sqliteColumn("price", "numeric", "1", "'9.50'", "0", "0"),
	}
	indexes := []m.Row{
		m.NewRow("name", "sqlite_autoindex_posts_1", "is_unique", "1", "origin", "u", "partial", "0", "columns", "status"),
		m.NewRow("name", "posts_lower_title", "is_unique", "0", "origin", "c", "partial", "0", "columns", "",
			"sql", "CREATE INDEX posts_lower_title ON posts (lower(title))"),
		m.NewRow("name", "posts_new_index", "is_unique", "0", "origin", "c", "partial", "1", "columns", "price"),
	}
	keys := []m.Row{m.NewRow("id", "0", "seq", "0", "foreign_table", "users", "column_name", "user_id",
		"foreign_column", "id", "on_update", "NO ACTION", "on_delete", "CASCADE")}

	table, err := m.SQLiteTable("posts", postsSQL, columns, indexes, keys)
	if err != nil {
		t.Fatal(err)
	}
	if id := table.Column("id"); !id.AutoIncrement {
		t.Error("id is not auto increment")
	}
	status := table.Column("status")
	if !reflect.DeepEqual(status.Type, m.Enum("draft", "it's")) || !reflect.DeepEqual(status.Default, m.TextDefault("draft")) {
		t.Errorf("status %+v", status)
	}
	if total := table.Column("total"); total.Generated == nil || !total.Generated.Stored || total.Generated.Expression != "price * 2" {
		t.Errorf("total %+v", total.Generated)
	}
	if price := table.Column("price"); !reflect.DeepEqual(price.Default, m.FloatDefault("9.50")) {
		t.Errorf("price default %+v", price.Default)
	}
	if pk := table.PrimaryKey(); pk == nil || !reflect.DeepEqual(pk.Columns, []string{"id"}) {
		t.Errorf("primary key %+v", pk)
	}
	unique := false
	for _, index := range table.Indexes {
		if index.Kind == m.IndexUnique && index.Name == "" {
			unique = true
		}
	}
	if !unique {
		t.Errorf("no unnamed unique index: %+v", table.Indexes)
	}
	if want := []string{"CREATE INDEX posts_lower_title ON posts (lower(title))"}; !reflect.DeepEqual(table.RawStatements, want) {
		t.Errorf("raw statements %v", table.RawStatements)
	}
	if !hasNote(table.Notes, "posts_new_index") {
		t.Errorf("notes %q", table.Notes)
	}
	if len(table.ForeignKeys) != 1 || table.ForeignKeys[0].OnDelete != m.Cascade {
		t.Errorf("foreign keys %+v", table.ForeignKeys)
	}
}

func TestSQLiteDefaults(t *testing.T) {
	cases := map[string]*m.DefaultValue{
		"'it''s'":             m.TextDefault("it's"),
		"0":                   m.IntegerDefault("0"),
		"-1.5":                m.FloatDefault("-1.5"),
		"CURRENT_TIMESTAMP":   m.ExpressionDefault("CURRENT_TIMESTAMP"),
		"(CURRENT_TIMESTAMP)": m.ExpressionDefault("CURRENT_TIMESTAMP"),
		"NULL":                nil,
		"true":                m.BoolDefault(true),
		"(lower('ABC'))":      m.ExpressionDefault("lower('ABC')"),
		"('x')":               m.TextDefault("x"),
	}
	for raw, want := range cases {
		table, err := m.SQLiteTable("t", "create table t (a text)",
			[]m.Row{sqliteColumn("a", "text", "0", raw, "0", "0")}, nil, nil)
		if err != nil {
			t.Fatal(err)
		}
		if got := table.Columns[0].Default; !reflect.DeepEqual(got, want) {
			t.Errorf("%s: got %+v want %+v", raw, got, want)
		}
	}
}

func TestACurrentTimeDefaultStaysAnExpressionOnAColumnThatIsNotTemporal(t *testing.T) {
	for typ, want := range map[string]*m.DefaultValue{
		"datetime": m.CurrentTimestampDefault(),
		"date":     m.CurrentTimestampDefault(),
		"varchar":  m.ExpressionDefault("CURRENT_TIMESTAMP"),
	} {
		table, err := m.SQLiteTable("t", "create table t (a text)",
			[]m.Row{sqliteColumn("a", typ, "0", "CURRENT_TIMESTAMP", "0", "0")}, nil, nil)
		if err != nil {
			t.Fatal(err)
		}
		if got := table.Columns[0].Default; !reflect.DeepEqual(got, want) {
			t.Errorf("%s: got %+v want %+v", typ, got, want)
		}
	}
}

func TestSQLiteVirtualTablesAndTheirShadowTablesBecomeRawSQL(t *testing.T) {
	db := newCatalog(m.SQLite)
	db.answer(m.SQLiteTablesQuery, nil, rows([]string{"name", "sql"},
		cells("docs", "CREATE VIRTUAL TABLE docs USING fts5(body)"),
		cells("docs_content", "CREATE TABLE 'docs_content'(id INTEGER PRIMARY KEY, c0)"),
		cells("docs_data", "CREATE TABLE 'docs_data'(id INTEGER PRIMARY KEY, block BLOB)"),
		cells("migrations", "CREATE TABLE migrations (id integer)"),
		cells("notes", "CREATE TABLE notes (id integer)"),
	))
	db.answer(m.SQLiteColumnsQuery, []string{"notes"}, []m.Row{sqliteColumn("id", "integer", "0", nil, "0", "0")})
	schema, err := m.Introspect(context.Background(), db, m.DefaultIntrospectOptions())
	if err != nil {
		t.Fatal(err)
	}
	if len(schema.Tables) != 2 || schema.Tables[0].Name != "docs" || schema.Tables[1].Name != "notes" {
		t.Fatalf("tables %+v", schema.Tables)
	}
	if schema.Tables[0].RawStatements[0] != "CREATE VIRTUAL TABLE docs USING fts5(body)" || len(schema.Tables[0].Columns) != 0 {
		t.Errorf("virtual table %+v", schema.Tables[0])
	}
}
