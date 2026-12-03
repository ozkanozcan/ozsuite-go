package migrationgen

import (
	"context"
	"fmt"
	"strings"
)

// MySQL and MariaDB introspection reads information_schema and SHOW CREATE
// PROCEDURE. The queries read the connection's current database. Every
// value is cast to char, because some information_schema columns are binary
// strings on MySQL 8.

// The MySQL and MariaDB catalog queries. Queries with a ? bind the table
// name.
const (
	// MySQLDatabaseQuery reads the current database's name.
	MySQLDatabaseQuery = "select cast(database() as char) as name"

	// MySQLTablesQuery lists the base tables of the current database.
	MySQLTablesQuery = "select cast(table_name as char) as name, cast(table_comment as char) as comment, " +
		"cast(table_collation as char) as collation from information_schema.tables " +
		"where table_schema = database() and table_type in ('BASE TABLE', 'SYSTEM VERSIONED') order by table_name"

	// MySQLColumnsQuery lists a table's columns.
	MySQLColumnsQuery = "select cast(column_name as char) as name, cast(column_type as char) as column_type, " +
		"cast(is_nullable as char) as is_nullable, cast(column_default as char) as column_default, " +
		"cast(extra as char) as extra, cast(column_comment as char) as comment, cast(collation_name as char) as collation, " +
		"cast(character_set_name as char) as charset, cast(generation_expression as char) as generation_expression " +
		"from information_schema.columns where table_schema = database() and table_name = ? order by ordinal_position"

	// MySQLIndexesQuery lists a table's indexes, one row per index.
	MySQLIndexesQuery = "select cast(index_name as char) as name, " +
		"cast(group_concat(coalesce(column_name, '') order by seq_in_index separator ',') as char) as columns, " +
		"cast(min(non_unique) as char) as non_unique, cast(max(index_type) as char) as index_type, " +
		"cast(max(sub_part) as char) as sub_part from information_schema.statistics " +
		"where table_schema = database() and table_name = ? group by index_name order by index_name"

	// MySQLForeignKeysQuery lists a table's foreign keys, one row per
	// constraint.
	MySQLForeignKeysQuery = "select cast(kc.constraint_name as char) as name, " +
		"cast(group_concat(kc.column_name order by kc.ordinal_position separator ',') as char) as columns, " +
		"cast(kc.referenced_table_name as char) as foreign_table, " +
		"cast(group_concat(kc.referenced_column_name order by kc.ordinal_position separator ',') as char) as foreign_columns, " +
		"cast(rc.update_rule as char) as on_update, cast(rc.delete_rule as char) as on_delete " +
		"from information_schema.key_column_usage kc join information_schema.referential_constraints rc " +
		"on rc.constraint_schema = kc.constraint_schema and rc.constraint_name = kc.constraint_name " +
		"where kc.table_schema = database() and kc.table_name = ? and kc.referenced_table_name is not null " +
		"group by kc.constraint_name, kc.referenced_table_name, rc.update_rule, rc.delete_rule order by kc.constraint_name"

	// MariaDBChecksQuery lists a MariaDB table's check constraints, which
	// hold json_valid for json columns.
	MariaDBChecksQuery = "select cast(constraint_name as char) as name, cast(check_clause as char) as clause " +
		"from information_schema.check_constraints where constraint_schema = database() and table_name = ?"

	// MySQLViewsQuery lists the views of the current database.
	MySQLViewsQuery = "select cast(table_name as char) as name, cast(view_definition as char) as definition " +
		"from information_schema.views where table_schema = database() order by table_name"

	// MySQLProceduresQuery lists the stored procedures of the current
	// database.
	MySQLProceduresQuery = "select cast(routine_name as char) as name from information_schema.routines " +
		"where routine_schema = database() and routine_type = 'PROCEDURE' order by routine_name"
)

// MySQLShowCreateProcedure returns the statement that reads a procedure's
// CREATE PROCEDURE.
func MySQLShowCreateProcedure(name string) string {
	return "show create procedure " + MySQL.Quote(name)
}

