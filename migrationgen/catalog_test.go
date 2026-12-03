package migrationgen_test

import (
	"context"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
	"time"

	m "github.com/ozkanozcan/ozsuite-go/migrationgen"
)

// catalog is a Database that answers each query with fixed rows, keyed by the
// SQL and its bindings, in the form each server's catalog returns them (the
// queries cast every value to text).
type catalog struct {
	driver  m.Driver
	answers map[string][]m.Row
}

func newCatalog(driver m.Driver) *catalog {
	return &catalog{driver: driver, answers: map[string][]m.Row{}}
}

func key(sql string, bindings []string) string {
	return sql + "\x00" + strings.Join(bindings, "\x00")
}

func (c *catalog) answer(sql string, bindings []string, rows []m.Row) {
	c.answers[key(sql, bindings)] = rows
}

func (c *catalog) Driver() m.Driver { return c.driver }

func (c *catalog) Select(_ context.Context, sql string, bindings ...string) ([]m.Row, error) {
	return c.answers[key(sql, bindings)], nil
}

// rows builds rows from a header and string cells, where ~ is NULL.
func rows(header []string, cells ...[]string) []m.Row {
	out := make([]m.Row, 0, len(cells))
	for _, row := range cells {
		pairs := make([]any, 0, len(header)*2)
		for i, name := range header {
			pairs = append(pairs, name)
			if row[i] == "~" {
				pairs = append(pairs, nil)
			} else {
				pairs = append(pairs, row[i])
			}
		}
		out = append(out, m.NewRow(pairs...))
	}
	return out
}

func cells(values ...string) []string { return values }

func testDate() time.Time { return time.Date(2026, 12, 2, 10, 0, 0, 0, time.UTC) }

// assertGolden compares generated files with testdata/<name>. With
// UPDATE_SNAPSHOTS set it rewrites the directory first.
func assertGolden(t *testing.T, files []m.MigrationFile, name string) {
	t.Helper()

	directory := filepath.Join("testdata", name)
	if os.Getenv("UPDATE_SNAPSHOTS") != "" {
		_ = os.RemoveAll(directory)
		if err := os.MkdirAll(directory, 0o755); err != nil {
			t.Fatal(err)
		}
		for _, file := range files {
			if err := os.WriteFile(filepath.Join(directory, file.Filename), []byte(file.Contents), 0o644); err != nil {
				t.Fatal(err)
			}
		}
	}
	entries, err := os.ReadDir(directory)
	if err != nil {
		t.Fatal(err)
	}
	var expected, got []string
	for _, entry := range entries {
		expected = append(expected, entry.Name())
	}
	for _, file := range files {
		got = append(got, file.Filename)
	}
	sort.Strings(expected)
	sort.Strings(got)
	if strings.Join(expected, ",") != strings.Join(got, ",") {
		t.Fatalf("files differ from %s:\n got %v\nwant %v", directory, got, expected)
	}
	for _, file := range files {
		want, err := os.ReadFile(filepath.Join(directory, file.Filename))
		if err != nil {
			t.Fatal(err)
		}
		if file.Contents != string(want) {
			t.Errorf("%s differs from %s:\n%s", file.Filename, directory, file.Contents)
		}
	}
}

var (
	mysqlColumns = []string{"name", "column_type", "is_nullable", "column_default", "extra", "comment", "collation", "charset", "generation_expression"}
	mysqlIndexes = []string{"name", "columns", "non_unique", "index_type", "sub_part"}
	mysqlKeys    = []string{"name", "columns", "foreign_table", "foreign_columns", "on_update", "on_delete"}
)

