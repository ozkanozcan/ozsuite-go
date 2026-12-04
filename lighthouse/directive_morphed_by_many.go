package lighthouse

import "github.com/vektah/gqlparser/v2/ast"

// @morphedByMany is the inverse of @morphToMany: Tag.posts reads taggables (tag_id,
// taggable_type = "Post", taggable_id). morphName defaults to the singular parent name with "able".
func init() {
	register(&directive{
		name: "morphedByMany",
		sdl: `"Corresponds to the Eloquent relationship MorphedByMany."
directive @morphedByMany(relation: String, scopes: [String!], type: _LighthousePaginateType, defaultCount: Int, maxCount: Int, morphName: String, table: String, foreignPivotKey: String, relatedPivotKey: String, parentKey: String, relatedKey: String) on FIELD_DEFINITION`,
		manipulate: func(m *manipulator, s site, d *ast.Directive) error { return m.paginate(s, d, false) },
		field:      func(b *fieldBuilder, d *ast.Directive) error { return relationField(morphedByMany, b, d) },
	})
}
