package nestedset

import (
	"context"
	"fmt"

	core "github.com/ozkanozcan/ozsuite-go/nestedset"
	"go.laravel.com/db"
	"go.laravel.com/model"
)

func nodeOf[M any, PT interface {
	*M
	Model
}](m M) core.Node {
	return PT(&m).TreeNode().Core(keyOf(&m))
}

// ToTree links rows into a tree and returns the first level. Rows must be in
// Lft order, as the query functions return them. The first level is the set of
// rows whose parent is the parent of the row with the smallest Lft, so the
// descendants of a node yield their top level.
func ToTree[M any, PT interface {
	*M
	Model
}](rows []M) []*Branch[M] {
	return core.ToTree(rows, nodeOf[M, PT])
}

// ToTreeFrom is like [ToTree] with the key of the parent of the first level
// given (nil for the roots).
func ToTreeFrom[M any, PT interface {
	*M
	Model
}](rows []M, root *int64) []*Branch[M] {
	return core.ToTreeFrom(rows, nodeOf[M, PT], root)
}

// ToFlatTree returns rows in tree order (a node, then its descendants), the
// order that keeps siblings sorted as in the input.
func ToFlatTree[M any, PT interface {
	*M
	Model
}](rows []M) []M {
	return core.ToFlatTree(rows, nodeOf[M, PT])
}

// Flatten returns the rows of branches in tree order.
func Flatten[M any](branches []*Branch[M]) []M { return core.Flatten(branches) }

// CountErrors counts the inconsistencies of the tree of M (one tree per scope).
// It reads the key, parent and bounds of every row of the scope.
func CountErrors[M any](ctx context.Context, scope ...Scope) (Errors, error) {
	s, err := specOf[M](scope)
	if err != nil {
		return Errors{}, err
	}
	nodes, err := s.nodes(ctx)
	if err != nil {
		return Errors{}, err
	}
	return core.Check(nodes), nil
}

// IsBroken reports whether the tree of M has any inconsistency.
func IsBroken[M any](ctx context.Context, scope ...Scope) (bool, error) {
	e, err := CountErrors[M](ctx, scope...)
	return e.IsBroken(), err
}

// TotalErrors returns the number of inconsistencies of the tree of M.
func TotalErrors[M any](ctx context.Context, scope ...Scope) (int, error) {
	e, err := CountErrors[M](ctx, scope...)
	return e.Total(), err
}

// FixTree rebuilds _lft and _rgt from parent_id for the tree of M (one tree
// per scope), keeping the current order of siblings. Rows whose parent does not
// exist become roots. It returns the number of rows that changed. Use it to
// fill the columns of a table that only had parent ids, or to repair a broken
// tree.
func FixTree[M any](ctx context.Context, scope ...Scope) (int, error) {
	s, err := specOf[M](scope)
	if err != nil {
		return 0, err
	}
	return s.fix(ctx, nil)
}

// FixSubtree rebuilds the numbers of the descendants of root, which must be
// in the tree, and makes room for (or removes the room of) the change. It
// returns the number of rows that changed.
func FixSubtree[M any, PT interface {
	*M
	Model
}](ctx context.Context, root PT) (int, error) {
	s, err := specFor[M](root)
	if err != nil {
		return 0, err
	}
	var changed int
	err = db.Transaction(ctx, func(ctx context.Context) error {
		cur, err := refresh[M](ctx, s, root)
		if err != nil {
			return err
		}
		cur.ID = keyOf((*M)(root))
		changed, err = s.fix(ctx, &cur)
		if err != nil {
			return err
		}
		_, err = refresh[M](ctx, s, root)
		return err
	})
	return changed, err
}

// fix runs core.Fix on the tree, or on the descendants of root, and writes the
// result.
func (s spec) fix(ctx context.Context, root *core.Node) (int, error) {
	var changed int
	err := db.Transaction(ctx, func(ctx context.Context) error {
		q := s.query()
		if root != nil {
			q = q.WhereBetween(LFT, root.Lft+1, root.Rgt)
		}
		rows, err := q.Select(s.columns()...).OrderBy(LFT).OrderBy(s.key).Get[row](ctx)
		if err != nil {
			return err
		}
		nodes := make([]core.Node, len(rows))
		for i, r := range rows {
			nodes[i] = r.node()
		}
		var err2 error
		changed, err2 = s.apply(ctx, core.Fix(nodes, root))
		return err2
	})
	return changed, err
}

// apply writes a fix result and returns the number of changed rows.
func (s spec) apply(ctx context.Context, res core.FixResult) (int, error) {
	moved := int64(0)
	if res.Gap.Height != 0 {
		n, err := s.gap(ctx, res.Gap)
		if err != nil {
			return 0, err
		}
		moved = n
	}
	for _, u := range res.Updates {
		_, err := s.query().WhereEq(s.key, u.ID).Update(ctx, db.Values{
			LFT: u.Lft, RGT: u.Rgt, ParentIDColumn: parentValue(u.ParentID),
		})
		if err != nil {
			return 0, err
		}
	}
	return len(res.Updates) + int(moved), nil
}

