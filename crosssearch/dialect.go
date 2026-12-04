package crosssearch

import (
	"fmt"
	"strings"
)

// Dialect is a SQL dialect.
type Dialect int

// Dialects. The zero value is not a dialect.
const (
	// SQLite is SQLite 3.
	SQLite Dialect = iota + 1
	// MySQL is MySQL and MariaDB.
	MySQL
	// Postgres is PostgreSQL.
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

// Valid reports whether d is one of the dialects.
func (d Dialect) Valid() bool { return d >= SQLite && d <= Postgres }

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

// IsIdentifierPath reports whether name is a plain table or column reference:
// up to three dot-separated parts, each starting with a letter or an
// underscore and holding only letters, digits and underscores (title,
// posts.title). A name that passes is safe to quote and put in SQL; anything
// else is refused instead of escaped.
func IsIdentifierPath(name string) bool {
	parts := strings.Split(name, ".")
	if len(parts) > 3 {
		return false
	}
	for _, part := range parts {
		if !isIdentifier(part) {
			return false
		}
	}
	return true
}

func isIdentifier(part string) bool {
	if part == "" {
		return false
	}
	for n, c := range part {
		letter := c == '_' || (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z')
		if !letter && (n == 0 || c < '0' || c > '9') {
			return false
		}
	}
	return true
}

// Quote quotes a reference accepted by IsIdentifierPath: backticks on MySQL,
// double quotes elsewhere. Each dot-separated part is quoted on its own. A
// name that is not a plain reference fails with an error that matches
// ErrInvalidIdentifier.
func (d Dialect) Quote(name string) (string, error) {
	if !IsIdentifierPath(name) {
		return "", fmt.Errorf("%w [%s]", ErrInvalidIdentifier, name)
	}
	q := `"`
	if d == MySQL {
		q = "`"
	}
	return q + strings.ReplaceAll(name, ".", q+"."+q) + q, nil
}

// quote quotes a name that the caller already validated.
func (d Dialect) quote(name string) string {
	q, _ := d.Quote(name)
	return q
}

// lengthFunc is the function that counts the characters of a string.
func (d Dialect) lengthFunc() string {
	if d == SQLite {
		return "LENGTH"
	}
	return "CHAR_LENGTH"
}

// rebind rewrites the ? placeholders of sql for the dialect: PostgreSQL
// drivers expect $1, $2, and so on. Placeholders inside quoted text are left
// alone.
func (d Dialect) rebind(sql string) string {
	if d != Postgres || !strings.Contains(sql, "?") {
		return sql
	}
	var b strings.Builder
	n := 0
	var quote byte
	for i := 0; i < len(sql); i++ {
		c := sql[i]
		switch {
		case quote != 0:
			if c == quote {
				quote = 0
			}
			b.WriteByte(c)
		case c == '\'' || c == '"' || c == '`':
			quote = c
			b.WriteByte(c)
		case c == '?':
			n++
			fmt.Fprintf(&b, "$%d", n)
		default:
			b.WriteByte(c)
		}
	}
	return b.String()
}
