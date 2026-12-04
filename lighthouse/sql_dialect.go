package lighthouse

import (
	"strconv"
	"strings"
)

// Dialect is the SQL flavor SQLSource writes: placeholder style, identifier quoting and a few
// functions.
type Dialect int

// The dialects SQLSource supports.
const (
	SQLite Dialect = iota
	Postgres
	MySQL
)

// String returns the dialect name.
func (d Dialect) String() string {
	switch d {
	case Postgres:
		return "postgres"
	case MySQL:
		return "mysql"
	}
	return "sqlite"
}

// ParseDialect maps a driver or connection name such as "sqlite3", "pgsql" or "mysql" to a Dialect.
func ParseDialect(name string) (Dialect, bool) {
	switch strings.ToLower(name) {
	case "sqlite", "sqlite3":
		return SQLite, true
	case "postgres", "postgresql", "pgsql", "pgx":
		return Postgres, true
	case "mysql", "mariadb":
		return MySQL, true
	}
	return SQLite, false
}

func (d Dialect) placeholder(n int) string {
	if d == Postgres {
		return "$" + strconv.Itoa(n)
	}
	return "?"
}

// quote quotes an identifier, keeping "table.column" qualification and "*".
func (d Dialect) quote(identifier string) string {
	if identifier == "*" {
		return identifier
	}
	parts := strings.Split(identifier, ".")
	q := `"`
	if d == MySQL {
		q = "`"
	}
	for i, part := range parts {
		if part == "*" {
			continue
		}
		parts[i] = q + strings.ReplaceAll(part, q, q+q) + q
	}
	return strings.Join(parts, ".")
}

// datePart wraps a quoted column in the expression that extracts a date part.
func (d Dialect) datePart(column string, part DatePart) string {
	switch d {
	case Postgres:
		switch part {
		case PartDate:
			return column + "::date"
		case PartTime:
			return column + "::time"
		default:
			return "extract(" + string(part) + " from " + column + ")"
		}
	case MySQL:
		switch part {
		case PartDate:
			return "date(" + column + ")"
		case PartTime:
			return "time(" + column + ")"
		default:
			return part.mysqlFunc() + "(" + column + ")"
		}
	default:
		switch part {
		case PartDate:
			return "date(" + column + ")"
		case PartTime:
			return "strftime('%H:%M:%S', " + column + ")"
		case PartYear:
			return "cast(strftime('%Y', " + column + ") as integer)"
		case PartMonth:
			return "cast(strftime('%m', " + column + ") as integer)"
		default:
			return "cast(strftime('%d', " + column + ") as integer)"
		}
	}
}

func (p DatePart) mysqlFunc() string {
	return strings.ToUpper(string(p))
}
