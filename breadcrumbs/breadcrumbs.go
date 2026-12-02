// Package breadcrumbs defines named breadcrumbs with parents and parameters,
// generates the trail of a page and renders it as Bootstrap 5 or Tailwind
// HTML and as a schema.org JSON-LD BreadcrumbList.
//
// It is the Go counterpart of the PHP package diglactic/laravel-breadcrumbs
// and depends on nothing but the standard library. There is no global
// registry: create a [Registry], define breadcrumbs on it and pass it around.
//
//	reg := breadcrumbs.NewRegistry()
//	_ = reg.Define("home", func(b *breadcrumbs.Builder, _ breadcrumbs.Params) {
//		b.Push("Home", "/")
//	})
//	_ = reg.Define("blog", func(b *breadcrumbs.Builder, _ breadcrumbs.Params) {
//		b.Parent("home")
//		b.Push("Blog", "/blog")
//	})
//
//	trail, err := reg.Generate(ctx, "blog", nil)
//	html := trail.HTML(breadcrumbs.HTMLOptions{})
//
// This is a community package, not an official Laravel package.
package breadcrumbs

// MaxDepth is the deepest chain of parents a trail may have. A breadcrumb that
// is its own ancestor hits it and fails with [ErrTooDeep].
const MaxDepth = 32