// mysqlDatabase is a MySQL 8 database shop with a customers and an orders
// table, a view and a procedure, as information_schema describes them. The
// rows cover the column types, defaults, extra flags and index kinds the
// generator handles.
func mysqlDatabase() *catalog {
	db := newCatalog(m.MySQL)
	db.answer(m.MySQLDatabaseQuery, nil, rows([]string{"name"}, cells("shop")))
	db.answer(m.MySQLTablesQuery, nil, rows([]string{"name", "comment", "collation"},
		cells("customers", "People who buy", "utf8mb4_unicode_ci"),
		cells("orders", "", "utf8mb4_unicode_ci"),
	))

	db.answer(m.MySQLColumnsQuery, []string{"customers"}, rows(mysqlColumns,
		cells("id", "int unsigned", "NO", "~", "auto_increment", "", "~", "~", ""),
		cells("email", "varchar(191)", "NO", "~", "", "", "utf8mb4_bin", "utf8mb4", ""),
		cells("name", "varchar(100)", "NO", "~", "", "Full name", "utf8mb4_unicode_ci", "utf8mb4", ""),
		cells("notes", "mediumtext", "YES", "~", "", "", "utf8mb4_unicode_ci", "utf8mb4", ""),
		cells("location", "point", "YES", "~", "", "Where they live", "~", "~", ""),
		cells("created_at", "timestamp", "YES", "~", "", "", "~", "~", ""),
		cells("updated_at", "timestamp", "YES", "~", "", "", "~", "~", ""),
	))
	db.answer(m.MySQLIndexesQuery, []string{"customers"}, rows(mysqlIndexes,
		cells("PRIMARY", "id", "0", "BTREE", "~"),
		cells("customers_email_unique", "email", "0", "BTREE", "~"),
		cells("customers_location_index", "location", "1", "SPATIAL", "~"),
	))

	db.answer(m.MySQLColumnsQuery, []string{"orders"}, rows(mysqlColumns,
		cells("id", "bigint", "NO", "~", "auto_increment", "", "~", "~", ""),
		cells("customer_id", "int unsigned", "NO", "~", "", "", "~", "~", ""),
		cells("reference", "char(12)", "NO", "~", "", "", "utf8mb4_unicode_ci", "utf8mb4", ""),
		cells("status", "enum('new','paid','shipped')", "NO", "new", "", "", "utf8mb4_unicode_ci", "utf8mb4", ""),
		cells("flags", "set('gift','rush')", "YES", "~", "", "", "utf8mb4_unicode_ci", "utf8mb4", ""),
		cells("total", "decimal(10,2) unsigned", "NO", "0.00", "", "", "~", "~", ""),
		cells("weight", "float", "YES", "~", "", "", "~", "~", ""),
		cells("paid", "tinyint(1)", "NO", "0", "", "", "~", "~", ""),
		cells("token", "binary(16)", "YES", "~", "", "", "~", "~", ""),
		cells("placed_at", "datetime(3)", "NO", "CURRENT_TIMESTAMP(3)", "DEFAULT_GENERATED on update CURRENT_TIMESTAMP(3)", "", "~", "~", ""),
		cells("code", "varchar(20)", "YES", `lower(_utf8mb4\'ABC\')`, "DEFAULT_GENERATED", "", "utf8mb4_unicode_ci", "utf8mb4", ""),
		cells("total_cents", "bigint", "YES", "~", "STORED GENERATED", "", "~", "~", "(`total` * 100)"),
		cells("year", "year", "YES", "~", "", "", "~", "~", ""),
		cells("meta", "json", "YES", "~", "", "", "~", "~", ""),
	))
	db.answer(m.MySQLIndexesQuery, []string{"orders"}, rows(mysqlIndexes,
		cells("PRIMARY", "id", "0", "BTREE", "~"),
		cells("orders_customer_id_foreign", "customer_id", "1", "BTREE", "~"),
		cells("orders_reference_status_unique", "reference,status", "0", "BTREE", "~"),
		cells("orders_code_hash", "code", "1", "HASH", "~"),
		cells("status", "status", "1", "FULLTEXT", "~"),
		cells("orders_code_prefix", "code", "1", "BTREE", "4"),
	))
	db.answer(m.MySQLForeignKeysQuery, []string{"orders"}, rows(mysqlKeys,
		cells("orders_customer_id_foreign", "customer_id", "customers", "id", "SET DEFAULT", "RESTRICT"),
	))

	db.answer(m.MySQLViewsQuery, nil, rows([]string{"name", "definition"}, cells(
		"paid_orders",
		"select `shop`.`orders`.`id` AS `id` from `shop`.`orders` where (`shop`.`orders`.`paid` = 1)",
	)))
	db.answer(m.MySQLProceduresQuery, nil, rows([]string{"name"}, cells("archive_orders")))
	db.answer(m.MySQLShowCreateProcedure("archive_orders"), nil, rows([]string{"Procedure", "sql_mode", "Create Procedure"}, cells(
		"archive_orders", "STRICT_TRANS_TABLES",
		"CREATE DEFINER=`root`@`%` PROCEDURE `archive_orders`(in days int)\nBEGIN\n  DELETE FROM orders WHERE placed_at < NOW() - INTERVAL days DAY;\nEND",
	)))
	return db
}

