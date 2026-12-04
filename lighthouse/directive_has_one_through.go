package lighthouse

import "github.com/vektah/gqlparser/v2/ast"

// @hasOneThrough resolves the first related model reached through an intermediate model:
// Mechanic.carOwner through Car reads cars.mechanic_id and owners.car_id. The intermediate model is
// named with through (an extension of this port, since the PHP relation method is not available).
func init() {
	register(&directive{
		name: "hasOneThrough",
		sdl: `"Corresponds to the Eloquent relationship HasOneThrough."
directive @hasOneThrough(relation: String, scopes: [String!], through: String, firstKey: String, secondKey: String, localKey: String, secondLocalKey: String) on FIELD_DEFINITION`,
		field: func(b *fieldBuilder, d *ast.Directive) error {
			if !dirHas(d, "through") {
				return b.errorf("@hasOneThrough needs the intermediate model, such as through: \"Car\"")
			}
			return relationField(hasOneThrough, b, d)
		},
	})
}
