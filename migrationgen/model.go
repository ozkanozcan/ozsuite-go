package migrationgen

import "strings"

// Driver is the database a schema was read from. Quoting, type names and
// defaults differ between them.
type Driver int

// The supported databases.
const (
	// SQLite is SQLite.
	SQLite Driver = iota + 1
	// MySQL is MySQL.
	MySQL
	// MariaDB is MariaDB.
	MariaDB
	// Postgres is PostgreSQL.
	Postgres
)

// String returns the name Laravel uses for the driver: sqlite, mysql,
// mariadb or pgsql.
func (d Driver) String() string {
	switch d {
	case SQLite:
		return "sqlite"
	case MySQL:
		return "mysql"
	case MariaDB:
		return "mariadb"
	case Postgres:
		return "pgsql"
	}
	return "unknown"
}

// IsMySQL reports whether the database is MySQL or MariaDB.
func (d Driver) IsMySQL() bool { return d == MySQL || d == MariaDB }

// SupportsUnsigned reports whether integer columns may be unsigned, which
// only MySQL and MariaDB support.
func (d Driver) SupportsUnsigned() bool { return d.IsMySQL() }

// Quote quotes an identifier for the database's SQL.
func (d Driver) Quote(name string) string {
	if d.IsMySQL() {
		return "`" + strings.ReplaceAll(name, "`", "``") + "`"
	}
	return `"` + strings.ReplaceAll(name, `"`, `""`) + `"`
}

// QuoteQualified quotes a possibly schema-qualified name such as
// analytics.events.
func (d Driver) QuoteQualified(name string) string {
	parts := strings.Split(name, ".")
	for i, part := range parts {
		parts[i] = d.Quote(part)
	}
	return strings.Join(parts, ".")
}

// Schema is everything read from one database connection.
type Schema struct {
	// Driver is the database the schema came from.
	Driver Driver
	// Database is the database name, used to name a squashed migration.
	Database string
	// Tables are the tables, in name order.
	Tables []Table
	// Views are the views, in name order.
	Views []View
	// Procedures are the stored procedures, in name order.
	Procedures []Procedure
}

// Table returns the table named name, or nil.
func (s *Schema) Table(name string) *Table {
	for i := range s.Tables {
		if s.Tables[i].Name == name {
			return &s.Tables[i]
		}
	}
	return nil
}

// Table is a table with its columns, indexes and foreign keys.
type Table struct {
	// Name is the table name, qualified with its schema when it is not in
	// the default one.
	Name string
	// Columns are the columns, in table order.
	Columns []Column
	// Indexes are the indexes and the primary key.
	Indexes []Index
	// ForeignKeys are the foreign keys, in declaration order where the
	// database reports it.
	ForeignKeys []ForeignKey
	// Comment is the table comment.
	Comment string
	// Collation is the MySQL or MariaDB default collation of the table.
	Collation string
	// RawStatements are statements the schema builder cannot express, such
	// as a PostgreSQL expression index. They run as raw SQL after the table
	// is created.
	RawStatements []string
	// Notes are things the generator could not carry over, for the report.
	Notes []string
}

// NewTable returns a table without columns.
func NewTable(name string) Table { return Table{Name: name} }

// Column returns the column named name, or nil.
func (t *Table) Column(name string) *Column {
	for i := range t.Columns {
		if t.Columns[i].Name == name {
			return &t.Columns[i]
		}
	}
	return nil
}

// PrimaryKey returns the primary key, or nil.
func (t *Table) PrimaryKey() *Index {
	for i := range t.Indexes {
		if t.Indexes[i].Kind == IndexPrimary {
			return &t.Indexes[i]
		}
	}
	return nil
}

// Column is a column and the schema builder method that recreates it.
type Column struct {
	// Name is the column name.
	Name string
	// Type is the schema builder type.
	Type ColumnType
	// DBType is the type exactly as the database reports it, such as
	// varchar(255).
	DBType string
	// Unsigned reports whether an integer column is unsigned (MySQL and
	// MariaDB).
	Unsigned bool
	// Nullable reports whether the column allows NULL.
	Nullable bool
	// Default is the parsed default, or nil.
	Default *DefaultValue
	// RawDefault is the default as the database reports it, for raw SQL, or
	// nil when there is none.
	RawDefault *string
	// AutoIncrement reports whether the database generates the values from a
	// sequence.
	AutoIncrement bool
	// OnUpdateCurrent reports whether a MySQL or MariaDB timestamp updates
	// itself when the row changes.
	OnUpdateCurrent bool
	// Comment is the column comment.
	Comment string
	// Charset is the MySQL or MariaDB character set of a text column.
	Charset string
	// Collation is the collation of a text column.
	Collation string
	// Generated is the expression of a generated column, or nil.
	Generated *Generated
}

