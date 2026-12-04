# Changelog

## v0.1.0

- `Node` to embed in a model (`_lft`, `_rgt`, `parent_id`), `Columns` and `DropColumns` migration helpers.
- Placement: `MakeRoot`, `AppendTo`, `PrependTo`, `InsertBefore`, `InsertAfter`, `Up`, `Down`; moves of whole subtrees;
  `Delete` of a subtree; `CreateTree` from nested data.
- Model hooks: `Creating` (place a plain `model.Create`, honoring `ParentID`), `Updating` (a changed `parent_id` moves
  the node), `Deleting` (remove the subtree).
- Queries: `Parent`, `Children`, `Ancestors`, `Descendants`, siblings, next and previous nodes, roots, leaves, `All`,
  `WithDepth`, `DepthOf`, and builder scopes (`Leaves`, `Roots`, `AncestorsOf`, `DescendantsOf`, `DefaultOrder`, ...).
- `ToTree`, `ToFlatTree`; `CountErrors`, `IsBroken`, `TotalErrors`, `FixTree`, `FixSubtree`, `RebuildTree`,
  `RebuildSubtree`.
- Scopes (`Scoper`): several independent trees in one table.
- Console commands `nestedset:check` and `nestedset:fix`.
