package migrationgen

import (
	"fmt"
	"go/format"
	"go/token"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

// MigrationKind says what a migration file creates.
type MigrationKind int

// The kinds of migration file.
const (
	// KindTableMigration creates a table, with its indexes.
	KindTableMigration MigrationKind = iota + 1
	// KindViewMigration creates a view.
	KindViewMigration
	// KindProcedureMigration creates a stored procedure.
	KindProcedureMigration
	// KindForeignKeyMigration adds the foreign keys of a table.
	KindForeignKeyMigration
	// KindSquashedMigration creates everything, in one file.
	KindSquashedMigration
)

// MigrationFile is one generated migration file.
type MigrationFile struct {
	// Filename is the file name, such as 2026_12_02_103000_create_users_table.go.
	Filename string
	// Kind says what the migration creates.
	Kind MigrationKind
	// Object is the table, view or procedure it creates.
	Object string
	// Function is the name of the migration function in the file.
	Function string
	// Contents is the Go source, formatted with gofmt.
	Contents string
}

// Name returns the migration's name, which the migrations table records: the
// file name without .go.
func (f MigrationFile) Name() string { return strings.TrimSuffix(f.Filename, ".go") }

// Note is something the generator could not carry over exactly.
type Note struct {
	// Object is the table, view or procedure.
	Object string
	// Message says what happened.
	Message string
}

// Generation is the generated migrations and the notes about them.
type Generation struct {
	// Package is the package name of the migrations.
	Package string
	// Files are the migration files, in the order they run.
	Files []MigrationFile
	// Notes say what could not be carried over exactly, such as types
	// without a schema builder method.
	Notes []Note
}

// Generator writes migrations for a schema.
type Generator struct {
	options Options
}

// NewGenerator returns a generator with options.
func NewGenerator(options Options) *Generator { return &Generator{options: options} }

// Options returns the generator's options.
func (g *Generator) Options() Options { return g.options }

func (g *Generator) template() string {
	if g.options.Template != "" {
		return g.options.Template
	}
	return DefaultTemplate
}

func (g *Generator) packageName() string {
	if g.options.Package != "" {
		return g.options.Package
	}
	return DefaultPackage
}

// ValidateTemplate checks that the template has the {{ up }} and
// {{ function }} placeholders. The error matches ErrInvalidTemplate.
func ValidateTemplate(template string) error {
	for _, placeholder := range []string{"{{ up }}", "{{ function }}"} {
		if !strings.Contains(template, placeholder) {
			return fmt.Errorf("%w: it has no `%s` placeholder", ErrInvalidTemplate, placeholder)
		}
	}
	return nil
}

// section is one migration's worth of steps before it is written.
type section struct {
	kind   MigrationKind
	object string
	date   time.Time
	steps  []step
	code   codeUse
}

// Generate generates the migrations of every table, view and procedure in
// schema.
func (g *Generator) Generate(schema *Schema) (*Generation, error) {
	if err := g.options.Patterns.Validate(); err != nil {
		return nil, err
	}
	if err := ValidateTemplate(g.template()); err != nil {
		return nil, err
	}

	generation := &Generation{Package: g.packageName()}
	driver := schema.Driver
	var sections []section

	date := g.options.Date
	for i := range schema.Tables {
		table := &schema.Tables[i]
		var code codeUse
		steps := g.tableSteps(driver, table, &code, &generation.Notes)
		sections = append(sections, section{kind: KindTableMigration, object: table.Name, date: date, steps: steps, code: code})
	}

	if !g.options.SkipViews {
		date = date.Add(time.Second)
		for _, view := range schema.Views {
			sections = append(sections, rawSection(KindViewMigration, view.Name, date, view.Definition))
		}
	}
	if !g.options.SkipProcedures {
		date = date.Add(time.Second)
		for _, procedure := range schema.Procedures {
			sections = append(sections, rawSection(KindProcedureMigration, procedure.Name, date, procedure.Definition))
		}
	}
	if !g.options.SkipForeignKeys {
		date = date.Add(time.Second)
		for i := range schema.Tables {
			table := &schema.Tables[i]
			if len(table.ForeignKeys) == 0 {
				continue
			}
			var code codeUse
			steps := g.foreignKeySteps(driver, table, &code, &generation.Notes)
			sections = append(sections, section{kind: KindForeignKeyMigration, object: table.Name, date: date, steps: steps, code: code})
		}
	}

	type pending struct {
		kind     MigrationKind
		object   string
		filename string
		steps    []step
		code     codeUse
	}
	var files []pending
	if g.options.Squash {
		name := schema.Database
		if name == "" {
			name = "database"
		}
		var merged pending
		for _, s := range sections {
			merged.code.merge(s.code)
			merged.steps = append(merged.steps, s.steps...)
		}
		merged.kind, merged.object = KindSquashedMigration, name
		merged.filename = filename(g.options.Patterns.Table, g.options.Date, name)
		files = append(files, merged)
	} else {
		for _, s := range sections {
			pattern := g.options.Patterns.Table
			switch s.kind {
			case KindViewMigration:
				pattern = g.options.Patterns.View
			case KindProcedureMigration:
				pattern = g.options.Patterns.Procedure
			case KindForeignKeyMigration:
				pattern = g.options.Patterns.ForeignKey
			}
			files = append(files, pending{s.kind, s.object, filename(pattern, s.date, s.object), s.steps, s.code})
		}
	}

	used := map[string]bool{}
	for _, name := range g.options.ReservedFunctions {
		used[name] = true
	}
	for _, p := range files {
		function := uniqueFunction(functionName(p.filename), used)
		contents, err := render(g.template(), g.packageName(), function, p.code, p.steps)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", p.filename, err)
		}
		generation.Files = append(generation.Files, MigrationFile{
			Filename: p.filename,
			Kind:     p.kind,
			Object:   p.object,
			Function: function,
			Contents: contents,
		})
	}
	return generation, nil
}

