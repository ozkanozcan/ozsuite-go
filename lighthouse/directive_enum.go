package lighthouse

// @enum sets the internal value of an enum value: arguments receive it and results map it back to
// the enum value's name.
func init() {
	register(&directive{
		name: "enum",
		sdl: `"Assign an internal value to an enum key."
directive @enum(value: _LighthouseAny) on ENUM_VALUE`,
	})
}
