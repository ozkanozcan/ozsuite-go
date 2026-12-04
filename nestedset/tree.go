package nestedset

// Branch is an item of a tree built by [ToTree].
type Branch[T any] struct {
	// Item is the original value.
	Item T
	// Node is the nested set data of Item.
	Node Node
	// Depth is the distance from the root of the tree that was built, 0 for
	// the first level.
	Depth int
	// Parent is the parent branch, nil for the first level.
	Parent *Branch[T]
	// Children are the child branches in input order.
	Children []*Branch[T]
}

// rootOf returns the parent id of the first level: the parent of the node with
// the smallest Lft, which makes partial lists (descendants of a node) work.
func rootOf[T any](items []T, node func(T) Node) *int64 {
	var root *int64
	var least int64
	for i, it := range items {
		n := node(it)
		if i == 0 || n.Lft < least {
			least = n.Lft
			root = n.ParentID
		}
	}
	return root
}

func group[T any](items []T, node func(T) Node) map[int64]*Branch[T] {
	byID := make(map[int64]*Branch[T], len(items))
	list := make([]*Branch[T], len(items))
	for i, it := range items {
		n := node(it)
		list[i] = &Branch[T]{Item: it, Node: n}
		byID[n.ID] = list[i]
	}
	for _, b := range list {
		if b.Node.ParentID == nil {
			continue
		}
		if p, ok := byID[*b.Node.ParentID]; ok && p != b {
			b.Parent = p
			p.Children = append(p.Children, b)
		}
	}
	return byID
}

// ToTree links items into a tree and returns the first level. node extracts
// the nested set data of an item. Items are expected in Lft order, which is
// the order children keep. The first level is the set of items whose parent is
// the parent of the item with the smallest Lft, so a list of descendants
// yields their top level.
func ToTree[T any](items []T, node func(T) Node) []*Branch[T] {
	if len(items) == 0 {
		return nil
	}
	return ToTreeFrom(items, node, rootOf(items, node))
}

// ToTreeFrom is like [ToTree] with an explicit parent id for the first level
// (nil for the roots).
func ToTreeFrom[T any](items []T, node func(T) Node, root *int64) []*Branch[T] {
	byID := group(items, node)
	var first []*Branch[T]
	for _, it := range items {
		b := byID[node(it).ID]
		if sameParent(b.Node.ParentID, root) {
			b.Parent = nil
			first = append(first, b)
		}
	}
	var depth func(list []*Branch[T], d int)
	depth = func(list []*Branch[T], d int) {
		for _, b := range list {
			b.Depth = d
			depth(b.Children, d+1)
		}
	}
	depth(first, 0)
	return first
}

// ToFlatTree returns items in tree order (every node followed by its
// descendants) starting at the first level, as [ToTree] defines it, without
// building branches.
func ToFlatTree[T any](items []T, node func(T) Node) []T {
	if len(items) == 0 {
		return nil
	}
	return ToFlatTreeFrom(items, node, rootOf(items, node))
}

// ToFlatTreeFrom is like [ToFlatTree] with an explicit parent id for the
// first level.
func ToFlatTreeFrom[T any](items []T, node func(T) Node, root *int64) []T {
	out := make([]T, 0, len(items))
	for _, b := range ToTreeFrom(items, node, root) {
		out = appendBranch(out, b)
	}
	return out
}

func appendBranch[T any](out []T, b *Branch[T]) []T {
	out = append(out, b.Item)
	for _, c := range b.Children {
		out = appendBranch(out, c)
	}
	return out
}

// Flatten returns the items of branches in tree order.
func Flatten[T any](branches []*Branch[T]) []T {
	var out []T
	for _, b := range branches {
		out = appendBranch(out, b)
	}
	return out
}
