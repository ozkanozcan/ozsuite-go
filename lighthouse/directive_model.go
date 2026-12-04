package lighthouse

// @model names the model class (and optionally the table) of an object type; modelForType reads it.
func init() {
	register(&directive{
		name: "model",
		sdl: `"Map a model class to an object type."
directive @model(class: String, table: String) on OBJECT`,
	})
}
