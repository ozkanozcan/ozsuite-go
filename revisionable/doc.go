// Package revisionable is the framework-free core of the Laravel Go
// counterpart of venturecraft/revisionable: it decides which changes of a
// model are stored as revisions, applies the history limit and cleanup, and
// formats the stored values for display.
//
// It is a community package, not an official Laravel package. The Laravel Go
// adapter that stores the revisions in a database is
// github.com/ozkanozcan/ozsuite-go/laravelgo/revisionable.
//
// The core works on text: a [FieldChange] holds the old and new value of one
// column as *string (nil is NULL).
//
//	opts := revisionable.Options{DontKeep: []string{"views"}, HistoryLimit: 500, Cleanup: true}.WithDefaults()
//	plan := opts.PlanUpdate(changes, existing, userID, nil)
//	// store plan.Revisions after deleting the plan.Prune oldest ones
package revisionable
