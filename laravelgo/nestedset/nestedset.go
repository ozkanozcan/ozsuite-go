// Package nestedset is the Laravel Go adapter of the nestedset core module
// (github.com/ozkanozcan/ozsuite-go/nestedset): nested set trees in a
// relational table, with insert, move and delete that keep the numbering
// right, ancestor and descendant queries, depth, tree building and
// consistency checking and fixing.
//
// It is a community package, not an official Laravel package. It corresponds
// to the PHP package kalnoy/nestedset.
//
// Embed [Node] in a model and add the columns in a migration with [Columns]:
//
//	type Category struct {
//		ID   int64  `json:"id"`
//		Name string `json:"name"`
//		nestedset.Node
//	}
//
//	schema.Create(ctx, "categories", func(t *db.Blueprint) {
//		t.ID()
//		t.String("name")
//		nestedset.Columns(t)
//	})
//
// Forward the model's hooks to place new rows (optional, see [Creating]):
//
//	func (c *Category) Creating(ctx context.Context) error { return nestedset.Creating(ctx, c) }
//
// Then build the tree with the placement functions:
//
//	root := Category{Name: "Shop"}
//	nestedset.MakeRoot(ctx, &root)
//	tv := Category{Name: "TV"}
//	nestedset.AppendTo(ctx, &tv, &root)
//	nestedset.Up(ctx, &tv, 1)
//	tree, _ := nestedset.Descendants(ctx, &root)
//
// Keys must be integers. Install the package in bootstrap/app.go to get the
// nestedset:check and nestedset:fix console commands:
//
//	Packages: []laravel.Package{nestedset.New()},
package nestedset

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"regexp"
	"strconv"
	"strings"

	core "github.com/ozkanozcan/ozsuite-go/nestedset"
	"go.laravel.com/db"
	"go.laravel.com/model"
)

// Column names of the nested set, as in kalnoy/nestedset.
const (
	// LFT is the left bound column.
	LFT = "_lft"
	// RGT is the right bound column.
	RGT = "_rgt"
	// ParentIDColumn is the parent key column.
	ParentIDColumn = "parent_id"
)

// Types and values of the core module, re-exported so applications import
// one package.
type (
	// Errors counts the inconsistencies of a tree.
	Errors = core.Errors
	// Branch is an item of a tree built by [ToTree].
	Branch[M any] = core.Branch[M]
	// Forest is an in-memory nested set.
	Forest = core.Forest
)

// Errors for errors.Is.
var (
	// ErrIntoItself means a node cannot be placed inside itself or one of its
	// descendants.
	ErrIntoItself = core.ErrIntoItself
	// ErrNotPlaced means a target node has no bounds (it is not in the tree).
	ErrNotPlaced = core.ErrNotPlaced
	// ErrScope means two nodes are not in the same scope.
	ErrScope = errors.New("nestedset: nodes must be in the same scope")
	// ErrNotFound means a node's row does not exist. Lookups of rows return
	// *db.NotFoundError; this is returned when a given model has no row.
	ErrNotFound = core.ErrNotFound
	// ErrInvalidModel wraps problems with a model type: no integer ID, an
	// unsafe table name.
	ErrInvalidModel = errors.New("nestedset: invalid model")
)

// Node holds the nested set columns. Embed it in a model:
//
//	type Category struct {
//		ID   int64
//		Name string
//		nestedset.Node
//	}
type Node struct {
	// Lft is the left bound (_lft). 0 means the row is not placed yet.
	Lft int64 `json:"_lft" db:"_lft"`
	// Rgt is the right bound (_rgt).
	Rgt int64 `json:"_rgt" db:"_rgt"`
	// ParentID is the key of the parent (parent_id), nil for a root.
	ParentID *int64 `json:"parent_id" db:"parent_id"`
}

// TreeNode returns n itself. It makes every model that embeds Node satisfy
// [Model].
func (n *Node) TreeNode() *Node { return n }

// Bounds returns Lft and Rgt.
func (n Node) Bounds() (lft, rgt int64) { return n.Lft, n.Rgt }

// Height returns Rgt - Lft + 1, 2 for a leaf.
func (n Node) Height() int64 { return n.Core(0).Height() }

// DescendantCount returns the number of descendants, from the bounds.
func (n Node) DescendantCount() int64 { return n.Core(0).DescendantCount() }

