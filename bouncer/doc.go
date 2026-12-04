// Package bouncer is roles and abilities for Go: the Go counterpart of the
// PHP package silber/bouncer. A community package, not an official Laravel
// package.
//
// A [Bouncer] works over a [Store]. [MemoryStore] ships here; the adapter
// module laravelgo/bouncer adds an SQL store for Laravel Go. Authorities and
// targets are [Entity] values (a kind such as "users", an id, attributes).
//
//	b := bouncer.New(bouncer.NewMemoryStore())
//	alice := bouncer.NewEntity("users", 1)
//
//	b.Assign("editor").To(ctx, alice)
//	b.Allow("editor").ToOn(ctx, []string{"edit"}, bouncer.Class("posts"))
//	ok, _ := b.Can(ctx, alice, "edit", bouncer.NewEntity("posts", 3))
package bouncer
