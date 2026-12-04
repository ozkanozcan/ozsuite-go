# nestedset (Laravel Go)

Nested set trees in a relational table for Laravel Go: insert, move and delete that keep the numbering right,
ancestor, descendant and sibling queries, depth, tree building, consistency checking and fixing. Part of OzSuite for
Go.

**Laravel Go counterpart of [kalnoy/nestedset](https://github.com/lazychaser/laravel-nestedset)** by Alexander
Kalnoy (see NOTICE). A community package, not an official Laravel package. The algorithms live in the core module
[nestedset](../nestedset).

## Install

```shell
go get github.com/ozkanozcan/ozsuite-go/laravelgo/nestedset
```

Install the package in `bootstrap/app.go` for the console commands (the model functions work without it):

```go
Packages: []laravel.Package{nestedset.New()},
```

## Usage

```go
type Category struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
	nestedset.Node // _lft, _rgt, parent_id
}

// Optional: place plain model.Create calls and react to parent_id and delete.
func (c *Category) Creating(ctx context.Context) error { return nestedset.Creating(ctx, c) }
func (c *Category) Updating(ctx context.Context, v db.Values) error { return nestedset.Updating(ctx, c, v) }

// Migration
schema.Create(ctx, "categories", func(t *db.Blueprint) {
	t.ID()
	t.String("name")
	nestedset.Columns(t)
})

shop := &Category{Name: "Shop"}
nestedset.MakeRoot(ctx, shop)
tv := &Category{Name: "TV"}
nestedset.AppendTo(ctx, tv, shop)          // also moves an existing node with its subtree
nestedset.InsertBefore(ctx, phones, tv)
nestedset.Up(ctx, tv, 1)

all, _ := nestedset.All[Category](ctx)
tree := nestedset.ToTree(all)               // []*Branch[Category] with Children, Parent, Depth
desc, _ := nestedset.Descendants(ctx, shop)
leveled, _ := nestedset.WithDepth[Category](ctx, model.Query[Category]().OrderBy("_lft"))

broken, _ := nestedset.IsBroken[Category](ctx)
nestedset.FixTree[Category](ctx)            // rebuild _lft/_rgt from parent_id
nestedset.Delete(ctx, tv)                   // subtree and gap
```

Functions that change the tree refresh the nodes they receive, but other models in memory go stale, as the rows of
the table are renumbered: call `nestedset.Refresh(ctx, node)`. Delete either with `nestedset.Delete`, or forward
`Deleting` to `nestedset.Deleting` and call `model.Delete`, not both.

### Scopes

Implement `NestedSetScope() []nestedset.Scope` for tables with several trees (one menu per `menu_id`). Queries and
moves stay inside the scope and moving across scopes returns `ErrScope`. Functions that take no node
(`CountErrors`, `FixTree`, `All`, ...) accept scopes as arguments.

### Console commands

```shell
go run . nestedset:check categories [--key=id] [--scope=menu_id=1]
go run . nestedset:fix categories [--key=id] [--scope=menu_id=1]
```

`check` exits with status 1 when the tree is broken.

## Differences from the PHP package

- No deferred saving: `AppendTo` and friends write immediately, in a transaction. There is no `appendNode` pair.
- Keys must be integers. The column names are fixed (`_lft`, `_rgt`, `parent_id`).
- `CountErrors` reads the rows and checks them in Go; `wrong_parent` counts each node once.
- Moves do not touch `updated_at` of the rows that are only renumbered.
- No soft-delete awareness.

## Coverage of kalnoy/nestedset (about 80%)

| Feature | Status |
| --- | --- |
| Migration helpers (`nestedSet`, `dropNestedSet`) | done (`Columns`, `DropColumns`) |
| makeRoot, appendTo, prependTo, insertBefore, insertAfter, up, down | done |
| Move subtree, errors for illegal moves | done |
| Create with children, rebuildTree, rebuildSubtree | done (`CreateTree`, `RebuildTree`, `RebuildSubtree`) |
| Delete with descendants | done (`Delete`, `Deleting` hook) |
| parent_id change moves the node | done (`Updating` hook) |
| Parent, children, ancestors, descendants, siblings, next and previous nodes | done |
| Roots, leaves, whereIsRoot, hasChildren, defaultOrder, reversed | done (builder scopes) |
| withDepth | done (`WithDepth`, `DepthOf`) |
| toTree, toFlatTree | done |
| countErrors, isBroken, getTotalErrors, fixTree, fixSubtree | done |
| Scoping | done (`Scoper`) |
| isDescendantOf, isChildOf, isSiblingOf, isAncestorOf, isLeaf, isRoot | done |
| Service provider, console commands | done (not in PHP: `nestedset:check`, `nestedset:fix`) |
| Soft delete handling, replicate, custom column names, non-integer keys | not done |
| Eloquent relations that can be eager loaded | not applicable (use `Descendants`, `Ancestors`) |
