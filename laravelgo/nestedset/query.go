package nestedset

import (
	"context"
	"fmt"
	"strings"

	"go.laravel.com/db"
	"go.laravel.com/model"
)

// Builder is the model query builder the scopes of this package work on.
type Builder[M any] = model.Builder[M]

// scoped limits a query to the scope of n.
func scoped[M any, PT interface {
	*M
	Model
}](q *Builder[M], n PT) *Builder[M] {
	sc, ok := any(n).(Scoper)
	if !ok {
		return q
	}
	for _, s := range sc.NestedSetScope() {
		if s.Value == nil {
			q = q.WhereNull(s.Column)
		} else {
			q = q.WhereEq(s.Column, s.Value)
		}
	}
	return q
}

func keyColumn[M any]() string {
	s, err := specOf[M](nil)
	if err != nil {
		return "id"
	}
	return s.key
}

// newQuery starts a query on M limited to the scope of n and ordered by Lft.
func newQuery[M any, PT interface {
	*M
	Model
}](n PT) *Builder[M] {
	return scoped[M](model.Query[M](), n)
}

// The scope functions below add one condition each to a query:
//
//	nodes, err := model.Query[Category]().Scope(nestedset.Leaves[Category]).Scope(nestedset.DefaultOrder[Category]).Get(ctx)

// Leaves limits a query to nodes without children.
func Leaves[M any](q *Builder[M]) *Builder[M] { return q.WhereRaw(RGT + " = " + LFT + " + 1") }

// WithChildren limits a query to nodes that have children.
func WithChildren[M any](q *Builder[M]) *Builder[M] { return q.WhereRaw(RGT + " > " + LFT + " + 1") }

// Roots limits a query to root nodes.
func Roots[M any](q *Builder[M]) *Builder[M] { return q.WhereNull(ParentIDColumn) }

// WithoutRoots limits a query to nodes that have a parent.
func WithoutRoots[M any](q *Builder[M]) *Builder[M] { return q.WhereNotNull(ParentIDColumn) }

// DefaultOrder orders a query by Lft, the order of the tree.
func DefaultOrder[M any](q *Builder[M]) *Builder[M] { return q.Reorder().OrderBy(LFT) }

// Reversed orders a query by Lft descending.
func Reversed[M any](q *Builder[M]) *Builder[M] { return q.Reorder().OrderByDesc(LFT) }

// AncestorsOf limits a query to the ancestors of n, using the bounds in n
// (call [Refresh] when they may be stale). With andSelf n is included. Add the
// scope of a scoped model with the query's own conditions.
func AncestorsOf[M any, PT interface {
	*M
	Model
}](n PT, andSelf bool) func(*Builder[M]) *Builder[M] {
	rgt, id := n.TreeNode().Rgt, keyOf((*M)(n))
	return func(q *Builder[M]) *Builder[M] {
		q = scoped[M](q, n).WhereRaw("? between "+LFT+" and "+RGT, rgt)
		if !andSelf {
			q = q.WhereNe(keyColumn[M](), id)
		}
		return q
	}
}

// DescendantsOf limits a query to the descendants of n, or n and its
// descendants with andSelf.
func DescendantsOf[M any, PT interface {
	*M
	Model
}](n PT, andSelf bool) func(*Builder[M]) *Builder[M] {
	lft, rgt := n.TreeNode().Lft, n.TreeNode().Rgt
	if !andSelf {
		lft++
	}
	return func(q *Builder[M]) *Builder[M] { return scoped[M](q, n).WhereBetween(LFT, lft, rgt) }
}

// NotDescendantsOf limits a query to rows outside the subtree of n (n
// included).
func NotDescendantsOf[M any, PT interface {
	*M
	Model
}](n PT) func(*Builder[M]) *Builder[M] {
	lft, rgt := n.TreeNode().Lft, n.TreeNode().Rgt
	return func(q *Builder[M]) *Builder[M] {
		return scoped[M](q, n).WhereGroup(func(g *Builder[M]) *Builder[M] {
			return g.WhereLt(LFT, lft).OrWhereGt(LFT, rgt)
		})
	}
}

// IsAfter limits a query to nodes that start after n starts.
func IsAfter[M any, PT interface {
	*M
	Model
}](n PT) func(*Builder[M]) *Builder[M] {
	lft := n.TreeNode().Lft
	return func(q *Builder[M]) *Builder[M] { return scoped[M](q, n).WhereGt(LFT, lft) }
}

// IsBefore limits a query to nodes that start before n starts.
func IsBefore[M any, PT interface {
	*M
	Model
}](n PT) func(*Builder[M]) *Builder[M] {
	lft := n.TreeNode().Lft
	return func(q *Builder[M]) *Builder[M] { return scoped[M](q, n).WhereLt(LFT, lft) }
}

// SiblingsQuery returns a query on the siblings of n (not n), ordered by Lft.
func SiblingsQuery[M any, PT interface {
	*M
	Model
}](n PT) *Builder[M] {
	return SiblingsAndSelfQuery[M](n).WhereNe(keyColumn[M](), keyOf((*M)(n)))
}