func introspectMySQL(ctx context.Context, db Database, options IntrospectOptions) (*Schema, error) {
	driver := db.Driver()
	mariadb := driver == MariaDB
	schema := &Schema{Driver: driver}

	rows, err := db.Select(ctx, MySQLDatabaseQuery)
	if err != nil {
		return nil, err
	}
	if len(rows) > 0 {
		schema.Database = rows[0].NonEmpty("name")
	}

	tables, err := db.Select(ctx, MySQLTablesQuery)
	if err != nil {
		return nil, err
	}
	for _, row := range tables {
		name, err := row.Text("name")
		if err != nil {
			return nil, err
		}
		if !options.Selects(name) {
			continue
		}
		columns, err := db.Select(ctx, MySQLColumnsQuery, name)
		if err != nil {
			return nil, err
		}
		indexes, err := db.Select(ctx, MySQLIndexesQuery, name)
		if err != nil {
			return nil, err
		}
		foreignKeys, err := db.Select(ctx, MySQLForeignKeysQuery, name)
		if err != nil {
			return nil, err
		}
		var checks []Row
		if mariadb {
			if checks, err = db.Select(ctx, MariaDBChecksQuery, name); err != nil {
				return nil, err
			}
		}
		table, err := MySQLTable(row, mariadb, columns, indexes, foreignKeys, checks)
		if err != nil {
			return nil, err
		}
		schema.Tables = append(schema.Tables, table)
	}

	if options.Views {
		views, err := db.Select(ctx, MySQLViewsQuery)
		if err != nil {
			return nil, err
		}
		for _, row := range views {
			name, err := row.Text("name")
			if err != nil {
				return nil, err
			}
			if options.Selects(name) {
				schema.Views = append(schema.Views, MySQLView(name, row.Str("definition"), schema.Database))
			}
		}
	}

	if options.Procedures {
		procedures, err := db.Select(ctx, MySQLProceduresQuery)
		if err != nil {
			return nil, err
		}
		for _, row := range procedures {
			name, err := row.Text("name")
			if err != nil {
				return nil, err
			}
			created, err := db.Select(ctx, MySQLShowCreateProcedure(name))
			if err != nil {
				return nil, err
			}
			if len(created) == 0 {
				continue
			}
			if statement := created[0].NonEmpty("create procedure"); statement != "" {
				schema.Procedures = append(schema.Procedures, Procedure{Name: name, Definition: WithoutDefiner(statement)})
			}
		}
	}
	return schema, nil
}

// MySQLTable builds a table from a row of MySQLTablesQuery and the rows of
// MySQLColumnsQuery, MySQLIndexesQuery, MySQLForeignKeysQuery and, on
// MariaDB, MariaDBChecksQuery.
func MySQLTable(tableRow Row, mariadb bool, columns, indexes, foreignKeys, checks []Row) (Table, error) {
	name, err := tableRow.Text("name")
	if err != nil {
		return Table{}, err
	}
	table := NewTable(name)
	table.Comment = tableRow.NonEmpty("comment")
	table.Collation = tableRow.NonEmpty("collation")

	for _, row := range columns {
		column, err := MySQLColumn(row, mariadb)
		if err != nil {
			return table, err
		}
		if mariadb && column.Type.Kind == KindText && column.Type.Size == SizeLong && isJSONChecked(column.Name, checks) {
			column.Type = JSON()
		}
		table.Columns = append(table.Columns, column)
	}

	for _, row := range indexes {
		indexName, err := row.Text("name")
		if err != nil {
			return table, err
		}
		cols := strings.Split(row.Str("columns"), ",")
		functional := false
		for _, column := range cols {
			if column == "" {
				functional = true
			}
		}
		if functional {
			table.Notes = append(table.Notes, fmt.Sprintf("index `%s` is a functional index and was skipped", indexName))
			continue
		}
		if row.NonEmpty("sub_part") != "" {
			table.Notes = append(table.Notes, fmt.Sprintf(
				"index `%s` has a prefix length, which the schema builder can't set; it indexes whole columns", indexName))
		}
		indexType := strings.ToUpper(row.Str("index_type"))
		if indexType == "" {
			indexType = "BTREE"
		}
		var kind IndexKind
		switch {
		case indexName == "PRIMARY":
			kind = IndexPrimary
		case indexType == "FULLTEXT":
			kind = IndexFullText
		case indexType == "SPATIAL":
			kind = IndexSpatial
		case row.Str("non_unique") == "0":
			kind = IndexUnique
		default:
			kind = IndexPlain
		}
		index := Index{Columns: cols, Kind: kind}
		if kind != IndexPrimary {
			index.Name = indexName
		}
		if indexType == "HASH" {
			index.Algorithm = "hash"
		}
		table.Indexes = append(table.Indexes, index)
	}

	for _, row := range foreignKeys {
		key, err := mysqlForeignKey(row)
		if err != nil {
			return table, err
		}
		table.ForeignKeys = append(table.ForeignKeys, key)
	}
	return table, nil
}

// MySQLColumn builds a column from a row of MySQLColumnsQuery.
func MySQLColumn(row Row, mariadb bool) (Column, error) {
	columnType, err := row.Text("column_type")
	if err != nil {
		return Column{}, err
	}
	name, err := row.Text("name")
	if err != nil {
		return Column{}, err
	}
	driver := MySQL
	if mariadb {
		driver = MariaDB
	}
	typ, unsigned := MapType(driver, columnType)
	extra := strings.ToLower(row.Str("extra"))

	column := NewColumn(name, typ)
	column.DBType = columnType
	column.Unsigned = unsigned && typ.IsInteger()
	column.Nullable = strings.EqualFold(row.Str("is_nullable"), "yes")
	column.AutoIncrement = strings.Contains(extra, "auto_increment")
	column.OnUpdateCurrent = strings.Contains(extra, "on update current_timestamp")
	column.Comment = row.NonEmpty("comment")
	column.Collation = row.NonEmpty("collation")
	column.Charset = row.NonEmpty("charset")
	if raw, ok := row.Get("column_default"); ok {
		column.RawDefault = &raw
	}

	if expression := row.NonEmpty("generation_expression"); expression != "" {
		expression = unescapeQuotes(expression)
		switch {
		case strings.Contains(extra, "virtual generated"):
			column.Generated = &Generated{Expression: expression}
		case strings.Contains(extra, "stored generated"), strings.Contains(extra, "persistent generated"):
			column.Generated = &Generated{Expression: expression, Stored: true}
		}
	}
	if column.Generated == nil && column.RawDefault != nil {
		if parsed := ParseMySQLDefault(*column.RawDefault, extra, mariadb); parsed != nil {
			column.Default = fitDefault(column.Type, parsed)
		}
	}
	return column, nil
}

