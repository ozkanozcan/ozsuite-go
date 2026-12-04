package nestedset

import "errors"

// Node is the nested set data of one row: its key, the key of its parent (nil
// for a root) and its bounds.
type Node struct {
	// ID is the primary key of the row.
	ID int64
	// ParentID is the key of the parent, or nil for a root.
	ParentID *int64
	// Lft is the left bound.
	Lft int64
	// Rgt is the right bound.
	Rgt int64
}

// Errors returned by the planning functions, for errors.Is.
var (
	// ErrIntoItself means a node cannot be placed inside itself or one of its
	// own descendants.
	ErrIntoItself = errors.New("nestedset: node must not be moved into itself or a descendant")
	// ErrNotFound means a node with the given ID is not in the tree.
	ErrNotFound = errors.New("nestedset: node not found")
	// ErrExists means a node with the given ID is already in the tree.
	ErrExists = errors.New("nestedset: node already exists")
	// ErrNotPlaced means a node has no bounds yet (Lft or Rgt is 0), so it
	// cannot be the target of a placement.
	ErrNotPlaced = errors.New("nestedset: node must exist in the tree")
)

// Ptr returns a pointer to v, for ParentID values.
func Ptr(v int64) *int64 { return &v }

// Height returns Rgt - Lft + 1: 2 for a leaf.
func (n Node) Height() int64 { return n.Rgt - n.Lft + 1 }

// DescendantCount returns the number of descendants, from the bounds.
func (n Node) DescendantCount() int64 { return (n.Height()+1)/2 - 1 }

// IsRoot reports whether the node has no parent.
func (n Node) IsRoot() bool { return n.ParentID == nil }

// IsLeaf reports whether the node has no descendants.
func (n Node) IsLeaf() bool { return n.Rgt-n.Lft == 1 }

// Placed reports whether the node has bounds, that is whether it was put in a
// tree.
func (n Node) Placed() bool { return n.Lft > 0 && n.Rgt > 0 }

// IsDescendantOf reports whether n lies strictly inside o.
func (n Node) IsDescendantOf(o Node) bool { return o.Lft < n.Lft && n.Lft < o.Rgt }

// IsSelfOrDescendantOf reports whether n is o or lies inside it.
func (n Node) IsSelfOrDescendantOf(o Node) bool { return o.Lft <= n.Lft && n.Lft < o.Rgt }

// IsAncestorOf reports whether o lies strictly inside n.
func (n Node) IsAncestorOf(o Node) bool { return o.IsDescendantOf(n) }

// IsSelfOrAncestorOf reports whether o is n or lies inside it.
func (n Node) IsSelfOrAncestorOf(o Node) bool { return o.IsSelfOrDescendantOf(n) }

// IsChildOf reports whether o is the parent of n.
func (n Node) IsChildOf(o Node) bool { return n.ParentID != nil && *n.ParentID == o.ID }

// IsSiblingOf reports whether n and o have the same parent. A node is its own
// sibling here, as in kalnoy/nestedset.
func (n Node) IsSiblingOf(o Node) bool { return sameParent(n.ParentID, o.ParentID) }

func sameParent(a, b *int64) bool {
	if a == nil || b == nil {
		return a == nil && b == nil
	}
	return *a == *b
}