// IsRoot reports whether the node has no parent.
func (n Node) IsRoot() bool { return n.ParentID == nil }

// IsLeaf reports whether the node has no descendants.
func (n Node) IsLeaf() bool { return n.Core(0).IsLeaf() }

// IsDescendantOf reports whether n lies strictly inside o.
func (n Node) IsDescendantOf(o Node) bool { return n.Core(0).IsDescendantOf(o.Core(0)) }

// IsSelfOrDescendantOf reports whether n is o or lies inside it.
func (n Node) IsSelfOrDescendantOf(o Node) bool { return n.Core(0).IsSelfOrDescendantOf(o.Core(0)) }

// IsAncestorOf reports whether o lies strictly inside n.
func (n Node) IsAncestorOf(o Node) bool { return n.Core(0).IsAncestorOf(o.Core(0)) }

// IsSelfOrAncestorOf reports whether o is n or lies inside it.
func (n Node) IsSelfOrAncestorOf(o Node) bool { return n.Core(0).IsSelfOrAncestorOf(o.Core(0)) }

// Core returns the core module's view of the node with the given key.
func (n Node) Core(id int64) core.Node {
	return core.Node{ID: id, ParentID: n.ParentID, Lft: n.Lft, Rgt: n.Rgt}
}

// Model is implemented by every model that embeds [Node].
type Model interface {
	// TreeNode returns the embedded Node.
	TreeNode() *Node
}

// Scope bounds a tree to the rows whose column equals Value; a nil Value
// matches NULL. Several scopes give independent trees in one table, such as one
// menu per menu_id.
type Scope struct {
	// Column is the database column.
	Column string
	// Value is the value of the column.
	Value any
}

// Scoper is optionally implemented, on the pointer receiver, by models whose
// table holds several trees:
//
//	func (m *MenuItem) NestedSetScope() []nestedset.Scope {
//		return []nestedset.Scope{{Column: "menu_id", Value: m.MenuID}}
//	}
type Scoper interface {
	// NestedSetScope returns the scope of this row.
	NestedSetScope() []Scope
}

