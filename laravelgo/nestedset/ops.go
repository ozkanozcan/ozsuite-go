package nestedset

import (
	"context"
	"errors"
	"fmt"
	"reflect"

	core "github.com/ozkanozcan/ozsuite-go/nestedset"
	"go.laravel.com/db"
	"go.laravel.com/model"
)

// sameScope checks that a and b have the same scope values.
func sameScope[M any, PT interface {
	*M
	Model
}](a, b PT) error {
	sa, ok := any(a).(Scoper)
	if !ok {
		return nil
	}
	sb, ok := any(b).(Scoper)
	if !ok {
		return nil
	}
	x, y := sa.NestedSetScope(), sb.NestedSetScope()
	if len(x) != len(y) {
		return ErrScope
	}
	for i := range x {
		if x[i].Column != y[i].Column || fmt.Sprint(x[i].Value) != fmt.Sprint(y[i].Value) {
			return ErrScope
		}
	}
	return nil
}

// notFound is the error for a node whose row is missing.
func notFound(s spec) error { return &db.NotFoundError{Table: s.table} }

// refresh sets the bounds and parent of n from its row.
func refresh[M any, PT interface {
	*M
	Model
}](ctx context.Context, s spec, n PT) (core.Node, error) {
	id := keyOf((*M)(n))
	if id == 0 {
		return core.Node{}, notFound(s)
	}
	cur, err := s.bounds(ctx, id)
	if err != nil {
		return core.Node{}, err
	}
	node := n.TreeNode()
	node.Lft, node.Rgt, node.ParentID = cur.Lft, cur.Rgt, cur.ParentID
	return cur, nil
}

// Refresh reads the bounds and parent of n again. Do it after other writes
// moved the tree, since moving or inserting a node renumbers other rows that
// models in memory do not see. It returns *db.NotFoundError when the row is
// gone.
func Refresh[M any, PT interface {
	*M
	Model
}](ctx context.Context, n PT) error {
	s, err := specFor[M](n)
	if err != nil {
		return err
	}
	_, err = refresh[M](ctx, s, n)
	return err
}

// placement resolves where a node goes.
type target struct {
	kind   core.Kind
	node   core.Node // fresh bounds of the target, zero for AsRoot
	parent *int64
}

// position computes the left bound the node takes and the parent it gets.
func (t target) position(maxRgt int64) int64 {
	return core.Placement{Kind: t.kind}.Position(t.node, maxRgt)
}

// resolve reads the target's fresh bounds and the parent a node placed there
// gets.
func resolve[M any, PT interface {
	*M
	Model
}](ctx context.Context, s spec, kind core.Kind, ref PT) (target, error) {
	t := target{kind: kind}
	if kind == core.AsRoot {
		return t, nil
	}
	if ref == nil {
		return t, ErrNotPlaced
	}
	node, err := refresh[M](ctx, s, ref)
	if err != nil {
		if db.IsNotFound(err) {
			return t, ErrNotPlaced
		}
		return t, err
	}
	if !node.Placed() {
		return t, ErrNotPlaced
	}
	t.node = core.Node{ID: keyOf((*M)(ref)), ParentID: node.ParentID, Lft: node.Lft, Rgt: node.Rgt}
	switch kind {
	case core.AppendTo, core.PrependTo:
		t.parent = core.Ptr(t.node.ID)
	default:
		t.parent = node.ParentID
	}
	return t, nil
}

// relocate moves the existing row cur next to t in the tree and returns its
// new bounds. It does not write the parent.
func relocate(ctx context.Context, s spec, cur core.Node, t target) (lft, rgt int64, err error) {
	if t.kind != core.AsRoot && (t.node.ID == cur.ID || t.node.IsDescendantOf(cur)) {
		return 0, 0, ErrIntoItself
	}
	max, err := s.maxRgt(ctx)
	if err != nil {
		return 0, 0, err
	}
	mv, err := core.PlanMove(cur.Lft, cur.Rgt, t.position(max))
	if err != nil {
		return 0, 0, err
	}
	if _, err := s.move(ctx, mv); err != nil {
		return 0, 0, err
	}
	return mv.Apply(cur.Lft), mv.Apply(cur.Rgt), nil
}