// RebuildTree makes the tree of M match data: entries with a key update that
// row (its attributes are saved) and are placed in data's order and nesting;
// entries without a key are created. Rows of the tree that are not in data
// are deleted when deleteMissing is set, and kept (with their parent) when
// not. It returns the number of rows whose numbers changed. An entry with a
// key that does not exist returns *db.NotFoundError.
func RebuildTree[M any, PT interface {
	*M
	Model
}](ctx context.Context, data []Entry[M], deleteMissing bool, scope ...Scope) (int, error) {
	s, err := specOf[M](scope)
	if err != nil {
		return 0, err
	}
	return rebuild[M, PT](ctx, s, nil, data, deleteMissing)
}

// RebuildSubtree is like [RebuildTree] for the descendants of root: data
// replaces them below root.
func RebuildSubtree[M any, PT interface {
	*M
	Model
}](ctx context.Context, root PT, data []Entry[M], deleteMissing bool) (int, error) {
	s, err := specFor[M](root)
	if err != nil {
		return 0, err
	}
	var changed int
	err = db.Transaction(ctx, func(ctx context.Context) error {
		cur, err := refresh[M](ctx, s, root)
		if err != nil {
			return err
		}
		cur.ID = keyOf((*M)(root))
		changed, err = rebuild[M, PT](ctx, s, &cur, data, deleteMissing)
		if err != nil {
			return err
		}
		_, err = refresh[M](ctx, s, root)
		return err
	})
	return changed, err
}

func rebuild[M any, PT interface {
	*M
	Model
}](ctx context.Context, s spec, root *core.Node, data []Entry[M], deleteMissing bool) (int, error) {
	var changed int
	err := db.Transaction(ctx, func(ctx context.Context) error {
		q := model.Query[M]()
		for _, sc := range s.scope {
			if sc.Value == nil {
				q = q.WhereNull(sc.Column)
			} else {
				q = q.WhereEq(sc.Column, sc.Value)
			}
		}
		if root != nil {
			q = q.WhereBetween(LFT, root.Lft+1, root.Rgt)
		}
		stored, err := q.OrderBy(LFT).Get(ctx)
		if err != nil {
			return err
		}
		existing := make(map[int64]M, len(stored))
		order := make([]int64, 0, len(stored))
		for i := range stored {
			id := keyOf(&stored[i])
			existing[id] = stored[i]
			order = append(order, id)
		}

		var nodes []core.Node
		var rootID *int64
		if root != nil {
			rootID = core.Ptr(root.ID)
		}
		var walk func(entries []Entry[M], parent *int64) error
		walk = func(entries []Entry[M], parent *int64) error {
			for _, e := range entries {
				m := e.Model
				n := PT(&m)
				node := n.TreeNode()
				if zeroKey(&m) {
					// Temporary bounds keep the Creating hook from opening a
					// gap; the fix below numbers the row.
					*node = Node{Lft: 1, Rgt: 2, ParentID: parent}
					if err := model.Create(ctx, &m); err != nil {
						return err
					}
				} else {
					id := keyOf(&m)
					old, ok := existing[id]
					if !ok {
						return &db.NotFoundError{Table: s.table}
					}
					delete(existing, id)
					oldNode := PT(&old).TreeNode()
					*node = Node{Lft: oldNode.Lft, Rgt: oldNode.Rgt, ParentID: parent}
					if err := model.Save(ctx, &m); err != nil {
						return err
					}
				}
				id := keyOf(&m)
				nodes = append(nodes, core.Node{ID: id, ParentID: parent, Lft: node.Lft, Rgt: node.Rgt})
				if err := walk(e.Children, core.Ptr(id)); err != nil {
					return err
				}
			}
			return nil
		}
		if err := walk(data, rootID); err != nil {
			return err
		}

		if len(existing) > 0 {
			if deleteMissing {
				ids := make([]int64, 0, len(existing))
				for id := range existing {
					ids = append(ids, id)
				}
				if _, err := s.query().WhereIn(s.key, ids).Delete(ctx); err != nil {
					return err
				}
			} else {
				for _, id := range order {
					m, ok := existing[id]
					if !ok {
						continue
					}
					n := PT(&m).TreeNode()
					nodes = append(nodes, core.Node{ID: id, ParentID: n.ParentID, Lft: n.Lft, Rgt: n.Rgt})
				}
			}
		}
		if len(nodes) == 0 && root == nil {
			return nil
		}
		changed, err = s.apply(ctx, core.Fix(nodes, root))
		return err
	})
	if err != nil {
		return 0, fmt.Errorf("nestedset: rebuild: %w", err)
	}
	return changed, nil
}