var identifier = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*(\.[A-Za-z_][A-Za-z0-9_]*)*$`)

// spec says where a tree lives: the table, its key column and the scope.
type spec struct {
	table string
	key   string
	scope []Scope
}

func (s spec) validate() error {
	for _, name := range append([]string{s.table, s.key}, scopeColumns(s.scope)...) {
		if !identifier.MatchString(name) {
			return fmt.Errorf("%w: %q is not a plain identifier", ErrInvalidModel, name)
		}
	}
	return nil
}

func scopeColumns(scope []Scope) []string {
	out := make([]string, len(scope))
	for i, sc := range scope {
		out[i] = sc.Column
	}
	return out
}

// specOf returns the spec of model type M with the given scope.
func specOf[M any](scope []Scope) (spec, error) {
	t := reflect.TypeFor[M]()
	field, err := model.KeyField(t)
	if err != nil {
		return spec{}, fmt.Errorf("%w: %v", ErrInvalidModel, err)
	}
	switch field.Type.Kind() {
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64,
		reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
	default:
		return spec{}, fmt.Errorf("%w: %s has a %s key, nested sets need an integer key", ErrInvalidModel, t, field.Type)
	}
	key := strings.ToLower(field.Name)
	if name, _, _ := strings.Cut(field.Tag.Get("db"), ","); name != "" && name != "-" {
		key = name
	}
	table := db.TableName(t.Name())
	if named, ok := reflect.New(t).Interface().(interface{ TableName() string }); ok {
		table = named.TableName()
	}
	s := spec{table: table, key: key, scope: scope}
	return s, s.validate()
}

// specFor returns the spec of the tree that n belongs to.
func specFor[M any, PT interface {
	*M
	Model
}](n PT) (spec, error) {
	var scope []Scope
	if sc, ok := any(n).(Scoper); ok {
		scope = sc.NestedSetScope()
	}
	return specOf[M](scope)
}

// keyOf returns the integer key of m, 0 when it is not set.
func keyOf[M any](m *M) int64 {
	field, err := model.KeyField(reflect.TypeFor[M]())
	if err != nil {
		return 0
	}
	rv := reflect.ValueOf(m).Elem().FieldByIndex(field.Index)
	if rv.CanInt() {
		return rv.Int()
	}
	if rv.CanUint() {
		return int64(rv.Uint())
	}
	return 0
}

// query returns a query on the table limited to the scope.
func (s spec) query() *db.Query {
	q := db.Table(s.table)
	for _, sc := range s.scope {
		if sc.Value == nil {
			q = q.WhereNull(sc.Column)
		} else {
			q = q.WhereEq(sc.Column, sc.Value)
		}
	}
	return q
}

// row is a nested set row as the engine reads it.
type row struct {
	ID       int64  `db:"id"`
	ParentID *int64 `db:"parent_id"`
	Lft      int64  `db:"_lft"`
	Rgt      int64  `db:"_rgt"`
}

func (r row) node() core.Node {
	return core.Node{ID: r.ID, ParentID: r.ParentID, Lft: r.Lft, Rgt: r.Rgt}
}

func (s spec) columns() []string {
	return []string{s.key + " as id", ParentIDColumn, LFT, RGT}
}

// nodes reads every node of the tree ordered by Lft (then key).
func (s spec) nodes(ctx context.Context) ([]core.Node, error) {
	rows, err := s.query().Select(s.columns()...).OrderBy(LFT).OrderBy(s.key).Get[row](ctx)
	if err != nil {
		return nil, err
	}
	out := make([]core.Node, len(rows))
	for i, r := range rows {
		out[i] = r.node()
	}
	return out, nil
}

// bounds reads one node; it returns *db.NotFoundError when it does not exist.
func (s spec) bounds(ctx context.Context, id int64) (core.Node, error) {
	r, err := s.query().Select(s.columns()...).WhereEq(s.key, id).First[row](ctx)
	if err != nil {
		return core.Node{}, err
	}
	return r.node(), nil
}

// maxRgt returns the largest right bound of the tree, 0 when it is empty.
func (s spec) maxRgt(ctx context.Context) (int64, error) {
	v, err := s.query().Max[*int64](ctx, RGT)
	if err != nil || v == nil {
		return 0, err
	}
	return *v, nil
}

// gap opens or closes room, and returns the rows touched.
func (s spec) gap(ctx context.Context, g core.Gap) (int64, error) {
	lft, lftArgs := g.SQL(LFT)
	rgt, rgtArgs := g.SQL(RGT)
	return s.query().
		WhereGroup(func(q *db.Query) *db.Query { return q.WhereGe(LFT, g.Cut).OrWhereGe(RGT, g.Cut) }).
		Update(ctx, db.Values{LFT: db.Raw(lft, lftArgs...), RGT: db.Raw(rgt, rgtArgs...)})
}

// move renumbers the tree for a planned move.
func (s spec) move(ctx context.Context, m core.Move) (int64, error) {
	if m.Noop() {
		return 0, nil
	}
	lft, lftArgs := m.SQL(LFT)
	rgt, rgtArgs := m.SQL(RGT)
	return s.query().
		WhereGroup(func(q *db.Query) *db.Query {
			return q.WhereBetween(LFT, m.From, m.To).OrWhereGroup(func(q *db.Query) *db.Query {
				return q.WhereBetween(RGT, m.From, m.To)
			})
		}).
		Update(ctx, db.Values{LFT: db.Raw(lft, lftArgs...), RGT: db.Raw(rgt, rgtArgs...)})
}

// parseID converts a parent_id value from an update to a pointer.
func parseID(v any) (*int64, error) {
	switch x := v.(type) {
	case nil:
		return nil, nil
	case *int64:
		if x == nil {
			return nil, nil
		}
		return core.Ptr(*x), nil
	case int64:
		return core.Ptr(x), nil
	case int:
		return core.Ptr(int64(x)), nil
	case int32:
		return core.Ptr(int64(x)), nil
	case uint:
		return core.Ptr(int64(x)), nil
	case uint32:
		return core.Ptr(int64(x)), nil
	case uint64:
		return core.Ptr(int64(x)), nil
	case string:
		n, err := strconv.ParseInt(x, 10, 64)
		if err != nil {
			return nil, fmt.Errorf("nestedset: parent_id %q is not an integer", x)
		}
		return &n, nil
	}
	return nil, fmt.Errorf("nestedset: parent_id of type %T is not an integer", v)
}

// checkNodes runs the core consistency check.
func checkNodes(nodes []core.Node) core.Errors { return core.Check(nodes) }