// NewColumn returns a NOT NULL column of type typ without a default.
func NewColumn(name string, typ ColumnType) Column {
	return Column{Name: name, Type: typ}
}

// Generated is the expression that computes a generated column.
type Generated struct {
	// Expression is the SQL expression.
	Expression string
	// Stored reports whether the value is computed when the row is written
	// and stored. Otherwise it is computed when the column is read.
	Stored bool
}

// Size is the size of an integer or MySQL text column.
type Size int

// The sizes of integer and text columns. Text uses Tiny, Regular, Medium
// and Long; integers use Tiny, Small, Medium, Regular and Big.
const (
	// SizeTiny is tinyint, or tinytext.
	SizeTiny Size = iota + 1
	// SizeSmall is smallint.
	SizeSmall
	// SizeMedium is mediumint, or mediumtext.
	SizeMedium
	// SizeRegular is int, or text.
	SizeRegular
	// SizeBig is bigint.
	SizeBig
	// SizeLong is longtext.
	SizeLong
)

// Kind is the kind of a column type, one per Laravel Go schema builder
// method.
type Kind int

// The column kinds.
const (
	// KindChar is Char with a length.
	KindChar Kind = iota + 1
	// KindString is String, a varchar with a length.
	KindString
	// KindText is TinyText, Text, MediumText or LongText.
	KindText
	// KindInteger is an integer of some Size.
	KindInteger
	// KindFloat is Float with its mantissa bits.
	KindFloat
	// KindDouble is Double.
	KindDouble
	// KindDecimal is Decimal with total digits and places.
	KindDecimal
	// KindBoolean is Boolean.
	KindBoolean
	// KindEnum is Enum with its values.
	KindEnum
	// KindSet is the MySQL Set with its values.
	KindSet
	// KindJSON is JSON.
	KindJSON
	// KindJSONB is JSONB.
	KindJSONB
	// KindDate is Date.
	KindDate
	// KindDateTime is DateTime.
	KindDateTime
	// KindTime is Time or TimeTZ.
	KindTime
	// KindTimestamp is Timestamp.
	KindTimestamp
	// KindYear is Year.
	KindYear
	// KindBinary is Binary.
	KindBinary
	// KindUUID is UUID.
	KindUUID
	// KindGeometry is Geometry.
	KindGeometry
	// KindGeography is Geography.
	KindGeography
	// KindVector is Vector with its dimensions.
	KindVector
	// KindRaw is a type the schema builder has no method for. The column is
	// added with raw SQL and the report lists it.
	KindRaw
)

// NoPrecision means the database did not report fractional second digits.
const NoPrecision = -1

// ColumnType is a column type: a Kind and the parameters that kind uses.
type ColumnType struct {
	// Kind says which schema builder method creates the column.
	Kind Kind
	// Size is the size of an integer or text column.
	Size Size
	// Length is the length of a Char, String or Binary column (0 when the
	// database reports none), or the dimensions of a Vector.
	Length int
	// Bits is the mantissa bits of a Float.
	Bits int
	// Total and Places are the digits of a Decimal.
	Total, Places int
	// Precision is the fractional second digits of a DateTime, Time or
	// Timestamp, or NoPrecision.
	Precision int
	// TimeZone reports whether a Time has a time zone (PostgreSQL).
	TimeZone bool
	// Fixed reports whether a Binary holds exactly Length bytes.
	Fixed bool
	// Values are the values of an Enum or Set.
	Values []string
	// Raw is the type name of a KindRaw column.
	Raw string
}

// Column type constructors.

// Char is a char column of length characters.
func Char(length int) ColumnType { return ColumnType{Kind: KindChar, Length: length} }

// String is a varchar column of length characters.
func String(length int) ColumnType { return ColumnType{Kind: KindString, Length: length} }

// Text is a text column of the given size (SizeTiny, SizeRegular, SizeMedium
// or SizeLong).
func Text(size Size) ColumnType { return ColumnType{Kind: KindText, Size: size} }

// Integer is an integer column of the given size.
func Integer(size Size) ColumnType { return ColumnType{Kind: KindInteger, Size: size} }

// Float is a float column with the given mantissa bits.
func Float(bits int) ColumnType { return ColumnType{Kind: KindFloat, Bits: bits} }

// Double is a double column.
func Double() ColumnType { return ColumnType{Kind: KindDouble} }

