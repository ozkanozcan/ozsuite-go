package lighthouse

import (
	"fmt"

	"github.com/vektah/gqlparser/v2/ast"
)

// @node registers a type for Relay's global object identification: the type implements the Node
// interface and Query.node(id: ID! @globalId): Node is added unless the schema defines it. The node
// field finds the object through the type's model by key, or calls the registered resolver
// (Builder.Resolver) with the decoded id in Args["id"].
func init() {
	register(&directive{
		name: "node",
		sdl: `"Register a type for Relay's global object identification."
directive @node(resolver: String, model: String) on OBJECT`,
		manipulate: func(m *manipulator, s site, d *ast.Directive) error {
			if s.field != nil {
				return nil
			}
			m.info.nodes[s.typ.Name] = d
			m.ensure(&ast.Definition{
				Kind: ast.Interface, Name: "Node", Description: "Any object implementing this type can be found by ID through `Query.node`.",
				Fields: ast.FieldList{{Name: "id", Description: "Global identifier that can be used to resolve any Node implementation.", Type: ast.NonNullNamedType("ID", nil)}},
			})
			if !containsString(s.typ.Interfaces, "Node") {
				s.typ.Interfaces = append(s.typ.Interfaces, "Node")
			}
			query := m.definition("Query")
			if query == nil {
				return fmt.Errorf("lighthouse: @node on %s needs a Query type", s)
			}
			if query.Fields.ForName("node") == nil {
				query.Fields = append(query.Fields, &ast.FieldDefinition{
					Name: "node", Description: "Fetch an object by its globally unique ID.",
					Arguments: ast.ArgumentDefinitionList{{
						Name: "id", Description: "The global ID of the object.", Type: ast.NonNullNamedType("ID", nil),
						Directives: ast.DirectiveList{{Name: "globalId", Location: ast.LocationArgumentDefinition}},
					}},
					Type: ast.NamedType("Node", nil),
				})
			}
			return nil
		},
	})
}

// nodeResolver resolves Query.node for the types registered with @node.
func (s *Server) nodeResolver() (resolveFunc, error) {
	type nodeType struct {
		resolver ResolverFunc
		model    modelRef
	}
	types := map[string]nodeType{}
	for typeName, d := range s.info.nodes {
		entry := nodeType{model: s.modelForType(typeName)}
		if name, ok := dirString(d, "resolver"); ok {
			fn, found := lookupByName(s.resolvers, name)
			if !found {
				return nil, fmt.Errorf("lighthouse: type [%s]: no resolver [%s] is registered for @node", typeName, name)
			}
			entry.resolver = fn
		} else if class, ok := dirString(d, "model"); ok {
			entry.model = s.modelByClass(class)
		}
		types[typeName] = entry
	}
	return func(c *fieldCall) ([]any, []error) {
		var typeName, id string
		switch v := c.args["id"].(type) {
		case []any:
			if len(v) == 2 {
				typeName, _ = toString(v[0])
				id, _ = toString(v[1])
			}
		case string:
			var err error
			if typeName, id, err = DecodeGlobalID(v); err != nil {
				return c.fail(NewClientError("The given ID is not a valid global ID."))
			}
		}
		entry, ok := types[typeName]
		if !ok {
			return c.fail(NewClientError("[%s] is not a type registered for @node.", typeName))
		}
		var found any
		if entry.resolver != nil {
			value, err := entry.resolver(ResolveParams{Context: c.ctx, Args: Row{"id": id}, ParentType: c.plan.typ.Name, FieldName: c.plan.def.Name})
			if err != nil {
				return c.fail(err)
			}
			found = value
		} else {
			ds, err := c.source()
			if err != nil {
				return c.fail(err)
			}
			q := Query{Table: entry.model.table, Conditions: []Condition{Eq(entry.model.key, id)}, Limit: 1}
			q.Conditions = append(q.Conditions, s.baseConditions(entry.model, "", nil)...)
			rows, err := ds.Select(c.ctx, q)
			if err != nil {
				return c.fail(err)
			}
			if len(rows) > 0 {
				found = rows[0]
			}
		}
		if row, ok := found.(Row); ok {
			typed := copyRow(row)
			typed["__typename"] = typeName
			found = typed
		}
		return c.same(found, nil)
	}, nil
}
