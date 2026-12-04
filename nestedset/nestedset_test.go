package nestedset_test

import (
	"errors"
	"fmt"
	"math/rand"
	"slices"
	"testing"

	ns "github.com/ozkanozcan/ozsuite-go/nestedset"
)

// model is an independent ordered-children tree used as the oracle.
type model struct {
	parent   map[int64]*int64
	children map[int64][]int64 // key 0 holds the roots
}

func newModel() *model {
	return &model{parent: map[int64]*int64{}, children: map[int64][]int64{}}
}

func key(p *int64) int64 {
	if p == nil {
		return 0
	}
	return *p
}

func (m *model) detach(id int64) {
	k := key(m.parent[id])
	m.children[k] = slices.DeleteFunc(m.children[k], func(c int64) bool { return c == id })
}

func (m *model) place(id int64, p ns.Placement) {
	_, exists := m.parent[id]
	if exists {
		m.detach(id)
	}
	var parent *int64
	var list []int64
	index := 0
	switch p.Kind {
	case ns.AsRoot:
		list = m.children[0]
		index = len(list)
	case ns.AppendTo, ns.PrependTo:
		parent = ns.Ptr(p.Target)
		list = m.children[p.Target]
		if p.Kind == ns.AppendTo {
			index = len(list)
		}
	case ns.Before, ns.After:
		parent = m.parent[p.Target]
		list = m.children[key(parent)]
		index = slices.Index(list, p.Target)
		if p.Kind == ns.After {
			index++
		}
	}
	m.parent[id] = parent
	m.children[key(parent)] = slices.Insert(slices.Clone(list), index, id)
}

func (m *model) descendantsOrSelf(id int64) []int64 {
	out := []int64{id}
	for _, c := range m.children[id] {
		out = append(out, m.descendantsOrSelf(c)...)
	}
	return out
}

func (m *model) remove(id int64) {
	for _, d := range m.descendantsOrSelf(id) {
		delete(m.children, d)
	}
	m.detach(id)
}

// numbered returns the expected nodes.
func (m *model) numbered() []ns.Node {
	var out []ns.Node
	n := int64(0)
	var walk func(id int64)
	walk = func(id int64) {
		n++
		lft := n
		for _, c := range m.children[id] {
			walk(c)
		}
		n++
		out = append(out, ns.Node{ID: id, ParentID: m.parent[id], Lft: lft, Rgt: n})
	}
	for _, r := range m.children[0] {
		walk(r)
	}
	slices.SortFunc(out, func(a, b ns.Node) int { return int(a.Lft - b.Lft) })
	return out
}

func equalNodes(a, b []ns.Node) bool {
	return slices.EqualFunc(a, b, func(x, y ns.Node) bool {
		return x.ID == y.ID && x.Lft == y.Lft && x.Rgt == y.Rgt && key(x.ParentID) == key(y.ParentID) && (x.ParentID == nil) == (y.ParentID == nil)
	})
}

func TestForestMatchesAnIndependentModelUnderRandomOperations(t *testing.T) {
	for seed := int64(1); seed <= 40; seed++ {
		r := rand.New(rand.NewSource(seed))
		f := &ns.Forest{}
		m := newModel()
		var ids []int64
		next := int64(1)
		for step := 0; step < 120; step++ {
			op := r.Intn(10)
			switch {
			case op < 4 || len(ids) < 2: // insert
				p := ns.Root()
				if len(ids) > 0 {
					p = ns.Placement{Kind: ns.Kind(r.Intn(5)), Target: ids[r.Intn(len(ids))]}
				}
				if err := f.Place(next, p); err != nil {
					t.Fatalf("seed %d step %d insert: %v", seed, step, err)
				}
				m.place(next, p)
				ids = append(ids, next)
				next++
			case op < 8: // move
				id := ids[r.Intn(len(ids))]
				p := ns.Root()
				if r.Intn(6) > 0 {
					p = ns.Placement{Kind: ns.Kind(1 + r.Intn(4)), Target: ids[r.Intn(len(ids))]}
				}
				err := f.Place(id, p)
				inside := p.Kind != ns.AsRoot && slices.Contains(m.descendantsOrSelf(id), p.Target)
				switch {
				case inside && !errors.Is(err, ns.ErrIntoItself):
					t.Fatalf("seed %d step %d: placing %d at %+v inside itself gave %v", seed, step, id, p, err)
				case inside:
					continue
				case err != nil:
					t.Fatalf("seed %d step %d move: %v", seed, step, err)
				}
				m.place(id, p)
			default: // delete
				id := ids[r.Intn(len(ids))]
				gone := m.descendantsOrSelf(id)
				n, err := f.Delete(id)
				if err != nil || n != len(gone) {
					t.Fatalf("seed %d step %d delete: %d, %v (want %d)", seed, step, n, err, len(gone))
				}
				m.remove(id)
				ids = slices.DeleteFunc(ids, func(x int64) bool { return slices.Contains(gone, x) })
			}
			if got, want := f.Nodes(), m.numbered(); !equalNodes(got, want) {
				t.Fatalf("seed %d step %d: forest\n%v\nwant\n%v", seed, step, got, want)
			}
			if e := f.Check(); e.IsBroken() {
				t.Fatalf("seed %d step %d: %+v", seed, step, e)
			}
		}
	}
}

