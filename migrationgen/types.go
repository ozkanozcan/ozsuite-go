package migrationgen

import (
	"strconv"
	"strings"
)

// Each database names its types differently: PostgreSQL's format_type
// reports "character varying(255)", MySQL's column_type reports "int
// unsigned", and SQLite keeps the declared type as written. MapType turns
// such a name into a ColumnType and says whether it is unsigned. A type that
// the schema builder has no method for becomes KindRaw.

// TypeName is a type name split into its base name, its parenthesized
// arguments, and what follows them.
type TypeName struct {
	// Base is the lowercased name before the parentheses, such as varchar or
	// timestamp.
	Base string
	// Args are the arguments inside the parentheses, trimmed. Quoted enum
	// values keep their quotes.
	Args []string
	// Suffix is the lowercased words after the parentheses, such as unsigned
	// or "without time zone".
	Suffix string
}

// ParseTypeName splits a type name such as "decimal(8,2) unsigned" or
// "timestamp(0) without time zone".
func ParseTypeName(name string) TypeName {
	name = strings.TrimSpace(name)
	open := strings.IndexByte(name, '(')
	if open < 0 {
		words := strings.Fields(strings.ToLower(name))
		// MySQL's attributes follow the type, as in "bigint unsigned".
		attributes := 0
		for i := len(words) - 1; i >= 0; i-- {
			if w := words[i]; w != "unsigned" && w != "signed" && w != "zerofill" {
				break
			}
			attributes++
		}
		split := len(words) - attributes
		return TypeName{Base: strings.Join(words[:split], " "), Suffix: strings.Join(words[split:], " ")}
	}
	closing, ok := matchingParen(name, open)
	if !ok {
		closing = len(name)
	}
	inner := ""
	if open+1 <= closing {
		inner = name[open+1 : closing]
	}
	rest := ""
	if closing+1 <= len(name) {
		rest = name[closing+1:]
	}
	var args []string
	for _, arg := range SplitTopLevel(inner, ',') {
		if arg = strings.TrimSpace(arg); arg != "" {
			args = append(args, arg)
		}
	}
	return TypeName{
		Base:   strings.ToLower(strings.TrimSpace(name[:open])),
		Args:   args,
		Suffix: strings.ToLower(strings.Join(strings.Fields(rest), " ")),
	}
}

func (t TypeName) number(index int) (int, bool) {
	if index >= len(t.Args) {
		return 0, false
	}
	n, err := strconv.Atoi(t.Args[index])
	return n, err == nil
}

func (t TypeName) numberOr(index, fallback int) int {
	if n, ok := t.number(index); ok {
		return n
	}
	return fallback
}

// matchingParen returns the index of the parenthesis that closes the one at
// open, skipping quoted text.
func matchingParen(text string, open int) (int, bool) {
	depth := 0
	var quote byte
	for i := open; i < len(text); i++ {
		ch := text[i]
		if quote != 0 {
			if ch == quote {
				// A doubled quote is an escaped quote.
				if i+1 < len(text) && text[i+1] == quote {
					i++
				} else {
					quote = 0
				}
			}
			continue
		}
		switch ch {
		case '\'', '"', '`':
			quote = ch
		case '(':
			depth++
		case ')':
			if depth > 0 {
				depth--
			}
			if depth == 0 {
				return i, true
			}
		}
	}
	return 0, false
}

// SplitTopLevel splits text on separator where it is not inside parentheses
// or quotes.
func SplitTopLevel(text string, separator byte) []string {
	var parts []string
	var current strings.Builder
	depth := 0
	var quote byte
	for i := 0; i < len(text); i++ {
		ch := text[i]
		if quote != 0 {
			current.WriteByte(ch)
			if ch == quote {
				if i+1 < len(text) && text[i+1] == quote && quote != ']' {
					current.WriteByte(quote)
					i++
				} else {
					quote = 0
				}
			}
			continue
		}
		switch {
		case ch == '\'' || ch == '"' || ch == '`':
			quote = ch
			current.WriteByte(ch)
		case ch == '[':
			quote = ']'
			current.WriteByte(ch)
		case ch == '(':
			depth++
			current.WriteByte(ch)
		case ch == ')':
			if depth > 0 {
				depth--
			}
			current.WriteByte(ch)
		case ch == separator && depth == 0:
			parts = append(parts, current.String())
			current.Reset()
		default:
			current.WriteByte(ch)
		}
	}
	return append(parts, current.String())
}

