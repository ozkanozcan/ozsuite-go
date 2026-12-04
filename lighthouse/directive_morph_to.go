package lighthouse

import (
	"sort"

	"github.com/vektah/gqlparser/v2/ast"
)

// @morphTo resolves the model that the parent's polymorphic columns point at: Image.imageable
// reads imageable_type and imageable_id. The type column holds a MorphMap alias or the model name
// (or a class whose basename is the type name). Rows get a __typename attribute, so unions and
// interfaces resolve without a type resolver.
func init() {
	register(&directive{
		name: "morphTo",
		sdl: `"Corresponds to the Eloquent relationship MorphTo."
directive @morphTo(relation: String, scopes: [String!], id: String, type: String) on FIELD_DEFINITION`,
		field: func(b *fieldBuilder, d *ast.Directive) error {
			name := Snake(dirStringOr(d, "relation", b.site.field.Name))
			idColumn := dirStringOr(d, "id", name+"_id")
			typeColumn := dirStringOr(d, "type", name+"_type")
			scopes, _ := dirStrings(d, "scopes")
			return b.setResolver("morphTo", func(c *fieldCall) ([]any, []error) {
				ds, err := c.source()
				if err != nil {
					return c.fail(err)
				}
				s := c.e.s
				byType := map[string][]any{}
				seen := map[string]bool{}
				for _, parent := range c.parents {
					typeValue, _ := attribute(parent, typeColumn)
					id, _ := attribute(parent, idColumn)
					typeText, ok := toString(typeValue)
					key, hasKey := keyOf(id)
					if !ok || typeText == "" || !hasKey {
						continue
					}
					typeName := s.morphType(typeText)
					if !seen[typeName+"\x00"+key] {
						seen[typeName+"\x00"+key] = true
						byType[typeName] = append(byType[typeName], id)
					}
				}
				typeNames := make([]string, 0, len(byType))
				for typeName := range byType {
					typeNames = append(typeNames, typeName)
				}
				sort.Strings(typeNames)
				found := map[string]Row{}
				for _, typeName := range typeNames {
					model := s.modelForType(typeName)
					q := Query{Table: model.table, Conditions: []Condition{In{Column: model.key, Values: byType[typeName]}}}
					q.Conditions = append(q.Conditions, s.baseConditions(model, c.parts.trashed, c.parts.withoutScopes)...)
					for _, scope := range scopes {
						if fn, ok := s.scopes[model.name+"."+scope]; ok {
							fn(&q, nil)
						}
					}
					rows, err := ds.Select(c.ctx, q)
					if err != nil {
						return c.fail(err)
					}
					for _, row := range rows {
						if key, ok := keyOf(row[model.key]); ok {
							typed := copyRow(row)
							typed["__typename"] = typeName
							found[typeName+"\x00"+key] = typed
						}
					}
				}
				out := make([]any, len(c.parents))
				for i, parent := range c.parents {
					typeValue, _ := attribute(parent, typeColumn)
					id, _ := attribute(parent, idColumn)
					typeText, _ := toString(typeValue)
					key, _ := keyOf(id)
					if row, ok := found[s.morphType(typeText)+"\x00"+key]; ok {
						out[i] = row
					}
				}
				return out, nil
			})
		},
	})
}
