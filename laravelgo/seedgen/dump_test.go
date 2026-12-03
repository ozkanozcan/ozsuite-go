package seedgen_test

// This file is also copied, with its package clause changed, into the module
// that TestGeneratedSeedersCompileAndRoundTrip builds, so the source tables and
// the comparison are the same on both sides. It imports only the standard
// library and go.laravel.com.

import (
	"context"
	"encoding/hex"
	"fmt"
	"strings"

	"go.laravel.com/db"
)

// roundTripTables is the order the seeders are checked in; posts refers to users.
var roundTripTables = []string{"users", "posts", "files"}

const roundTripSchema = `
create table users (
	id integer primary key autoincrement,
	email text not null unique,
	name text not null,
	bio text,
	active boolean not null default 1,
	score real,
	big integer,
	created_at datetime
);
create table posts (
	id integer primary key autoincrement,
	user_id integer not null references users(id),
	title text not null,
	body text
);
create table files (
	id integer primary key autoincrement,
	name text not null,
	data blob
);
`

func createTables(ctx context.Context) error {
	for _, statement := range strings.Split(roundTripSchema, ";") {
		if strings.TrimSpace(statement) == "" {
			continue
		}
		if _, err := db.Exec(ctx, statement); err != nil {
			return err
		}
	}
	return nil
}

// insertSource fills the tables with values that are awkward to write as source.
func insertSource(ctx context.Context) error {
	statements := []string{
		`insert into users (id, email, name, bio, active, score, big, created_at) values
			(1, 'admin@example.com', 'Admin User', null, 1, 9.5, 9223372036854775807, '2024-02-29 15:30:00'),
			(2, 'o''brien@example.com', 'Özkan "Q" \ ` + "`x`" + ` {{table}}', 'line1' || char(10) || 'line2' || char(13) || char(9) || char(0), 0, 3.0, -9223372036854775808, '2024-03-01 09:00:00.123456'),
			(3, 'zero-width@example.com', 'a' || char(8206) || 'b' || char(8238) || 'c', '', 1, -0.0000001, 2147483648, null),
			(4, 'emoji@example.com', '日本語 😀 çğış', null, 1, 1e300, 0, null)`,
		`insert into posts (id, user_id, title, body) values (1, 1, 'First', 'Body'), (2, 1, 'Second', null), (3, 4, 'Third', 'x')`,
		`insert into files (id, name, data) values (1, 'zero', x'00'), (2, 'empty', x''), (3, 'none', null), (4, 'png', x'89504e470d0a1a0a00ff')`,
	}
	for _, statement := range statements {
		if _, err := db.Exec(ctx, statement); err != nil {
			return err
		}
	}
	return nil
}

// dumpTables writes every row of tables, ordered by id, with the Go type of
// each value, so a lost type or a changed value shows up as a difference.
func dumpTables(ctx context.Context, tables ...string) (string, error) {
	var out strings.Builder
	for _, table := range tables {
		rows, err := db.From(ctx).QueryContext(ctx, "select * from "+table+" order by id")
		if err != nil {
			return "", err
		}
		columns, err := rows.Columns()
		if err != nil {
			_ = rows.Close()
			return "", err
		}
		fmt.Fprintf(&out, "# %s (%s)\n", table, strings.Join(columns, ","))
		for rows.Next() {
			values := make([]any, len(columns))
			targets := make([]any, len(columns))
			for i := range values {
				targets[i] = &values[i]
			}
			if err := rows.Scan(targets...); err != nil {
				_ = rows.Close()
				return "", err
			}
			for i, v := range values {
				if b, ok := v.([]byte); ok {
					fmt.Fprintf(&out, "%s=%T(%s) ", columns[i], v, hex.EncodeToString(b))
					continue
				}
				fmt.Fprintf(&out, "%s=%T(%#v) ", columns[i], v, v)
			}
			out.WriteString("\n")
		}
		if err := rows.Err(); err != nil {
			_ = rows.Close()
			return "", err
		}
		_ = rows.Close()
	}
	return out.String(), nil
}
