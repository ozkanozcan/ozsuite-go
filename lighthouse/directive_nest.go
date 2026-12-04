package lighthouse

// @nest applies the directives of the fields of a nested input (such as @eq or @where) without
// spreading its values into the parent arguments.
func init() {
	register(&directive{
		name: "nest",
		sdl: `"A no-op nested arg resolver that delegates all calls to the ArgResolver directives of its children."
directive @nest on ARGUMENT_DEFINITION | INPUT_FIELD_DEFINITION`,
	})
}