// Decimal is a decimal column.
func Decimal(total, places int) ColumnType {
	return ColumnType{Kind: KindDecimal, Total: total, Places: places}
}

// Boolean is a boolean column.
func Boolean() ColumnType { return ColumnType{Kind: KindBoolean} }

// Enum is an enum column with its values.
func Enum(values ...string) ColumnType { return ColumnType{Kind: KindEnum, Values: values} }

// Set is a MySQL set column with its values.
func Set(values ...string) ColumnType { return ColumnType{Kind: KindSet, Values: values} }

// JSON is a json column.
func JSON() ColumnType { return ColumnType{Kind: KindJSON} }

// JSONB is a jsonb column.
func JSONB() ColumnType { return ColumnType{Kind: KindJSONB} }

// Date is a date column.
func Date() ColumnType { return ColumnType{Kind: KindDate} }

// DateTime is a datetime column; precision is NoPrecision when unknown.
func DateTime(precision int) ColumnType { return ColumnType{Kind: KindDateTime, Precision: precision} }

// Time is a time column; precision is NoPrecision when unknown.
func Time(precision int, timeZone bool) ColumnType {
	return ColumnType{Kind: KindTime, Precision: precision, TimeZone: timeZone}
}

// Timestamp is a timestamp column; precision is NoPrecision when unknown.
func Timestamp(precision int) ColumnType {
	return ColumnType{Kind: KindTimestamp, Precision: precision}
}

// Year is a year column.
func Year() ColumnType { return ColumnType{Kind: KindYear} }

// Binary is a binary column; length is 0 when unbounded.
func Binary(length int, fixed bool) ColumnType {
	return ColumnType{Kind: KindBinary, Length: length, Fixed: fixed}
}

// UUID is a uuid column.
func UUID() ColumnType { return ColumnType{Kind: KindUUID} }

// Geometry is a geometry column.
func Geometry() ColumnType { return ColumnType{Kind: KindGeometry} }

// Geography is a geography column.
func Geography() ColumnType { return ColumnType{Kind: KindGeography} }

// Vector is a vector column with its dimensions.
func Vector(dimensions int) ColumnType { return ColumnType{Kind: KindVector, Length: dimensions} }

// Raw is a type the schema builder has no method for.
func Raw(name string) ColumnType { return ColumnType{Kind: KindRaw, Raw: name} }

// IsInteger reports whether the type is an integer.
func (t ColumnType) IsInteger() bool { return t.Kind == KindInteger }

// IsTemporal reports whether the type is a date or time type.
func (t ColumnType) IsTemporal() bool {
	switch t.Kind {
	case KindDate, KindDateTime, KindTime, KindTimestamp:
		return true
	}
	return false
}

// IsTextual reports whether the type holds text, which a collation applies
// to.
func (t ColumnType) IsTextual() bool {
	switch t.Kind {
	case KindChar, KindString, KindText, KindEnum, KindSet:
		return true
	}
	return false
}

// DefaultKind is the kind of a column default.
type DefaultKind int

// The kinds of default.
const (
	// DefaultInteger is an integer literal.
	DefaultInteger DefaultKind = iota + 1
	// DefaultFloat is a decimal literal, kept as written, such as 8.50.
	DefaultFloat
	// DefaultBoolean is a boolean literal.
	DefaultBoolean
	// DefaultText is a text literal.
	DefaultText
	// DefaultCurrentTimestamp is the current date or time.
	DefaultCurrentTimestamp
	// DefaultExpression is a SQL expression, such as lower('ABC').
	DefaultExpression
)

// DefaultValue is a column default.
type DefaultValue struct {
	// Kind says what the default is.
	Kind DefaultKind
	// Text is the digits of an integer or decimal, the text of a literal, or
	// the SQL of an expression.
	Text string
	// Bool is the value of a boolean default.
	Bool bool
}

// IntegerDefault is an integer default, given as digits.
func IntegerDefault(digits string) *DefaultValue {
	return &DefaultValue{Kind: DefaultInteger, Text: digits}
}

// FloatDefault is a decimal default, given as written.
func FloatDefault(text string) *DefaultValue { return &DefaultValue{Kind: DefaultFloat, Text: text} }

// BoolDefault is a boolean default.
func BoolDefault(value bool) *DefaultValue { return &DefaultValue{Kind: DefaultBoolean, Bool: value} }

// TextDefault is a text default.
func TextDefault(text string) *DefaultValue { return &DefaultValue{Kind: DefaultText, Text: text} }

// CurrentTimestampDefault is the current date or time.
func CurrentTimestampDefault() *DefaultValue { return &DefaultValue{Kind: DefaultCurrentTimestamp} }

