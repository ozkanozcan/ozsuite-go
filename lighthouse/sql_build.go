package lighthouse

import (
	"encoding/json"
	"fmt"
	"sort"
	"strconv"
	"strings"
)

// sqlBuilder writes one SQL statement and collects its bind arguments.
type sqlBuilder struct {
	d    Dialect
	sb   strings.Builder
	args []any
}

func (b *sqlBuilder) write(parts ...string) {
	for _, part := range parts {
		b.sb.WriteString(part)
	}
}

func (b *sqlBuilder) bind(value any) string {
	b.args = append(b.args, bindValue(value))
	return b.d.placeholder(len(b.args))
}

func (b *sqlBuilder) String() string { return b.sb.String() }

// bindValue turns values a database driver may not accept, such as lists and maps, into JSON text.
func bindValue(value any) any {
	switch v := value.(type) {
	case []any, map[string]any, []string:
		data, err := json.Marshal(v)
		if err != nil {
			return fmt.Sprint(v)
		}
		return string(data)
	case json.Number:
		if i, err := v.Int64(); err == nil {
			return i
		}
		if f, err := v.Float64(); err == nil {
			return f
		}
		return v.String()
	}
	return value
}

// condition writes a condition as SQL.
func (b *sqlBuilder) condition(c Condition) error {
	switch c := c.(type) {
	case Compare:
		column := b.d.quote(c.Column)
		if c.Part != "" {
			column = b.d.datePart(column, c.Part)
		}
		if c.Value == nil {
			switch c.Operator {
			case OpEq:
				b.write(column, " is null")
				return nil
			case OpNe:
				b.write(column, " is not null")
				return nil
			}
		}
		op := string(c.Operator)
		switch c.Operator {
		case OpLike:
			if b.d == Postgres {
				op = "ilike"
			}
		case OpNotLike:
			if b.d == Postgres {
				op = "not ilike"
			}
		case OpEq, OpNe, OpLt, OpLe, OpGt, OpGe:
		default:
			return fmt.Errorf("lighthouse: unsupported operator %q", c.Operator)
		}
		b.write(column, " ", op, " ", b.bind(c.Value))
		if text, ok := c.Value.(string); ok && b.d == SQLite && (c.Operator == OpLike || c.Operator == OpNotLike) && strings.Contains(text, `\`) {
			// Backslash escapes wildcards, as on MySQL and PostgreSQL.
			b.write(` escape '\'`)
		}
	case In:
		if len(c.Values) == 0 {
			if c.Negate {
				b.write("1 = 1")
			} else {
				b.write("1 = 0")
			}
			return nil
		}
		b.write(b.d.quote(c.Column))
		if c.Negate {
			b.write(" not")
		}
		b.write(" in (")
		for i, v := range c.Values {
			if i > 0 {
				b.write(", ")
			}
			b.write(b.bind(v))
		}
		b.write(")")
	case Between:
		b.write(b.d.quote(c.Column))
		if c.Negate {
			b.write(" not")
		}
		b.write(" between ", b.bind(c.Low), " and ", b.bind(c.High))
	case Null:
		b.write(b.d.quote(c.Column))
		if c.Negate {
			b.write(" is not null")
		} else {
			b.write(" is null")
		}
	case All:
		return b.group(c, " and ", "1 = 1")
	case Any:
		return b.group(c, " or ", "1 = 0")
	case Not:
		b.write("not (")
		if err := b.condition(c.Condition); err != nil {
			return err
		}
		b.write(")")
	case InQuery:
		return b.inQuery(c)
	case JSONContains:
		return b.jsonContains(c)
	case nil:
		b.write("1 = 1")
	default:
		return fmt.Errorf("lighthouse: SQLSource does not support the condition %T", c)
	}
	return nil
}

func (b *sqlBuilder) group(conditions []Condition, glue, empty string) error {
	if len(conditions) == 0 {
		b.write(empty)
		return nil
	}
	b.write("(")
	for i, c := range conditions {
		if i > 0 {
			b.write(glue)
		}
		if err := b.condition(c); err != nil {
			return err
		}
	}
	b.write(")")
	return nil
}

func (b *sqlBuilder) where(conditions []Condition) error {
	if len(conditions) == 0 {
		return nil
	}
	b.write(" where ")
	for i, c := range conditions {
		if i > 0 {
			b.write(" and ")
		}
		if err := b.condition(c); err != nil {
			return err
		}
	}
	return nil
}

func (b *sqlBuilder) orderAndPage(q Query) {
	for i, o := range q.Orders {
		if i == 0 {
			b.write(" order by ")
		} else {
			b.write(", ")
		}
		b.write(b.d.quote(o.Column))
		if o.Descending {
			b.write(" desc")
		} else {
			b.write(" asc")
		}
	}
	switch {
	case q.Limit > 0:
		b.write(" limit ", strconv.Itoa(q.Limit))
	case q.Offset > 0 && b.d == SQLite:
		b.write(" limit -1")
	case q.Offset > 0 && b.d == MySQL:
		b.write(" limit 18446744073709551615")
	}
	if q.Offset > 0 {
		b.write(" offset ", strconv.Itoa(q.Offset))
	}
}

func buildSelect(d Dialect, q Query) (string, []any, error) {
	b := &sqlBuilder{d: d}
	b.write("select * from ", d.quote(q.Table))
	if err := b.where(q.Conditions); err != nil {
		return "", nil, err
	}
	b.orderAndPage(q)
	return b.String(), b.args, nil
}

