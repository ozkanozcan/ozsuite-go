package lighthouse

import (
	"fmt"
	"strings"

	"github.com/vektah/gqlparser/v2/ast"
)

// @whereConditions lets clients send nested conditions ({ column, operator, value, AND, OR, HAS })
// that become the field's query conditions; @whereHasConditions applies them to a relation
// (whereHas). The manipulation generates the input and column enum types like Lighthouse:
// QueryPeopleWhereWhereConditions, QueryPeopleWhereColumn and ...WhereConditionsRelation, or the
// shared WhereConditions input when no columns are given.
func init() {
	sdl := func(name, description, extra string) string {
		return `"` + description + `"
directive @` + name + `(` + extra + `columns: [String!], columnsEnum: String, handler: String) on ARGUMENT_DEFINITION`
	}
	register(&directive{
		name:       "whereConditions",
		sdl:        sdl("whereConditions", "Add a dynamically client-controlled WHERE condition to a fields query.", ""),
		manipulate: func(m *manipulator, s site, d *ast.Directive) error { return m.whereConditions(s, d, true) },
		constrain: func(c *constraint, d *ast.Directive) error {
			row, ok := c.value.(Row)
			if !ok {
				return nil
			}
			if handled, err := whereConditionsHandler(c, d, row); handled || err != nil {
				return err
			}
			condition, err := buildWhereConditions(c.call.e.s, c.call.plan.returnType, row)
			if err != nil || condition == nil {
				return err
			}
			c.where(condition)
			return nil
		},
	})
	register(&directive{
		name:       "whereHasConditions",
		sdl:        sdl("whereHasConditions", "Allow clients to filter a query by the existence of a related model.", "relation: String, "),
		manipulate: func(m *manipulator, s site, d *ast.Directive) error { return m.whereConditions(s, d, false) },
		constrain: func(c *constraint, d *ast.Directive) error {
			row, ok := c.value.(Row)
			if !ok {
				return nil
			}
			name, ok := dirString(d, "relation")
			if !ok {
				name = strings.TrimPrefix(c.name, "has")
				if name != "" {
					name = strings.ToLower(name[:1]) + name[1:]
				}
			}
			s := c.call.e.s
			r := s.relationNamed(c.call.plan.returnType, name)
			inner := s.baseConditions(r.related, "", nil)
			if handled, err := whereConditionsHandler(c, d, row); handled || err != nil {
				return err
			}
			condition, err := buildWhereConditions(s, typeOfModel(s, r.related), row)
			if err != nil {
				return err
			}
			if condition != nil {
				inner = append(inner, condition)
			}
			c.where(r.exists(inner, nil))
			return nil
		},
	})
}

// whereConditionsHandler runs a custom handler (Builder.BuilderMethod) with the conditions.
func whereConditionsHandler(c *constraint, d *ast.Directive, row Row) (bool, error) {
	name, ok := dirString(d, "handler")
	if !ok || strings.HasSuffix(name, "WhereConditionsHandler") {
		return false, nil
	}
	fn, found := lookupByName(c.call.e.s.builderFns, name)
	if !found {
		return true, fmt.Errorf("lighthouse: no builder method [%s] is registered as a where conditions handler", name)
	}
	c.parts.apply = append(c.parts.apply, func(q *Query) { fn(q, row) })
	return true, nil
}

// typeOfModel finds the schema type of a model, for nested HAS conditions.
func typeOfModel(s *Server, model modelRef) string {
	if def := s.schema.Types[model.name]; def != nil {
		return model.name
	}
	for name, def := range s.schema.Types {
		if def.Kind == ast.Object && !def.BuiltIn && s.modelForType(name).table == model.table {
			return name
		}
	}
	return model.name
}

