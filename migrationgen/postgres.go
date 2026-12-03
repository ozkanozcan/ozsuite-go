package migrationgen

import (
	"context"
	"fmt"
	"strings"
)

// PostgreSQL introspection reads pg_catalog. The queries read the tables and
// views of the schemas on the search path. A table outside the current
// schema keeps its schema in its name, such as analytics.events. Every value
// is cast to text.

// The PostgreSQL catalog queries. Queries with a ? bind the quoted table
// name.
const (
	// PostgresDatabaseQuery reads the current database's name.
	PostgresDatabaseQuery = "select current_database()::text as name"

	// PostgresTablesQuery lists the tables of the schemas on the search path.
	PostgresTablesQuery = "select c.relname::text as name, n.nspname::text as schema, " +
		"(n.nspname = current_schema())::text as is_current, obj_description(c.oid, 'pg_class')::text as comment " +
		"from pg_class c join pg_namespace n on n.oid = c.relnamespace " +
		"where c.relkind in ('r', 'p') and not c.relispartition and n.nspname = any(current_schemas(false)) " +
		"order by n.nspname, c.relname"

	// PostgresColumnsQuery lists a table's columns.
	PostgresColumnsQuery = "select a.attname::text as name, format_type(a.atttypid, a.atttypmod)::text as type_name, " +
		"t.typtype::text as typtype, (not a.attnotnull)::text as nullable, " +
		"case when a.attgenerated = '' then pg_get_expr(d.adbin, d.adrelid) end::text as default_value, " +
		"case when a.attgenerated <> '' then pg_get_expr(d.adbin, d.adrelid) end::text as generation, " +
		"a.attgenerated::text as generated_kind, a.attidentity::text as identity, " +
		"col_description(a.attrelid, a.attnum)::text as comment, " +
		"case when a.attcollation <> t.typcollation then co.collname end::text as collation " +
		"from pg_attribute a join pg_type t on t.oid = a.atttypid " +
		"left join pg_attrdef d on d.adrelid = a.attrelid and d.adnum = a.attnum " +
		"left join pg_collation co on co.oid = a.attcollation " +
		"where a.attrelid = to_regclass(?) and a.attnum > 0 and not a.attisdropped order by a.attnum"

	// PostgresIndexesQuery lists a table's indexes with their columns, method
	// and create index statement.
	PostgresIndexesQuery = "select ic.relname::text as name, " +
		"(select string_agg(coalesce(a.attname::text, ''), ',' order by k.position) " +
		"from unnest(i.indkey::int2[]) with ordinality as k(attnum, position) " +
		"left join pg_attribute a on a.attrelid = i.indrelid and a.attnum = k.attnum) as columns, " +
		"i.indisunique::text as is_unique, i.indisprimary::text as is_primary, am.amname::text as method, " +
		"(i.indexprs is not null)::text as has_expressions, (i.indpred is not null)::text as is_partial, " +
		"pg_get_indexdef(i.indexrelid)::text as definition " +
		"from pg_index i join pg_class ic on ic.oid = i.indexrelid join pg_am am on am.oid = ic.relam " +
		"where i.indrelid = to_regclass(?) order by ic.relname"

	// PostgresForeignKeysQuery lists a table's foreign keys, one row per
	// constraint.
	PostgresForeignKeysQuery = "select c.conname::text as name, " +
		"string_agg(la.attname::text, ',' order by k.ord) as columns, fn.nspname::text as foreign_schema, " +
		"(fn.nspname = current_schema())::text as is_current, fc.relname::text as foreign_table, " +
		"string_agg(fa.attname::text, ',' order by k.ord) as foreign_columns, " +
		"c.confupdtype::text as on_update, c.confdeltype::text as on_delete " +
		"from pg_constraint c join pg_class fc on fc.oid = c.confrelid " +
		"join pg_namespace fn on fn.oid = fc.relnamespace " +
		"join lateral unnest(c.conkey) with ordinality as k(num, ord) on true " +
		"join pg_attribute la on la.attrelid = c.conrelid and la.attnum = k.num " +
		"join pg_attribute fa on fa.attrelid = c.confrelid and fa.attnum = c.confkey[k.ord] " +
		"where c.contype = 'f' and c.conrelid = to_regclass(?) " +
		"group by c.conname, fn.nspname, fc.relname, c.confupdtype, c.confdeltype order by c.conname"

	// PostgresChecksQuery lists a table's check constraints, which hold the
	// values of Enum columns.
	PostgresChecksQuery = "select conname::text as name, pg_get_constraintdef(oid)::text as definition " +
		"from pg_constraint where contype = 'c' and conrelid = to_regclass(?) order by conname"

	// PostgresViewsQuery lists the views of the schemas on the search path.
	PostgresViewsQuery = "select viewname::text as name, schemaname::text as schema, " +
		"(schemaname = current_schema())::text as is_current, definition::text as definition from pg_views " +
		"where schemaname = any(current_schemas(false)) order by schemaname, viewname"

	// PostgresProceduresQuery lists the procedures of the schemas on the
	// search path, with their CREATE PROCEDURE.
	PostgresProceduresQuery = "select p.proname::text as name, pg_get_functiondef(p.oid)::text as definition " +
		"from pg_proc p join pg_namespace n on n.oid = p.pronamespace " +
		"where p.prokind = 'p' and n.nspname = any(current_schemas(false)) order by p.proname"
)