// SiblingsAndSelfQuery returns a query on the children of n's parent, n
// included, ordered by Lft.
func SiblingsAndSelfQuery[M any, PT interface {
	*M
	Model
}](n PT) *Builder[M] {
	q := newQuery[M](n)
	if p := n.TreeNode().ParentID; p != nil {
		q = q.WhereEq(ParentIDColumn, *p)
	} else {
		q = q.WhereNull(ParentIDColumn)
	}
	return q.OrderBy(LFT)
}

// NextSiblingsQuery returns a query on the siblings after n, ordered by Lft.
func NextSiblingsQuery[M any, PT interface {
	*M
	Model
}](n PT) *Builder[M] {
	return SiblingsAndSelfQuery[M](n).WhereGt(LFT, n.TreeNode().Lft)
}

// PrevSiblingsQuery returns a query on the siblings before n, ordered by Lft.
func PrevSiblingsQuery[M any, PT interface {
	*M
	Model
}](n PT) *Builder[M] {
	return SiblingsAndSelfQuery[M](n).WhereLt(LFT, n.TreeNode().Lft)
}

// Parent returns the parent of n, or nil for a root.
func Parent[M any, PT interface {
	*M
	Model
}](ctx context.Context, n PT) (*M, error) {
	p := n.TreeNode().ParentID
	if p == nil {
		return nil, nil
	}
	found, err := newQuery[M](n).WhereEq(keyColumn[M](), *p).First(ctx)
	if err != nil {
		return nil, err
	}
	return &found, nil
}

// Children returns the children of n ordered by Lft.
func Children[M any, PT interface {
	*M
	Model
}](ctx context.Context, n PT) ([]M, error) {
	return newQuery[M](n).WhereEq(ParentIDColumn, keyOf((*M)(n))).OrderBy(LFT).Get(ctx)
}

// Ancestors returns the ancestors of n ordered from the root down.
func Ancestors[M any, PT interface {
	*M
	Model
}](ctx context.Context, n PT) ([]M, error) {
	return newQuery[M](n).Scope(AncestorsOf[M](n, false)).OrderBy(LFT).Get(ctx)
}

// AncestorsAndSelf returns the ancestors of n and n, ordered from the root down.
func AncestorsAndSelf[M any, PT interface {
	*M
	Model
}](ctx context.Context, n PT) ([]M, error) {
	return newQuery[M](n).Scope(AncestorsOf[M](n, true)).OrderBy(LFT).Get(ctx)
}

// Descendants returns the descendants of n ordered by Lft.
func Descendants[M any, PT interface {
	*M
	Model
}](ctx context.Context, n PT) ([]M, error) {
	return newQuery[M](n).Scope(DescendantsOf[M](n, false)).OrderBy(LFT).Get(ctx)
}

// DescendantsAndSelf returns n and its descendants ordered by Lft.
func DescendantsAndSelf[M any, PT interface {
	*M
	Model
}](ctx context.Context, n PT) ([]M, error) {
	return newQuery[M](n).Scope(DescendantsOf[M](n, true)).OrderBy(LFT).Get(ctx)
}

// Siblings returns the siblings of n (not n) ordered by Lft.
func Siblings[M any, PT interface {
	*M
	Model
}](ctx context.Context, n PT) ([]M, error) {
	return SiblingsQuery[M](n).Get(ctx)
}

// SiblingsAndSelf returns n and its siblings ordered by Lft.
func SiblingsAndSelf[M any, PT interface {
	*M
	Model
}](ctx context.Context, n PT) ([]M, error) {
	return SiblingsAndSelfQuery[M](n).Get(ctx)
}

// NextSiblings returns the siblings after n ordered by Lft.
func NextSiblings[M any, PT interface {
	*M
	Model
}](ctx context.Context, n PT) ([]M, error) {
	return NextSiblingsQuery[M](n).Get(ctx)
}

// PrevSiblings returns the siblings before n ordered by Lft.
func PrevSiblings[M any, PT interface {
	*M
	Model
}](ctx context.Context, n PT) ([]M, error) {
	return PrevSiblingsQuery[M](n).Get(ctx)
}

// NextSibling returns the sibling right after n, or *db.NotFoundError.
func NextSibling[M any, PT interface {
	*M
	Model
}](ctx context.Context, n PT) (M, error) {
	return NextSiblingsQuery[M](n).Reorder().OrderBy(LFT).First(ctx)
}

// PrevSibling returns the sibling right before n, or *db.NotFoundError.
func PrevSibling[M any, PT interface {
	*M
	Model
}](ctx context.Context, n PT) (M, error) {
	return PrevSiblingsQuery[M](n).Reorder().OrderByDesc(LFT).First(ctx)
}

// NextNodes returns every node (at any level) that starts after n, ordered
// by Lft.
func NextNodes[M any, PT interface {
	*M
	Model
}](ctx context.Context, n PT) ([]M, error) {
	return newQuery[M](n).Scope(IsAfter[M](n)).OrderBy(LFT).Get(ctx)
}