// UnquoteLiteral unquotes a single-quoted SQL string literal, in which a quote
// inside the text is written twice. It reports false for text that is not one.
func UnquoteLiteral(text string) (string, bool) {
	text = strings.TrimSpace(text)
	if len(text) < 2 || text[0] != '\'' || text[len(text)-1] != '\'' {
		return "", false
	}
	inner := text[1 : len(text)-1]
	var value strings.Builder
	for i := 0; i < len(inner); i++ {
		if inner[i] == '\'' {
			// Only a doubled quote may appear inside the literal.
			if i+1 >= len(inner) || inner[i+1] != '\'' {
				return "", false
			}
			i++
		}
		value.WriteByte(inner[i])
	}
	return value.String(), true
}

// LiteralList returns the values of an enum('a','b') or set('a','b') type,
// or of an in ('a', 'b') list. It reports false when an argument is not a
// literal.
func LiteralList(args []string) ([]string, bool) {
	values := make([]string, 0, len(args))
	for _, arg := range args {
		value, ok := UnquoteLiteral(arg)
		if !ok {
			return nil, false
		}
		values = append(values, value)
	}
	return values, true
}

// MapType maps a type name reported by driver to a schema builder type, and
// reports whether it is unsigned.
func MapType(driver Driver, typeName string) (ColumnType, bool) {
	parsed := ParseTypeName(typeName)
	switch driver {
	case SQLite:
		return sqliteType(parsed, typeName), false
	case MySQL, MariaDB:
		unsigned := false
		for _, word := range strings.Fields(parsed.Suffix) {
			if word == "unsigned" {
				unsigned = true
			}
		}
		return mysqlType(parsed, typeName), unsigned
	default:
		return postgresType(parsed, typeName), false
	}
}

func rawType(typeName string) ColumnType { return Raw(strings.TrimSpace(typeName)) }

func sqliteType(p TypeName, typeName string) ColumnType {
	switch p.Base {
	case "tinyint":
		if n, ok := p.number(0); ok && n == 1 {
			return Boolean()
		}
		return Integer(SizeTiny)
	case "boolean", "bool":
		return Boolean()
	case "integer", "int":
		return Integer(SizeRegular)
	case "bigint":
		return Integer(SizeBig)
	case "mediumint":
		return Integer(SizeMedium)
	case "smallint":
		return Integer(SizeSmall)
	case "varchar", "nvarchar", "varchar2", "character varying", "string":
		return String(p.numberOr(0, 255))
	case "char", "character", "nchar":
		return Char(p.numberOr(0, 255))
	case "text", "clob":
		return Text(SizeRegular)
	case "tinytext":
		return Text(SizeTiny)
	case "mediumtext":
		return Text(SizeMedium)
	case "longtext":
		return Text(SizeLong)
	case "json":
		return JSON()
	case "jsonb":
		return JSONB()
	case "date":
		return Date()
	case "datetime", "timestamp":
		// The framework writes both DateTime and Timestamp as datetime on
		// SQLite.
		return Timestamp(NoPrecision)
	case "time":
		return Time(NoPrecision, false)
	case "float":
		return Float(53)
	case "double", "double precision", "real":
		return Double()
	case "decimal", "numeric":
		return Decimal(p.numberOr(0, 8), p.numberOr(1, 2))
	case "blob", "":
		return Binary(0, false)
	case "uuid":
		return UUID()
	case "year":
		return Year()
	case "geometry":
		return Geometry()
	}
	return rawType(typeName)
}