func rawSection(kind MigrationKind, object string, date time.Time, sql string) section {
	var code codeUse
	return section{kind: kind, object: object, date: date, steps: []step{statementStep(sql, &code)}, code: code}
}

// TableMigration generates the migration function body of one table without
// its foreign keys, as a complete file.
func (g *Generator) TableMigration(driver Driver, table *Table) (string, error) {
	var code codeUse
	var notes []Note
	steps := g.tableSteps(driver, table, &code, &notes)
	return render(g.template(), g.packageName(), "createTable", code, steps)
}

// ForeignKeysMigration generates the migration that adds one table's foreign
// keys, as a complete file.
func (g *Generator) ForeignKeysMigration(driver Driver, table *Table) (string, error) {
	var code codeUse
	var notes []Note
	steps := g.foreignKeySteps(driver, table, &code, &notes)
	return render(g.template(), g.packageName(), "addForeignKeys", code, steps)
}

// codeUse records the imports a migration needs.
type codeUse struct {
	schema bool
	db     bool
}

func (c *codeUse) merge(other codeUse) {
	c.schema = c.schema || other.schema
	c.db = c.db || other.db
}

// rawExpression returns db.Raw("..") for a SQL expression. Schema statements
// run as written, so a ? in the expression stays a literal question mark.
func (c *codeUse) rawExpression(expression string) string {
	c.db = true
	return "db.Raw(" + expressionLiteral(expression) + ")"
}

func (c codeUse) imports() string {
	var third []string
	if c.db {
		third = append(third, `"go.laravel.com/db"`)
	}
	if c.schema {
		third = append(third, `"go.laravel.com/schema"`)
	}
	if len(third) == 0 {
		return `import "context"`
	}
	return "import (\n\"context\"\n\n" + strings.Join(third, "\n") + "\n)"
}

// step is one expression in a migration function, optionally run only when
// the table named by guard does not exist.
type step struct {
	expression string
	// result reports that the expression returns (sql.Result, error) instead
	// of error.
	result bool
	// guard is the table that must not exist for the step to run, or "".
	guard string
}

// statementStep runs a statement as written, such as a view's CREATE VIEW.
func statementStep(sql string, code *codeUse) step {
	code.db = true
	return step{expression: "db.Unprepared(ctx, " + sqlLiteral(sql) + ")", result: true}
}

// render writes the migration: the imports and the steps in the template.
func render(template, pkg, function string, code codeUse, steps []step) (string, error) {
	source := strings.NewReplacer(
		"{{ package }}", pkg,
		"{{ use }}", code.imports(),
		"{{ function }}", function,
		"{{ up }}", body(steps),
	).Replace(template)
	formatted, err := format.Source([]byte(source))
	if err != nil {
		return "", fmt.Errorf("%w: %v", ErrFormat, err)
	}
	return string(formatted), nil
}