func place[M any, PT interface {
	*M
	Model
}](ctx context.Context, n PT, kind core.Kind, ref PT) error {
	s, err := specFor[M](n)
	if err != nil {
		return err
	}
	if ref != nil {
		if err := sameScope[M](n, ref); err != nil {
			return err
		}
		if n == ref {
			return ErrIntoItself
		}
	}
	return db.Transaction(ctx, func(ctx context.Context) error {
		t, err := resolve[M](ctx, s, kind, ref)
		if err != nil {
			return err
		}
		node := n.TreeNode()
		id := keyOf((*M)(n))

		var cur core.Node
		if id != 0 {
			// A key whose row is gone (a deleted model) is inserted again.
			if cur, err = s.bounds(ctx, id); db.IsNotFound(err) {
				id = 0
			} else if err != nil {
				return err
			}
		}

		if id == 0 {
			max, err := s.maxRgt(ctx)
			if err != nil {
				return err
			}
			pos := t.position(max)
			if kind != core.AsRoot {
				if _, err := s.gap(ctx, core.Gap{Cut: pos, Height: 2}); err != nil {
					return err
				}
			}
			node.Lft, node.Rgt, node.ParentID = pos, pos+1, t.parent
			if err := model.Create(ctx, (*M)(n)); err != nil {
				return err
			}
			if ref != nil {
				_, err = refresh[M](ctx, s, ref)
			}
			return err
		}

		lft, rgt, err := relocate(ctx, s, cur, t)
		if err != nil {
			return err
		}
		if !sameParentPtr(cur.ParentID, t.parent) {
			// Written directly: the model's own Updating hook would move the
			// row a second time.
			if _, err := s.query().WhereEq(s.key, id).Update(ctx, db.Values{ParentIDColumn: parentValue(t.parent)}); err != nil {
				return err
			}
		}
		node.Lft, node.Rgt, node.ParentID = lft, rgt, t.parent
		if ref != nil {
			_, err = refresh[M](ctx, s, ref)
		}
		return err
	})
}

func sameParentPtr(a, b *int64) bool {
	if a == nil || b == nil {
		return a == nil && b == nil
	}
	return *a == *b
}

func parentValue(p *int64) any {
	if p == nil {
		return nil
	}
	return *p
}

// MakeRoot makes n a root, after the last existing root. A new row is
// inserted; an existing one is moved with its descendants.
func MakeRoot[M any, PT interface {
	*M
	Model
}](ctx context.Context, n PT) error {
	return place[M](ctx, n, core.AsRoot, nil)
}

// AppendTo makes n the last child of parent. A new row (zero key) is
// inserted; an existing one is moved with its descendants. It returns
// ErrIntoItself when parent is n or one of its descendants and ErrScope when
// the nodes are not in the same scope. parent's bounds are refreshed.
func AppendTo[M any, PT interface {
	*M
	Model
}](ctx context.Context, n, parent PT) error {
	return place[M](ctx, n, core.AppendTo, parent)
}

// PrependTo makes n the first child of parent, as [AppendTo] does.
func PrependTo[M any, PT interface {
	*M
	Model
}](ctx context.Context, n, parent PT) error {
	return place[M](ctx, n, core.PrependTo, parent)
}

// InsertBefore puts n immediately before node, as its sibling (it takes the
// same parent). It returns ErrIntoItself when node is n or one of its
// descendants.
func InsertBefore[M any, PT interface {
	*M
	Model
}](ctx context.Context, n, node PT) error {
	return place[M](ctx, n, core.Before, node)
}

// InsertAfter puts n immediately after node, as its sibling.
func InsertAfter[M any, PT interface {
	*M
	Model
}](ctx context.Context, n, node PT) error {
	return place[M](ctx, n, core.After, node)
}

