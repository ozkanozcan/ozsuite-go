package lighthouse

import (
	"fmt"

	"github.com/vektah/gqlparser/v2/ast"
)

// manipulator applies the directives' schema manipulations to the parsed document.
type manipulator struct {
	doc      *ast.SchemaDocument
	settings schemaSettings
	info     *schemaInfo
}

func (m *manipulator) run() error {
	m.filter()
	count := len(m.doc.Definitions)
	for i := 0; i < count; i++ {
		def := m.doc.Definitions[i]
		if def.BuiltIn {
			continue
		}
		for _, d := range def.Directives {
			if spec := lookupDirective(d.Name); spec != nil && spec.manipulate != nil {
				if err := spec.manipulate(m, site{typ: def}, d); err != nil {
					return err
				}
			}
		}
	}
	count = len(m.doc.Definitions)
	for i := 0; i < count; i++ {
		def := m.doc.Definitions[i]
		if def.BuiltIn || (def.Kind != ast.Object && def.Kind != ast.Interface) {
			continue
		}
		for _, field := range def.Fields {
			for _, d := range field.Directives {
				if spec := lookupDirective(d.Name); spec != nil && spec.manipulate != nil {
					if err := spec.manipulate(m, site{typ: def, field: field}, d); err != nil {
						return err
					}
				}
			}
			for _, arg := range field.Arguments {
				for _, d := range arg.Directives {
					if spec := lookupDirective(d.Name); spec != nil && spec.manipulate != nil {
						if err := spec.manipulate(m, site{typ: def, field: field, arg: arg}, d); err != nil {
							return err
						}
					}
				}
			}
		}
	}
	return nil
}

// filter removes the types, fields, arguments and input fields that a directive with an exclude
// hook (@show, @hide, @feature) leaves out of the schema.
func (m *manipulator) filter() {
	excluded := func(list ast.DirectiveList) bool {
		for _, d := range list {
			if spec := lookupDirective(d.Name); spec != nil && spec.exclude != nil && spec.exclude(d, m.settings) {
				return true
			}
		}
		return false
	}
	defs := m.doc.Definitions[:0]
	for _, def := range m.doc.Definitions {
		if !def.BuiltIn && excluded(def.Directives) {
			continue
		}
		defs = append(defs, def)
		if def.BuiltIn {
			continue
		}
		fields := def.Fields[:0]
		for _, field := range def.Fields {
			if excluded(field.Directives) {
				continue
			}
			args := field.Arguments[:0]
			for _, arg := range field.Arguments {
				if !excluded(arg.Directives) {
					args = append(args, arg)
				}
			}
			field.Arguments = args
			fields = append(fields, field)
		}
		def.Fields = fields
	}
	m.doc.Definitions = defs
}

// definition returns the type definition with the name, or nil.
func (m *manipulator) definition(name string) *ast.Definition {
	for _, def := range m.doc.Definitions {
		if def.Name == name {
			return def
		}
	}
	return nil
}

// ensure adds a generated type unless a type with its name exists.
func (m *manipulator) ensure(def *ast.Definition) {
	if m.definition(def.Name) == nil {
		m.doc.Definitions = append(m.doc.Definitions, def)
	}
}

// paginationKind is a pagination style.
type paginationKind int

const (
	// paginatorKind is offset pagination with a total (PaginatorInfo).
	paginatorKind paginationKind = iota
	// simpleKind is offset pagination without a total (SimplePaginatorInfo).
	simpleKind
	// connectionKind is a Relay cursor connection (PageInfo).
	connectionKind
)

// pagination is how a paginated field pages.
type pagination struct {
	kind         paginationKind
	node         string
	defaultCount int
	maxCount     int
}

func parsePaginationKind(d *ast.Directive) (paginationKind, bool, error) {
	value, ok := dirString(d, "type")
	if !ok {
		return paginatorKind, false, nil
	}
	switch value {
	case "PAGINATOR", "paginator":
		return paginatorKind, true, nil
	case "SIMPLE", "simple":
		return simpleKind, true, nil
	case "CONNECTION", "connection", "relay":
		return connectionKind, true, nil
	}
	return 0, false, fmt.Errorf("lighthouse: the pagination type [%s] of @%s is not one of PAGINATOR, SIMPLE or CONNECTION", value, d.Name)
}