func mysqlType(p TypeName, typeName string) ColumnType {
	switch p.Base {
	case "tinyint":
		if n, ok := p.number(0); ok && n == 1 {
			return Boolean()
		}
		return Integer(SizeTiny)
	case "bit":
		if p.numberOr(0, 1) == 1 {
			return Boolean()
		}
	case "bool", "boolean":
		return Boolean()
	case "smallint":
		return Integer(SizeSmall)
	case "mediumint":
		return Integer(SizeMedium)
	case "int", "integer":
		return Integer(SizeRegular)
	case "bigint":
		return Integer(SizeBig)
	case "varchar":
		return String(p.numberOr(0, 255))
	case "char":
		return Char(p.numberOr(0, 1))
	case "tinytext":
		return Text(SizeTiny)
	case "text":
		return Text(SizeRegular)
	case "mediumtext":
		return Text(SizeMedium)
	case "longtext":
		return Text(SizeLong)
	case "float":
		// MySQL stores float(p) with p up to 24 as float and above as double.
		return Float(24)
	case "double", "double precision", "real":
		return Double()
	case "decimal", "numeric":
		if total, ok := p.number(0); ok {
			return Decimal(total, p.numberOr(1, 0))
		}
		return Decimal(10, 0)
	case "enum":
		if values, ok := LiteralList(p.Args); ok {
			return Enum(values...)
		}
	case "set":
		if values, ok := LiteralList(p.Args); ok {
			return Set(values...)
		}
	case "json":
		return JSON()
	case "date":
		return Date()
	case "datetime":
		return DateTime(p.numberOr(0, 0))
	case "timestamp":
		// The framework's Timestamp is datetime on MySQL, so a MySQL
		// timestamp maps to it and the report says so.
		return Timestamp(p.numberOr(0, 0))
	case "time":
		return Time(p.numberOr(0, 0), false)
	case "year":
		return Year()
	case "blob":
		return Binary(0, false)
	case "varbinary":
		n, _ := p.number(0)
		return Binary(n, false)
	case "binary":
		return Binary(p.numberOr(0, 1), true)
	case "uuid":
		return UUID()
	case "geometry":
		return Geometry()
	case "vector":
		if n, ok := p.number(0); ok {
			return Vector(n)
		}
	}
	return rawType(typeName)
}

func postgresType(p TypeName, typeName string) ColumnType {
	if strings.HasSuffix(strings.TrimRight(typeName, " \t"), "[]") {
		return rawType(typeName)
	}
	withTimeZone := p.Suffix == "with time zone" || strings.HasSuffix(p.Base, "with time zone")
	base := strings.TrimSuffix(strings.TrimSuffix(p.Base, " without time zone"), " with time zone")
	switch base {
	case "smallint", "int2":
		return Integer(SizeSmall)
	case "integer", "int", "int4":
		return Integer(SizeRegular)
	case "bigint", "int8":
		return Integer(SizeBig)
	case "boolean", "bool":
		return Boolean()
	case "character varying", "varchar":
		if n, ok := p.number(0); ok {
			return String(n)
		}
	case "character", "char", "bpchar":
		return Char(p.numberOr(0, 1))
	case "text":
		return Text(SizeRegular)
	case "real", "float4":
		return Float(24)
	case "double precision", "float8":
		return Double()
	case "numeric", "decimal":
		if total, ok := p.number(0); ok {
			return Decimal(total, p.numberOr(1, 0))
		}
	case "json":
		return JSON()
	case "jsonb":
		return JSONB()
	case "date":
		return Date()
	case "timestamp":
		if withTimeZone {
			return rawType(typeName)
		}
		return Timestamp(p.numberOr(0, 6))
	case "time":
		return Time(p.numberOr(0, 6), withTimeZone)
	case "bytea":
		return Binary(0, false)
	case "uuid":
		return UUID()
	case "geometry":
		if len(p.Args) == 0 {
			return Geometry()
		}
	case "geography":
		if len(p.Args) == 0 || isDefaultGeography(p.Args) {
			return Geography()
		}
	case "vector":
		if n, ok := p.number(0); ok {
			return Vector(n)
		}
	}
	return rawType(typeName)
}

// isDefaultGeography reports whether the arguments are those of the
// framework's geography(geometry, 4326).
func isDefaultGeography(args []string) bool {
	return len(args) == 2 && strings.EqualFold(args[0], "geometry") && args[1] == "4326"
}
