package migrationgen

import (
	"context"
	"database/sql"
	"fmt"
	"strings"

	core "github.com/ozkanozcan/ozsuite-go/migrationgen"
	"go.laravel.com/db"
)

// ConnectionDatabase runs introspection queries on a Laravel Go connection.
// It implements the core module's Database:
//
//	schema, err := core.Introspect(ctx, migrationgen.ConnectionDatabase{Conn: db.From(ctx)}, core.DefaultIntrospectOptions())
type ConnectionDatabase struct {
	// Conn is the connection to read.
	Conn *db.DB
}

// Driver implements Database.
func (d ConnectionDatabase) Driver() core.Driver {
	switch d.Conn.Dialect() {
	case db.MySQL:
		return core.MySQL
	case db.MariaDB:
		return core.MariaDB
	case db.Postgres:
		return core.Postgres
	}
	return core.SQLite
}

// Select implements Database. Every value comes back as text, and column
// names are lowercased.
func (d ConnectionDatabase) Select(ctx context.Context, query string, bindings ...string) ([]core.Row, error) {
	args := make([]any, len(bindings))
	for i, binding := range bindings {
		args[i] = binding
	}
	// QueryContext runs the SQL as written, so the placeholders are rewritten
	// here.
	rows, err := d.Conn.QueryContext(ctx, core.Rebind(d.Driver(), query), args...)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", core.ErrQuery, err)
	}
	defer func() { _ = rows.Close() }()

	columns, err := rows.Columns()
	if err != nil {
		return nil, fmt.Errorf("%w: %v", core.ErrQuery, err)
	}
	var result []core.Row
	for rows.Next() {
		values := make([]sql.NullString, len(columns))
		targets := make([]any, len(columns))
		for i := range values {
			targets[i] = &values[i]
		}
		if err := rows.Scan(targets...); err != nil {
			return nil, fmt.Errorf("%w: %v", core.ErrQuery, err)
		}
		row := make(core.Row, len(columns))
		for i, name := range columns {
			if values[i].Valid {
				text := values[i].String
				row[strings.ToLower(name)] = &text
			} else {
				row[strings.ToLower(name)] = nil
			}
		}
		result = append(result, row)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("%w: %v", core.ErrQuery, err)
	}
	return result, nil
}