// paginate turns a list field into a paginated field: it adds the first and page (or after)
// arguments, replaces the type with the paginator type and generates the paginator types. A field
// without a type argument is only paginated when always is set (@paginate, not relations).
func (m *manipulator) paginate(s site, d *ast.Directive, always bool) error {
	kind, explicit, err := parsePaginationKind(d)
	if err != nil {
		return err
	}
	if !explicit && !always {
		return nil
	}
	field := s.field
	if field.Type.Elem == nil {
		return fmt.Errorf("lighthouse: the paginated field %s must have a list type such as [%s!]!", s, field.Type.Name())
	}
	node := field.Type.Name()

	defaultCount, ok := dirInt(d, "defaultCount")
	if !ok {
		defaultCount = m.settings.paginationDefaultCount
	}
	maxCount, ok := dirInt(d, "maxCount")
	if !ok {
		maxCount = m.settings.paginationMaxCount
	}

	description := "Limits number of fetched items."
	if maxCount > 0 {
		description += fmt.Sprintf(" Maximum allowed value: %d.", maxCount)
	}
	first := &ast.ArgumentDefinition{Name: "first", Description: description, Type: ast.NonNullNamedType("Int", nil)}
	if defaultCount > 0 {
		first.DefaultValue = &ast.Value{Kind: ast.IntValue, Raw: fmt.Sprint(defaultCount)}
	}
	field.Arguments = append(field.Arguments, first)

	var wrapper, info string
	switch kind {
	case connectionKind:
		field.Arguments = append(field.Arguments, &ast.ArgumentDefinition{
			Name: "after", Description: "A cursor after which elements are returned.", Type: ast.NamedType("String", nil),
		})
		wrapper, info = node+"Connection", "PageInfo"
	case simpleKind:
		field.Arguments = append(field.Arguments, &ast.ArgumentDefinition{
			Name: "page", Description: "The offset from which items are returned.", Type: ast.NamedType("Int", nil),
		})
		wrapper, info = node+"SimplePaginator", "SimplePaginatorInfo"
	default:
		field.Arguments = append(field.Arguments, &ast.ArgumentDefinition{
			Name: "page", Description: "The offset from which items are returned.", Type: ast.NamedType("Int", nil),
		})
		wrapper, info = node+"Paginator", "PaginatorInfo"
	}
	field.Type = ast.NonNullNamedType(wrapper, nil)

	for _, def := range paginatorTypes(kind, node, wrapper, info) {
		m.ensure(def)
	}
	m.info.paginated[s.typ.Name+"."+field.Name] = &pagination{
		kind: kind, node: node, defaultCount: defaultCount, maxCount: maxCount,
	}
	return nil
}

func object(name, description string, fields ...*ast.FieldDefinition) *ast.Definition {
	return &ast.Definition{Kind: ast.Object, Name: name, Description: description, Fields: fields}
}

func fieldDef(name string, typ *ast.Type, description string) *ast.FieldDefinition {
	return &ast.FieldDefinition{Name: name, Type: typ, Description: description}
}

func nonNullList(name string) *ast.Type {
	return ast.NonNullListType(ast.NonNullNamedType(name, nil), nil)
}

func paginatorTypes(kind paginationKind, node, wrapper, info string) []*ast.Definition {
	var types []*ast.Definition
	nn := func(name string) *ast.Type { return ast.NonNullNamedType(name, nil) }
	named := func(name string) *ast.Type { return ast.NamedType(name, nil) }

	switch kind {
	case connectionKind:
		edge := node + "Edge"
		types = append(types,
			object(wrapper, fmt.Sprintf("A paginated list of %s edges.", node),
				fieldDef("pageInfo", nn("PageInfo"), "Pagination information about the list of edges."),
				fieldDef("edges", nonNullList(edge), fmt.Sprintf("A list of %s edges.", node)),
			),
			object(edge, fmt.Sprintf("An edge that contains a node of type %s and a cursor.", node),
				fieldDef("node", nn(node), fmt.Sprintf("The %s node.", node)),
				fieldDef("cursor", nn("String"), "A unique cursor that can be used for pagination."),
			),
			object("PageInfo", "Information about pagination using a Relay style cursor connection.",
				fieldDef("hasNextPage", nn("Boolean"), "When paginating forwards, are there more items?"),
				fieldDef("hasPreviousPage", nn("Boolean"), "When paginating backwards, are there more items?"),
				fieldDef("startCursor", named("String"), "The cursor to continue paginating backwards."),
				fieldDef("endCursor", named("String"), "The cursor to continue paginating forwards."),
				fieldDef("total", nn("Int"), "Total number of nodes in the paginated connection."),
				fieldDef("count", nn("Int"), "Number of nodes in the current page."),
				fieldDef("currentPage", nn("Int"), "Index of the current page."),
				fieldDef("lastPage", nn("Int"), "Index of the last available page."),
			),
		)
	case simpleKind:
		types = append(types,
			object(wrapper, fmt.Sprintf("A paginated list of %s items.", node),
				fieldDef("paginatorInfo", nn(info), "Pagination information about the list of items."),
				fieldDef("data", nonNullList(node), fmt.Sprintf("A list of %s items.", node)),
			),
			object("SimplePaginatorInfo", "Information about pagination using a simple paginator.",
				fieldDef("count", nn("Int"), "Number of items in the current page."),
				fieldDef("currentPage", nn("Int"), "Index of the current page."),
				fieldDef("firstItem", named("Int"), "Index of the first item in the current page."),
				fieldDef("lastItem", named("Int"), "Index of the last item in the current page."),
				fieldDef("perPage", nn("Int"), "Number of items per page."),
				fieldDef("hasMorePages", nn("Boolean"), "Are there more pages after this one?"),
			),
		)
	default:
		types = append(types,
			object(wrapper, fmt.Sprintf("A paginated list of %s items.", node),
				fieldDef("paginatorInfo", nn(info), "Pagination information about the list of items."),
				fieldDef("data", nonNullList(node), fmt.Sprintf("A list of %s items.", node)),
			),
			object("PaginatorInfo", "Information about pagination using a fully featured paginator.",
				fieldDef("count", nn("Int"), "Number of items in the current page."),
				fieldDef("currentPage", nn("Int"), "Index of the current page."),
				fieldDef("firstItem", named("Int"), "Index of the first item in the current page."),
				fieldDef("hasMorePages", nn("Boolean"), "Are there more pages after this one?"),
				fieldDef("lastItem", named("Int"), "Index of the last item in the current page."),
				fieldDef("lastPage", nn("Int"), "Index of the last available page."),
				fieldDef("perPage", nn("Int"), "Number of items per page."),
				fieldDef("total", nn("Int"), "Number of total available items."),
			),
		)
	}
	return types
}

