package migrationgen

import (
	"context"
	"fmt"
	"sort"
	"strconv"
	"strings"
)

// SQLite introspection reads sqlite_master and the pragma_table_xinfo,
// pragma_index_list, pragma_index_info and pragma_foreign_key_list
// functions. SQLite keeps no catalog of check constraints, generated
// expressions, collations or autoincrement, so these come from the table's
// create table statement, which ColumnDefinitions splits into one definition
// per column.

// The SQLite catalog queries. Every value is selected as text. Queries with a
// ? bind the table name.
const (
	// SQLiteTablesQuery lists the tables of the main database with their
	// create table statements.
	SQLiteTablesQuery = "select name, sql from sqlite_master where type = 'table' " +
		"and name not like 'sqlite\\_%' escape '\\' order by name"

	// SQLiteColumnsQuery lists a table's columns, including generated ones.
	SQLiteColumnsQuery = `select name, type, cast("notnull" as text) as "notnull", dflt_value, ` +
		`cast(pk as text) as pk, cast(hidden as text) as hidden from pragma_table_xinfo(?) order by cid`

	// SQLiteIndexesQuery lists a table's indexes with their columns and
	// create index statements.
	SQLiteIndexesQuery = `select l.name as name, cast(l."unique" as text) as is_unique, l.origin as origin, ` +
		`cast(l.partial as text) as partial, ` +
		`(select group_concat(coalesce(i.name, ''), ',') from (select name from pragma_index_info(l.name) order by seqno) i) ` +
		`as columns, (select m.sql from sqlite_master m where m.type = 'index' and m.name = l.name) as sql ` +
		`from pragma_index_list(?) l order by l.name`

	// SQLiteForeignKeysQuery lists a table's foreign keys, one row per
	// column, in declaration order.
	SQLiteForeignKeysQuery = `select cast(id as text) as id, cast(seq as text) as seq, "table" as foreign_table, ` +
		`"from" as column_name, "to" as foreign_column, on_update, on_delete ` +
		`from pragma_foreign_key_list(?) order by id desc, seq`

	// SQLiteViewsQuery lists the views with their create view statements.
	SQLiteViewsQuery = "select name, sql from sqlite_master where type = 'view' order by name"
)

func introspectSQLite(ctx context.Context, db Database, options IntrospectOptions) (*Schema, error) {
	schema := &Schema{Driver: SQLite, Database: "main"}

	tables, err := db.Select(ctx, SQLiteTablesQuery)
	if err != nil {
		return nil, err
	}
	var virtual []string
	for _, row := range tables {
		if isVirtualTable(row.Str("sql")) {
			virtual = append(virtual, row.Str("name"))
		}
	}
	for _, row := range tables {
		name, err := row.Text("name")
		if err != nil {
			return nil, err
		}
		if !options.Selects(name) || isShadowTable(name, virtual) {
			continue
		}
		sql := row.Str("sql")
		if isVirtualTable(sql) {
			table := NewTable(name)
			table.RawStatements = append(table.RawStatements, sql)
			table.Notes = append(table.Notes, "virtual table, created with raw SQL")
			schema.Tables = append(schema.Tables, table)
			continue
		}
		columns, err := db.Select(ctx, SQLiteColumnsQuery, name)
		if err != nil {
			return nil, err
		}
		indexes, err := db.Select(ctx, SQLiteIndexesQuery, name)
		if err != nil {
			return nil, err
		}
		foreignKeys, err := db.Select(ctx, SQLiteForeignKeysQuery, name)
		if err != nil {
			return nil, err
		}
		table, err := SQLiteTable(name, sql, columns, indexes, foreignKeys)
		if err != nil {
			return nil, err
		}
		schema.Tables = append(schema.Tables, table)
	}

	if options.Views {
		views, err := db.Select(ctx, SQLiteViewsQuery)
		if err != nil {
			return nil, err
		}
		for _, row := range views {
			name, err := row.Text("name")
			if err != nil {
				return nil, err
			}
			if !options.Selects(name) {
				continue
			}
			definition, err := row.Text("sql")
			if err != nil {
				return nil, err
			}
			schema.Views = append(schema.Views, View{Name: name, Definition: definition})
		}
	}
	return schema, nil
}

func isVirtualTable(sql string) bool {
	sql = strings.TrimLeft(sql, " \t\r\n")
	return len(sql) >= 20 && strings.EqualFold(sql[:20], "create virtual table")
}

