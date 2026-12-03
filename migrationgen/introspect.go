package migrationgen

import (
	"context"
	"fmt"
	"strconv"
	"strings"
)

// Row is one result row, as lowercased column name to text. A SQL NULL is a
// nil pointer, or a missing key.
type Row map[string]*string

// NewRow builds a row from alternating column names and values. A value is a
// string, or nil for NULL.
func NewRow(pairs ...any) Row {
	row := Row{}
	for i := 0; i+1 < len(pairs); i += 2 {
		name := strings.ToLower(fmt.Sprint(pairs[i]))
		switch value := pairs[i+1].(type) {
		case nil:
			row[name] = nil
		case string:
			text := value
			row[name] = &text
		default:
			text := fmt.Sprint(value)
			row[name] = &text
		}
	}
	return row
}

// Get returns the column's value. It reports false when the value is NULL or
// the column is missing.
func (r Row) Get(column string) (string, bool) {
	value := r[strings.ToLower(column)]
	if value == nil {
		return "", false
	}
	return *value, true
}

// Str returns the column's value, or "" when it is NULL or missing.
func (r Row) Str(column string) string {
	value, _ := r.Get(column)
	return value
}

// Text returns the column's value, or an error when it is NULL or missing.
func (r Row) Text(column string) (string, error) {
	value, ok := r.Get(column)
	if !ok {
		return "", &MissingColumnError{Column: column}
	}
	return value, nil
}

// Flag returns the column's value as a boolean: 1, t, true, yes and y are
// true.
func (r Row) Flag(column string) bool {
	value, ok := r.Get(column)
	if !ok {
		return false
	}
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "1", "t", "true", "yes", "y":
		return true
	}
	return false
}

// NonEmpty returns the column's value, or "" when it is NULL, missing or
// empty.
func (r Row) NonEmpty(column string) string { return r.Str(column) }

// Database is a database connection that introspection runs its queries on.
//
// Select runs one query with positional bindings and returns every row with
// its values as text. Every query uses ? placeholders; an implementation for
// PostgreSQL rewrites them to $1, $2 (see Rebind).
type Database interface {
	// Driver is the database the connection talks to.
	Driver() Driver
	// Select runs a query and returns its rows.
	Select(ctx context.Context, sql string, bindings ...string) ([]Row, error)
}

// Rebind rewrites the ? placeholders of a query to the form the driver
// expects: $1, $2 for PostgreSQL, unchanged for the others. Question marks
// inside quotes are left alone.
func Rebind(driver Driver, query string) string {
	if driver != Postgres || !strings.Contains(query, "?") {
		return query
	}
	var out strings.Builder
	n := 0
	var quote byte
	for i := 0; i < len(query); i++ {
		ch := query[i]
		switch {
		case quote != 0:
			if ch == quote {
				quote = 0
			}
		case ch == '\'' || ch == '"' || ch == '`':
			quote = ch
		case ch == '?':
			n++
			out.WriteString("$" + strconv.Itoa(n))
			continue
		}
		out.WriteByte(ch)
	}
	return out.String()
}

// IntrospectOptions say which tables, views and procedures to read.
type IntrospectOptions struct {
	// Tables reads only these tables and views. Nil reads all of them.
	Tables []string
	// Ignore never reads these tables and views.
	Ignore []string
	// Views reads views.
	Views bool
	// Procedures reads stored procedures (MySQL, MariaDB and PostgreSQL).
	Procedures bool
	// MigrationsTable is the table that records migrations, which is always
	// left out. The default is "migrations".
	MigrationsTable string
}

// DefaultIntrospectOptions reads everything except the migrations table.
func DefaultIntrospectOptions() IntrospectOptions {
	return IntrospectOptions{Views: true, Procedures: true, MigrationsTable: "migrations"}
}

// Selects reports whether a table or view named name is selected.
func (o IntrospectOptions) Selects(name string) bool {
	migrations := o.MigrationsTable
	if migrations == "" {
		migrations = "migrations"
	}
	if name == migrations {
		return false
	}
	for _, ignored := range o.Ignore {
		if ignored == name {
			return false
		}
	}
	if o.Tables == nil {
		return true
	}
	for _, table := range o.Tables {
		if table == name {
			return true
		}
	}
	return false
}

