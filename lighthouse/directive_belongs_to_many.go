package lighthouse

import "github.com/vektah/gqlparser/v2/ast"

// @belongsToMany resolves the related models through a pivot table (role_user for User.roles),
// as a list or, with type, paginated. Each row gets a pivot attribute with its pivot row.
func init() {
	register(&directive{
		name: "belongsToMany",
		sdl: `"Corresponds to the Eloquent relationship BelongsToMany."
directive @belongsToMany(relation: String, scopes: [String!], type: _LighthousePaginateType, defaultCount: Int, maxCount: Int, table: String, foreignPivotKey: String, relatedPivotKey: String, parentKey: String, relatedKey: String) on FIELD_DEFINITION`,
		manipulate: func(m *manipulator, s site, d *ast.Directive) error { return m.paginate(s, d, false) },
		field:      func(b *fieldBuilder, d *ast.Directive) error { return relationField(belongsToMany, b, d) },
	})
}