// Up moves n before its amount-th previous sibling. It reports false when there
// are fewer siblings above.
func Up[M any, PT interface {
	*M
	Model
}](ctx context.Context, n PT, amount int) (bool, error) {
	if amount < 1 {
		amount = 1
	}
	if _, err := refreshed[M](ctx, n); err != nil {
		return false, err
	}
	siblings, err := PrevSiblingsQuery[M](n).Reorder().OrderByDesc(LFT).Offset(amount - 1).Limit(1).Get(ctx)
	if err != nil || len(siblings) == 0 {
		return false, err
	}
	return true, InsertBefore[M](ctx, n, PT(&siblings[0]))
}

// Down moves n after its amount-th next sibling. It reports false when there
// are fewer siblings below.
func Down[M any, PT interface {
	*M
	Model
}](ctx context.Context, n PT, amount int) (bool, error) {
	if amount < 1 {
		amount = 1
	}
	if _, err := refreshed[M](ctx, n); err != nil {
		return false, err
	}
	siblings, err := NextSiblingsQuery[M](n).Reorder().OrderBy(LFT).Offset(amount - 1).Limit(1).Get(ctx)
	if err != nil || len(siblings) == 0 {
		return false, err
	}
	return true, InsertAfter[M](ctx, n, PT(&siblings[0]))
}

func refreshed[M any, PT interface {
	*M
	Model
}](ctx context.Context, n PT) (core.Node, error) {
	s, err := specFor[M](n)
	if err != nil {
		return core.Node{}, err
	}
	return refresh[M](ctx, s, n)
}

// Creating places a row that is about to be inserted without a position. Call
// it from the model's Creating hook:
//
//	func (c *Category) Creating(ctx context.Context) error { return nestedset.Creating(ctx, c) }
//
// A row that already has bounds (placed by [AppendTo] and friends) is left as
// it is. A row with a ParentID is appended to that parent (an unknown parent
// returns *db.NotFoundError); one without becomes the last root. It runs inside
// the insert transaction.
func Creating[M any, PT interface {
	*M
	Model
}](ctx context.Context, n PT) error {
	node := n.TreeNode()
	if node.Lft > 0 && node.Rgt > 0 {
		return nil
	}
	s, err := specFor[M](n)
	if err != nil {
		return err
	}
	if node.ParentID == nil {
		max, err := s.maxRgt(ctx)
		if err != nil {
			return err
		}
		node.Lft, node.Rgt = max+1, max+2
		return nil
	}
	parent, err := s.bounds(ctx, *node.ParentID)
	if err != nil {
		return err
	}
	if _, err := s.gap(ctx, core.Gap{Cut: parent.Rgt, Height: 2}); err != nil {
		return err
	}
	node.Lft, node.Rgt = parent.Rgt, parent.Rgt+1
	return nil
}

// Updating moves a row whose parent_id is changed by an update. Call it from
// the model's Updating hook:
//
//	func (c *Category) Updating(ctx context.Context, v db.Values) error { return nestedset.Updating(ctx, c, v) }
//
// A new parent_id appends the row, with its descendants, to that parent; nil
// makes it the last root. The new bounds are written with the update. Updates
// that do not mention parent_id are not touched. It returns ErrIntoItself when
// the new parent is the row or one of its descendants.
func Updating[M any, PT interface {
	*M
	Model
}](ctx context.Context, n PT, values db.Values) error {
	pending, has := values[ParentIDColumn]
	if !has {
		return nil
	}
	if _, raw := pending.(db.Expr); raw {
		return errors.New("nestedset: parent_id cannot be set with a raw expression")
	}
	parent, err := parseID(pending)
	if err != nil {
		return err
	}
	s, err := specFor[M](n)
	if err != nil {
		return err
	}
	cur, err := refresh[M](ctx, s, n)
	if err != nil {
		return err
	}
	if sameParentPtr(cur.ParentID, parent) {
		return nil
	}
	t := target{kind: core.AsRoot}
	if parent != nil {
		pb, err := s.bounds(ctx, *parent)
		if err != nil {
			return err
		}
		t = target{kind: core.AppendTo, node: pb, parent: parent}
		t.node.ID = *parent
	}
	id := keyOf((*M)(n))
	cur.ID = id
	lft, rgt, err := relocate(ctx, s, cur, t)
	if err != nil {
		return err
	}
	values[LFT], values[RGT] = lft, rgt
	node := n.TreeNode()
	node.Lft, node.Rgt = lft, rgt
	return nil
}

