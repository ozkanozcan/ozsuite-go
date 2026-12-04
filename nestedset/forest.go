package nestedset

import "slices"

// Forest is an in-memory nested set. It applies the same renumbering the
// laravelgo/nestedset adapter runs in SQL, so the rules can be used and tested
// without a database. The zero value is an empty forest. A Forest is not safe
// for concurrent use.
type Forest struct {
	nodes []Node
}

// NewForest returns a forest holding a copy of nodes, which must be
// consistent (see [Check]).
func NewForest(nodes []Node) *Forest {
	f := &Forest{nodes: slices.Clone(nodes)}
	for i := range f.nodes {
		f.nodes[i].ParentID = copyPtr(f.nodes[i].ParentID)
	}
	return f
}

func copyPtr(p *int64) *int64 {
	if p == nil {
		return nil
	}
	v := *p
	return &v
}

func (f *Forest) index(id int64) int {
	return slices.IndexFunc(f.nodes, func(n Node) bool { return n.ID == id })
}

// Len returns the number of nodes.
func (f *Forest) Len() int { return len(f.nodes) }

// Get returns the node with the given key.
func (f *Forest) Get(id int64) (Node, bool) {
	i := f.index(id)
	if i < 0 {
		return Node{}, false
	}
	n := f.nodes[i]
	n.ParentID = copyPtr(n.ParentID)
	return n, true
}

// Nodes returns a copy of all nodes ordered by Lft.
func (f *Forest) Nodes() []Node {
	out := NewForest(f.nodes).nodes
	slices.SortFunc(out, func(a, b Node) int { return int(a.Lft - b.Lft) })
	return out
}

// MaxRgt returns the largest right bound, 0 for an empty forest.
func (f *Forest) MaxRgt() int64 {
	var max int64
	for _, n := range f.nodes {
		max = maxInt(max, n.Rgt)
	}
	return max
}

func maxInt(a, b int64) int64 {
	if a > b {
		return a
	}
	return b
}

// Place puts the node with key id at p. A new key is inserted as a leaf (a
// subtree it brings is not supported here); an existing node is moved
// together with its descendants. It returns ErrNotFound when the target is
// missing and ErrIntoItself when the target is the node or one of its
// descendants.
func (f *Forest) Place(id int64, p Placement) error {
	var target Node
	if p.Kind != AsRoot {
		t, ok := f.Get(p.Target)
		if !ok {
			return ErrNotFound
		}
		if !t.Placed() {
			return ErrNotPlaced
		}
		target = t
	}

	var parent *int64
	switch p.Kind {
	case AppendTo, PrependTo:
		parent = Ptr(target.ID)
	case Before, After:
		parent = copyPtr(target.ParentID)
	}

	i := f.index(id)
	if i < 0 {
		pos := p.Position(target, f.MaxRgt())
		f.applyGap(Gap{Cut: pos, Height: 2})
		f.nodes = append(f.nodes, Node{ID: id, ParentID: parent, Lft: pos, Rgt: pos + 1})
		return nil
	}

	node := f.nodes[i]
	if p.Kind != AsRoot && (target.ID == id || target.IsDescendantOf(node)) {
		return ErrIntoItself
	}
	move, err := PlanMove(node.Lft, node.Rgt, p.Position(target, f.MaxRgt()))
	if err != nil {
		return err
	}
	for j := range f.nodes {
		f.nodes[j].Lft = move.Apply(f.nodes[j].Lft)
		f.nodes[j].Rgt = move.Apply(f.nodes[j].Rgt)
	}
	f.nodes[i].ParentID = parent
	return nil
}

func (f *Forest) applyGap(g Gap) {
	for i := range f.nodes {
		f.nodes[i].Lft = g.Apply(f.nodes[i].Lft)
		f.nodes[i].Rgt = g.Apply(f.nodes[i].Rgt)
	}
}

// Delete removes the node and its descendants, closes the gap and returns the
// number of nodes removed.
func (f *Forest) Delete(id int64) (int, error) {
	i := f.index(id)
	if i < 0 {
		return 0, ErrNotFound
	}
	node := f.nodes[i]
	before := len(f.nodes)
	f.nodes = slices.DeleteFunc(f.nodes, func(n Node) bool { return n.Lft >= node.Lft && n.Lft <= node.Rgt })
	f.applyGap(Gap{Cut: node.Rgt + 1, Height: -node.Height()})
	return before - len(f.nodes), nil
}

// Ancestors returns the ancestors of id, root first.
func (f *Forest) Ancestors(id int64) []Node {
	n, ok := f.Get(id)
	if !ok {
		return nil
	}
	var out []Node
	for _, o := range f.Nodes() {
		if o.ID != id && o.Lft <= n.Lft && n.Lft <= o.Rgt {
			out = append(out, o)
		}
	}
	return out
}

// Descendants returns the descendants of id in Lft order.
func (f *Forest) Descendants(id int64) []Node {
	n, ok := f.Get(id)
	if !ok {
		return nil
	}
	var out []Node
	for _, o := range f.Nodes() {
		if o.Lft > n.Lft && o.Lft < n.Rgt {
			out = append(out, o)
		}
	}
	return out
}

// Children returns the children of id (nil for the roots) in Lft order.
func (f *Forest) Children(id *int64) []Node {
	var out []Node
	for _, o := range f.Nodes() {
		if sameParent(o.ParentID, id) {
			out = append(out, o)
		}
	}
	return out
}

// Depth returns the number of ancestors of id, or -1 when it is not found.
func (f *Forest) Depth(id int64) int {
	if _, ok := f.Get(id); !ok {
		return -1
	}
	return len(f.Ancestors(id))
}

// Check counts the inconsistencies of the forest.
func (f *Forest) Check() Errors { return Check(f.nodes) }

// Fix rebuilds the bounds from the parent ids, in the current order, and
// returns the number of nodes that changed.
func (f *Forest) Fix() int {
	res := Fix(f.Nodes(), nil)
	for _, u := range res.Updates {
		if i := f.index(u.ID); i >= 0 {
			f.nodes[i] = u
		}
	}
	return len(res.Updates)
}