// body writes the statements of the migration function.
func body(steps []step) string {
	if len(steps) == 0 {
		return "return nil"
	}
	var b strings.Builder
	if len(steps) == 1 && steps[0].guard == "" {
		writeLast(&b, steps[0])
		return b.String()
	}
	last := len(steps) - 1
	for i := 0; i < len(steps); {
		if guard := steps[i].guard; guard != "" {
			// Consecutive steps with the same guard share one if.
			fmt.Fprintf(&b, "if exists, err := schema.HasTable(ctx, %s); err != nil {\nreturn err\n} else if !exists {\n", quote(guard))
			for i < len(steps) && steps[i].guard == guard {
				writeCheck(&b, steps[i])
				i++
			}
			b.WriteString("}\n\n")
			continue
		}
		if i == last {
			writeLast(&b, steps[i])
			return b.String()
		}
		writeCheck(&b, steps[i])
		b.WriteString("\n")
		i++
	}
	b.WriteString("return nil")
	return b.String()
}

func writeLast(b *strings.Builder, s step) {
	if s.result {
		fmt.Fprintf(b, "_, err := %s\nreturn err", s.expression)
		return
	}
	fmt.Fprintf(b, "return %s", s.expression)
}

func writeCheck(b *strings.Builder, s step) {
	if s.result {
		fmt.Fprintf(b, "if _, err := %s; err != nil {\nreturn err\n}\n", s.expression)
		return
	}
	fmt.Fprintf(b, "if err := %s; err != nil {\nreturn err\n}\n", s.expression)
}

// schemaCall is schema.Create or schema.Alter with the blueprint lines.
func schemaCall(method, table string, lines []string) string {
	return "schema." + method + "(ctx, " + quote(table) + ", func(table *schema.Blueprint) {\n" +
		strings.Join(lines, "\n") + "\n})"
}

func (g *Generator) tableSteps(driver Driver, table *Table, code *codeUse, notes *[]Note) []step {
	note := func(message string) {
		*notes = append(*notes, Note{Object: table.Name, Message: message})
	}
	for _, message := range table.Notes {
		note(message)
	}

	rawColumns := map[string]bool{}
	for _, column := range table.Columns {
		if column.Type.Kind == KindRaw {
			rawColumns[column.Name] = true
			note(fmt.Sprintf("column `%s` has the type `%s`, which the schema builder has no method for; it is added with raw SQL",
				column.Name, column.DBType))
		}
	}
	if driver.IsMySQL() {
		for _, column := range table.Columns {
			if column.Type.Kind == KindTimestamp {
				note(fmt.Sprintf("column `%s` is a MySQL `timestamp`; the schema builder's `Timestamp` creates `datetime`", column.Name))
			}
		}
	}

	// The auto-incrementing column is the primary key, so the key needs no
	// index of its own.
	var autoIncrement []string
	for _, column := range table.Columns {
		if column.AutoIncrement && column.Type.IsInteger() {
			autoIncrement = append(autoIncrement, column.Name)
		}
	}
	var indexes []Index
	for _, index := range table.Indexes {
		implied := index.Kind == IndexPrimary && len(autoIncrement) == 1 && equalStrings(index.Columns, autoIncrement)
		if index.Kind == IndexPrimary && len(autoIncrement) > 0 && !implied {
			note("the auto-incrementing column isn't the whole primary key; the schema builder makes it the primary key")
		}
		if implied || (index.Kind == IndexPrimary && len(autoIncrement) > 0) {
			continue
		}
		indexes = append(indexes, index)
	}
	var builderIndexes, lateIndexes []Index
	for _, index := range indexes {
		onRaw := false
		for _, column := range index.Columns {
			if rawColumns[column] {
				onRaw = true
			}
		}
		if onRaw {
			lateIndexes = append(lateIndexes, index)
		} else {
			builderIndexes = append(builderIndexes, index)
		}
	}
	chained := g.chainableIndexes(table, builderIndexes)

	var lines []string
	if g.options.UseDBCollation && driver.IsMySQL() && table.Collation != "" {
		if charset, _, ok := strings.Cut(table.Collation, "_"); ok {
			lines = append(lines, "table.Charset("+quote(charset)+")")
		}
		lines = append(lines, "table.Collation("+quote(table.Collation)+")")
	}
	if table.Comment != "" {
		lines = append(lines, "table.Comment("+quote(table.Comment)+")")
	}
	if len(lines) > 0 {
		lines = append(lines, "")
	}

	var columns []*Column
	for i := range table.Columns {
		if !rawColumns[table.Columns[i].Name] {
			columns = append(columns, &table.Columns[i])
		}
	}
	for i := 0; i < len(columns); {
		column := columns[i]
		if i+1 < len(columns) && isTimestampsPair(column, columns[i+1], chained) {
			lines = append(lines, "table.Timestamps()")
			i += 2
			continue
		}
		lines = append(lines, g.columnLine(driver, column, chained[column.Name], code))
		i++
	}

	var separate []Index
	for _, index := range builderIndexes {
		if !isChained(chained, index) {
			separate = append(separate, index)
		}
	}
	if len(separate) > 0 {
		lines = append(lines, "")
		for _, index := range separate {
			lines = append(lines, g.indexLine(table, index))
		}
	}

	code.schema = true
	steps := []step{{expression: schemaCall("Create", table.Name, lines)}}

	for _, column := range table.Columns {
		if !rawColumns[column.Name] {
			continue
		}
		for _, sql := range rawColumnSQL(driver, table.Name, &column, g.options.UseDBCollation) {
			steps = append(steps, statementStep(sql, code))
		}
	}
	if len(lateIndexes) > 0 {
		var late []string
		for _, index := range lateIndexes {
			late = append(late, g.indexLine(table, index))
		}
		steps = append(steps, step{expression: schemaCall("Alter", table.Name, late)})
	}
	for _, statement := range table.RawStatements {
		steps = append(steps, statementStep(statement, code))
	}

	if g.options.WithHasTable {
		for i := range steps {
			steps[i].guard = table.Name
		}
	}
	return steps
}

