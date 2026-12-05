// Package flash builds flash notifications: success, error, warning and info
// messages, overlay modals and alerts that must be dismissed, several of them
// in one request, rendered as Bootstrap HTML for the next page.
//
// It uses only the standard library and does not need a web framework or a
// session. It is the Go counterpart of the laravel-flash Rust crate and of the
// PHP package laracasts/flash. The Laravel Go integration (the session, the
// view functions) lives in the laravelgo/flash adapter.
//
//	store := flash.NewMemoryStore()
//	n := flash.New(store)
//
//	n.Message("Welcome Aboard!")
//	n.Error("Sorry! Please try again.").Important()
//	n.Overlay("You are now a member!", "Yay")
//
//	store.NextRequest() // the next request shows them once
//	html := flash.Render(store.Pending(), flash.DefaultHTMLOptions())
//
// A [Store] holds the messages between two requests; implement it to keep
// them in a cookie, a cache or a database.
//
// It is a community package, not an official Laravel package.
package flash
