package nestedset

// FixResult is the outcome of [Fix].
type FixResult struct {
	// Updates holds the nodes whose Lft, Rgt or ParentID changed, with their
	// new values. Nodes that were already right are not listed.
	Updates []Node
	// Gap is the renumbering the rest of the tree needs when the fixed subtree
	// grew or shrank (only for a subtree fix): apply it to every bound
	// outside the subtree before saving Updates. Its Height is 0 when nothing
	// is needed.
	Gap Gap
}

// Fix rebuilds Lft and Rgt from the parent ids. nodes are the nodes to fix,
// in the order their siblings should keep (normally ordered by Lft). Nodes
// whose parent is missing become roots (or children of root for a subtree
// fix).
//
// With root nil the nodes are the whole tree and numbering starts at 1. With
// root set, nodes are the descendants of root: numbering starts at
// root.Lft+1 and, when the subtree changed size, the result carries the Gap
// for the rest of the tree and the new bounds of root in Updates.
func Fix(nodes []Node, root *Node) FixResult {
	groups := map[int64][]Node{}
	var roots []Node
	var order []int64 // group keys (parent ids) in first-seen order
	for _, n := range nodes {
		if n.ParentID == nil {
			roots = append(roots, n)
			continue
		}
		k := *n.ParentID
		if _, seen := groups[k]; !seen {
			order = append(order, k)
		}
		groups[k] = append(groups[k], n)
	}

	var parentID *int64
	cut := int64(1)
	if root != nil {
		parentID = Ptr(root.ID)
		cut = root.Lft + 1
		// The nodes under the root hang from its key; roots in the input
		// (a nil parent) are treated like orphans of it.
		if len(roots) > 0 {
			if _, seen := groups[root.ID]; !seen {
				order = append(order, root.ID)
			}
			groups[root.ID] = append(append([]Node(nil), roots...), groups[root.ID]...)
			roots = nil
		}
	}

	var updates []Node
	var reorder func(key *int64, cut int64) int64
	reorder = func(key *int64, cut int64) int64 {
		var list []Node
		if key == nil {
			list, roots = roots, nil
		} else {
			list = groups[*key]
			delete(groups, *key)
		}
		for _, n := range list {
			lft := cut
			cut = reorder(Ptr(n.ID), cut+1)
			fixed := Node{ID: n.ID, ParentID: copyPtr(key), Lft: lft, Rgt: cut}
			if fixed.Lft != n.Lft || fixed.Rgt != n.Rgt || !sameParent(fixed.ParentID, n.ParentID) {
				updates = append(updates, fixed)
			}
			cut++
		}
		return cut
	}

	cut = reorder(parentID, cut)
	// Orphans: groups whose parent is not among the nodes become roots.
	for len(groups) > 0 {
		var next *int64
		for _, k := range order {
			if _, ok := groups[k]; ok {
				next = Ptr(k)
				break
			}
		}
		roots = groups[*next]
		delete(groups, *next)
		cut = reorder(nil, cut)
		if root != nil {
			// Re-parent the orphans below the root.
			for i := range updates {
				if updates[i].ParentID == nil {
					updates[i].ParentID = Ptr(root.ID)
				}
			}
		}
	}

	res := FixResult{Updates: updates}
	if root != nil {
		if grown := cut - root.Rgt; grown != 0 {
			res.Gap = Gap{Cut: root.Rgt + 1, Height: grown}
			res.Updates = append(res.Updates, Node{ID: root.ID, ParentID: copyPtr(root.ParentID), Lft: root.Lft, Rgt: cut})
		}
	}
	return res
}