// Introspect reads the schema of db.
func Introspect(ctx context.Context, db Database, options IntrospectOptions) (*Schema, error) {
	switch db.Driver() {
	case SQLite:
		return introspectSQLite(ctx, db, options)
	case MySQL, MariaDB:
		return introspectMySQL(ctx, db, options)
	case Postgres:
		return introspectPostgres(ctx, db, options)
	}
	return nil, fmt.Errorf("migrationgen: %w", ErrUnsupportedDriver)
}

// parseNumber parses a number literal into an integer or decimal default.
func parseNumber(text string) (*DefaultValue, bool) {
	text = strings.TrimSpace(text)
	if isInteger(text) {
		return IntegerDefault(text), true
	}
	digits := strings.TrimPrefix(text, "-")
	whole, fraction, found := strings.Cut(digits, ".")
	if found && isDigits(whole) && isDigits(fraction) {
		return FloatDefault(text), true
	}
	return nil, false
}

func isDigits(text string) bool {
	if text == "" {
		return false
	}
	for i := 0; i < len(text); i++ {
		if text[i] < '0' || text[i] > '9' {
			return false
		}
	}
	return true
}

func isInteger(text string) bool {
	return isDigits(strings.TrimPrefix(strings.TrimPrefix(text, "-"), "+"))
}

// isCurrentTime reports whether text names the current date or time, as
// each database writes it.
func isCurrentTime(text string) bool {
	lower := strings.ToLower(strings.TrimSpace(text))
	lower = strings.TrimRight(strings.TrimLeft(lower, "("), ")")
	name, _, _ := strings.Cut(lower, "(")
	switch strings.TrimSpace(name) {
	case "current_timestamp", "now", "current_date", "current_time", "localtimestamp", "localtime", "curdate", "curtime":
		return true
	}
	return false
}

// fitDefault fits a parsed default to the column's type: 0 and 1 become
// booleans on boolean columns, numbers in quotes become numbers on numeric
// columns, and a current-time default on a column that is not temporal stays
// an expression.
func fitDefault(typ ColumnType, value *DefaultValue) *DefaultValue {
	switch {
	case typ.Kind == KindBoolean && value.Kind == DefaultInteger:
		// Any digit other than 0 makes it true.
		return BoolDefault(strings.Trim(value.Text, "+-0") != "")
	case typ.Kind == KindBoolean && value.Kind == DefaultText:
		switch strings.ToLower(strings.TrimSpace(value.Text)) {
		case "0", "false", "f", "b'0'":
			return BoolDefault(false)
		case "1", "true", "t", "b'1'":
			return BoolDefault(true)
		}
		return value
	case value.Kind == DefaultText && isNumeric(typ):
		if number, ok := parseNumber(value.Text); ok {
			return number
		}
		return value
	case value.Kind == DefaultCurrentTimestamp && !typ.IsTemporal():
		return ExpressionDefault("CURRENT_TIMESTAMP")
	}
	return value
}

func isNumeric(typ ColumnType) bool {
	switch typ.Kind {
	case KindInteger, KindDecimal, KindFloat, KindDouble, KindYear:
		return true
	}
	return false
}

// stripOuterParens strips the parentheses around a whole expression, such as
// (lower('a')).
func stripOuterParens(text string) string {
	text = strings.TrimSpace(text)
	for strings.HasPrefix(text, "(") && strings.HasSuffix(text, ")") {
		inner := text[1 : len(text)-1]
		// "(a) + (b)" starts and ends with parentheses that do not belong
		// together.
		depth := 0
		balanced := true
		for i := 0; i < len(inner); i++ {
			switch inner[i] {
			case '(':
				depth++
			case ')':
				depth--
				if depth < 0 {
					balanced = false
				}
			}
			if !balanced {
				break
			}
		}
		if !balanced || depth != 0 {
			break
		}
		text = strings.TrimSpace(inner)
	}
	return text
}

// splitList splits a comma separated list of names.
func splitList(text string) []string {
	if text == "" {
		return nil
	}
	return strings.Split(text, ",")
}