// isShadowTable reports whether name is a table that an FTS or R-Tree
// virtual table creates for itself, such as docs_content.
func isShadowTable(name string, virtual []string) bool {
	for _, table := range virtual {
		if len(name) > len(table)+1 && strings.HasPrefix(name, table) && name[len(table)] == '_' {
			return true
		}
	}
	return false
}

// SQLiteTable builds a table from its create table statement and the rows of
// SQLiteColumnsQuery, SQLiteIndexesQuery and SQLiteForeignKeysQuery.
func SQLiteTable(name, sql string, columns, indexes, foreignKeys []Row) (Table, error) {
	definitions := ColumnDefinitions(sql)
	table := NewTable(name)

	type keyPart struct {
		position int
		column   string
	}
	var primary []keyPart
	for _, row := range columns {
		columnName, err := row.Text("name")
		if err != nil {
			return table, err
		}
		declared := row.Str("type")
		lower := strings.ToLower(columnName)
		definition, hasDefinition := definitions.Columns[lower]
		pk, _ := strconv.Atoi(row.Str("pk"))
		if pk > 0 {
			primary = append(primary, keyPart{pk, columnName})
		}

		typ, _ := MapType(SQLite, declared)
		if typ.Kind == KindString || typ.Kind == KindChar {
			if values, ok := definitions.Enums[lower]; ok {
				typ = Enum(values...)
			}
		}

		column := NewColumn(columnName, typ)
		column.DBType = declared
		column.Nullable = !row.Flag("notnull")
		if raw, ok := row.Get("dflt_value"); ok {
			column.RawDefault = &raw
			if parsed := parseSQLiteDefault(raw); parsed != nil {
				column.Default = fitDefault(column.Type, parsed)
			}
		}
		if hasDefinition {
			column.Collation = definition.Collation
			if definition.Generated != "" {
				switch row.Str("hidden") {
				case "2":
					column.Generated = &Generated{Expression: definition.Generated}
				case "3":
					column.Generated = &Generated{Expression: definition.Generated, Stored: true}
				}
			}
		}
		if column.Generated != nil {
			column.Nullable = false
		}
		table.Columns = append(table.Columns, column)
	}

	sort.SliceStable(primary, func(i, j int) bool { return primary[i].position < primary[j].position })
	if len(primary) == 1 {
		only := primary[0].column
		autoincrement := definitions.Columns[strings.ToLower(only)].Autoincrement
		if column := table.Column(only); column != nil && autoincrement && column.Type.IsInteger() {
			column.AutoIncrement = true
		}
	}
	if len(primary) > 0 {
		index := Index{Kind: IndexPrimary}
		for _, part := range primary {
			index.Columns = append(index.Columns, part.column)
		}
		table.Indexes = append(table.Indexes, index)
	}

	for _, row := range indexes {
		indexName, err := row.Text("name")
		if err != nil {
			return table, err
		}
		origin := row.Str("origin")
		if origin == "" {
			origin = "c"
		}
		if origin == "pk" {
			continue
		}
		cols := strings.Split(row.Str("columns"), ",")
		expression := false
		for _, column := range cols {
			if column == "" {
				expression = true
			}
		}
		if expression || row.Flag("partial") {
			if sql, ok := row.Get("sql"); ok {
				table.RawStatements = append(table.RawStatements, sql)
				table.Notes = append(table.Notes, fmt.Sprintf("index `%s` has expressions or a condition, created with raw SQL", indexName))
			} else {
				table.Notes = append(table.Notes, fmt.Sprintf("index `%s` has expressions and was skipped", indexName))
			}
			continue
		}
		kind := IndexPlain
		if row.Flag("is_unique") {
			kind = IndexUnique
		}
		index := Index{Columns: cols, Kind: kind}
		// An inline unique constraint's index is named sqlite_autoindex_*.
		if origin != "u" {
			index.Name = indexName
		}
		table.Indexes = append(table.Indexes, index)
	}

	keys, err := sqliteForeignKeys(foreignKeys)
	if err != nil {
		return table, err
	}
	table.ForeignKeys = keys
	return table, nil
}