// buildWhereConditions turns a where conditions input into a condition on rows of typeName.
func buildWhereConditions(s *Server, typeName string, row Row) (Condition, error) {
	var all All
	if column, ok := toString(row["column"]); ok && row["column"] != nil {
		condition, err := whereOperator(column, row["operator"], row["value"])
		if err != nil {
			return nil, err
		}
		all = append(all, condition)
	}
	for _, group := range []string{"AND", "OR"} {
		items, ok := row[group].([]any)
		if !ok {
			continue
		}
		var list []Condition
		for _, item := range items {
			nested, ok := item.(Row)
			if !ok {
				continue
			}
			condition, err := buildWhereConditions(s, typeName, nested)
			if err != nil {
				return nil, err
			}
			if condition != nil {
				list = append(list, condition)
			}
		}
		if len(list) == 0 {
			continue
		}
		if group == "AND" {
			all = append(all, All(list))
		} else {
			all = append(all, Any(list))
		}
	}
	if has, ok := row["HAS"].(Row); ok {
		name, _ := toString(has["relation"])
		r := s.relationNamed(typeName, name)
		inner := s.baseConditions(r.related, "", nil)
		if nested, ok := has["condition"].(Row); ok {
			condition, err := buildWhereConditions(s, typeOfModel(s, r.related), nested)
			if err != nil {
				return nil, err
			}
			if condition != nil {
				inner = append(inner, condition)
			}
		}
		count := CountCompare{Operator: OpGe, Value: 1}
		if text, ok := toString(has["operator"]); ok && has["operator"] != nil {
			op, valid := ParseOperator(text)
			if !valid {
				return nil, NewClientError("The HAS operator [%s] is not supported.", text)
			}
			count.Operator = op
		}
		if amount, ok := toInt64(has["amount"]); ok && has["amount"] != nil {
			count.Value = int(amount)
		}
		all = append(all, r.exists(inner, &count))
	}
	switch len(all) {
	case 0:
		return nil, nil
	case 1:
		return all[0], nil
	}
	return all, nil
}

// whereOperator builds the condition of one SQLOperator value.
func whereOperator(column string, operator, value any) (Condition, error) {
	text, _ := toString(operator)
	if operator == nil {
		text = "="
	}
	list, _ := value.([]any)
	switch text {
	case "In":
		return In{Column: column, Values: list}, nil
	case "NotIn":
		return In{Column: column, Values: list, Negate: true}, nil
	case "Between", "NotBetween":
		if len(list) != 2 {
			return nil, NewClientError("The %s operator needs a list of two values.", text)
		}
		return Between{Column: column, Low: list[0], High: list[1], Negate: text == "NotBetween"}, nil
	case "Null":
		return Null{Column: column}, nil
	case "NotNull":
		return Null{Column: column, Negate: true}, nil
	case "LIKE":
		return Compare{Column: column, Operator: OpLike, Value: value}, nil
	case "NOT_LIKE":
		return Compare{Column: column, Operator: OpNotLike, Value: value}, nil
	}
	op, ok := ParseOperator(text)
	if !ok {
		return nil, NewClientError("The operator [%s] is not supported.", text)
	}
	return Compare{Column: column, Operator: op, Value: value}, nil
}

// whereConditions generates the types of a @whereConditions or @whereHasConditions argument and
// sets its type.
func (m *manipulator) whereConditions(s site, d *ast.Directive, withHas bool) error {
	if s.arg == nil {
		return fmt.Errorf("lighthouse: @%s on %s must be on an argument", d.Name, s)
	}
	if dirHas(d, "columns") && dirHas(d, "columnsEnum") {
		return fmt.Errorf("lighthouse: the @%s directive on %s can only have one of the following arguments: `columns`, `columnsEnum`", d.Name, s)
	}
	m.ensureWhereConditionTypes()

	where := fmt.Sprintf("the `%s` argument of the %s `%s`", s.arg.Name, strings.ToLower(s.typ.Name), s.field.Name)
	prefix := Studly(s.typ.Name) + Studly(s.field.Name) + Studly(s.arg.Name)
	columnType := ""
	if columns, ok := dirStrings(d, "columns"); ok {
		columnType = prefix + "Column"
		values := make(ast.EnumValueList, 0, len(columns))
		for _, column := range columns {
			values = append(values, &ast.EnumValueDefinition{Name: enumValueName(column), Directives: ast.DirectiveList{enumDirective(column)}})
		}
		m.ensure(&ast.Definition{Kind: ast.Enum, Name: columnType, Description: "Allowed column names for " + where + ".", EnumValues: values})
	} else if enum, ok := dirString(d, "columnsEnum"); ok {
		columnType = enum
	}
	if columnType == "" {
		m.ensureConditionsInput("WhereConditions", "String", "Dynamic WHERE conditions for queries.", true)
		s.arg.Type = ast.NamedType("WhereConditions", nil)
		return nil
	}
	name := prefix + "WhereConditions"
	m.ensureConditionsInput(name, columnType, "Dynamic WHERE conditions for "+where+".", withHas)
	s.arg.Type = ast.NamedType(name, nil)
	return nil
}

