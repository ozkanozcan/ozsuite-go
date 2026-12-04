# Changelog

## v0.1.0

- `Node`, `Placement` (root, append, prepend, before, after) and the renumbering rules: `PlanMove`, `Move`, `Gap`,
  with `Apply` for in-memory use and `SQL` for CASE expressions.
- `Forest`: an in-memory nested set with `Place`, `Delete`, `Ancestors`, `Descendants`, `Children`, `Depth`, `Check`
  and `Fix`.
- `Check` counts oddness, duplicates, wrong parent and missing parent errors; `Fix` rebuilds `Lft` and `Rgt` from
  parent ids (orphans become roots, subtree fix returns the gap for the rest of the tree).
- `ToTree`, `ToTreeFrom`, `ToFlatTree`, `Flatten` build trees of any item type.
- Randomized tests compare the forest with an independent ordered-children model.