func TestPlanMove(t *testing.T) {
	// Tree: 1[2[3] 4] numbered 1..8 with 1:(1,8) 2:(2,5) 3:(3,4) 4:(6,7).
	m, err := ns.PlanMove(2, 5, 7) // append node 2 to node 4
	if err != nil {
		t.Fatal(err)
	}
	if m.Noop() || m.Apply(2) != 3 || m.Apply(5) != 6 || m.Apply(6) != 2 || m.Apply(7) != 7 || m.Apply(8) != 8 {
		t.Errorf("move = %+v", m)
	}
	if _, err := ns.PlanMove(2, 5, 3); !errors.Is(err, ns.ErrIntoItself) {
		t.Errorf("into itself: %v", err)
	}
	if m, _ := ns.PlanMove(2, 5, 6); !m.Noop() {
		t.Errorf("moving to the same place should be a no-op: %+v", m)
	}
	sql, args := m.SQL("_lft")
	want := "case when _lft between ? and ? then _lft + ? when _lft between ? and ? then _lft + ? else _lft end"
	if sql != want || len(args) != 6 {
		t.Errorf("sql = %q %v", sql, args)
	}
	sql, args = ns.Gap{Cut: 4, Height: -2}.SQL("_rgt")
	if sql != "case when _rgt >= ? then _rgt + ? else _rgt end" || args[0] != int64(4) || args[1] != int64(-2) {
		t.Errorf("gap sql = %q %v", sql, args)
	}
}

func TestPlacementPositions(t *testing.T) {
	n := ns.Node{Lft: 4, Rgt: 9}
	cases := []struct {
		p    ns.Placement
		want int64
	}{
		{ns.AppendToNode(1), 9}, {ns.PrependToNode(1), 5}, {ns.BeforeNode(1), 4}, {ns.AfterNode(1), 10}, {ns.Root(), 21},
	}
	for _, c := range cases {
		if got := c.p.Position(n, 20); got != c.want {
			t.Errorf("%+v = %d, want %d", c.p, got, c.want)
		}
	}
}

func TestForestErrors(t *testing.T) {
	f := &ns.Forest{}
	_ = f.Place(1, ns.Root())
	_ = f.Place(2, ns.AppendToNode(1))
	if err := f.Place(3, ns.AppendToNode(99)); !errors.Is(err, ns.ErrNotFound) {
		t.Errorf("missing target: %v", err)
	}
	if err := f.Place(1, ns.AppendToNode(2)); !errors.Is(err, ns.ErrIntoItself) {
		t.Errorf("into descendant: %v", err)
	}
	if err := f.Place(1, ns.BeforeNode(1)); !errors.Is(err, ns.ErrIntoItself) {
		t.Errorf("before itself: %v", err)
	}
	if _, err := f.Delete(99); !errors.Is(err, ns.ErrNotFound) {
		t.Errorf("delete missing: %v", err)
	}
}

func TestForestQueries(t *testing.T) {
	f := &ns.Forest{}
	mustPlace(t, f, 1, ns.Root())
	mustPlace(t, f, 2, ns.AppendToNode(1))
	mustPlace(t, f, 3, ns.AppendToNode(2))
	mustPlace(t, f, 4, ns.AppendToNode(1))
	mustPlace(t, f, 5, ns.Root())
	ids := func(nodes []ns.Node) string {
		var s []int64
		for _, n := range nodes {
			s = append(s, n.ID)
		}
		return fmt.Sprint(s)
	}
	if got := ids(f.Ancestors(3)); got != "[1 2]" {
		t.Errorf("ancestors = %s", got)
	}
	if got := ids(f.Descendants(1)); got != "[2 3 4]" {
		t.Errorf("descendants = %s", got)
	}
	if got := ids(f.Children(ns.Ptr(1))); got != "[2 4]" {
		t.Errorf("children = %s", got)
	}
	if got := ids(f.Children(nil)); got != "[1 5]" {
		t.Errorf("roots = %s", got)
	}
	if f.Depth(3) != 2 || f.Depth(5) != 0 || f.Depth(42) != -1 {
		t.Errorf("depths = %d %d %d", f.Depth(3), f.Depth(5), f.Depth(42))
	}
	n, _ := f.Get(1)
	c, _ := f.Get(3)
	if n.Height() != 8 || n.DescendantCount() != 3 || !c.IsDescendantOf(n) || !n.IsAncestorOf(c) || !c.IsLeaf() || n.IsLeaf() || !n.IsRoot() {
		t.Errorf("predicates wrong: %+v %+v", n, c)
	}
	d, _ := f.Get(2)
	if !d.IsChildOf(n) || c.IsChildOf(n) || !d.IsSiblingOf(ns.Node{ParentID: ns.Ptr(1)}) || !n.IsSelfOrAncestorOf(n) || !n.IsSelfOrDescendantOf(n) {
		t.Errorf("relations wrong")
	}
}

