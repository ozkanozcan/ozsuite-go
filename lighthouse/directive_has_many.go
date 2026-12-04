package lighthouse

import "github.com/vektah/gqlparser/v2/ast"

// @hasMany resolves the related models whose foreign key (user_id on User) points at the parent,
// as a list or, with type, paginated.
func init() {
	register(&directive{
		name: "hasMany",
		sdl: `"Corresponds to the Eloquent relationship HasMany."
directive @hasMany(relation: String, scopes: [String!], foreignKey: String, localKey: String, type: _LighthousePaginateType, defaultCount: Int, maxCount: Int) on FIELD_DEFINITION`,
		manipulate: func(m *manipulator, s site, d *ast.Directive) error { return m.paginate(s, d, false) },
		field:      func(b *fieldBuilder, d *ast.Directive) error { return relationField(hasMany, b, d) },
	})
}