// ExpressionDefault is a SQL expression default.
func ExpressionDefault(sql string) *DefaultValue {
	return &DefaultValue{Kind: DefaultExpression, Text: sql}
}

// IndexKind is what kind of index an Index is.
type IndexKind int

// The kinds of index.
const (
	// IndexPrimary is the primary key.
	IndexPrimary IndexKind = iota + 1
	// IndexUnique is a unique index.
	IndexUnique
	// IndexPlain is a plain index.
	IndexPlain
	// IndexFullText is a full-text index.
	IndexFullText
	// IndexSpatial is a spatial index.
	IndexSpatial
)

// suffix is the last word of the framework's conventional index name.
func (k IndexKind) suffix() string {
	switch k {
	case IndexPrimary:
		return "primary"
	case IndexUnique:
		return "unique"
	case IndexFullText:
		return "fulltext"
	case IndexSpatial:
		return "spatialindex"
	}
	return "index"
}

// Index is an index or the primary key.
type Index struct {
	// Name is the index name. It is empty when the database gives the index
	// no meaningful name, such as a SQLite integer primary key or an index
	// of an inline unique constraint.
	Name string
	// Columns are the indexed columns, in order.
	Columns []string
	// Kind is the kind of index.
	Kind IndexKind
	// Algorithm is the index method when it is not the default, such as gin
	// or hash.
	Algorithm string
}

// NewIndex returns an index without an algorithm.
func NewIndex(name string, kind IndexKind, columns ...string) Index {
	return Index{Name: name, Kind: kind, Columns: columns}
}

// ReferentialAction is what a foreign key does when the referenced row is
// deleted or its key changes.
type ReferentialAction int

// The referential actions.
const (
	// NoAction refuses the change at the end of the statement. It is the
	// default of every database.
	NoAction ReferentialAction = iota
	// Cascade deletes or updates the row too.
	Cascade
	// Restrict refuses the change.
	Restrict
	// SetNull sets the key to NULL.
	SetNull
	// SetDefault sets the key to its default.
	SetDefault
)

// ParseReferentialAction parses an action as a database reports it: a name
// such as SET NULL, or one of PostgreSQL's single-letter codes. It returns
// false for anything else.
func ParseReferentialAction(action string) (ReferentialAction, bool) {
	switch strings.ToLower(strings.TrimSpace(action)) {
	case "cascade", "c":
		return Cascade, true
	case "restrict", "r":
		return Restrict, true
	case "set null", "n":
		return SetNull, true
	case "set default", "d":
		return SetDefault, true
	case "no action", "a", "":
		return NoAction, true
	}
	return NoAction, false
}

// SQL returns the action as SQL keywords.
func (a ReferentialAction) SQL() string {
	switch a {
	case Cascade:
		return "CASCADE"
	case Restrict:
		return "RESTRICT"
	case SetNull:
		return "SET NULL"
	case SetDefault:
		return "SET DEFAULT"
	}
	return "NO ACTION"
}

// ForeignKey is a foreign key.
type ForeignKey struct {
	// Name is the constraint name. SQLite does not report one.
	Name string
	// Columns are the referencing columns, in order.
	Columns []string
	// ForeignTable is the referenced table.
	ForeignTable string
	// ForeignColumns are the referenced columns, in the same order.
	ForeignColumns []string
	// OnUpdate is the action when the referenced key changes.
	OnUpdate ReferentialAction
	// OnDelete is the action when the referenced row is deleted.
	OnDelete ReferentialAction
}

// NewForeignKey returns a foreign key with no action on update and delete.
func NewForeignKey(columns []string, foreignTable string, foreignColumns []string) ForeignKey {
	return ForeignKey{Columns: columns, ForeignTable: foreignTable, ForeignColumns: foreignColumns}
}

// View is a view and the statement that creates it.
type View struct {
	// Name is the view name.
	Name string
	// Definition is the complete CREATE VIEW statement.
	Definition string
}

// Procedure is a stored procedure and the statement that creates it.
type Procedure struct {
	// Name is the procedure name.
	Name string
	// Definition is the complete CREATE PROCEDURE statement.
	Definition string
}

// ConventionalName is the framework's conventional name for an index or a
// foreign key: {table}_{columns}_{suffix}, lowercased, with - and . replaced
// by _.
func ConventionalName(table string, columns []string, suffix string) string {
	name := strings.ToLower(table + "_" + strings.Join(columns, "_") + "_" + suffix)
	return strings.NewReplacer("-", "_", ".", "_").Replace(name)
}