func sqliteForeignKeys(rows []Row) ([]ForeignKey, error) {
	type entry struct {
		id  string
		key *ForeignKey
	}
	var keys []entry
	for _, row := range rows {
		id, err := row.Text("id")
		if err != nil {
			return nil, err
		}
		column, err := row.Text("column_name")
		if err != nil {
			return nil, err
		}
		foreignColumn, ok := row.Get("foreign_column")
		if !ok {
			foreignColumn = "id"
		}
		found := false
		for _, existing := range keys {
			if existing.id == id {
				existing.key.Columns = append(existing.key.Columns, column)
				existing.key.ForeignColumns = append(existing.key.ForeignColumns, foreignColumn)
				found = true
				break
			}
		}
		if found {
			continue
		}
		foreignTable, err := row.Text("foreign_table")
		if err != nil {
			return nil, err
		}
		key := NewForeignKey([]string{column}, foreignTable, []string{foreignColumn})
		key.OnUpdate, _ = ParseReferentialAction(row.Str("on_update"))
		key.OnDelete, _ = ParseReferentialAction(row.Str("on_delete"))
		keys = append(keys, entry{id, &key})
	}
	out := make([]ForeignKey, 0, len(keys))
	for _, e := range keys {
		out = append(out, *e.key)
	}
	return out, nil
}

// parseSQLiteDefault parses a SQLite dflt_value, which is the default as
// written in create table. It returns nil for no default.
func parseSQLiteDefault(text string) *DefaultValue {
	trimmed := strings.TrimSpace(text)
	if strings.EqualFold(trimmed, "null") {
		return nil
	}
	if value, ok := UnquoteLiteral(trimmed); ok {
		return TextDefault(value)
	}
	if number, ok := parseNumber(trimmed); ok {
		return number
	}
	switch strings.ToLower(trimmed) {
	case "true":
		return BoolDefault(true)
	case "false":
		return BoolDefault(false)
	}
	expression := stripOuterParens(trimmed)
	if isCurrentTime(expression) && !strings.ContainsAny(expression, "',") {
		return CurrentTimestampDefault()
	}
	if value, ok := UnquoteLiteral(expression); ok {
		return TextDefault(value)
	}
	return ExpressionDefault(expression)
}

// ColumnSQL is what a column's definition in create table says beyond its
// type.
type ColumnSQL struct {
	// Autoincrement reports whether the column is autoincrement.
	Autoincrement bool
	// Collation is the collate name.
	Collation string
	// Generated is the expression of generated always as (..).
	Generated string
}

// Definitions are the column definitions of a create table statement, by
// lowercased column name, and the values of check (column in (..))
// constraints, by lowercased column name.
type Definitions struct {
	// Columns holds each column's definition.
	Columns map[string]ColumnSQL
	// Enums holds each column's allowed values.
	Enums map[string][]string
}

// ColumnDefinitions splits a create table statement into its column
// definitions and check constraints.
func ColumnDefinitions(sql string) Definitions {
	definitions := Definitions{Columns: map[string]ColumnSQL{}, Enums: map[string][]string{}}
	open := strings.IndexByte(sql, '(')
	if open < 0 {
		return definitions
	}
	closing := strings.LastIndexByte(sql, ')')
	if closing < 0 {
		closing = len(sql)
	}
	if closing <= open {
		return definitions
	}
	for _, part := range SplitTopLevel(sql[open+1:closing], ',') {
		part = strings.TrimSpace(part)
		masked := strings.ToLower(maskQuotes(part))
		first := ""
		if fields := strings.Fields(masked); len(fields) > 0 {
			first = fields[0]
		}
		switch first {
		case "constraint", "primary", "unique", "check", "foreign":
			if column, values, ok := checkInList(part, masked); ok {
				definitions.Enums[strings.ToLower(column)] = values
			}
			continue
		}
		name, restStart, ok := identifier(part)
		if !ok {
			continue
		}
		rest := part[restStart:]
		restMasked := masked[restStart:]
		key := strings.ToLower(name)
		if column, values, ok := checkInList(rest, restMasked); ok && strings.EqualFold(column, name) {
			definitions.Enums[key] = values
		}
		definitions.Columns[key] = ColumnSQL{
			Autoincrement: hasWord(restMasked, "autoincrement"),
			Collation:     wordAfter(rest, restMasked, "collate"),
			Generated:     generatedExpression(rest, restMasked),
		}
	}
	return definitions
}

// maskQuotes replaces the text inside quotes with spaces, keeping byte
// positions, so keyword searches skip string literals and quoted names.
func maskQuotes(text string) string {
	masked := make([]byte, len(text))
	var quote byte
	for i := 0; i < len(text); i++ {
		ch := text[i]
		switch {
		case quote != 0 && ch == quote:
			quote = 0
			masked[i] = ch
		case quote != 0:
			masked[i] = ' '
		default:
			if ch == '\'' || ch == '"' || ch == '`' {
				quote = ch
			} else if ch == '[' {
				quote = ']'
			}
			masked[i] = ch
		}
	}
	return string(masked)
}

