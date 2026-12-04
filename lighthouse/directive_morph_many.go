package lighthouse

import "github.com/vektah/gqlparser/v2/ast"

// @morphMany resolves the related models whose polymorphic columns point at the parent, as a list
// or, with type, paginated.
func init() {
	register(&directive{
		name: "morphMany",
		sdl: `"Corresponds to the Eloquent relationship MorphMany."
directive @morphMany(relation: String, scopes: [String!], type: _LighthousePaginateType, defaultCount: Int, maxCount: Int, morphName: String, morphType: String, foreignKey: String, localKey: String) on FIELD_DEFINITION`,
		manipulate: func(m *manipulator, s site, d *ast.Directive) error { return m.paginate(s, d, false) },
		field:      func(b *fieldBuilder, d *ast.Directive) error { return relationField(morphMany, b, d) },
	})
}
