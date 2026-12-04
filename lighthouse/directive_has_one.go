package lighthouse

import "github.com/vektah/gqlparser/v2/ast"

// @hasOne resolves the first related model whose foreign key (user_id on User) points at the parent.
func init() {
	register(&directive{
		name: "hasOne",
		sdl: `"Corresponds to the Eloquent relationship HasOne."
directive @hasOne(relation: String, scopes: [String!], foreignKey: String, localKey: String) on FIELD_DEFINITION`,
		field: func(b *fieldBuilder, d *ast.Directive) error { return relationField(hasOne, b, d) },
	})
}