// ParseMySQLDefault parses a MySQL or MariaDB column_default, given the
// column's extra. It returns nil for no default.
//
// MySQL reports a literal default without quotes and marks an expression
// default with DEFAULT_GENERATED. MariaDB quotes literal text, reports NULL
// for no default, and reports expressions as written.
func ParseMySQLDefault(raw, extra string, mariadb bool) *DefaultValue {
	trimmed := strings.TrimSpace(raw)
	if mariadb {
		if strings.EqualFold(trimmed, "null") {
			return nil
		}
		if text, ok := UnquoteLiteral(trimmed); ok {
			return TextDefault(unescapeBackslashes(text))
		}
		if number, ok := parseNumber(trimmed); ok {
			return number
		}
		if isCurrentTime(trimmed) && !strings.Contains(trimmed, "'") {
			return CurrentTimestampDefault()
		}
		return ExpressionDefault(trimmed)
	}
	if strings.Contains(strings.ToLower(extra), "default_generated") {
		if isCurrentTime(trimmed) && !strings.Contains(trimmed, "'") {
			return CurrentTimestampDefault()
		}
		return ExpressionDefault(unescapeQuotes(trimmed))
	}
	if isCurrentTime(trimmed) && !strings.Contains(trimmed, "'") {
		return CurrentTimestampDefault()
	}
	return TextDefault(raw)
}

// unescapeQuotes undoes MySQL 8, which writes ' in expressions as \'.
func unescapeQuotes(expression string) string {
	return strings.ReplaceAll(expression, `\'`, `'`)
}

func unescapeBackslashes(text string) string {
	if !strings.Contains(text, `\`) {
		return text
	}
	var value strings.Builder
	for i := 0; i < len(text); i++ {
		if text[i] != '\\' {
			value.WriteByte(text[i])
			continue
		}
		i++
		if i >= len(text) {
			value.WriteByte('\\')
			break
		}
		switch text[i] {
		case 'n':
			value.WriteByte('\n')
		case 'r':
			value.WriteByte('\r')
		case 't':
			value.WriteByte('\t')
		case '0':
			value.WriteByte(0)
		case 'Z':
			value.WriteByte(0x1a)
		case 'b':
			value.WriteByte(8)
		default:
			value.WriteByte(text[i])
		}
	}
	return value.String()
}

func isJSONChecked(column string, checks []Row) bool {
	needle := strings.ToLower("json_valid(`" + column + "`)")
	for _, row := range checks {
		clause, ok := row.Get("clause")
		if ok && strings.ToLower(strings.ReplaceAll(clause, " ", "")) == needle {
			return true
		}
	}
	return false
}

func mysqlForeignKey(row Row) (ForeignKey, error) {
	columns, err := row.Text("columns")
	if err != nil {
		return ForeignKey{}, err
	}
	foreignTable, err := row.Text("foreign_table")
	if err != nil {
		return ForeignKey{}, err
	}
	foreignColumns, err := row.Text("foreign_columns")
	if err != nil {
		return ForeignKey{}, err
	}
	key := ForeignKey{
		Name:           row.NonEmpty("name"),
		Columns:        splitList(columns),
		ForeignTable:   foreignTable,
		ForeignColumns: splitList(foreignColumns),
	}
	key.OnUpdate, _ = ParseReferentialAction(row.Str("on_update"))
	key.OnDelete, _ = ParseReferentialAction(row.Str("on_delete"))
	return key, nil
}

// MySQLView builds a view's CREATE VIEW from its view_definition, without the
// current database's name, which MySQL writes before every table and column.
func MySQLView(name, definition, database string) View {
	if database != "" {
		definition = strings.ReplaceAll(definition, MySQL.Quote(database)+".", "")
	}
	return View{Name: name, Definition: "CREATE VIEW " + MySQL.Quote(name) + " AS " + strings.TrimSpace(definition)}
}

// WithoutDefiner drops the DEFINER=.. clause of SHOW CREATE PROCEDURE, so the
// procedure belongs to whoever runs the migration.
func WithoutDefiner(statement string) string {
	lower := strings.ToLower(statement)
	definer := strings.Index(lower, "definer=")
	procedure := strings.Index(lower, " procedure ")
	if definer >= 0 && procedure >= 0 && definer < procedure {
		return strings.TrimRight(statement[:definer], " \t\r\n") + statement[procedure:]
	}
	return statement
}
