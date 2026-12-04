package lighthouse

import "github.com/vektah/gqlparser/v2/ast"

// @show keeps an element in the schema only in the listed environments, @hide removes it in them
// (Config.Environment). @feature keeps it only while a feature flag (Config.Features) is in the
// wanted state. They are applied once, when the schema is built.
func init() {
	register(&directive{
		name: "show",
		sdl: `"Includes the annotated element from the schema conditionally."
directive @show(env: [String!]!) repeatable on ARGUMENT_DEFINITION | INPUT_FIELD_DEFINITION | FIELD_DEFINITION | OBJECT`,
		exclude: func(d *ast.Directive, settings schemaSettings) bool {
			envs, _ := dirStrings(d, "env")
			return !containsString(envs, settings.environment)
		},
	})
	register(&directive{
		name: "hide",
		sdl: `"Excludes the annotated element from the schema conditionally."
directive @hide(env: [String!]!) repeatable on ARGUMENT_DEFINITION | INPUT_FIELD_DEFINITION | FIELD_DEFINITION | OBJECT`,
		exclude: func(d *ast.Directive, settings schemaSettings) bool {
			envs, _ := dirStrings(d, "env")
			return containsString(envs, settings.environment)
		},
	})
	register(&directive{
		name: "feature",
		sdl: `"Include the annotated element in the schema depending on a feature flag."
directive @feature(name: String!, when: _LighthouseFeatureState! = ACTIVE) repeatable on ARGUMENT_DEFINITION | INPUT_FIELD_DEFINITION | FIELD_DEFINITION | OBJECT

"Options for the when argument of @feature."
enum _LighthouseFeatureState {
  ACTIVE
  INACTIVE
}`,
		exclude: func(d *ast.Directive, settings schemaSettings) bool {
			name, _ := dirString(d, "name")
			active := settings.features != nil && settings.features(name)
			want := dirStringOr(d, "when", "ACTIVE") != "INACTIVE"
			return active != want
		},
	})
}

func containsString(list []string, value string) bool {
	for _, item := range list {
		if item == value {
			return true
		}
	}
	return false
}