// orderBy generates the input and enum types of an @orderBy argument and sets its type.
func (m *manipulator) orderBy(s site, d *ast.Directive) error {
	if dirHas(d, "relations") {
		return fmt.Errorf("lighthouse: @orderBy(relations: ...) on %s is not supported yet", s)
	}
	if dirHas(d, "columns") && dirHas(d, "columnsEnum") {
		return fmt.Errorf("lighthouse: the @orderBy directive on %s can only have one of the following arguments: `columns`, `columnsEnum`", s)
	}

	m.ensure(&ast.Definition{
		Kind: ast.Enum, Name: "SortOrder", Description: "Directions for ordering a list of records.",
		EnumValues: ast.EnumValueList{
			{Name: "ASC", Description: "Sort records in ascending order."},
			{Name: "DESC", Description: "Sort records in descending order."},
		},
	})

	where := fmt.Sprintf("%s.%s.%s", s.typ.Name, s.field.Name, s.arg.Name)
	prefix := Studly(s.typ.Name) + Studly(s.field.Name) + Studly(s.arg.Name)
	columnType := ""
	if columns, ok := dirStrings(d, "columns"); ok {
		columnType = prefix + "Column"
		values := make(ast.EnumValueList, 0, len(columns))
		for _, column := range columns {
			values = append(values, &ast.EnumValueDefinition{
				Name:       enumValueName(column),
				Directives: ast.DirectiveList{enumDirective(column)},
			})
		}
		m.ensure(&ast.Definition{
			Kind: ast.Enum, Name: columnType, Description: "Allowed column names for " + where + ".", EnumValues: values,
		})
	} else if enum, ok := dirString(d, "columnsEnum"); ok {
		columnType = enum
	}

	clause := "OrderByClause"
	description := "Allows ordering a list of records."
	if columnType != "" {
		clause = prefix + "OrderByClause"
		description = "Order by clause for " + where + "."
	} else {
		columnType = "String"
	}
	m.ensure(&ast.Definition{
		Kind: ast.InputObject, Name: clause, Description: description,
		Fields: ast.FieldList{
			{Name: "column", Description: "The column that is used for ordering.", Type: ast.NonNullNamedType(columnType, nil)},
			{Name: "order", Description: "The direction that is used for ordering.", Type: ast.NonNullNamedType("SortOrder", nil)},
		},
	})
	s.arg.Type = ast.ListType(ast.NonNullNamedType(clause, nil), nil)
	return nil
}

// enumDirective builds @enum(value: "...") for a generated enum value.
func enumDirective(value string) *ast.Directive {
	return &ast.Directive{
		Name:     "enum",
		Location: ast.LocationEnumValue,
		Arguments: ast.ArgumentList{
			{Name: "value", Value: &ast.Value{Kind: ast.StringValue, Raw: value}},
		},
	}
}
