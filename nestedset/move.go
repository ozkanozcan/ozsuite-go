package nestedset

import "strings"

// Kind says where a node is placed relative to a target.
type Kind int

const (
	// AsRoot places the node after the last root.
	AsRoot Kind = iota
	// AppendTo places the node as the last child of the target.
	AppendTo
	// PrependTo places the node as the first child of the target.
	PrependTo
	// Before places the node immediately before the target, as its sibling.
	Before
	// After places the node immediately after the target, as its sibling.
	After
)

// Placement is a position in the tree.
type Placement struct {
	// Kind is the relation to Target.
	Kind Kind
	// Target is the key of the node the placement is relative to. Unused for
	// AsRoot.
	Target int64
}

// Root places a node after the last root.
func Root() Placement { return Placement{Kind: AsRoot} }

// AppendToNode places a node as the last child of parent.
func AppendToNode(parent int64) Placement { return Placement{Kind: AppendTo, Target: parent} }

// PrependToNode places a node as the first child of parent.
func PrependToNode(parent int64) Placement { return Placement{Kind: PrependTo, Target: parent} }

// BeforeNode places a node immediately before target.
func BeforeNode(target int64) Placement { return Placement{Kind: Before, Target: target} }

// AfterNode places a node immediately after target.
func AfterNode(target int64) Placement { return Placement{Kind: After, Target: target} }

// Position returns the number a node placed by p takes as its left bound,
// before the gap is made. target is the bounds of p's target (ignored for
// AsRoot) and maxRgt the largest right bound of the tree (0 for an empty
// tree).
func (p Placement) Position(target Node, maxRgt int64) int64 {
	switch p.Kind {
	case AppendTo:
		return target.Rgt
	case PrependTo:
		return target.Lft + 1
	case Before:
		return target.Lft
	case After:
		return target.Rgt + 1
	}
	return maxRgt + 1
}

// Gap opens (positive Height) or closes (negative Height) room in the tree:
// every bound greater than or equal to Cut moves by Height.
type Gap struct {
	// Cut is the first number that moves.
	Cut int64
	// Height is the distance to move, negative to close a gap.
	Height int64
}

// Apply returns the new value of the bound v.
func (g Gap) Apply(v int64) int64 {
	if v >= g.Cut {
		return v + g.Height
	}
	return v
}

// SQL returns a CASE expression that renumbers the column col, and its
// arguments. col must be a trusted identifier.
func (g Gap) SQL(col string) (string, []any) {
	return "case when " + col + " >= ? then " + col + " + ? else " + col + " end", []any{g.Cut, g.Height}
}

// Move renumbers a tree so that the subtree [Lft, Rgt] takes a new position.
// Build it with [PlanMove].
type Move struct {
	// Lft and Rgt are the bounds of the node that moves.
	Lft, Rgt int64
	// From and To delimit every number the move touches.
	From, To int64
	// Height is added to the numbers of the nodes that make room (the ones
	// between From and To that are not part of the subtree). Its sign is
	// negative when the subtree moves forward.
	Height int64
	// Distance is added to the numbers of the subtree itself.
	Distance int64
}

// PlanMove computes the renumbering that moves the subtree with bounds
// lft..rgt so that its left bound takes position (a number of the tree before
// the move, as given by [Placement.Position]). It returns ErrIntoItself when
// position lies inside the subtree. A move that changes nothing has Noop true.
func PlanMove(lft, rgt, position int64) (Move, error) {
	if lft < position && position <= rgt {
		return Move{}, ErrIntoItself
	}
	from := min(lft, position)
	to := max(rgt, position-1)
	height := rgt - lft + 1
	distance := to - from + 1 - height
	if distance == 0 {
		return Move{Lft: lft, Rgt: rgt, From: from, To: to}, nil
	}
	if position > lft {
		height = -height
	} else {
		distance = -distance
	}
	return Move{Lft: lft, Rgt: rgt, From: from, To: to, Height: height, Distance: distance}, nil
}

// Noop reports whether the move changes nothing.
func (m Move) Noop() bool { return m.Distance == 0 }

// Apply returns the new value of the bound v.
func (m Move) Apply(v int64) int64 {
	switch {
	case m.Noop():
		return v
	case v >= m.Lft && v <= m.Rgt:
		return v + m.Distance
	case v >= m.From && v <= m.To:
		return v + m.Height
	}
	return v
}

// SQL returns a CASE expression that renumbers the column col, and its
// arguments. col must be a trusted identifier.
func (m Move) SQL(col string) (string, []any) {
	var b strings.Builder
	b.WriteString("case when " + col + " between ? and ? then " + col + " + ? ")
	b.WriteString("when " + col + " between ? and ? then " + col + " + ? ")
	b.WriteString("else " + col + " end")
	return b.String(), []any{m.Lft, m.Rgt, m.Distance, m.From, m.To, m.Height}
}