func equalStrings(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

// chainableIndexes returns the single-column indexes that chain onto their
// column, such as .Unique(), by column.
func (g *Generator) chainableIndexes(table *Table, indexes []Index) map[string]*Index {
	chained := map[string]*Index{}
	for i := range indexes {
		index := &indexes[i]
		if len(index.Columns) != 1 || index.Algorithm != "" || !g.keepsDefaultIndexName(table, index) {
			continue
		}
		if _, taken := chained[index.Columns[0]]; !taken {
			chained[index.Columns[0]] = index
		}
	}
	return chained
}

func isChained(chained map[string]*Index, index Index) bool {
	for _, c := range chained {
		if c.Kind == index.Kind && c.Name == index.Name && equalStrings(c.Columns, index.Columns) && c.Algorithm == index.Algorithm {
			return true
		}
	}
	return false
}

// keepsDefaultIndexName reports whether the index needs no name in the
// migration: its name is empty or the framework's conventional one, or
// DefaultIndexNames is on.
func (g *Generator) keepsDefaultIndexName(table *Table, index *Index) bool {
	return g.options.DefaultIndexNames ||
		index.Kind == IndexPrimary ||
		index.Name == "" ||
		index.Name == ConventionalName(table.Name, index.Columns, index.Kind.suffix())
}

func (g *Generator) indexLine(table *Table, index Index) string {
	method := "Index"
	switch index.Kind {
	case IndexPrimary:
		method = "Primary"
	case IndexUnique:
		method = "Unique"
	case IndexFullText:
		method = "FullText"
	case IndexSpatial:
		method = "SpatialIndex"
	}
	line := "table." + method + "(" + columnsArgs(index.Columns) + ")"
	if !g.keepsDefaultIndexName(table, &index) {
		line += ".Name(" + quote(index.Name) + ")"
	}
	if index.Algorithm != "" {
		line += ".Algorithm(" + quote(index.Algorithm) + ")"
	}
	return line
}

// isTimestampsPair reports whether created and updated are what Timestamps
// creates: nullable timestamps of the default precision with nothing else
// set.
func isTimestampsPair(created, updated *Column, chained map[string]*Index) bool {
	if created.Name != "created_at" || updated.Name != "updated_at" {
		return false
	}
	plain := func(c *Column) bool {
		return c.Type.Kind == KindTimestamp && hasDefaultPrecision(c.Type) && isPlainNullable(c) && chained[c.Name] == nil
	}
	return plain(created) && plain(updated)
}

// hasDefaultPrecision reports whether a time type has the connection's
// default precision: unknown or six digits.
func hasDefaultPrecision(t ColumnType) bool {
	return t.Precision == NoPrecision || t.Precision == 6
}

// isPlainNullable reports whether the column is nullable and has nothing
// else set, as the framework's shortcut methods create it.
func isPlainNullable(c *Column) bool {
	return c.Nullable && c.Default == nil && c.Comment == "" && c.Generated == nil && !c.OnUpdateCurrent &&
		c.Collation == "" && c.Charset == ""
}

func (g *Generator) columnLine(driver Driver, column *Column, chained *Index, code *codeUse) string {
	name := quote(column.Name)
	var modifiers []string
	var call string
	shortcut := false

	switch column.Type.Kind {
	case KindInteger:
		size := column.Type.Size
		switch {
		case column.AutoIncrement && driver.SupportsUnsigned() && !column.Unsigned:
			modifiers = append(modifiers, "AutoIncrement()")
			call = integerMethod(size) + "(" + name + ")"
		case column.AutoIncrement && column.Name == "id" && (size == SizeBig || driver == SQLite):
			call, shortcut = "ID()", true
		case column.AutoIncrement:
			call = incrementsMethod(size) + "(" + name + ")"
		default:
			if column.Unsigned && driver.SupportsUnsigned() {
				modifiers = append(modifiers, "Unsigned()")
			}
			call = integerMethod(size) + "(" + name + ")"
		}
	case KindString, KindChar:
		method := "String"
		if column.Type.Kind == KindChar {
			method = "Char"
		}
		if column.Type.Kind == KindString && column.Name == "remember_token" && column.Type.Length == 100 &&
			isPlainNullable(column) && chained == nil {
			call, shortcut = "RememberToken()", true
			break
		}
		if column.Type.Length != 255 {
			modifiers = append(modifiers, "Length("+strconv.Itoa(column.Type.Length)+")")
		}
		call = method + "(" + name + ")"
	case KindText:
		call = map[Size]string{SizeTiny: "TinyText", SizeRegular: "Text", SizeMedium: "MediumText", SizeLong: "LongText"}[column.Type.Size] +
			"(" + name + ")"
	case KindFloat:
		if column.Type.Bits != 53 {
			modifiers = append(modifiers, "Precision("+strconv.Itoa(column.Type.Bits)+")")
		}
		call = "Float(" + name + ")"
	case KindDouble:
		call = "Double(" + name + ")"
	case KindDecimal:
		call = fmt.Sprintf("Decimal(%s, %d, %d)", name, column.Type.Total, column.Type.Places)
	case KindBoolean:
		call = "Boolean(" + name + ")"
	case KindEnum:
		call = "Enum(" + name + ", " + valuesArgs(column.Type.Values) + ")"
	case KindSet:
		call = "Set(" + name + ", " + valuesArgs(column.Type.Values) + ")"
	case KindJSON:
		call = "JSON(" + name + ")"
	case KindJSONB:
		call = "JSONB(" + name + ")"
	case KindDate:
		call = "Date(" + name + ")"
	case KindDateTime:
		pushPrecision(&modifiers, column.Type)
		call = "DateTime(" + name + ")"
	case KindTime:
		pushPrecision(&modifiers, column.Type)
		method := "Time"
		if column.Type.TimeZone {
			method = "TimeTZ"
		}
		call = method + "(" + name + ")"
	case KindTimestamp:
		if column.Name == "deleted_at" && hasDefaultPrecision(column.Type) && isPlainNullable(column) && chained == nil {
			call, shortcut = "SoftDeletes()", true
			break
		}
		pushPrecision(&modifiers, column.Type)
		call = "Timestamp(" + name + ")"
	case KindYear:
		call = "Year(" + name + ")"
	case KindBinary:
		if column.Type.Length > 0 {
			modifiers = append(modifiers, "Length("+strconv.Itoa(column.Type.Length)+")")
			if column.Type.Fixed {
				modifiers = append(modifiers, "Fixed()")
			}
		}
		call = "Binary(" + name + ")"
	case KindUUID:
		call = "UUID(" + name + ")"
	case KindGeometry:
		call = "Geometry(" + name + ")"
	case KindGeography:
		call = "Geography(" + name + ")"
	case KindVector:
		call = fmt.Sprintf("Vector(%s, %d)", name, column.Type.Length)
	default:
		call = "String(" + name + ")"
	}

	if shortcut {
		// The shortcut methods that add a plain nullable column return
		// nothing, so no modifier follows them. ID() is the exception.
		if call != "ID()" {
			return "table." + call
		}
	}

	if g.options.UseDBCollation && column.Type.IsTextual() {
		if driver.IsMySQL() && column.Charset != "" {
			modifiers = append(modifiers, "Charset("+quote(column.Charset)+")")
		}
		if column.Collation != "" {
			modifiers = append(modifiers, "Collation("+quote(column.Collation)+")")
		}
	}
	if column.Nullable && column.Generated == nil && !shortcut {
		modifiers = append(modifiers, "Nullable()")
	}
	if column.Generated == nil && column.Default != nil {
		modifiers = append(modifiers, defaultModifier(driver, column.Type, column.Default, code))
	}
	if column.OnUpdateCurrent && column.Type.IsTemporal() {
		modifiers = append(modifiers, "UseCurrentOnUpdate()")
	}
	if column.Generated != nil {
		if column.Generated.Stored {
			modifiers = append(modifiers, "StoredAs("+expressionLiteral(column.Generated.Expression)+")")
		} else {
			modifiers = append(modifiers, "VirtualAs("+expressionLiteral(column.Generated.Expression)+")")
		}
	}
	if chained != nil {
		modifiers = append(modifiers, map[IndexKind]string{
			IndexPrimary:  "Primary()",
			IndexUnique:   "Unique()",
			IndexPlain:    "Index()",
			IndexFullText: "FullText()",
			IndexSpatial:  "SpatialIndex()",
		}[chained.Kind])
	}
	if column.Comment != "" {
		modifiers = append(modifiers, "Comment("+quote(column.Comment)+")")
	}

	line := "table." + call
	for _, modifier := range modifiers {
		line += "." + modifier
	}
	return line
}

func pushPrecision(modifiers *[]string, t ColumnType) {
	if !hasDefaultPrecision(t) {
		*modifiers = append(*modifiers, "Precision("+strconv.Itoa(t.Precision)+")")
	}
}

func integerMethod(size Size) string {
	switch size {
	case SizeTiny:
		return "TinyInteger"
	case SizeSmall:
		return "SmallInteger"
	case SizeMedium:
		return "MediumInteger"
	case SizeBig:
		return "BigInteger"
	}
	return "Integer"
}

func incrementsMethod(size Size) string {
	switch size {
	case SizeTiny:
		return "TinyIncrements"
	case SizeSmall:
		return "SmallIncrements"
	case SizeMedium:
		return "MediumIncrements"
	case SizeBig:
		return "BigIncrements"
	}
	return "Increments"
}

// defaultModifier writes .Default(..) or .UseCurrent() for a default.
func defaultModifier(driver Driver, typ ColumnType, value *DefaultValue, code *codeUse) string {
	switch value.Kind {
	case DefaultInteger:
		if n, err := strconv.ParseInt(value.Text, 10, 64); err == nil && strconv.FormatInt(n, 10) == value.Text {
			if n >= -1<<31 && n < 1<<31 {
				return "Default(" + value.Text + ")"
			}
			return "Default(int64(" + value.Text + "))"
		}
		return "Default(" + quote(value.Text) + ")"
	case DefaultFloat:
		if !typ.IsTextual() {
			if f, err := strconv.ParseFloat(value.Text, 64); err == nil && fmt.Sprint(f) == value.Text && strings.Contains(value.Text, ".") {
				return "Default(" + value.Text + ")"
			}
		}
		return "Default(" + quote(value.Text) + ")"
	case DefaultBoolean:
		return "Default(" + strconv.FormatBool(value.Bool) + ")"
	case DefaultText:
		return "Default(" + quote(value.Text) + ")"
	case DefaultCurrentTimestamp:
		switch typ.Kind {
		case KindDate, KindDateTime, KindTimestamp:
			return "UseCurrent()"
		case KindTime:
			return "Default(" + code.rawExpression("CURRENT_TIME") + ")"
		}
		return "Default(" + code.rawExpression("CURRENT_TIMESTAMP") + ")"
	}
	// SQLite and MySQL accept an expression as a default only in parentheses.
	expression := value.Text
	if driver != Postgres && stripOuterParens(expression) == strings.TrimSpace(expression) {
		expression = "(" + expression + ")"
	}
	return "Default(" + code.rawExpression(expression) + ")"
}

func (g *Generator) foreignKeySteps(driver Driver, table *Table, code *codeUse, notes *[]Note) []step {
	var lines []string
	var raw []step
	for _, key := range table.ForeignKeys {
		if key.OnDelete == SetDefault || key.OnUpdate == SetDefault {
			if driver == SQLite {
				*notes = append(*notes, Note{Object: table.Name, Message: fmt.Sprintf(
					"foreign key on `%s` uses SET DEFAULT, which the schema builder can't create on SQLite; the action is left out",
					strings.Join(key.Columns, ", "))})
				if key.OnDelete == SetDefault {
					key.OnDelete = NoAction
				}
				if key.OnUpdate == SetDefault {
					key.OnUpdate = NoAction
				}
			} else {
				raw = append(raw, statementStep(g.rawForeignKeySQL(driver, table, key), code))
				continue
			}
		}
		lines = append(lines, g.foreignKeyLine(table, key))
	}
	var steps []step
	if len(lines) > 0 {
		code.schema = true
		steps = append(steps, step{expression: schemaCall("Alter", table.Name, lines)})
	}
	return append(steps, raw...)
}

func (g *Generator) foreignKeyLine(table *Table, key ForeignKey) string {
	line := "table.Foreign(" + columnsArgs(key.Columns) + ").References(" + quote(key.ForeignTable) + ", " + columnsArgs(key.ForeignColumns) + ")"
	if key.Name != "" && !g.options.DefaultFKNames && key.Name != ConventionalName(table.Name, key.Columns, "foreign") {
		line += ".Name(" + quote(key.Name) + ")"
	}
	switch key.OnDelete {
	case Cascade:
		line += ".CascadeOnDelete()"
	case Restrict:
		line += ".RestrictOnDelete()"
	case SetNull:
		line += ".NullOnDelete()"
	}
	switch key.OnUpdate {
	case Cascade:
		line += ".CascadeOnUpdate()"
	case Restrict:
		line += ".RestrictOnUpdate()"
	case SetNull:
		line += ".NullOnUpdate()"
	}
	return line
}

// rawForeignKeySQL writes the ALTER TABLE that adds a foreign key with a
// SET DEFAULT action, which the schema builder has no method for.
func (g *Generator) rawForeignKeySQL(driver Driver, table *Table, key ForeignKey) string {
	name := key.Name
	if name == "" || g.options.DefaultFKNames {
		name = ConventionalName(table.Name, key.Columns, "foreign")
	}
	quoteAll := func(names []string) string {
		quoted := make([]string, len(names))
		for i, n := range names {
			quoted[i] = driver.Quote(n)
		}
		return strings.Join(quoted, ", ")
	}
	sql := fmt.Sprintf("ALTER TABLE %s ADD CONSTRAINT %s FOREIGN KEY (%s) REFERENCES %s (%s)",
		driver.QuoteQualified(table.Name), driver.Quote(name), quoteAll(key.Columns),
		driver.QuoteQualified(key.ForeignTable), quoteAll(key.ForeignColumns))
	if key.OnDelete != NoAction {
		sql += " ON DELETE " + key.OnDelete.SQL()
	}
	if key.OnUpdate != NoAction {
		sql += " ON UPDATE " + key.OnUpdate.SQL()
	}
	return sql
}

// rawColumnSQL returns the SQL that adds a column whose type the schema
// builder has no method for.
func rawColumnSQL(driver Driver, table string, column *Column, collation bool) []string {
	tableName := driver.QuoteQualified(table)
	sql := fmt.Sprintf("ALTER TABLE %s ADD COLUMN %s %s", tableName, driver.Quote(column.Name), column.DBType)
	if collation && column.Collation != "" {
		if driver.IsMySQL() {
			sql += " COLLATE " + column.Collation
		} else {
			sql += " COLLATE " + driver.Quote(column.Collation)
		}
	}
	switch {
	case column.Generated != nil && column.Generated.Stored:
		sql += " GENERATED ALWAYS AS (" + column.Generated.Expression + ") STORED"
	case column.Generated != nil:
		sql += " GENERATED ALWAYS AS (" + column.Generated.Expression + ") VIRTUAL"
	default:
		if !column.Nullable {
			sql += " NOT NULL"
		}
		if column.RawDefault != nil && !(driver == MariaDB && strings.EqualFold(*column.RawDefault, "null")) {
			def := *column.RawDefault
			if driver == MySQL && !strings.HasPrefix(def, "(") && column.Default != nil && column.Default.Kind == DefaultText {
				def = "'" + strings.ReplaceAll(def, "'", "''") + "'"
			}
			sql += " DEFAULT " + def
		}
	}
	switch {
	case column.Comment != "" && driver.IsMySQL():
		return []string{sql + " COMMENT '" + strings.ReplaceAll(column.Comment, "'", "''") + "'"}
	case column.Comment != "" && driver == Postgres:
		return []string{sql, fmt.Sprintf("COMMENT ON COLUMN %s.%s IS '%s'", tableName, driver.Quote(column.Name),
			strings.ReplaceAll(column.Comment, "'", "''"))}
	}
	return []string{sql}
}

// columnsArgs writes the arguments of a variadic column list: "a" or "a", "b".
func columnsArgs(columns []string) string {
	quoted := make([]string, len(columns))
	for i, column := range columns {
		quoted[i] = quote(column)
	}
	return strings.Join(quoted, ", ")
}

// valuesArgs writes the values of an Enum or Set as variadic arguments.
func valuesArgs(values []string) string { return columnsArgs(values) }

// quote is a Go string literal.
func quote(text string) string { return strconv.Quote(text) }

// expressionLiteral is a Go string literal for a one-line SQL expression: a
// raw string when it holds quotes or backslashes, so it stays readable.
func expressionLiteral(text string) string {
	if strings.ContainsAny(text, "\"\\") && !strings.ContainsAny(text, "`\r\n\x00") && utf8.ValidString(text) {
		return "`" + text + "`"
	}
	return strconv.Quote(text)
}

// sqlLiteral is a Go string literal for SQL: a raw string when possible, so
// multi-line statements stay readable.
func sqlLiteral(text string) string {
	if strings.ContainsAny(text, "\r\x00") || !utf8.ValidString(text) {
		return strconv.Quote(text)
	}
	if !strings.Contains(text, "`") {
		return "`" + text + "`"
	}
	if !strings.Contains(text, "\n") {
		// MySQL quotes names with backticks; a one-line statement stays
		// readable as an ordinary string.
		return strconv.Quote(text)
	}
	// A raw string cannot hold a backtick, so join the pieces around them.
	var parts []string
	for i, piece := range strings.Split(text, "`") {
		if i > 0 {
			parts = append(parts, `"`+"`"+`"`)
		}
		if piece != "" {
			parts = append(parts, "`"+piece+"`")
		}
	}
	return strings.Join(parts, " + ")
}

var datePrefix = regexp.MustCompile(`^\d{4}_\d{2}_\d{2}_\d{6}_`)

// filename returns the file name for pattern, date and the object name.
func filename(pattern string, date time.Time, name string) string {
	safe := strings.Map(func(r rune) rune {
		if r < unicode.MaxASCII && (unicode.IsLetter(r) || unicode.IsDigit(r) || r == '_') {
			return r
		}
		return '_'
	}, name)
	file := strings.NewReplacer("[datetime]", date.Format(DatetimeLayout), "[name]", safe).Replace(pattern)
	// Go builds a file whose name ends in _test.go only for tests.
	if strings.HasSuffix(file, "_test.go") {
		file = strings.TrimSuffix(file, ".go") + "_migration.go"
	}
	return file
}

// functionName returns the name of the migration function for a file: the
// file name without its date and extension, in camel case, as make:migration
// names it.
func functionName(file string) string {
	name := datePrefix.ReplaceAllString(strings.TrimSuffix(file, ".go"), "")
	words := strings.FieldsFunc(name, func(r rune) bool { return !(unicode.IsLetter(r) || unicode.IsDigit(r)) })
	var b strings.Builder
	for i, word := range words {
		runes := []rune(word)
		if i == 0 {
			runes[0] = unicode.ToLower(runes[0])
		} else {
			runes[0] = unicode.ToUpper(runes[0])
		}
		b.WriteString(string(runes))
	}
	function := b.String()
	if function == "" || unicode.IsDigit([]rune(function)[0]) || token.IsKeyword(function) || function == "init" || function == "main" {
		runes := []rune(function)
		if len(runes) > 0 {
			runes[0] = unicode.ToUpper(runes[0])
		}
		function = "migrate" + string(runes)
	}
	return function
}

// uniqueFunction returns name, or name with a number when it is used.
func uniqueFunction(name string, used map[string]bool) string {
	candidate := name
	for n := 2; used[candidate]; n++ {
		candidate = name + strconv.Itoa(n)
	}
	used[candidate] = true
	return candidate
}