var (
	pgColumns = []string{"name", "type_name", "typtype", "nullable", "default_value", "generation", "generated_kind", "identity", "comment", "collation"}
	pgIndexes = []string{"name", "columns", "is_unique", "is_primary", "method", "has_expressions", "is_partial", "definition"}
)

// postgresDatabase is a PostgreSQL database app with public.accounts and
// analytics.events, a view and a procedure, as pg_catalog describes them.
func postgresDatabase() *catalog {
	db := newCatalog(m.Postgres)
	db.answer(m.PostgresDatabaseQuery, nil, rows([]string{"name"}, cells("app")))
	db.answer(m.PostgresTablesQuery, nil, rows([]string{"name", "schema", "is_current", "comment"},
		cells("accounts", "public", "true", "~"),
		cells("events", "analytics", "false", "Raw event stream"),
	))

	accounts := []string{`"accounts"`}
	db.answer(m.PostgresColumnsQuery, accounts, rows(pgColumns,
		cells("id", "bigint", "b", "false", "nextval('accounts_id_seq'::regclass)", "~", "", "", "~", "~"),
		cells("uuid", "uuid", "b", "false", "gen_random_uuid()", "~", "", "", "~", "~"),
		cells("handle", "character varying(40)", "b", "false", "~", "~", "", "", "~", "C"),
		cells("plan", "character varying(255)", "b", "false", "'free'::character varying", "~", "", "", "~", "~"),
		cells("mood", "mood", "e", "true", "~", "~", "", "", "~", "~"),
		cells("settings", "jsonb", "b", "false", "'{}'::jsonb", "~", "", "", "~", "~"),
		cells("ip", "inet", "b", "true", "~", "~", "", "", "Last login address", "~"),
		cells("balance", "numeric(12,4)", "b", "false", "0", "~", "", "", "~", "~"),
		cells("opens_at", "time(0) with time zone", "b", "true", "~", "~", "", "", "~", "~"),
		cells("embedding", "vector(3)", "b", "true", "~", "~", "", "", "~", "~"),
		cells("remember_token", "character varying(100)", "b", "true", "~", "~", "", "", "~", "~"),
		cells("created_at", "timestamp(0) without time zone", "b", "true", "~", "~", "", "", "~", "~"),
		cells("updated_at", "timestamp(0) without time zone", "b", "true", "~", "~", "", "", "~", "~"),
		cells("deleted_at", "timestamp(0) without time zone", "b", "true", "~", "~", "", "", "~", "~"),
		cells("synced_at", "timestamp with time zone", "b", "true", "now()", "~", "", "", "~", "~"),
		cells("handle_lower", "text", "b", "true", "~", "lower((handle)::text)", "s", "", "~", "~"),
		cells("tags", "text[]", "b", "false", "'{}'::text[]", "~", "", "", "~", "~"),
	))
	db.answer(m.PostgresIndexesQuery, accounts, rows(pgIndexes,
		cells("accounts_pkey", "id", "true", "true", "btree", "false", "false", "CREATE UNIQUE INDEX accounts_pkey ON public.accounts USING btree (id)"),
		cells("accounts_uuid_unique", "uuid", "true", "false", "btree", "false", "false", "CREATE UNIQUE INDEX accounts_uuid_unique ON public.accounts USING btree (uuid)"),
		cells("accounts_settings_index", "settings", "false", "false", "gin", "false", "false", "CREATE INDEX accounts_settings_index ON public.accounts USING gin (settings)"),
		cells("accounts_tags_index", "tags", "false", "false", "gin", "false", "false", "CREATE INDEX accounts_tags_index ON public.accounts USING gin (tags)"),
		cells("accounts_active_handle", "handle", "false", "false", "btree", "false", "true", "CREATE INDEX accounts_active_handle ON public.accounts USING btree (handle) WHERE (deleted_at IS NULL)"),
	))
	db.answer(m.PostgresChecksQuery, accounts, rows([]string{"name", "definition"}, cells(
		"accounts_plan_check",
		"CHECK (((plan)::text = ANY ((ARRAY['free'::character varying, 'pro'::character varying])::text[])))",
	)))

	events := []string{`"analytics"."events"`}
	db.answer(m.PostgresColumnsQuery, events, rows(pgColumns,
		cells("id", "integer", "b", "false", "~", "~", "", "a", "~", "~"),
		cells("account_id", "bigint", "b", "false", "~", "~", "", "", "~", "~"),
		cells("name", "text", "b", "false", "~", "~", "", "", "~", "~"),
		cells("payload", "json", "b", "true", "~", "~", "", "", "~", "~"),
		cells("happened_at", "timestamp(6) without time zone", "b", "false", "CURRENT_TIMESTAMP", "~", "", "", "~", "~"),
		cells("score", "double precision", "b", "false", "'0.5'::double precision", "~", "", "", "~", "~"),
		cells("ratio", "real", "b", "true", "~", "~", "", "", "~", "~"),
		cells("flag", "boolean", "b", "false", "true", "~", "", "", "~", "~"),
		cells("pattern", "text", "b", "true", "'{a,b}?'::text", "~", "", "", "~", "~"),
		cells("path", "text", "b", "true", "concat('/', 'x?')", "~", "", "", "~", "~"),
	))
	db.answer(m.PostgresIndexesQuery, events, rows(pgIndexes,
		cells("events_pkey", "id", "true", "true", "btree", "false", "false", "~"),
		cells("events_account_id_happened_at_index", "account_id,happened_at", "false", "false", "btree", "false", "false", "~"),
		cells("events_name_hash", "name", "false", "false", "hash", "false", "false", "~"),
	))
	db.answer(m.PostgresForeignKeysQuery, events, rows(
		[]string{"name", "columns", "foreign_schema", "is_current", "foreign_table", "foreign_columns", "on_update", "on_delete"},
		cells("events_account_id_foreign", "account_id", "public", "true", "accounts", "id", "c", "n"),
	))

	db.answer(m.PostgresViewsQuery, nil, rows([]string{"name", "schema", "is_current", "definition"}, cells(
		"active_accounts", "public", "true",
		" SELECT id,\n    handle\n   FROM accounts\n  WHERE (deleted_at IS NULL);",
	)))
	db.answer(m.PostgresProceduresQuery, nil, rows([]string{"name", "definition"}, cells(
		"touch_account",
		"CREATE OR REPLACE PROCEDURE public.touch_account(IN account bigint)\n LANGUAGE sql\nAS $procedure$UPDATE accounts SET updated_at = now() WHERE id = account$procedure$\n",
	)))
	return db
}

