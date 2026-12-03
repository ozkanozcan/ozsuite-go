package seedgen

import (
	"context"
	"database/sql"
	"fmt"
	"slices"
	"strings"
	"unicode/utf8"

	core "github.com/ozkanozcan/ozsuite-go/seedgen"
	"go.laravel.com/db"
)

// TableNotFoundError means the database has no table of that name.
type TableNotFoundError struct {
	Table string
}

// Error implements error.
func (e *TableNotFoundError) Error() string { return "Table " + e.Table + " was not found." }

// ReadOptions limit what [ReadTable] reads. The fields mirror the options of
// `php artisan iseed`.
type ReadOptions struct {
	// Exclude lists columns to leave out (--exclude).
	Exclude []string
	// OrderBy is a column of the table to sort by (--orderby). Empty keeps
	// the database's order.
	OrderBy string
	// Descending sorts from the largest value (--direction=desc).
	Descending bool
	// Where is a SQL condition added to the query as written (--where). It
	// is not a bound parameter, so pass only text you trust.
	Where string
	// Max is the most rows to read; 0 or less means all (--max).
	Max int
	// Skip is the number of rows to skip first; with Max and OrderBy this
	// pages through a big table (--skip).
	Skip int
}

// ListTables returns the names of the tables of the connection ctx carries
// (the default one, or the one selected with db.Connection), ordered by name.
func ListTables(ctx context.Context) ([]string, error) {
	tables, err := db.From(ctx).Schema().Tables(ctx)
	if err != nil {
		return nil, err
	}
	names := make([]string, len(tables))
	for i, table := range tables {
		names[i] = table.Name
	}
	return names, nil
}

// isBinaryType reports whether a column type name, as database/sql reports it,
// holds binary data.
func isBinaryType(typeName string) bool {
	upper := strings.ToUpper(typeName)
	return strings.Contains(upper, "BLOB") || strings.Contains(upper, "BYTEA") || strings.Contains(upper, "BINARY")
}

// value turns a scanned value into one the generator writes faithfully. Drivers
// such as MySQL's return text as []byte: that becomes a string unless the
// column is binary (by its declared type, or its storage on SQLite, which
// returns text as a string) or the bytes are not valid UTF-8.
func value(v any, binary bool) any {
	b, ok := v.([]byte)
	if ok && b == nil {
		// A NULL arrives as an untyped nil; drivers return an empty value
		// as a nil slice. Keep it a value, not NULL.
		b = []byte{}
	}
	if !ok || binary || !utf8.Valid(b) {
		if ok {
			return b
		}
		return v
	}
	return string(b)
}

// ReadTable reads the rows of a table from the connection ctx carries into a
// [Table] for [Generate]. It returns a [*TableNotFoundError] when the table does
// not exist, and an error when OrderBy or Exclude name a column that is not in
// the table, or when every column is excluded.
func ReadTable(ctx context.Context, table string, read ReadOptions) (Table, error) {
	conn := db.From(ctx)
	exists, err := conn.Schema().HasTable(ctx, table)
	if err != nil {
		return Table{}, err
	}
	if !exists {
		return Table{}, &TableNotFoundError{Table: table}
	}
	infos, err := conn.Schema().Columns(ctx, table)
	if err != nil {
		return Table{}, err
	}
	all := make([]string, len(infos))
	for i, info := range infos {
		all[i] = info.Name
	}
	// Like iSeed, an unknown excluded column is not an error: it excludes
	// nothing.
	var columns []string
	for _, name := range all {
		if !slices.Contains(read.Exclude, name) {
			columns = append(columns, name)
		}
	}
	if len(columns) == 0 {
		return Table{}, fmt.Errorf("every column of %s is excluded: nothing is left to seed", table)
	}

	query := db.Table(table).Select(columns...)
	if where := strings.TrimSpace(read.Where); where != "" {
		query = query.WhereRaw(where)
	}
	if read.OrderBy != "" {
		if !slices.Contains(all, read.OrderBy) {
			return Table{}, fmt.Errorf("cannot order %s by %q: it is not a column of the table (columns: %s)",
				table, read.OrderBy, strings.Join(all, ", "))
		}
		if read.Descending {
			query = query.OrderByDesc(read.OrderBy)
		} else {
			query = query.OrderBy(read.OrderBy)
		}
	}
	if read.Skip > 0 {
		query = query.Offset(read.Skip)
	}
	if read.Max > 0 {
		query = query.Limit(read.Max)
	}
	statement, args, err := query.ToSQL(ctx)
	if err != nil {
		return Table{}, err
	}

	rows, err := conn.QueryContext(ctx, statement, args...)
	if err != nil {
		return Table{}, err
	}
	defer rows.Close()
	binary := make([]bool, len(columns))
	for i, name := range columns {
		for _, info := range infos {
			if info.Name == name {
				binary[i] = isBinaryType(info.Type) || conn.Dialect() == db.SQLite
			}
		}
	}
	return scan(table, columns, binary, rows)
}

func scan(table string, columns []string, binary []bool, rows *sql.Rows) (Table, error) {
	types, err := rows.ColumnTypes()
	if err != nil {
		return Table{}, err
	}
	out := Table{Name: table, Columns: columns}
	for rows.Next() {
		values := make([]any, len(columns))
		targets := make([]any, len(columns))
		for i := range values {
			targets[i] = &values[i]
		}
		if err := rows.Scan(targets...); err != nil {
			return Table{}, err
		}
		for i, v := range values {
			values[i] = value(v, binary[i] || isBinaryType(types[i].DatabaseTypeName()))
		}
		out.Rows = append(out.Rows, values)
	}
	if err := rows.Err(); err != nil {
		return Table{}, err
	}
	return out, nil
}

// FromDatabase reads a table and writes its seeder: ReadTable followed by
// Generate. Use it to produce seeders from your own code or tests.
func FromDatabase(ctx context.Context, table string, read ReadOptions, opts Options) (Seeder, error) {
	data, err := ReadTable(ctx, table, read)
	if err != nil {
		return Seeder{}, err
	}
	return core.Generate(data, opts)
}
