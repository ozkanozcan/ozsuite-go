package migrationgen_test

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"io"
	"strings"
	"sync"
	"testing"

	"go.laravel.com/db"

	mysqlmigrations "github.com/ozkanozcan/ozsuite-go/laravelgo/migrationgen/snapshots/mysql"
	postgresmigrations "github.com/ozkanozcan/ozsuite-go/laravelgo/migrationgen/snapshots/postgres"
)

// recorder is a database/sql driver that records every statement and answers
// every query with no rows, so a test sees the SQL that the schema builder
// writes for a dialect without a server.
type recorder struct {
	mu         sync.Mutex
	statements []string
}

func (r *recorder) add(statement string) {
	r.mu.Lock()
	defer r.mu.Unlock()

	r.statements = append(r.statements, statement)
}

func (r *recorder) take() []string {
	r.mu.Lock()
	defer r.mu.Unlock()
	taken := r.statements
	r.statements = nil

	return taken
}

type recordingConn struct{ r *recorder }

func (recordingConn) Prepare(string) (driver.Stmt, error) { return nil, io.ErrUnexpectedEOF }
func (recordingConn) Close() error                        { return nil }
func (recordingConn) Begin() (driver.Tx, error)           { return nil, io.ErrUnexpectedEOF }

func (c recordingConn) ExecContext(_ context.Context, query string, _ []driver.NamedValue) (driver.Result, error) {
	c.r.add(query)

	return driver.ResultNoRows, nil
}

func (c recordingConn) QueryContext(_ context.Context, query string, _ []driver.NamedValue) (driver.Rows, error) {
	c.r.add(query)

	return noRows{}, nil
}

type noRows struct{}

func (noRows) Columns() []string           { return nil }
func (noRows) Close() error                { return nil }
func (noRows) Next(_ []driver.Value) error { return io.EOF }

type recordingConnector struct{ r *recorder }

func (c recordingConnector) Connect(context.Context) (driver.Conn, error) {
	return recordingConn{c.r}, nil
}
func (recordingConnector) Driver() driver.Driver { return nil }

type recordingDriver struct {
	r       *recorder
	dialect db.Dialect
}

func (recordingDriver) Schemes() []string { return []string{"recording"} }
func (d recordingDriver) Open(db.Config) (*sql.DB, db.Dialect, error) {
	return sql.OpenDB(recordingConnector{d.r}), d.dialect, nil
}
func (recordingDriver) Failure(error) db.Failure { return db.OtherFailure }
func (recordingDriver) Code(error) string        { return "" }

// run runs the migrations on a recording connection and returns the
// statements of each one, by migration name.
func run(t *testing.T, dialect db.Dialect, migrations []db.Migration) map[string][]string {
	t.Helper()

	r := &recorder{}
	conn, err := db.Open(db.Config{URL: "recording://app"}, recordingDriver{r, dialect})
	if err != nil {
		t.Fatal(err)
	}
	statements := map[string][]string{}
	for _, migration := range migrations {
		if err := migration.Run(conn.Context(context.Background())); err != nil {
			t.Fatalf("%s: %v", migration.Name, err)
		}
		statements[migration.Name] = r.take()
	}

	return statements
}

func assertStatements(t *testing.T, statements []string, parts ...string) {
	t.Helper()

	joined := strings.Join(statements, "\n")
	for _, part := range parts {
		if !strings.Contains(joined, part) {
			t.Errorf("no statement contains %q:\n%s", part, joined)
		}
	}
}

func TestTheGeneratedMySQLMigrationsBuildValidStatements(t *testing.T) {
	statements := run(t, db.MySQL, mysqlmigrations.All)
	assertStatements(t, statements["2026_12_02_100000_create_customers_table"],
		"`id` int unsigned not null auto_increment primary key",
		"`email` varchar(191) character set utf8mb4 collate 'utf8mb4_bin' not null",
		"`created_at` datetime null",
		"default character set utf8mb4 collate 'utf8mb4_unicode_ci' comment = 'People who buy'",
		"alter table `customers` add unique `customers_email_unique` (`email`)",
		"ALTER TABLE `customers` ADD COLUMN `location` point COMMENT 'Where they live'",
		"add spatial index `customers_location_index` (`location`)",
	)
	assertStatements(t, statements["2026_12_02_100000_create_orders_table"],
		"`id` bigint not null auto_increment primary key",
		"`status` enum('new', 'paid', 'shipped')",
		"`flags` set('gift', 'rush')",
		"`weight` float(24) null",
		"`token` binary(16) null",
		"`placed_at` datetime(3) not null default CURRENT_TIMESTAMP(3) on update CURRENT_TIMESTAMP(3)",
		"default (lower(_utf8mb4'ABC'))",
		"`total_cents` bigint as ((`total` * 100)) stored",
		"add index `orders_code_hash` using hash (`code`)",
		"add fulltext `status` (`status`)",
	)
	assertStatements(t, statements["2026_12_02_100003_add_foreign_keys_to_orders_table"],
		"ADD CONSTRAINT `orders_customer_id_foreign` FOREIGN KEY (`customer_id`) REFERENCES `customers` (`id`) ON DELETE RESTRICT ON UPDATE SET DEFAULT")
}

func TestTheGeneratedPostgresMigrationsBuildValidStatements(t *testing.T) {
	statements := run(t, db.Postgres, postgresmigrations.All)
	assertStatements(t, statements["2026_12_02_100000_create_accounts_table"],
		`"id" bigserial not null primary key`,
		`"uuid" uuid not null default gen_random_uuid()`,
		`"plan" varchar(255) check ("plan" in ('free', 'pro')) not null default 'free'`,
		`"opens_at" time(0) with time zone null`,
		`"embedding" vector(3) null`,
		`"deleted_at" timestamp(0) without time zone null`,
		`"handle_lower" text not null generated always as (lower((handle)::text)) stored`,
		`create index "accounts_settings_index" on "accounts" using gin ("settings")`,
		`ALTER TABLE "accounts" ADD COLUMN "tags" text[] NOT NULL DEFAULT '{}'::text[]`,
		`COMMENT ON COLUMN "accounts"."ip" IS 'Last login address'`,
	)
	assertStatements(t, statements["2026_12_02_100000_create_analytics_events_table"],
		`create table "analytics"."events" ("id" serial not null primary key`,
		`"path" text null default concat('/', 'x?')`,
		`comment on table "analytics"."events" is 'Raw event stream'`,
	)
	assertStatements(t, statements["2026_12_02_100003_add_foreign_keys_to_analytics_events_table"],
		`foreign key ("account_id") references "accounts" ("id") on delete set null on update cascade`)
}