// Deleting removes the descendants of n and closes the gap it leaves. Call it
// from the model's Deleting hook, which runs before the row itself is deleted
// inside the same transaction:
//
//	func (c *Category) Deleting(ctx context.Context) error { return nestedset.Deleting(ctx, c) }
//
// Use either this hook or [Delete], not both.
func Deleting[M any, PT interface {
	*M
	Model
}](ctx context.Context, n PT) error {
	s, err := specFor[M](n)
	if err != nil {
		return err
	}
	cur, err := refresh[M](ctx, s, n)
	if err != nil {
		return err
	}
	if _, err := s.query().WhereBetween(LFT, cur.Lft+1, cur.Rgt).Delete(ctx); err != nil {
		return err
	}
	_, err = s.gap(ctx, core.Gap{Cut: cur.Rgt + 1, Height: -cur.Height()})
	return err
}

// Delete removes n and all its descendants and closes the gap in one
// transaction. Afterwards n has no bounds, so it can be inserted again. It
// returns *db.NotFoundError when the row does not exist. A model that
// forwards its Deleting hook to [Deleting] should call model.Delete instead.
func Delete[M any, PT interface {
	*M
	Model
}](ctx context.Context, n PT) error {
	err := db.Transaction(ctx, func(ctx context.Context) error {
		if err := Deleting[M](ctx, n); err != nil {
			return err
		}
		return model.Delete(ctx, (*M)(n))
	})
	if err != nil {
		return err
	}
	*n.TreeNode() = Node{}
	return nil
}

// Entry is one node of a tree given as data, with its children. It is the
// input of [CreateTree] and [RebuildTree].
type Entry[M any] struct {
	// Model holds the attributes of the node. A zero key means a new row.
	// Its nested set fields are ignored.
	Model M
	// Children are the child entries in order.
	Children []Entry[M]
}

// CreateTree inserts entry and its children below parent (a root when parent
// is nil) and returns the created root of the entry. The children are created
// in order as the last children of their parent.
func CreateTree[M any, PT interface {
	*M
	Model
}](ctx context.Context, entry Entry[M], parent PT) (M, error) {
	var out M
	err := db.Transaction(ctx, func(ctx context.Context) error {
		var err error
		out, err = createTree[M](ctx, entry, parent)
		return err
	})
	return out, err
}

func createTree[M any, PT interface {
	*M
	Model
}](ctx context.Context, entry Entry[M], parent PT) (M, error) {
	m := entry.Model
	n := PT(&m)
	*n.TreeNode() = Node{}
	var err error
	if parent == nil {
		err = MakeRoot[M](ctx, n)
	} else {
		err = AppendTo[M](ctx, n, parent)
	}
	if err != nil {
		return m, err
	}
	for _, child := range entry.Children {
		if _, err := createTree[M](ctx, child, n); err != nil {
			return m, err
		}
	}
	if len(entry.Children) > 0 {
		if _, err := refresh[M](ctx, mustSpec[M](n), n); err != nil {
			return m, err
		}
	}
	return m, nil
}

func mustSpec[M any, PT interface {
	*M
	Model
}](n PT) spec {
	s, _ := specFor[M](n)
	return s
}

// zeroKey reports whether the model's key is unset.
func zeroKey[M any](m *M) bool {
	field, err := model.KeyField(reflect.TypeFor[M]())
	if err != nil {
		return true
	}
	return reflect.ValueOf(m).Elem().FieldByIndex(field.Index).IsZero()
}