func introspectPostgres(ctx context.Context, db Database, options IntrospectOptions) (*Schema, error) {
	schema := &Schema{Driver: Postgres}
	rows, err := db.Select(ctx, PostgresDatabaseQuery)
	if err != nil {
		return nil, err
	}
	if len(rows) > 0 {
		schema.Database = rows[0].NonEmpty("name")
	}

	tables, err := db.Select(ctx, PostgresTablesQuery)
	if err != nil {
		return nil, err
	}
	for _, row := range tables {
		name, err := qualifiedName(row)
		if err != nil {
			return nil, err
		}
		if !options.Selects(name) {
			continue
		}
		binding := Postgres.QuoteQualified(name)
		columns, err := db.Select(ctx, PostgresColumnsQuery, binding)
		if err != nil {
			return nil, err
		}
		indexes, err := db.Select(ctx, PostgresIndexesQuery, binding)
		if err != nil {
			return nil, err
		}
		foreignKeys, err := db.Select(ctx, PostgresForeignKeysQuery, binding)
		if err != nil {
			return nil, err
		}
		checks, err := db.Select(ctx, PostgresChecksQuery, binding)
		if err != nil {
			return nil, err
		}
		table, err := PostgresTable(name, columns, indexes, foreignKeys, checks)
		if err != nil {
			return nil, err
		}
		table.Comment = row.NonEmpty("comment")
		schema.Tables = append(schema.Tables, table)
	}

	if options.Views {
		views, err := db.Select(ctx, PostgresViewsQuery)
		if err != nil {
			return nil, err
		}
		for _, row := range views {
			name, err := qualifiedName(row)
			if err != nil {
				return nil, err
			}
			if options.Selects(name) {
				schema.Views = append(schema.Views, PostgresView(name, row.Str("definition")))
			}
		}
	}

	if options.Procedures {
		procedures, err := db.Select(ctx, PostgresProceduresQuery)
		if err != nil {
			return nil, err
		}
		for _, row := range procedures {
			name, err := row.Text("name")
			if err != nil {
				return nil, err
			}
			definition, err := row.Text("definition")
			if err != nil {
				return nil, err
			}
			schema.Procedures = append(schema.Procedures, Procedure{Name: name, Definition: strings.TrimSpace(definition)})
		}
	}
	return schema, nil
}

// qualifiedName returns the name of a table or view, qualified with its
// schema when it is not the current schema.
func qualifiedName(row Row) (string, error) {
	name, err := row.Text("name")
	if err != nil {
		return "", err
	}
	if schema, ok := row.Get("schema"); ok && !row.Flag("is_current") {
		return schema + "." + name, nil
	}
	return name, nil
}