// identifier reads a quoted or bare identifier at the start of text, and
// where the rest begins.
func identifier(text string) (string, int, bool) {
	if text == "" {
		return "", 0, false
	}
	var closing byte
	switch text[0] {
	case '"':
		closing = '"'
	case '`':
		closing = '`'
	case '[':
		closing = ']'
	default:
		end := strings.IndexAny(text, " \t\r\n")
		if end < 0 {
			end = len(text)
		}
		return text[:end], end, true
	}
	var name strings.Builder
	inner := text[1:]
	for i := 0; i < len(inner); i++ {
		ch := inner[i]
		if ch == closing {
			if closing != ']' && i+1 < len(inner) && inner[i+1] == closing {
				name.WriteByte(ch)
				i++
				continue
			}
			return name.String(), i + 2, true
		}
		name.WriteByte(ch)
	}
	return "", 0, false
}

// hasWord reports whether word appears as a whole word in the masked,
// lowercased text.
func hasWord(masked, word string) bool { return wordPosition(masked, word) >= 0 }

func wordPosition(masked, word string) int {
	from := 0
	for {
		found := strings.Index(masked[from:], word)
		if found < 0 {
			return -1
		}
		start := from + found
		end := start + len(word)
		before := start == 0 || !isWordByte(masked[start-1])
		after := end == len(masked) || !isWordByte(masked[end])
		if before && after {
			return start
		}
		from = end
	}
}

func isWordByte(b byte) bool {
	return b >= 'a' && b <= 'z' || b >= 'A' && b <= 'Z' || b >= '0' && b <= '9' || b == '_'
}

// wordAfter returns the identifier after keyword, such as the collation name
// after collate.
func wordAfter(original, masked, keyword string) string {
	position := wordPosition(masked, keyword)
	if position < 0 {
		return ""
	}
	rest := strings.TrimLeft(original[position+len(keyword):], " \t\r\n")
	name, _, ok := identifier(rest)
	if !ok {
		return ""
	}
	return name
}

// generatedExpression returns the expression of generated always as (..) or
// the shorter as (..).
func generatedExpression(original, masked string) string {
	start := wordPosition(masked, "as")
	if start < 0 {
		return ""
	}
	after := start + 2
	offset := strings.IndexByte(masked[after:], '(')
	if offset < 0 {
		return ""
	}
	open := after + offset
	if strings.TrimSpace(masked[after:open]) != "" {
		return ""
	}
	closing, ok := matchingMasked(masked, open)
	if !ok {
		return ""
	}
	return strings.TrimSpace(original[open+1 : closing])
}

// matchingMasked returns the index of the parenthesis that closes the one at
// open, in masked text.
func matchingMasked(masked string, open int) (int, bool) {
	depth := 0
	for i := open; i < len(masked); i++ {
		switch masked[i] {
		case '(':
			depth++
		case ')':
			depth--
			if depth == 0 {
				return i, true
			}
			if depth < 0 {
				return 0, false
			}
		}
	}
	return 0, false
}

// checkInList returns the column and values of check (column in ('a', 'b')).
func checkInList(original, masked string) (string, []string, bool) {
	position := wordPosition(masked, "check")
	if position < 0 {
		return "", nil, false
	}
	start := position + len("check")
	offset := strings.IndexByte(masked[start:], '(')
	if offset < 0 {
		return "", nil, false
	}
	open := start + offset
	closing, ok := matchingMasked(masked, open)
	if !ok {
		return "", nil, false
	}
	inner := strings.TrimSpace(original[open+1 : closing])
	column, restStart, ok := identifier(inner)
	if !ok {
		return "", nil, false
	}
	rest := strings.TrimLeft(inner[restStart:], " \t\r\n")
	lower := strings.ToLower(rest)
	if !strings.HasPrefix(lower, "in") {
		return "", nil, false
	}
	list := strings.TrimLeft(rest[2:], " \t\r\n")
	if !strings.HasPrefix(list, "(") {
		return "", nil, false
	}
	parsed := ParseTypeName("in" + list)
	values, ok := LiteralList(parsed.Args)
	if !ok || len(values) == 0 {
		return "", nil, false
	}
	return column, values, true
}
