package lighthouse

import "github.com/vektah/gqlparser/v2/ast"

// @morphOne resolves the first related model whose polymorphic columns point at the parent:
// Post.image reads images.imageable_id and images.imageable_type = "Post". morphName defaults to
// the singular relation name with "able".
func init() {
	register(&directive{
		name: "morphOne",
		sdl: `"Corresponds to the Eloquent relationship MorphOne."
directive @morphOne(relation: String, scopes: [String!], morphName: String, morphType: String, foreignKey: String, localKey: String) on FIELD_DEFINITION`,
		field: func(b *fieldBuilder, d *ast.Directive) error { return relationField(morphOne, b, d) },
	})
}