// PostgresTable builds a table from the rows of PostgresColumnsQuery,
// PostgresIndexesQuery, PostgresForeignKeysQuery and PostgresChecksQuery.
func PostgresTable(name string, columns, indexes, foreignKeys, checks []Row) (Table, error) {
	table := NewTable(name)
	var definitions []string
	for _, row := range checks {
		if definition, ok := row.Get("definition"); ok {
			definitions = append(definitions, definition)
		}
	}

	for _, row := range columns {
		column, err := PostgresColumn(row)
		if err != nil {
			return table, err
		}
		if column.Type.Kind == KindString {
			for _, definition := range definitions {
				if values := PostgresEnumValues(column.Name, definition); values != nil {
					column.Type = Enum(values...)
					break
				}
			}
		}
		if typtype := row.Str("typtype"); typtype == "e" || typtype == "d" {
			table.Notes = append(table.Notes, fmt.Sprintf(
				"column `%s` uses the user-defined type `%s`, which must exist before the migration runs",
				column.Name, column.DBType))
		}
		table.Columns = append(table.Columns, column)
	}

	for _, row := range indexes {
		indexName, err := row.Text("name")
		if err != nil {
			return table, err
		}
		if row.Flag("has_expressions") || row.Flag("is_partial") {
			if definition := row.NonEmpty("definition"); definition != "" {
				table.RawStatements = append(table.RawStatements, definition)
				table.Notes = append(table.Notes, fmt.Sprintf("index `%s` has expressions or a condition, created with raw SQL", indexName))
			} else {
				table.Notes = append(table.Notes, fmt.Sprintf("index `%s` was skipped", indexName))
			}
			continue
		}
		cols := strings.Split(row.Str("columns"), ",")
		method := strings.ToLower(row.Str("method"))
		if method == "" {
			method = "btree"
		}
		spatial := method == "gist"
		for _, column := range cols {
			found := table.Column(column)
			if found == nil || (found.Type.Kind != KindGeometry && found.Type.Kind != KindGeography) {
				spatial = false
			}
		}
		var kind IndexKind
		switch {
		case row.Flag("is_primary"):
			kind = IndexPrimary
		case spatial:
			kind = IndexSpatial
		case row.Flag("is_unique"):
			kind = IndexUnique
		default:
			kind = IndexPlain
		}
		index := Index{Columns: cols, Kind: kind}
		if kind != IndexPrimary {
			index.Name = indexName
		}
		if method != "btree" && kind != IndexSpatial {
			index.Algorithm = method
		}
		table.Indexes = append(table.Indexes, index)
	}

	for _, row := range foreignKeys {
		columns, err := row.Text("columns")
		if err != nil {
			return table, err
		}
		foreignColumns, err := row.Text("foreign_columns")
		if err != nil {
			return table, err
		}
		foreignTable, err := row.Text("foreign_table")
		if err != nil {
			return table, err
		}
		if schema, ok := row.Get("foreign_schema"); ok && !row.Flag("is_current") {
			foreignTable = schema + "." + foreignTable
		}
		key := ForeignKey{
			Name:           row.NonEmpty("name"),
			Columns:        splitList(columns),
			ForeignTable:   foreignTable,
			ForeignColumns: splitList(foreignColumns),
		}
		key.OnUpdate, _ = ParseReferentialAction(row.Str("on_update"))
		key.OnDelete, _ = ParseReferentialAction(row.Str("on_delete"))
		table.ForeignKeys = append(table.ForeignKeys, key)
	}
	return table, nil
}

// PostgresColumn builds a column from a row of PostgresColumnsQuery.
func PostgresColumn(row Row) (Column, error) {
	typeName, err := row.Text("type_name")
	if err != nil {
		return Column{}, err
	}
	name, err := row.Text("name")
	if err != nil {
		return Column{}, err
	}
	typ, _ := MapType(Postgres, typeName)
	column := NewColumn(name, typ)
	column.DBType = typeName
	column.Nullable = row.Flag("nullable")
	column.Comment = row.NonEmpty("comment")
	column.Collation = row.NonEmpty("collation")
	if raw := row.NonEmpty("default_value"); raw != "" {
		column.RawDefault = &raw
	}

	sequence := false
	if column.RawDefault != nil {
		sequence = strings.HasPrefix(strings.ToLower(strings.TrimLeft(*column.RawDefault, " \t")), "nextval(")
	}
	identity := row.Str("identity")
	column.AutoIncrement = identity == "a" || identity == "d" || sequence
	if expression := row.NonEmpty("generation"); expression != "" {
		switch row.Str("generated_kind") {
		case "s":
			column.Generated = &Generated{Expression: expression, Stored: true}
		case "v":
			column.Generated = &Generated{Expression: expression}
		}
	}
	if !sequence && column.RawDefault != nil {
		if parsed := ParsePostgresDefault(*column.RawDefault); parsed != nil {
			column.Default = fitDefault(column.Type, parsed)
		}
	}
	return column, nil
}

