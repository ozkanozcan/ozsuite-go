// Package nestedset implements the nested set model for hierarchical data:
// every node stores a left and a right number so that a whole subtree is one
// range, and ancestors, descendants, depth and ordering need no recursion.
//
// It uses only the standard library and needs no framework or database. It is
// the Go counterpart of the algorithmic part of the PHP package
// kalnoy/nestedset (the Laravel integration lives in the laravelgo/nestedset
// adapter):
//
//   - [PlanMove], [Move] and [Gap] compute the renumbering that inserting,
//     moving and deleting a node need. They also produce the SQL fragments
//     (SQL) the adapter runs.
//   - [Forest] is an in-memory nested set that applies those plans, so the
//     rules can be used and tested without a database.
//   - [Check] counts the four kinds of inconsistency and [Fix] rebuilds the
//     numbers from the parent ids.
//   - [ToTree] and [ToFlatTree] build a tree of any item type from a flat list.
//
// Numbers start at 1: a leaf has Rgt = Lft + 1 and a tree with n nodes spans
// 1..2n.
//
// It is a community package, not an official Laravel package.
package nestedset
