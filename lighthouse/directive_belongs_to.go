package lighthouse

import "github.com/vektah/gqlparser/v2/ast"

// @belongsTo resolves the model that the parent's foreign key points at: author reads author_id
// unless foreignKey says otherwise.
func init() {
	register(&directive{
		name: "belongsTo",
		sdl: `"Resolves a field through the Eloquent BelongsTo relationship."
directive @belongsTo(relation: String, scopes: [String!], foreignKey: String, ownerKey: String) on FIELD_DEFINITION`,
		field: func(b *fieldBuilder, d *ast.Directive) error { return relationField(belongsTo, b, d) },
	})
}
