package lighthouse

// @scalar names the implementation of a custom scalar, registered with Builder.Scalar.
func init() {
	register(&directive{
		name: "scalar",
		sdl: `"Reference a class implementing a scalar definition."
directive @scalar(class: String!) on SCALAR`,
	})
}