// PrevNodes returns every node (at any level) that starts before n, ordered by
// Lft.
func PrevNodes[M any, PT interface {
	*M
	Model
}](ctx context.Context, n PT) ([]M, error) {
	return newQuery[M](n).Scope(IsBefore[M](n)).OrderBy(LFT).Get(ctx)
}

// RootNodes returns the roots of the tree that n belongs to (the scope of n),
// ordered by Lft. Use [RootsOf] for a model type without an instance.
func RootNodes[M any, PT interface {
	*M
	Model
}](ctx context.Context, n PT) ([]M, error) {
	return newQuery[M](n).Scope(Roots[M]).OrderBy(LFT).Get(ctx)
}

// RootsOf returns the roots of the table of M, ordered by Lft, limited to
// scope.
func RootsOf[M any](ctx context.Context, scope ...Scope) ([]M, error) {
	return withScope(model.Query[M](), scope).Scope(Roots[M]).OrderBy(LFT).Get(ctx)
}

// RootOf returns the first root, or *db.NotFoundError.
func RootOf[M any](ctx context.Context, scope ...Scope) (M, error) {
	return withScope(model.Query[M](), scope).Scope(Roots[M]).OrderBy(LFT).First(ctx)
}

// LeavesOf returns the nodes without children, ordered by Lft, limited to
// scope.
func LeavesOf[M any](ctx context.Context, scope ...Scope) ([]M, error) {
	return withScope(model.Query[M](), scope).Scope(Leaves[M]).OrderBy(LFT).Get(ctx)
}

// All returns every node of the tree in tree order, limited to scope.
func All[M any](ctx context.Context, scope ...Scope) ([]M, error) {
	return withScope(model.Query[M](), scope).OrderBy(LFT).Get(ctx)
}

func withScope[M any](q *Builder[M], scope []Scope) *Builder[M] {
	for _, s := range scope {
		if s.Value == nil {
			q = q.WhereNull(s.Column)
		} else {
			q = q.WhereEq(s.Column, s.Value)
		}
	}
	return q
}

// Leveled is a model together with its depth.
type Leveled[M any] struct {
	// Model is the row.
	Model M
	// Depth is the number of ancestors, 0 for a root.
	Depth int
}

// WithDepth runs q and returns each row with its depth. A model of a scoped
// tree must implement [Scoper] (the columns are read from a zero value).
func WithDepth[M any, PT interface {
	*M
	Model
}](ctx context.Context, q *Builder[M]) ([]Leveled[M], error) {
	rows, err := q.Get(ctx)
	if err != nil || len(rows) == 0 {
		return nil, err
	}
	s, err := specFor[M](PT(new(M)))
	if err != nil {
		return nil, err
	}
	depths, err := depthsOf(ctx, s, func(i int) int64 { return keyOf(&rows[i]) }, len(rows))
	if err != nil {
		return nil, err
	}
	out := make([]Leveled[M], len(rows))
	for i := range rows {
		out[i] = Leveled[M]{Model: rows[i], Depth: depths[keyOf(&rows[i])]}
	}
	return out, nil
}

// DepthOf returns the number of ancestors of n, 0 for a root.
func DepthOf[M any, PT interface {
	*M
	Model
}](ctx context.Context, n PT) (int, error) {
	count, err := newQuery[M](n).Scope(AncestorsOf[M](n, false)).Count(ctx)
	return count, err
}

// depthsOf returns the depth of the rows whose keys key(0..n-1) gives.
func depthsOf(ctx context.Context, s spec, key func(i int) int64, n int) (map[int64]int, error) {
	out := make(map[int64]int, n)
	var conditions strings.Builder
	for _, sc := range s.scope {
		fmt.Fprintf(&conditions, " and _d.%s = %s.%s", sc.Column, s.table, sc.Column)
	}
	depth := fmt.Sprintf("(select count(1) - 1 from %s as _d where %s.%s between _d.%s and _d.%s%s)",
		s.table, s.table, LFT, LFT, RGT, conditions.String())
	type depthRow struct {
		ID    int64 `db:"id"`
		Depth int   `db:"depth"`
	}
	const batch = 500
	for start := 0; start < n; start += batch {
		end := min(start+batch, n)
		ids := make([]int64, 0, end-start)
		for i := start; i < end; i++ {
			ids = append(ids, key(i))
		}
		rows, err := db.Table(s.table).Select(s.key+" as id").SelectRaw(depth+" as depth").WhereIn(s.key, ids).Get[depthRow](ctx)
		if err != nil {
			return nil, err
		}
		for _, r := range rows {
			out[r.ID] = r.Depth
		}
	}
	return out, nil
}

// Predicates that need the key of both nodes.

// IsChildOf reports whether parent is the parent of n.
func IsChildOf[M any, PT interface {
	*M
	Model
}](n, parent PT) bool {
	p := n.TreeNode().ParentID
	return p != nil && *p == keyOf((*M)(parent))
}

// IsSiblingOf reports whether n and other have the same parent (and n is not
// other).
func IsSiblingOf[M any, PT interface {
	*M
	Model
}](n, other PT) bool {
	return keyOf((*M)(n)) != keyOf((*M)(other)) && sameParentPtr(n.TreeNode().ParentID, other.TreeNode().ParentID)
}
