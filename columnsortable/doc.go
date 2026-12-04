// Package columnsortable sorts queries by a request's sort and direction and
// renders sortable table header links. It is the Go counterpart of the PHP
// package kyslik/column-sortable (and of the Rust crate laravel-column-sortable)
// and a community package, not an official Laravel package.
//
// The package needs only the standard library. A [Spec] says which columns a
// model lets requests sort by (the PHP $sortable, $sortableAs and
// $sortableRelations and the {column}Sortable hooks), [Spec.Plan] and
// [Spec.Resolve] turn a request into a [Plan] (a join, an ORDER BY or a hook to
// call), and [Link] renders the anchor with its icon. For Laravel Go use
// github.com/ozkanozcan/ozsuite-go/laravelgo/columnsortable.
//
//	users := columnsortable.NewSpec("users").
//		Sortable("id", "name", "email").
//		Relation(columnsortable.HasOne("detail", "user_details", "user_id", "id").Sortable("phone_number"))
//
//	req := columnsortable.NewRequestState("/users", "sort=name&direction=desc")
//	plan, err := users.Resolve(req, nil, columnsortable.DefaultOptions())
//	html, err := columnsortable.NewLink("name").Render(req, columnsortable.DefaultOptions())
package columnsortable