func notesOf(g *m.Generation) []string {
	out := make([]string, len(g.Notes))
	for i, note := range g.Notes {
		out[i] = note.Object + ": " + note.Message
	}
	return out
}

func hasNote(notes []string, part string) bool {
	for _, note := range notes {
		if strings.Contains(note, part) {
			return true
		}
	}
	return false
}

func TestMySQLCatalogRowsGenerateTheSnapshot(t *testing.T) {
	schema, err := m.Introspect(context.Background(), mysqlDatabase(), m.DefaultIntrospectOptions())
	if err != nil {
		t.Fatal(err)
	}
	if schema.Database != "shop" || len(schema.Tables) != 2 {
		t.Fatalf("database %q with %d tables", schema.Database, len(schema.Tables))
	}
	if first, _, _ := strings.Cut(schema.Procedures[0].Definition, "\n"); first != "CREATE PROCEDURE `archive_orders`(in days int)" {
		t.Errorf("procedure starts %q", first)
	}

	options := m.NewOptions(testDate())
	options.UseDBCollation = true
	generation, err := m.NewGenerator(options).Generate(schema)
	if err != nil {
		t.Fatal(err)
	}
	assertGolden(t, generation.Files, "mysql")

	notes := notesOf(generation)
	for _, part := range []string{"`location` has the type `point`", "prefix length", "`created_at` is a MySQL `timestamp`"} {
		if !hasNote(notes, part) {
			t.Errorf("no note contains %q: %q", part, notes)
		}
	}
}