// ensureConditionsInput adds a where conditions input and, with has, its relation input.
func (m *manipulator) ensureConditionsInput(name, columnType, description string, has bool) {
	self := func() *ast.Type { return ast.ListType(ast.NonNullNamedType(name, nil), nil) }
	fields := ast.FieldList{
		{Name: "column", Description: "The column that is used for the condition.", Type: ast.NamedType(columnType, nil)},
		{Name: "operator", Description: "The operator that is used for the condition.", Type: ast.NamedType("SQLOperator", nil), DefaultValue: &ast.Value{Kind: ast.EnumValue, Raw: "EQ"}},
		{Name: "value", Description: "The value that is used for the condition.", Type: ast.NamedType("Mixed", nil)},
		{Name: "AND", Description: "A set of conditions that requires all conditions to match.", Type: self()},
		{Name: "OR", Description: "A set of conditions that requires at least one condition to match.", Type: self()},
	}
	if has {
		relation := name + "Relation"
		fields = append(fields, &ast.FieldDefinition{
			Name: "HAS", Description: "Check whether a relation exists. Extra conditions or a minimum amount can be applied.",
			Type: ast.NamedType(relation, nil),
		})
		m.ensure(&ast.Definition{
			Kind: ast.InputObject, Name: relation, Description: "Dynamic HAS conditions for WHERE condition queries.",
			Fields: ast.FieldList{
				{Name: "relation", Description: "The relation that is checked.", Type: ast.NonNullNamedType("String", nil)},
				{Name: "operator", Description: "The comparison operator to test against the amount.", Type: ast.NamedType("SQLOperator", nil), DefaultValue: &ast.Value{Kind: ast.EnumValue, Raw: "GTE"}},
				{Name: "amount", Description: "The amount to test.", Type: ast.NamedType("Int", nil), DefaultValue: &ast.Value{Kind: ast.IntValue, Raw: "1"}},
				{Name: "condition", Description: "Additional condition logic.", Type: ast.NamedType(name, nil)},
			},
		})
	}
	m.ensure(&ast.Definition{Kind: ast.InputObject, Name: name, Description: description, Fields: fields})
}

// ensureWhereConditionTypes adds the SQLOperator enum and the Mixed scalar.
func (m *manipulator) ensureWhereConditionTypes() {
	m.ensure(&ast.Definition{Kind: ast.Scalar, Name: "Mixed", Description: "Loose type that allows any value. Be careful when passing in large Int or Float literals, as they may not be parsed correctly on the server side. Use String literals if you are dealing with really large numbers to be on the safe side."})
	op := func(name, internal, description string) *ast.EnumValueDefinition {
		return &ast.EnumValueDefinition{Name: name, Description: description, Directives: ast.DirectiveList{enumDirective(internal)}}
	}
	m.ensure(&ast.Definition{
		Kind: ast.Enum, Name: "SQLOperator", Description: "The available SQL operators that are used to filter query results.",
		EnumValues: ast.EnumValueList{
			op("EQ", "=", "Equal operator (`=`)"),
			op("NEQ", "!=", "Not equal operator (`!=`)"),
			op("GT", ">", "Greater than operator (`>`)"),
			op("GTE", ">=", "Greater than or equal operator (`>=`)"),
			op("LT", "<", "Less than operator (`<`)"),
			op("LTE", "<=", "Less than or equal operator (`<=`)"),
			op("LIKE", "LIKE", "Simple pattern matching (`LIKE`)"),
			op("NOT_LIKE", "NOT_LIKE", "Negation of simple pattern matching (`NOT LIKE`)"),
			op("IN", "In", "Whether a value is within a set of values (`IN`)"),
			op("NOT_IN", "NotIn", "Whether a value is not within a set of values (`NOT IN`)"),
			op("BETWEEN", "Between", "Whether a value is within a range of values (`BETWEEN`)"),
			op("NOT_BETWEEN", "NotBetween", "Whether a value is not within a range of values (`NOT BETWEEN`)"),
			op("IS_NULL", "Null", "Whether a value is null (`IS NULL`)"),
			op("IS_NOT_NULL", "NotNull", "Whether a value is not null (`IS NOT NULL`)"),
		},
	})
}
