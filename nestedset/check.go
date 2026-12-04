package nestedset

import "slices"

// Errors counts the inconsistencies of a nested set, in the four categories
// of kalnoy/nestedset.
type Errors struct {
	// Oddness counts nodes whose bounds are not a valid pair: Lft >= Rgt, or
	// an even difference (a node has an odd number of numbers inside it).
	Oddness int
	// Duplicates counts pairs of nodes that share a bound value.
	Duplicates int
	// WrongParent counts nodes whose parent id does not match the bounds: the
	// node is outside its parent, or another node sits between them.
	WrongParent int
	// MissingParent counts nodes whose parent id points at no node.
	MissingParent int
}

// Total returns the sum of all categories.
func (e Errors) Total() int { return e.Oddness + e.Duplicates + e.WrongParent + e.MissingParent }

// IsBroken reports whether any inconsistency was found.
func (e Errors) IsBroken() bool { return e.Total() > 0 }

// Check counts the inconsistencies of nodes, which are all the nodes of one
// tree (or one scope). Unlike the SQL of kalnoy/nestedset, which counts rows of
// a join, WrongParent counts each node once.
func Check(nodes []Node) Errors {
	var e Errors
	byID := make(map[int64]Node, len(nodes))
	for _, n := range nodes {
		byID[n.ID] = n
		if n.Lft >= n.Rgt || (n.Rgt-n.Lft)%2 == 0 {
			e.Oddness++
		}
	}

	// Duplicates: pairs of nodes with a common value among Lft and Rgt.
	owners := make(map[int64][]int64, 2*len(nodes))
	for _, n := range nodes {
		owners[n.Lft] = append(owners[n.Lft], n.ID)
		if n.Rgt != n.Lft {
			owners[n.Rgt] = append(owners[n.Rgt], n.ID)
		}
	}
	type pair struct{ a, b int64 }
	pairs := map[pair]struct{}{}
	for _, ids := range owners {
		for i := range ids {
			for j := i + 1; j < len(ids); j++ {
				a, b := ids[i], ids[j]
				if a == b {
					continue
				}
				if a > b {
					a, b = b, a
				}
				pairs[pair{a, b}] = struct{}{}
			}
		}
	}
	e.Duplicates = len(pairs)

	for _, n := range nodes {
		if n.ParentID != nil {
			if _, ok := byID[*n.ParentID]; !ok {
				e.MissingParent++
			}
		}
	}

	// Wrong parent: sweep the nodes by Lft with a stack of the nodes that
	// contain the current one.
	sorted := slices.Clone(nodes)
	slices.SortStableFunc(sorted, func(a, b Node) int {
		switch {
		case a.Lft < b.Lft:
			return -1
		case a.Lft > b.Lft:
			return 1
		case a.Rgt > b.Rgt:
			return -1
		case a.Rgt < b.Rgt:
			return 1
		}
		return 0
	})
	var stack []Node
	for _, c := range sorted {
		for len(stack) > 0 && stack[len(stack)-1].Rgt < c.Lft {
			stack = stack[:len(stack)-1]
		}
		if c.ParentID != nil {
			if p, ok := byID[*c.ParentID]; ok && p.ID != c.ID {
				wrong := c.Lft < p.Lft || c.Lft > p.Rgt
				for k := len(stack) - 1; !wrong && k >= 0 && stack[k].Lft >= p.Lft; k-- {
					if i := stack[k]; i.ID != p.ID && i.ID != c.ID {
						wrong = true
					}
				}
				if wrong {
					e.WrongParent++
				}
			}
		}
		stack = append(stack, c)
	}
	return e
}