func buildAggregate(d Dialect, q Query, agg Aggregate) (string, []any, error) {
	column := agg.Column
	if column == "" {
		column = "*"
	}
	var expr string
	switch agg.Function {
	case AggCount:
		expr = "count(" + d.quote(column) + ")"
	case AggCountDistinct:
		expr = "count(distinct " + d.quote(column) + ")"
	case AggSum, AggAvg, AggMin, AggMax:
		expr = string(agg.Function) + "(" + d.quote(column) + ")"
	default:
		return "", nil, fmt.Errorf("lighthouse: unsupported aggregate %q", agg.Function)
	}
	b := &sqlBuilder{d: d}
	b.write("select ")
	if agg.GroupBy != "" {
		b.write(d.quote(agg.GroupBy), " as lighthouse_group, ")
	}
	b.write(expr, " as lighthouse_aggregate from ", d.quote(q.Table))
	if err := b.where(q.Conditions); err != nil {
		return "", nil, err
	}
	if agg.GroupBy != "" {
		b.write(" group by ", d.quote(agg.GroupBy))
	}
	return b.String(), b.args, nil
}

func sortedColumns(values Row) []string {
	columns := make([]string, 0, len(values))
	for column := range values {
		columns = append(columns, column)
	}
	sort.Strings(columns)
	return columns
}

func buildInsert(d Dialect, table string, values Row, returning string) (string, []any) {
	b := &sqlBuilder{d: d}
	b.write("insert into ", d.quote(table))
	columns := sortedColumns(values)
	switch {
	case len(columns) == 0 && d == MySQL:
		b.write(" () values ()")
	case len(columns) == 0:
		b.write(" default values")
	default:
		b.write(" (")
		for i, column := range columns {
			if i > 0 {
				b.write(", ")
			}
			b.write(d.quote(column))
		}
		b.write(") values (")
		for i, column := range columns {
			if i > 0 {
				b.write(", ")
			}
			b.write(b.bind(values[column]))
		}
		b.write(")")
	}
	if returning != "" {
		b.write(" returning ", d.quote(returning))
	}
	return b.String(), b.args
}

func buildUpdate(d Dialect, table string, values Row, conditions []Condition) (string, []any, error) {
	b := &sqlBuilder{d: d}
	b.write("update ", d.quote(table), " set ")
	for i, column := range sortedColumns(values) {
		if i > 0 {
			b.write(", ")
		}
		b.write(d.quote(column), " = ", b.bind(values[column]))
	}
	if err := b.where(conditions); err != nil {
		return "", nil, err
	}
	return b.String(), b.args, nil
}

func buildDelete(d Dialect, table string, conditions []Condition) (string, []any, error) {
	b := &sqlBuilder{d: d}
	b.write("delete from ", d.quote(table))
	if err := b.where(conditions); err != nil {
		return "", nil, err
	}
	return b.String(), b.args, nil
}

// inQuery writes "column [not] in (select ...)".
func (b *sqlBuilder) inQuery(c InQuery) error {
	b.write(b.d.quote(c.Column))
	if c.Negate {
		b.write(" not")
	}
	b.write(" in (select ", b.d.quote(c.Select), " from ", b.d.quote(c.Query.Table))
	if err := b.where(c.Query.Conditions); err != nil {
		return err
	}
	if c.Count != nil {
		switch c.Count.Operator {
		case OpEq, OpNe, OpLt, OpLe, OpGt, OpGe:
		default:
			return fmt.Errorf("lighthouse: unsupported count operator %q", c.Count.Operator)
		}
		b.write(" group by ", b.d.quote(c.Select), " having count(*) ", string(c.Count.Operator), " ", b.bind(int64(c.Count.Value)))
	}
	b.write(")")
	return nil
}

// jsonContains writes Laravel's whereJsonContains for the dialect.
func (b *sqlBuilder) jsonContains(c JSONContains) error {
	column, path, _ := strings.Cut(c.Column, "->")
	var segments []string
	if path != "" {
		segments = strings.Split(path, "->")
	}
	quoted := b.d.quote(column)
	switch b.d {
	case Postgres:
		if len(segments) > 0 {
			quoted = "(" + quoted + " #> '{" + strings.Join(segments, ",") + "}')"
		}
		b.write("(", quoted, ")::jsonb @> ", b.bind(jsonText(c.Value)), "::jsonb")
	case MySQL:
		b.write("json_contains(", quoted, ", ", b.bind(jsonText(c.Value)))
		if len(segments) > 0 {
			b.write(", ", b.bind("$."+strings.Join(segments, ".")))
		}
		b.write(")")
	default:
		items, isList := c.Value.([]any)
		if !isList {
			items = []any{c.Value}
		}
		if len(items) == 0 {
			b.write("1 = 1")
			return nil
		}
		b.write("(")
		for i, item := range items {
			if i > 0 {
				b.write(" and ")
			}
			b.write("exists (select 1 from json_each(", quoted)
			if len(segments) > 0 {
				b.write(", ", b.bind("$."+strings.Join(segments, ".")))
			}
			b.write(") where json_each.value = ", b.bind(item), ")")
		}
		b.write(")")
	}
	return nil
}

// jsonText encodes a value as JSON text.
func jsonText(value any) string {
	data, err := json.Marshal(value)
	if err != nil {
		return "null"
	}
	return string(data)
}
