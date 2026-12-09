# nestedset

The nested set model for Go: renumbering rules for insert, move and delete, an in-memory `Forest`, consistency
checking, fixing from parent ids and tree building. Standard library only, no framework and no database. Part of
OzSuite for Go.

For Laravel Go models and SQL use the adapter module, see [laravelgo/nestedset](../laravelgo/nestedset). This is a
community package, not an official Laravel package.

**PHP counterpart:** [kalnoy/nestedset](https://github.com/lazychaser/laravel-nestedset) by Alexander Kalnoy
(see NOTICE). This module is its algorithmic part.

**Laravel Go compatibility:** the adapter module [laravelgo/nestedset](../laravelgo/nestedset) requires Laravel Go v0.3.0
since v0.1.1.

## Install

```shell
go get github.com/ozkanozcan/ozsuite-go/nestedset
```

Requires Go 1.24 or newer.

## Usage

```go
f := &nestedset.Forest{}
f.Place(1, nestedset.Root())
f.Place(2, nestedset.AppendToNode(1))
f.Place(3, nestedset.AppendToNode(2))
f.Place(4, nestedset.BeforeNode(2))   // sibling of 2, takes its parent
f.Place(1, nestedset.AppendToNode(3)) // nestedset.ErrIntoItself

f.Ancestors(3)   // nodes 1 and 2
f.Descendants(1) // nodes 4, 2, 3 in order
f.Delete(2)      // removes 2 and 3 and closes the gap

e := nestedset.Check(nodes)           // Errors{Oddness, Duplicates, WrongParent, MissingParent}
res := nestedset.Fix(nodes, nil)      // new Lft, Rgt and ParentID of the nodes that changed
tree := nestedset.ToTree(items, func(it Item) nestedset.Node { return it.Node })
```

`PlanMove(lft, rgt, position)` and `Gap` are the building blocks the SQL adapter uses; `Move.SQL(col)` and
`Gap.SQL(col)` return the CASE expression and arguments that renumber a column.

Keys are `int64`. Numbers start at 1 and a tree of n nodes spans 1..2n.

## Coverage of kalnoy/nestedset

This module covers the algorithms; the database and model parts live in the adapter. Estimated 80% of the package
together with the adapter.

| Feature | Status |
| --- | --- |
| Insert as root, child (append, prepend), before, after | done (`Forest.Place`, `Placement`) |
| Move subtree, reject move into itself | done |
| Delete subtree and close the gap | done |
| Ancestors, descendants, children, depth (in memory) | done |
| toTree, toFlatTree | done |
| Consistency check (4 error kinds), `isBroken` | done (`Check`) |
| fixTree, fixSubtree | done (`Fix`) |
| SQL, query builder, model events, migration macros | adapter |
| Soft deletes, custom column names, non-integer keys | not done |

## Support and custom work

This package is built and maintained by [Özkan Özcan](https://ozkanozcan.com). See it running in the
[live demo](https://godemo.ozkanozcan.com).

Need a fix sooner, a custom feature, a port of another Laravel package, or a project moved to Laravel Go?
[Hire me](https://ozkanozcan.com/laravel-rust/?utm_source=github&utm_medium=readme&utm_campaign=ozsuite-go-nestedset): I reply within one working day.
