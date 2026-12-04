package lighthouse

import "github.com/vektah/gqlparser/v2/ast"

// @morphToMany resolves the related models through a polymorphic pivot table: Post.tags reads
// taggables (taggable_id, taggable_type = "Post", tag_id). morphName defaults to the singular
// relation name with "able".
func init() {
	register(&directive{
		name: "morphToMany",
		sdl: `"Corresponds to the Eloquent relationship MorphToMany."
directive @morphToMany(relation: String, scopes: [String!], type: _LighthousePaginateType, defaultCount: Int, maxCount: Int, morphName: String, table: String, foreignPivotKey: String, relatedPivotKey: String, parentKey: String, relatedKey: String) on FIELD_DEFINITION`,
		manipulate: func(m *manipulator, s site, d *ast.Directive) error { return m.paginate(s, d, false) },
		field:      func(b *fieldBuilder, d *ast.Directive) error { return relationField(morphToMany, b, d) },
	})
}