func TestPostgresCatalogRowsGenerateTheSnapshot(t *testing.T) {
	schema, err := m.Introspect(context.Background(), postgresDatabase(), m.DefaultIntrospectOptions())
	if err != nil {
		t.Fatal(err)
	}
	if schema.Tables[1].Name != "analytics.events" || schema.Tables[1].Comment != "Raw event stream" {
		t.Fatalf("table %q with comment %q", schema.Tables[1].Name, schema.Tables[1].Comment)
	}

	generation, err := m.NewGenerator(m.NewOptions(testDate())).Generate(schema)
	if err != nil {
		t.Fatal(err)
	}
	assertGolden(t, generation.Files, "postgres")

	notes := notesOf(generation)
	for _, part := range []string{"user-defined type `mood`", "`timestamp with time zone`"} {
		if !hasNote(notes, part) {
			t.Errorf("no note contains %q: %q", part, notes)
		}
	}
}

func TestOptionsFilterTablesViewsAndProcedures(t *testing.T) {
	options := m.DefaultIntrospectOptions()
	options.Tables = []string{"orders", "paid_orders"}
	options.Ignore = []string{"paid_orders"}
	options.Procedures = false
	schema, err := m.Introspect(context.Background(), mysqlDatabase(), options)
	if err != nil {
		t.Fatal(err)
	}
	if len(schema.Tables) != 1 || schema.Tables[0].Name != "orders" || len(schema.Views) != 0 || len(schema.Procedures) != 0 {
		t.Errorf("tables %d, views %d, procedures %d", len(schema.Tables), len(schema.Views), len(schema.Procedures))
	}
}

// The example in the adapter's README, from the rows MySQL returns for it.
func TestTheReadmeExample(t *testing.T) {
	db := newCatalog(m.MySQL)
	db.answer(m.MySQLDatabaseQuery, nil, rows([]string{"name"}, cells("app")))
	db.answer(m.MySQLTablesQuery, nil, rows([]string{"name", "comment", "collation"},
		cells("comments", "", "utf8mb4_unicode_ci"), cells("users", "", "utf8mb4_unicode_ci")))
	db.answer(m.MySQLColumnsQuery, []string{"comments"}, rows(mysqlColumns,
		cells("id", "bigint unsigned", "NO", "~", "auto_increment", "", "~", "~", ""),
		cells("user_id", "bigint unsigned", "YES", "~", "", "", "~", "~", ""),
		cells("title", "varchar(255)", "YES", "~", "", "", "utf8mb4_unicode_ci", "utf8mb4", ""),
		cells("comment", "varchar(255)", "YES", "~", "", "", "utf8mb4_unicode_ci", "utf8mb4", ""),
		cells("created_at", "timestamp", "YES", "~", "", "", "~", "~", ""),
		cells("updated_at", "timestamp", "YES", "~", "", "", "~", "~", ""),
	))
	db.answer(m.MySQLIndexesQuery, []string{"comments"}, rows(mysqlIndexes,
		cells("PRIMARY", "id", "0", "BTREE", "~"),
		cells("comment", "comment", "0", "BTREE", "~"),
		cells("comments_user_id_index", "user_id", "1", "BTREE", "~"),
	))
	db.answer(m.MySQLForeignKeysQuery, []string{"comments"}, rows(mysqlKeys,
		cells("comments_user_id_foreign", "user_id", "users", "id", "NO ACTION", "NO ACTION")))
	db.answer(m.MySQLColumnsQuery, []string{"users"}, rows(mysqlColumns,
		cells("id", "bigint unsigned", "NO", "~", "auto_increment", "", "~", "~", ""),
	))

	schema, err := m.Introspect(context.Background(), db, m.DefaultIntrospectOptions())
	if err != nil {
		t.Fatal(err)
	}
	generation, err := m.NewGenerator(m.NewOptions(time.Date(2026, 12, 2, 10, 15, 0, 0, time.UTC))).Generate(schema)
	if err != nil {
		t.Fatal(err)
	}
	comments := contents(t, generation, "_create_comments_table.go")
	assertContains(t, comments,
		"func createCommentsTable(ctx context.Context) error {",
		"\t\ttable.ID()\n",
		"\t\ttable.BigInteger(\"user_id\").Unsigned().Nullable().Index()\n",
		"\t\ttable.String(\"title\").Nullable()\n",
		"\t\ttable.String(\"comment\").Nullable()\n",
		"\t\ttable.Timestamp(\"created_at\").Precision(0).Nullable()\n",
		"\t\ttable.Unique(\"comment\").Name(\"comment\")\n",
	)
	assertContains(t, contents(t, generation, "2026_12_02_101503_add_foreign_keys_to_comments_table.go"),
		`table.Foreign("user_id").References("users", "id")`)
}