// ParsePostgresDefault parses a default as pg_get_expr prints it, such as
// 'draft'::character varying, 0, true or now(). It returns nil for no
// default.
func ParsePostgresDefault(raw string) *DefaultValue {
	text := stripOuterParens(raw)
	lower := strings.ToLower(text)
	if strings.HasPrefix(lower, "nextval(") || lower == "null" || strings.HasPrefix(lower, "null::") {
		return nil
	}
	if strings.HasPrefix(text, "'") {
		literal, cast, _ := splitCast(text)
		if value, ok := UnquoteLiteral(literal); ok && !strings.Contains(cast, "(") {
			return TextDefault(value)
		}
	}
	uncast, _, _ := splitCast(text)
	if number, ok := parseNumber(stripOuterParens(uncast)); ok {
		return number
	}
	switch lower {
	case "true":
		return BoolDefault(true)
	case "false":
		return BoolDefault(false)
	}
	if isCurrentTime(text) && !strings.Contains(text, "'") {
		return CurrentTimestampDefault()
	}
	return ExpressionDefault(text)
}

// splitCast splits value::type at its first top-level cast. The cast is ""
// when there is none.
func splitCast(text string) (value, cast string, found bool) {
	quote := false
	depth := 0
	for i := 0; i < len(text); i++ {
		switch text[i] {
		case '\'':
			quote = !quote
		case '(':
			if !quote {
				depth++
			}
		case ')':
			if !quote && depth > 0 {
				depth--
			}
		case ':':
			if !quote && depth == 0 && i+1 < len(text) && text[i+1] == ':' {
				return text[:i], text[i+2:], true
			}
		}
	}
	return text, "", false
}

// PostgresEnumValues returns the allowed values of column when definition is
// a check constraint that limits it to a list, as the framework's Enum
// writes it. It returns nil otherwise.
func PostgresEnumValues(column, definition string) []string {
	lower := strings.ToLower(definition)
	column = strings.ToLower(column)
	needles := []string{
		"((" + column + ")",
		"(" + column + ")::",
		"(" + column + " ",
		"(\"" + column + "\"",
		column + " in (",
	}
	mentions := false
	for _, needle := range needles {
		if strings.Contains(lower, needle) {
			mentions = true
			break
		}
	}
	if !mentions {
		return nil
	}
	var list string
	if start := strings.Index(lower, "array["); start >= 0 {
		start += len("array[")
		end := strings.IndexByte(lower[start:], ']')
		if end < 0 {
			return nil
		}
		list = definition[start : start+end]
	} else {
		start := strings.Index(lower, " in (")
		if start < 0 {
			return nil
		}
		start += len(" in (")
		end := strings.IndexByte(lower[start:], ')')
		if end < 0 {
			return nil
		}
		list = definition[start : start+end]
	}
	var values []string
	for _, item := range SplitTopLevel(list, ',') {
		item = strings.TrimSpace(item)
		literal, _, _ := splitCast(item)
		value, ok := UnquoteLiteral(literal)
		if !ok {
			return nil
		}
		values = append(values, value)
	}
	return values
}

// PostgresView builds a view's CREATE VIEW from pg_views.definition.
func PostgresView(name, definition string) View {
	body := strings.TrimSpace(strings.TrimRight(strings.TrimSpace(definition), ";"))
	return View{Name: name, Definition: "CREATE VIEW " + Postgres.QuoteQualified(name) + " AS " + body}
}