func mustPlace(t *testing.T, f *ns.Forest, id int64, p ns.Placement) {
	t.Helper()
	if err := f.Place(id, p); err != nil {
		t.Fatal(err)
	}
}

func TestCheckFindsEachKindOfError(t *testing.T) {
	good := []ns.Node{
		{ID: 1, Lft: 1, Rgt: 6}, {ID: 2, ParentID: ns.Ptr(1), Lft: 2, Rgt: 3}, {ID: 3, ParentID: ns.Ptr(1), Lft: 4, Rgt: 5},
	}
	if e := ns.Check(good); e.IsBroken() {
		t.Fatalf("good tree reported %+v", e)
	}
	cases := []struct {
		name  string
		nodes []ns.Node
		want  ns.Errors
	}{
		{"even width", []ns.Node{{ID: 1, Lft: 1, Rgt: 5}}, ns.Errors{Oddness: 1}},
		{"lft not below rgt", []ns.Node{{ID: 1, Lft: 4, Rgt: 3}}, ns.Errors{Oddness: 1}},
		{"duplicate bounds", []ns.Node{{ID: 1, Lft: 1, Rgt: 2}, {ID: 2, Lft: 1, Rgt: 2}}, ns.Errors{Duplicates: 1}},
		{"touching bounds", []ns.Node{{ID: 1, Lft: 1, Rgt: 2}, {ID: 2, Lft: 2, Rgt: 3}}, ns.Errors{Duplicates: 1, Oddness: 0}},
		{"missing parent", []ns.Node{{ID: 1, ParentID: ns.Ptr(9), Lft: 1, Rgt: 2}}, ns.Errors{MissingParent: 1}},
		{"outside parent", []ns.Node{{ID: 1, Lft: 1, Rgt: 2}, {ID: 2, ParentID: ns.Ptr(1), Lft: 3, Rgt: 4}}, ns.Errors{WrongParent: 1}},
		{"node between", []ns.Node{
			{ID: 1, Lft: 1, Rgt: 6}, {ID: 2, ParentID: ns.Ptr(1), Lft: 2, Rgt: 5}, {ID: 3, ParentID: ns.Ptr(1), Lft: 3, Rgt: 4},
		}, ns.Errors{WrongParent: 1}},
	}
	for _, c := range cases {
		if got := ns.Check(c.nodes); got != c.want {
			t.Errorf("%s: %+v, want %+v", c.name, got, c.want)
		}
	}
	if e := (ns.Errors{Oddness: 1, WrongParent: 2}); e.Total() != 3 || !e.IsBroken() {
		t.Errorf("total = %d", e.Total())
	}
}

func TestFixRebuildsFromParents(t *testing.T) {
	// Parent ids only; bounds are zero. Order of input is sibling order.
	nodes := []ns.Node{
		{ID: 1}, {ID: 2, ParentID: ns.Ptr(1)}, {ID: 3, ParentID: ns.Ptr(2)}, {ID: 4, ParentID: ns.Ptr(1)}, {ID: 5},
	}
	res := ns.Fix(nodes, nil)
	if len(res.Updates) != 5 || res.Gap.Height != 0 {
		t.Fatalf("result = %+v", res)
	}
	f := ns.NewForest(res.Updates)
	want := map[int64][2]int64{1: {1, 8}, 2: {2, 5}, 3: {3, 4}, 4: {6, 7}, 5: {9, 10}}
	for id, b := range want {
		if n, _ := f.Get(id); n.Lft != b[0] || n.Rgt != b[1] {
			t.Errorf("node %d = %d..%d, want %v", id, n.Lft, n.Rgt, b)
		}
	}
	if f.Check().IsBroken() {
		t.Errorf("fixed tree is broken: %+v", f.Check())
	}
	// A tree that is already right changes nothing.
	if again := ns.Fix(f.Nodes(), nil); len(again.Updates) != 0 {
		t.Errorf("second fix changed %v", again.Updates)
	}
}

