package trend

import (
	"fmt"
	"strings"
)

// Dialect is a SQL dialect with its own date formatting function.
type Dialect int

// Dialects. The zero value is not a dialect.
const (
	// SQLite uses strftime.
	SQLite Dialect = iota + 1
	// MySQL (and MariaDB) uses date_format.
	MySQL
	// Postgres uses to_char.
	Postgres
)

// String returns the Laravel driver name: sqlite, mysql or pgsql.
func (d Dialect) String() string {
	switch d {
	case SQLite:
		return "sqlite"
	case MySQL:
		return "mysql"
	case Postgres:
		return "pgsql"
	}
	return fmt.Sprintf("Dialect(%d)", int(d))
}

// ParseDialect maps a driver name to a dialect: sqlite, mysql, mariadb, pgsql,
// postgres or postgresql, case-insensitively. Anything else fails with an
// error that matches ErrUnsupportedDriver.
func ParseDialect(name string) (Dialect, error) {
	switch strings.ToLower(strings.TrimSpace(name)) {
	case "sqlite", "sqlite3":
		return SQLite, nil
	case "mysql", "mariadb":
		return MySQL, nil
	case "pgsql", "postgres", "postgresql":
		return Postgres, nil
	}
	return 0, fmt.Errorf("%w [%s]", ErrUnsupportedDriver, name)
}

// FormatString returns the format string the dialect's function takes for
// interval, or "" for an invalid dialect or interval.
//
// These are the PHP adapters' formats, with one fix: PostgreSQL hours are
// "YYYY-MM-DD HH24:00" (the PHP adapter's "HH24:00:00" never matches the
// "Y-m-d H:00" label it merges with, so every hour showed up twice).
func (d Dialect) FormatString(interval Interval) string {
	switch d {
	case SQLite:
		return [...]string{"", "%Y-%m-%d %H:%M:00", "%Y-%m-%d %H:00", "%Y-%m-%d", "%Y-%W", "%Y-%m", "%Y"}[index(interval)]
	case MySQL:
		return [...]string{"", "%Y-%m-%d %H:%i:00", "%Y-%m-%d %H:00", "%Y-%m-%d", "%Y-%u", "%Y-%m", "%Y"}[index(interval)]
	case Postgres:
		return [...]string{"", "YYYY-MM-DD HH24:MI:00", "YYYY-MM-DD HH24:00", "YYYY-MM-DD", "IYYY-IW", "YYYY-MM", "YYYY"}[index(interval)]
	}
	return ""
}

func index(i Interval) int {
	if !i.Valid() {
		return 0
	}
	return int(i)
}

// Expression returns the SQL that formats quotedColumn, a column already
// quoted with Quote, into the interval's label. It fails for an invalid
// dialect or interval.
func (d Dialect) Expression(quotedColumn string, interval Interval) (string, error) {
	format := d.FormatString(interval)
	if format == "" {
		return "", fmt.Errorf("%w: dialect %s, interval %s", ErrInvalidInterval, d, interval)
	}
	switch d {
	case SQLite:
		return "strftime('" + format + "', " + quotedColumn + ")", nil
	case MySQL:
		return "date_format(" + quotedColumn + ", '" + format + "')", nil
	default:
		return "to_char(" + quotedColumn + ", '" + format + "')", nil
	}
}

// IsIdentifierPath reports whether name is a plain column reference: up to
// three dot-separated parts, each starting with a letter or an underscore and
// holding only letters, digits and underscores (created_at,
// orders.paid_at). A name that passes is safe to quote and put in SQL;
// anything else is refused instead of escaped.
func IsIdentifierPath(name string) bool {
	parts := strings.Split(name, ".")
	if len(parts) > 3 {
		return false
	}
	for _, part := range parts {
		if part == "" {
			return false
		}
		for n, c := range part {
			letter := c == '_' || (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z')
			if !letter && (n == 0 || c < '0' || c > '9') {
				return false
			}
		}
	}
	return true
}

// Quote quotes a column reference accepted by IsIdentifierPath: backticks on
// MySQL, double quotes elsewhere. Each dot-separated part is quoted on its
// own. A name that is not a plain column reference fails with an error that
// matches ErrInvalidColumn.
func (d Dialect) Quote(name string) (string, error) {
	if !IsIdentifierPath(name) {
		return "", fmt.Errorf("%w [%s]", ErrInvalidColumn, name)
	}
	q := `"`
	if d == MySQL {
		q = "`"
	}
	return q + strings.ReplaceAll(name, ".", q+"."+q) + q, nil
}
