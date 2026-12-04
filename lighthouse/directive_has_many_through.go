package lighthouse

import "github.com/vektah/gqlparser/v2/ast"

// @hasManyThrough resolves the related models reached through an intermediate model:
// Country.posts through User reads users.country_id and posts.user_id, as a list or, with type,
// paginated. The intermediate model is named with through.
func init() {
	register(&directive{
		name: "hasManyThrough",
		sdl: `"Corresponds to the Eloquent relationship HasManyThrough."
directive @hasManyThrough(relation: String, scopes: [String!], type: _LighthousePaginateType, defaultCount: Int, maxCount: Int, through: String, firstKey: String, secondKey: String, localKey: String, secondLocalKey: String) on FIELD_DEFINITION`,
		manipulate: func(m *manipulator, s site, d *ast.Directive) error { return m.paginate(s, d, false) },
		field: func(b *fieldBuilder, d *ast.Directive) error {
			if !dirHas(d, "through") {
				return b.errorf("@hasManyThrough needs the intermediate model, such as through: \"User\"")
			}
			return relationField(hasManyThrough, b, d)
		},
	})
}