func TestFixMakesOrphansRoots(t *testing.T) {
	nodes := []ns.Node{
		{ID: 1, Lft: 1, Rgt: 2},
		{ID: 2, ParentID: ns.Ptr(99), Lft: 3, Rgt: 6},
		{ID: 3, ParentID: ns.Ptr(2), Lft: 4, Rgt: 5},
		{ID: 4, ParentID: ns.Ptr(5), Lft: 7, Rgt: 8}, // 5 and 4 point at each other
		{ID: 5, ParentID: ns.Ptr(4), Lft: 9, Rgt: 10},
	}
	f := ns.NewForest(nodes)
	f.Fix()
	if e := f.Check(); e.IsBroken() {
		t.Fatalf("still broken: %+v %v", e, f.Nodes())
	}
	if n, _ := f.Get(2); n.ParentID != nil {
		t.Errorf("orphan 2 should be a root, parent = %v", *n.ParentID)
	}
	if n, _ := f.Get(5); n.ParentID != nil && n.IsRoot() {
		t.Errorf("unexpected %+v", n)
	}
}

func TestFixSubtreeGrowsTheGap(t *testing.T) {
	// Tree 1[2 3] 9; the subtree of 1 gets a new unnumbered child 4.
	nodes := []ns.Node{
		{ID: 1, Lft: 1, Rgt: 6}, {ID: 2, ParentID: ns.Ptr(1), Lft: 2, Rgt: 3}, {ID: 3, ParentID: ns.Ptr(1), Lft: 4, Rgt: 5},
		{ID: 9, Lft: 7, Rgt: 8},
	}
	root := nodes[0]
	sub := []ns.Node{nodes[1], nodes[2], {ID: 4, ParentID: ns.Ptr(1)}}
	res := ns.Fix(sub, &root)
	if res.Gap != (ns.Gap{Cut: 7, Height: 2}) {
		t.Fatalf("gap = %+v", res.Gap)
	}
	f := ns.NewForest(nodes)
	// Apply like the adapter: gap first, then the absolute updates.
	all := f.Nodes()
	for i := range all {
		all[i].Lft, all[i].Rgt = res.Gap.Apply(all[i].Lft), res.Gap.Apply(all[i].Rgt)
	}
	f = ns.NewForest(append(all, ns.Node{ID: 4, ParentID: ns.Ptr(1)}))
	merged := f.Nodes()
	for _, u := range res.Updates {
		i := slices.IndexFunc(merged, func(n ns.Node) bool { return n.ID == u.ID })
		merged[i] = u
	}
	if e := ns.Check(merged); e.IsBroken() {
		t.Errorf("merged = %v, errors %+v", merged, e)
	}
}

func TestToTreeAndFlatTree(t *testing.T) {
	nodes := []ns.Node{
		{ID: 1, Lft: 1, Rgt: 8}, {ID: 2, ParentID: ns.Ptr(1), Lft: 2, Rgt: 5}, {ID: 3, ParentID: ns.Ptr(2), Lft: 3, Rgt: 4},
		{ID: 4, ParentID: ns.Ptr(1), Lft: 6, Rgt: 7}, {ID: 5, Lft: 9, Rgt: 10},
	}
	id := func(n ns.Node) ns.Node { return n }
	tree := ns.ToTree(nodes, id)
	if len(tree) != 2 || tree[0].Item.ID != 1 || len(tree[0].Children) != 2 || tree[0].Children[0].Children[0].Depth != 2 {
		t.Fatalf("tree = %+v", tree)
	}
	if tree[0].Children[0].Parent != tree[0] || tree[0].Parent != nil {
		t.Errorf("parents not linked")
	}
	flat := ns.ToFlatTree(nodes, id)
	var got []int64
	for _, n := range flat {
		got = append(got, n.ID)
	}
	if fmt.Sprint(got) != "[1 2 3 4 5]" {
		t.Errorf("flat = %v", got)
	}
	// A list of descendants starts at their top level.
	sub := ns.ToTree(nodes[1:4], id)
	if len(sub) != 2 || sub[0].Item.ID != 2 || sub[1].Item.ID != 4 || sub[0].Depth != 0 {
		t.Errorf("subtree = %+v", sub)
	}
	// An explicit first level.
	if got := ns.ToTreeFrom(nodes, id, ns.Ptr(2)); len(got) != 1 || got[0].Item.ID != 3 {
		t.Errorf("from 2 = %+v", got)
	}
	if len(ns.Flatten(tree)) != 5 || ns.ToTree[ns.Node](nil, id) != nil {
		t.Errorf("flatten/empty wrong")
	}
}

func TestForestCopiesItsInput(t *testing.T) {
	in := []ns.Node{{ID: 1, Lft: 1, Rgt: 2}}
	f := ns.NewForest(in)
	_ = f.Place(2, ns.Root())
	if len(in) != 1 || f.Len() != 2 {
		t.Errorf("input mutated: %v", in)
	}
}
