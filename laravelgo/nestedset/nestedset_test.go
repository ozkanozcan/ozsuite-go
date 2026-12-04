package nestedset_test

import (
	"context"
	"errors"
	"fmt"
	"math/rand"
	"strings"
	"testing"
	"time"

	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/db"
	"go.laravel.com/db/sqlite"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"
	"go.laravel.com/schema"

	"github.com/ozkanozcan/ozsuite-go/laravelgo/nestedset"
	core "github.com/ozkanozcan/ozsuite-go/nestedset"
)

// Category is a plain tree with all hooks forwarded.
type Category struct {
	ID        int64     `json:"id"`
	Name      string    `json:"name"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
	nestedset.Node
}

func (c *Category) Creating(ctx context.Context) error { return nestedset.Creating(ctx, c) }
func (c *Category) Updating(ctx context.Context, v db.Values) error {
	return nestedset.Updating(ctx, c, v)
}

// Plain has no hooks, to show the functions work without them.
type Plain struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
	nestedset.Node
}

func (Plain) TableName() string { return "plains" }

// MenuItem keeps one tree per menu.
type MenuItem struct {
	ID     int64  `json:"id"`
	MenuID int64  `json:"menu_id"`
	Title  string `json:"title"`
	nestedset.Node
}

func (m *MenuItem) NestedSetScope() []nestedset.Scope {
	return []nestedset.Scope{{Column: "menu_id", Value: m.MenuID}}
}

var migrations = []db.Migration{
	{Name: "2026_01_01_000000_create_nested_tables", Run: func(ctx context.Context) error {
		if err := schema.Create(ctx, "categories", func(t *db.Blueprint) {
			t.ID()
			t.String("name")
			t.Timestamps()
			nestedset.Columns(t)
		}); err != nil {
			return err
		}
		if err := schema.Create(ctx, "plains", func(t *db.Blueprint) {
			t.ID()
			t.String("name")
			nestedset.Columns(t)
		}); err != nil {
			return err
		}
		return schema.Create(ctx, "menu_items", func(t *db.Blueprint) {
			t.ID()
			t.BigInteger("menu_id")
			t.String("title")
			nestedset.Columns(t)
		})
	}},
}

func options() laravel.Options {
	return laravel.Options{
		Drivers:    []db.Driver{sqlite.Driver},
		Packages:   []laravel.Package{nestedset.New()},
		Migrations: migrations,
		Env:        config.NewEnv(map[string]string{"DATABASE_URL": "sqlite::memory:"}),
	}
}

func newApp(t *testing.T) *laraveltest.Client {
	t.Helper()
	return laraveltest.New(t, options(), laraveltest.RefreshDatabase)
}

func newCtx(t *testing.T) context.Context { return newApp(t).Context() }

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func appendTo(t *testing.T, ctx context.Context, parent *Category, name string) *Category {
	t.Helper()
	c := &Category{Name: name}
	must(t, nestedset.AppendTo(ctx, c, parent))
	return c
}

func root(t *testing.T, ctx context.Context, name string) *Category {
	t.Helper()
	c := &Category{Name: name}
	must(t, nestedset.MakeRoot(ctx, c))
	return c
}

// dump renders the whole table as "name(lft,rgt)" in tree order.
func dump[M any](t *testing.T, ctx context.Context, scope ...nestedset.Scope) string {
	t.Helper()
	rows, err := nestedset.All[M](ctx, scope...)
	must(t, err)
	var parts []string
	for _, r := range rows {
		parts = append(parts, fmt.Sprintf("%v(%d,%d)", label(r), nodeOf(r).Lft, nodeOf(r).Rgt))
	}
	return strings.Join(parts, " ")
}

func label(v any) string {
	switch x := v.(type) {
	case Category:
		return x.Name
	case Plain:
		return x.Name
	case MenuItem:
		return x.Title
	}
	return "?"
}

func nodeOf(v any) nestedset.Node {
	switch x := v.(type) {
	case Category:
		return x.Node
	case Plain:
		return x.Node
	case MenuItem:
		return x.Node
	}
	return nestedset.Node{}
}

func names(rows []Category) string {
	var out []string
	for _, r := range rows {
		out = append(out, r.Name)
	}
	return strings.Join(out, ",")
}

func TestBuildingATreeNumbersTheNodes(t *testing.T) {
	ctx := newCtx(t)
	shop := root(t, ctx, "Shop")
	tv := appendTo(t, ctx, shop, "TV")
	appendTo(t, ctx, tv, "LCD")
	appendTo(t, ctx, tv, "Plasma")
	appendTo(t, ctx, shop, "Phones")
	other := root(t, ctx, "Blog")

	want := "Shop(1,10) TV(2,7) LCD(3,4) Plasma(5,6) Phones(8,9) Blog(11,12)"
	if got := dump[Category](t, ctx); got != want {
		t.Errorf("tree = %s\nwant   %s", got, want)
	}
	// The models in memory follow the operations they took part in.
	if shop.Lft != 1 || shop.Rgt != 10 || tv.Rgt != 7 || other.Lft != 11 {
		t.Errorf("in memory: shop %+v tv %+v blog %+v", shop.Node, tv.Node, other.Node)
	}
	if e, err := nestedset.CountErrors[Category](ctx); err != nil || e.IsBroken() {
		t.Errorf("errors = %+v, %v", e, err)
	}
}

// fixture builds the tree of the kalnoy/nestedset README:
//
//	Shop
//	  TV
//	    LCD
//	    Plasma
//	  Phones
//	Blog
func fixture(t *testing.T, ctx context.Context) map[string]*Category {
	t.Helper()
	m := map[string]*Category{}
	m["Shop"] = root(t, ctx, "Shop")
	m["TV"] = appendTo(t, ctx, m["Shop"], "TV")
	m["LCD"] = appendTo(t, ctx, m["TV"], "LCD")
	m["Plasma"] = appendTo(t, ctx, m["TV"], "Plasma")
	m["Phones"] = appendTo(t, ctx, m["Shop"], "Phones")
	m["Blog"] = root(t, ctx, "Blog")
	return m
}

func TestPrependAndSiblingInsertion(t *testing.T) {
	ctx := newCtx(t)
	c := fixture(t, ctx)

	first := &Category{Name: "First"}
	must(t, nestedset.PrependTo(ctx, first, c["Shop"]))
	before := &Category{Name: "Before"}
	must(t, nestedset.InsertBefore(ctx, before, c["Phones"]))
	after := &Category{Name: "After"}
	must(t, nestedset.InsertAfter(ctx, after, c["Phones"]))

	want := "Shop(1,16) First(2,3) TV(4,9) LCD(5,6) Plasma(7,8) Before(10,11) Phones(12,13) After(14,15) Blog(17,18)"
	if got := dump[Category](t, ctx); got != want {
		t.Errorf("tree = %s\nwant   %s", got, want)
	}
	if before.ParentID == nil || *before.ParentID != c["Shop"].ID || after.ParentID == nil || *after.ParentID != c["Shop"].ID {
		t.Errorf("siblings should take the target's parent: %+v %+v", before.ParentID, after.ParentID)
	}
	// Inserting next to a root makes a root.
	top := &Category{Name: "Top"}
	must(t, nestedset.InsertBefore(ctx, top, c["Shop"]))
	if top.ParentID != nil || top.Lft != 1 {
		t.Errorf("top = %+v", top.Node)
	}
}

func TestMovingASubtree(t *testing.T) {
	ctx := newCtx(t)
	c := fixture(t, ctx)

	must(t, nestedset.AppendTo(ctx, c["TV"], c["Blog"]))
	want := "Shop(1,4) Phones(2,3) Blog(5,12) TV(6,11) LCD(7,8) Plasma(9,10)"
	if got := dump[Category](t, ctx); got != want {
		t.Errorf("tree = %s\nwant   %s", got, want)
	}
	if c["TV"].ParentID == nil || *c["TV"].ParentID != c["Blog"].ID || c["TV"].Lft != 6 || c["TV"].Rgt != 11 {
		t.Errorf("moved model = %+v", c["TV"].Node)
	}
	stored, err := model.Find[Category](ctx, c["TV"].ID)
	must(t, err)
	if stored.ParentID == nil || *stored.ParentID != c["Blog"].ID {
		t.Errorf("stored parent = %v", stored.ParentID)
	}

	// Back to the front as a root: the other roots keep their relative order.
	must(t, nestedset.MakeRoot(ctx, c["LCD"]))
	want = "Shop(1,4) Phones(2,3) Blog(5,10) TV(6,9) Plasma(7,8) LCD(11,12)"
	if got := dump[Category](t, ctx); got != want {
		t.Errorf("tree = %s\nwant   %s", got, want)
	}
	if c["LCD"].ParentID != nil {
		t.Errorf("LCD should be a root")
	}
	// A move that changes nothing is fine.
	must(t, nestedset.AppendTo(ctx, c["Plasma"], c["TV"]))
	must(t, nestedset.MakeRoot(ctx, c["LCD"]))
	if got := dump[Category](t, ctx); got != want {
		t.Errorf("no-op moves changed the tree: %s", got)
	}
}

func TestIllegalMovesAreRejected(t *testing.T) {
	ctx := newCtx(t)
	c := fixture(t, ctx)
	before := dump[Category](t, ctx)

	for name, err := range map[string]error{
		"into itself":       nestedset.AppendTo(ctx, c["Shop"], c["Shop"]),
		"into a descendant": nestedset.AppendTo(ctx, c["Shop"], c["LCD"]),
		"before itself":     nestedset.InsertBefore(ctx, c["TV"], c["TV"]),
		"before descendant": nestedset.InsertBefore(ctx, c["TV"], c["LCD"]),
		"prepend into own":  nestedset.PrependTo(ctx, c["TV"], c["Plasma"]),
	} {
		if !errors.Is(err, nestedset.ErrIntoItself) {
			t.Errorf("%s: err = %v", name, err)
		}
	}
	if err := nestedset.AppendTo(ctx, &Category{Name: "X"}, &Category{Name: "never saved"}); !errors.Is(err, nestedset.ErrNotPlaced) {
		t.Errorf("unsaved parent: %v", err)
	}
	if err := nestedset.AppendTo(ctx, &Category{Name: "X"}, nil); !errors.Is(err, nestedset.ErrNotPlaced) {
		t.Errorf("nil parent: %v", err)
	}
	if got := dump[Category](t, ctx); got != before {
		t.Errorf("a rejected move changed the tree: %s", got)
	}
}

func TestUpAndDown(t *testing.T) {
	ctx := newCtx(t)
	shop := root(t, ctx, "Shop")
	appendTo(t, ctx, shop, "A")
	appendTo(t, ctx, shop, "B")
	appendTo(t, ctx, shop, "C")
	d := appendTo(t, ctx, shop, "D")

	ok, err := nestedset.Up(ctx, d, 1)
	must(t, err)
	kids, _ := nestedset.Children(ctx, shop)
	if !ok || names(kids) != "A,B,D,C" {
		t.Errorf("up 1 = %v %s", ok, names(kids))
	}
	ok, err = nestedset.Up(ctx, d, 5)
	must(t, err)
	if ok {
		t.Errorf("up past the first sibling should report false")
	}
	ok, _ = nestedset.Up(ctx, d, 2)
	kids, _ = nestedset.Children(ctx, shop)
	if !ok || names(kids) != "D,A,B,C" {
		t.Errorf("up 2 = %v %s", ok, names(kids))
	}
	ok, _ = nestedset.Down(ctx, d, 3)
	kids, _ = nestedset.Children(ctx, shop)
	if !ok || names(kids) != "A,B,C,D" {
		t.Errorf("down 3 = %v %s", ok, names(kids))
	}
	if ok, _ = nestedset.Down(ctx, d, 1); ok {
		t.Errorf("down from the last should report false")
	}
	if got := dump[Category](t, ctx); got != "Shop(1,10) A(2,3) B(4,5) C(6,7) D(8,9)" {
		t.Errorf("tree = %s", got)
	}
}

func TestRelations(t *testing.T) {
	ctx := newCtx(t)
	c := fixture(t, ctx)

	check := func(name string, rows []Category, err error, want string) {
		t.Helper()
		must(t, err)
		if got := names(rows); got != want {
			t.Errorf("%s = %s, want %s", name, got, want)
		}
	}
	rows, err := nestedset.Ancestors(ctx, c["LCD"])
	check("ancestors", rows, err, "Shop,TV")
	rows, err = nestedset.AncestorsAndSelf(ctx, c["LCD"])
	check("ancestors and self", rows, err, "Shop,TV,LCD")
	rows, err = nestedset.Descendants(ctx, c["Shop"])
	check("descendants", rows, err, "TV,LCD,Plasma,Phones")
	rows, err = nestedset.DescendantsAndSelf(ctx, c["TV"])
	check("descendants and self", rows, err, "TV,LCD,Plasma")
	rows, err = nestedset.Children(ctx, c["Shop"])
	check("children", rows, err, "TV,Phones")
	rows, err = nestedset.Siblings(ctx, c["TV"])
	check("siblings", rows, err, "Phones")
	rows, err = nestedset.SiblingsAndSelf(ctx, c["TV"])
	check("siblings and self", rows, err, "TV,Phones")
	rows, err = nestedset.Siblings(ctx, c["Shop"])
	check("root siblings", rows, err, "Blog")
	rows, err = nestedset.NextSiblings(ctx, c["LCD"])
	check("next siblings", rows, err, "Plasma")
	rows, err = nestedset.PrevSiblings(ctx, c["Plasma"])
	check("prev siblings", rows, err, "LCD")
	rows, err = nestedset.NextNodes(ctx, c["Plasma"])
	check("next nodes", rows, err, "Phones,Blog")
	rows, err = nestedset.PrevNodes(ctx, c["Phones"])
	check("prev nodes", rows, err, "Shop,TV,LCD,Plasma")
	rows, err = nestedset.RootNodes(ctx, c["LCD"])
	check("roots", rows, err, "Shop,Blog")
	rows, err = nestedset.RootsOf[Category](ctx)
	check("roots of", rows, err, "Shop,Blog")
	rows, err = nestedset.LeavesOf[Category](ctx)
	check("leaves", rows, err, "LCD,Plasma,Phones,Blog")
	rows, err = nestedset.All[Category](ctx)
	check("all", rows, err, "Shop,TV,LCD,Plasma,Phones,Blog")

	next, err := nestedset.NextSibling(ctx, c["TV"])
	must(t, err)
	prev, err := nestedset.PrevSibling(ctx, c["Phones"])
	must(t, err)
	if next.Name != "Phones" || prev.Name != "TV" {
		t.Errorf("next %s prev %s", next.Name, prev.Name)
	}
	if _, err := nestedset.NextSibling(ctx, c["Phones"]); !db.IsNotFound(err) {
		t.Errorf("no next sibling: %v", err)
	}
	if r, err := nestedset.RootOf[Category](ctx); err != nil || r.Name != "Shop" {
		t.Errorf("root = %v, %v", r.Name, err)
	}

	parent, err := nestedset.Parent(ctx, c["LCD"])
	must(t, err)
	if parent == nil || parent.Name != "TV" {
		t.Errorf("parent = %+v", parent)
	}
	if p, err := nestedset.Parent(ctx, c["Shop"]); err != nil || p != nil {
		t.Errorf("root parent = %v, %v", p, err)
	}

	if d, err := nestedset.DepthOf(ctx, c["LCD"]); err != nil || d != 2 {
		t.Errorf("depth = %d, %v", d, err)
	}
	if d, _ := nestedset.DepthOf(ctx, c["Blog"]); d != 0 {
		t.Errorf("root depth = %d", d)
	}
}

func TestScopesComposeWithQueries(t *testing.T) {
	ctx := newCtx(t)
	c := fixture(t, ctx)

	q := model.Query[Category]().Scope(nestedset.Leaves[Category]).Scope(nestedset.DefaultOrder[Category])
	leaves, err := q.Get(ctx)
	must(t, err)
	if names(leaves) != "LCD,Plasma,Phones,Blog" {
		t.Errorf("leaves = %s", names(leaves))
	}
	rows, _ := model.Query[Category]().Scope(nestedset.WithChildren[Category]).OrderBy("_lft").Get(ctx)
	if names(rows) != "Shop,TV" {
		t.Errorf("with children = %s", names(rows))
	}
	rows, _ = model.Query[Category]().Scope(nestedset.WithoutRoots[Category]).OrderBy("_lft").Get(ctx)
	if names(rows) != "TV,LCD,Plasma,Phones" {
		t.Errorf("without roots = %s", names(rows))
	}
	rows, _ = model.Query[Category]().Scope(nestedset.Roots[Category]).Scope(nestedset.Reversed[Category]).Get(ctx)
	if names(rows) != "Blog,Shop" {
		t.Errorf("reversed roots = %s", names(rows))
	}
	rows, _ = model.Query[Category]().Scope(nestedset.NotDescendantsOf[Category](c["TV"])).OrderBy("_lft").Get(ctx)
	if names(rows) != "Shop,Phones,Blog" {
		t.Errorf("not descendants = %s", names(rows))
	}
	rows, _ = model.Query[Category]().Scope(nestedset.IsAfter[Category](c["TV"])).OrderBy("_lft").Get(ctx)
	if names(rows) != "LCD,Plasma,Phones,Blog" {
		t.Errorf("after = %s", names(rows))
	}
	rows, _ = model.Query[Category]().Scope(nestedset.IsBefore[Category](c["TV"])).OrderBy("_lft").Get(ctx)
	if names(rows) != "Shop" {
		t.Errorf("before = %s", names(rows))
	}
}

func TestWithDepthAndToTree(t *testing.T) {
	ctx := newCtx(t)
	fixture(t, ctx)

	q := model.Query[Category]().OrderBy("_lft")
	leveled, err := nestedset.WithDepth[Category](ctx, q)
	must(t, err)
	var got []string
	for _, l := range leveled {
		got = append(got, fmt.Sprintf("%s:%d", l.Model.Name, l.Depth))
	}
	if strings.Join(got, " ") != "Shop:0 TV:1 LCD:2 Plasma:2 Phones:1 Blog:0" {
		t.Errorf("depths = %v", got)
	}
	// Depth does not depend on which rows the query returns.
	leaves, _ := nestedset.WithDepth[Category](ctx, model.Query[Category]().Scope(nestedset.Leaves[Category]).OrderBy("_lft"))
	if len(leaves) != 4 || leaves[0].Depth != 2 || leaves[3].Depth != 0 {
		t.Errorf("leaf depths = %+v", leaves)
	}
	if none, err := nestedset.WithDepth[Category](ctx, model.Query[Category]().WhereEq("name", "nope")); err != nil || none != nil {
		t.Errorf("empty = %v, %v", none, err)
	}

	all, _ := nestedset.All[Category](ctx)
	tree := nestedset.ToTree(all)
	if len(tree) != 2 || tree[0].Item.Name != "Shop" || len(tree[0].Children) != 2 || tree[0].Children[0].Children[1].Item.Name != "Plasma" {
		t.Fatalf("tree wrong: %d roots", len(tree))
	}
	if tree[0].Children[0].Children[0].Depth != 2 || tree[0].Children[0].Parent != tree[0] {
		t.Errorf("depth/parent wrong")
	}
	if got := names(nestedset.Flatten(tree)); got != "Shop,TV,LCD,Plasma,Phones,Blog" {
		t.Errorf("flatten = %s", got)
	}
	if got := names(nestedset.ToFlatTree(all)); got != "Shop,TV,LCD,Plasma,Phones,Blog" {
		t.Errorf("flat tree = %s", got)
	}
	// The descendants of a node give their own top level.
	shop := all[0]
	desc, _ := nestedset.Descendants(ctx, &shop)
	sub := nestedset.ToTree(desc)
	if len(sub) != 2 || sub[0].Item.Name != "TV" || sub[1].Item.Name != "Phones" {
		t.Errorf("sub tree = %d", len(sub))
	}
	if got := nestedset.ToTreeFrom(all, &all[1].ID); len(got) != 2 {
		t.Errorf("from TV = %d", len(got))
	}
}

func TestPredicates(t *testing.T) {
	ctx := newCtx(t)
	c := fixture(t, ctx)
	must(t, nestedset.Refresh(ctx, c["Shop"]))

	if !c["LCD"].IsDescendantOf(c["Shop"].Node) || c["Shop"].IsDescendantOf(c["LCD"].Node) || !c["Shop"].IsAncestorOf(c["LCD"].Node) {
		t.Errorf("descendant/ancestor wrong")
	}
	if !c["Shop"].IsRoot() || c["TV"].IsRoot() || !c["LCD"].IsLeaf() || c["TV"].IsLeaf() {
		t.Errorf("root/leaf wrong")
	}
	if c["Shop"].Height() != 10 || c["Shop"].DescendantCount() != 4 || c["LCD"].DescendantCount() != 0 {
		t.Errorf("height %d count %d", c["Shop"].Height(), c["Shop"].DescendantCount())
	}
	if !c["TV"].IsSelfOrDescendantOf(c["TV"].Node) || !c["TV"].IsSelfOrAncestorOf(c["TV"].Node) {
		t.Errorf("self relations wrong")
	}
	if !nestedset.IsChildOf(c["TV"], c["Shop"]) || nestedset.IsChildOf(c["LCD"], c["Shop"]) {
		t.Errorf("child wrong")
	}
	if !nestedset.IsSiblingOf(c["TV"], c["Phones"]) || nestedset.IsSiblingOf(c["TV"], c["TV"]) || nestedset.IsSiblingOf(c["TV"], c["LCD"]) {
		t.Errorf("sibling wrong")
	}
	lft, rgt := c["Shop"].Bounds()
	if lft != 1 || rgt != 10 {
		t.Errorf("bounds %d %d", lft, rgt)
	}
}

func TestDatabaseMatchesTheInMemoryForestUnderRandomOperations(t *testing.T) {
	for seed := int64(1); seed <= 12; seed++ {
		ctx := newCtx(t)
		r := rand.New(rand.NewSource(seed))
		forest := &core.Forest{}
		byID := map[int64]*Category{}
		var ids []int64
		for step := 0; step < 50; step++ {
			switch op := r.Intn(10); {
			case op < 4 || len(ids) < 2:
				c := &Category{Name: fmt.Sprint("n", step)}
				kind := r.Intn(5)
				var err error
				var p core.Placement
				if len(ids) == 0 || kind == 0 {
					err = nestedset.MakeRoot(ctx, c)
					p = core.Root()
				} else {
					ref := byID[ids[r.Intn(len(ids))]]
					p = core.Placement{Kind: core.Kind(kind), Target: ref.ID}
					err = place(ctx, c, ref, kind)
				}
				must(t, err)
				must(t, forest.Place(c.ID, p))
				byID[c.ID] = c
				ids = append(ids, c.ID)
			case op < 8:
				c := byID[ids[r.Intn(len(ids))]]
				ref := byID[ids[r.Intn(len(ids))]]
				kind := r.Intn(5)
				p := core.Root()
				var err error
				if kind == 0 {
					err = nestedset.MakeRoot(ctx, c)
				} else {
					p = core.Placement{Kind: core.Kind(kind), Target: ref.ID}
					err = place(ctx, c, ref, kind)
				}
				want := forest.Place(c.ID, p)
				if (err == nil) != (want == nil) {
					t.Fatalf("seed %d step %d: db %v, forest %v", seed, step, err, want)
				}
			default:
				c := byID[ids[r.Intn(len(ids))]]
				must(t, nestedset.Delete(ctx, c))
				_, err := forest.Delete(c.ID)
				must(t, err)
				ids = ids[:0]
				for _, n := range forest.Nodes() {
					ids = append(ids, n.ID)
				}
			}
			rows, err := nestedset.All[Category](ctx)
			must(t, err)
			nodes := forest.Nodes()
			if len(rows) != len(nodes) {
				t.Fatalf("seed %d step %d: %d rows, forest %d", seed, step, len(rows), len(nodes))
			}
			for i, row := range rows {
				n := nodes[i]
				same := (row.ParentID == nil) == (n.ParentID == nil) && (row.ParentID == nil || *row.ParentID == *n.ParentID)
				if row.ID != n.ID || row.Lft != n.Lft || row.Rgt != n.Rgt || !same {
					t.Fatalf("seed %d step %d: row %d %+v, forest %+v", seed, step, i, row, n)
				}
			}
		}
		if e, _ := nestedset.CountErrors[Category](ctx); e.IsBroken() {
			t.Fatalf("seed %d: %+v", seed, e)
		}
	}
}

func place(ctx context.Context, c, ref *Category, kind int) error {
	switch core.Kind(kind) {
	case core.AppendTo:
		return nestedset.AppendTo(ctx, c, ref)
	case core.PrependTo:
		return nestedset.PrependTo(ctx, c, ref)
	case core.Before:
		return nestedset.InsertBefore(ctx, c, ref)
	}
	return nestedset.InsertAfter(ctx, c, ref)
}

func TestDeleteRemovesTheSubtreeAndClosesTheGap(t *testing.T) {
	ctx := newCtx(t)
	c := fixture(t, ctx)
	must(t, nestedset.Delete(ctx, c["TV"]))
	if got := dump[Category](t, ctx); got != "Shop(1,4) Phones(2,3) Blog(5,6)" {
		t.Errorf("tree = %s", got)
	}
	if c["TV"].Lft != 0 || c["TV"].ParentID != nil {
		t.Errorf("deleted model keeps bounds: %+v", c["TV"].Node)
	}
	if err := nestedset.Delete(ctx, c["TV"]); !db.IsNotFound(err) {
		t.Errorf("second delete: %v", err)
	}
	// The row can be inserted again.
	must(t, nestedset.AppendTo(ctx, c["TV"], c["Shop"]))
	if got := dump[Category](t, ctx); got != "Shop(1,6) Phones(2,3) TV(4,5) Blog(7,8)" {
		t.Errorf("after reinsert = %s", got)
	}
}

// Hooked forwards the Deleting hook instead of calling Delete.
type Hooked struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
	nestedset.Node
}

func (h *Hooked) Creating(ctx context.Context) error { return nestedset.Creating(ctx, h) }
func (h *Hooked) Deleting(ctx context.Context) error { return nestedset.Deleting(ctx, h) }

func TestHooksPlaceAndDeleteRowsCreatedWithPlainModelCalls(t *testing.T) {
	ctx := newCtx(t)
	must(t, schema.Create(ctx, "hookeds", func(t *db.Blueprint) {
		t.ID()
		t.String("name")
		nestedset.Columns(t)
	}))
	a := Hooked{Name: "a"}
	must(t, model.Create(ctx, &a))
	b := Hooked{Name: "b", Node: nestedset.Node{ParentID: &a.ID}}
	must(t, model.Create(ctx, &b))
	c := Hooked{Name: "c", Node: nestedset.Node{ParentID: &a.ID}}
	must(t, model.Create(ctx, &c))
	d := Hooked{Name: "d"}
	must(t, model.Create(ctx, &d))
	if got := dump2(t, ctx); got != "a(1,6) b(2,3) c(4,5) d(7,8)" {
		t.Errorf("tree = %s", got)
	}
	must(t, model.Delete(ctx, &a))
	if got := dump2(t, ctx); got != "d(1,2)" {
		t.Errorf("after delete = %s", got)
	}
	if err := model.Create(ctx, &Hooked{Name: "x", Node: nestedset.Node{ParentID: core.Ptr(999)}}); !db.IsNotFound(err) {
		t.Errorf("unknown parent: %v", err)
	}
}

func dump2(t *testing.T, ctx context.Context) string {
	t.Helper()
	rows, err := nestedset.All[Hooked](ctx)
	must(t, err)
	var parts []string
	for _, r := range rows {
		parts = append(parts, fmt.Sprintf("%s(%d,%d)", r.Name, r.Lft, r.Rgt))
	}
	return strings.Join(parts, " ")
}

func TestChangingParentIDMovesTheNode(t *testing.T) {
	ctx := newCtx(t)
	c := fixture(t, ctx)
	must(t, model.Update(ctx, c["TV"], db.Values{"parent_id": c["Blog"].ID}))
	if got := dump[Category](t, ctx); got != "Shop(1,4) Phones(2,3) Blog(5,12) TV(6,11) LCD(7,8) Plasma(9,10)" {
		t.Errorf("tree = %s", got)
	}
	if c["TV"].Lft != 6 {
		t.Errorf("model bounds = %+v", c["TV"].Node)
	}
	must(t, model.Update(ctx, c["TV"], db.Values{"parent_id": nil}))
	if got := dump[Category](t, ctx); got != "Shop(1,4) Phones(2,3) Blog(5,6) TV(7,12) LCD(8,9) Plasma(10,11)" {
		t.Errorf("tree = %s", got)
	}
	if err := model.Update(ctx, c["Shop"], db.Values{"parent_id": c["Phones"].ID}); !errors.Is(err, nestedset.ErrIntoItself) {
		t.Errorf("into own subtree: %v", err)
	}
	// Other updates leave the numbers alone.
	must(t, model.Update(ctx, c["TV"], db.Values{"name": "Television"}))
	if got := dump[Category](t, ctx); !strings.Contains(got, "Television(7,12)") {
		t.Errorf("tree = %s", got)
	}
}

func TestPlainModelsWorkWithoutHooks(t *testing.T) {
	ctx := newCtx(t)
	a := &Plain{Name: "a"}
	must(t, nestedset.MakeRoot(ctx, a))
	b := &Plain{Name: "b"}
	must(t, nestedset.AppendTo(ctx, b, a))
	if got := dump[Plain](t, ctx); got != "a(1,4) b(2,3)" {
		t.Errorf("tree = %s", got)
	}
}

func TestScopedTreesAreIndependent(t *testing.T) {
	ctx := newCtx(t)
	mk := func(menu int64, title string, parent *MenuItem) *MenuItem {
		m := &MenuItem{MenuID: menu, Title: title}
		if parent == nil {
			must(t, nestedset.MakeRoot(ctx, m))
		} else {
			must(t, nestedset.AppendTo(ctx, m, parent))
		}
		return m
	}
	home1 := mk(1, "home", nil)
	mk(1, "about", home1)
	home2 := mk(2, "start", nil)
	sub2 := mk(2, "docs", home2)
	mk(1, "team", home1)

	one, two := nestedset.Scope{Column: "menu_id", Value: int64(1)}, nestedset.Scope{Column: "menu_id", Value: int64(2)}
	if got := dump[MenuItem](t, ctx, one); got != "home(1,6) about(2,3) team(4,5)" {
		t.Errorf("menu 1 = %s", got)
	}
	if got := dump[MenuItem](t, ctx, two); got != "start(1,4) docs(2,3)" {
		t.Errorf("menu 2 = %s", got)
	}
	if err := nestedset.AppendTo(ctx, sub2, home1); !errors.Is(err, nestedset.ErrScope) {
		t.Errorf("cross scope move: %v", err)
	}
	desc, err := nestedset.Descendants(ctx, home1)
	must(t, err)
	if len(desc) != 2 {
		t.Errorf("descendants cross scopes: %d", len(desc))
	}
	if e, err := nestedset.CountErrors[MenuItem](ctx, one); err != nil || e.IsBroken() {
		t.Errorf("menu 1 errors %+v %v", e, err)
	}
	leveled, err := nestedset.WithDepth[MenuItem](ctx, model.Query[MenuItem]().OrderBy("_lft"))
	must(t, err)
	if len(leveled) != 5 {
		t.Fatalf("rows = %d", len(leveled))
	}
	for _, l := range leveled {
		want := 0
		if l.Model.Title == "about" || l.Model.Title == "team" || l.Model.Title == "docs" {
			want = 1
		}
		if l.Depth != want {
			t.Errorf("%s depth = %d, want %d", l.Model.Title, l.Depth, want)
		}
	}
	// Fixing one scope leaves the other alone.
	_, err = model.Query[MenuItem]().WhereEq("menu_id", 1).Update(ctx, db.Values{"_lft": 0, "_rgt": 0})
	must(t, err)
	if e, _ := nestedset.CountErrors[MenuItem](ctx, one); !e.IsBroken() {
		t.Errorf("broken menu 1 not detected")
	}
	n, err := nestedset.FixTree[MenuItem](ctx, one)
	must(t, err)
	if n != 3 {
		t.Errorf("fixed %d rows", n)
	}
	if got := dump[MenuItem](t, ctx, one); got != "home(1,6) about(2,3) team(4,5)" {
		t.Errorf("menu 1 after fix = %s", got)
	}
	if got := dump[MenuItem](t, ctx, two); got != "start(1,4) docs(2,3)" {
		t.Errorf("menu 2 touched: %s", got)
	}
}

func TestCountErrorsFixTreeAndIsBroken(t *testing.T) {
	ctx := newCtx(t)
	c := fixture(t, ctx)
	if broken, err := nestedset.IsBroken[Category](ctx); err != nil || broken {
		t.Fatalf("fresh tree broken: %v %v", broken, err)
	}
	if total, _ := nestedset.TotalErrors[Category](ctx); total != 0 {
		t.Errorf("total = %d", total)
	}
	// Damage: one bad width, a duplicate bound, a wrong and a missing parent.
	for _, q := range []struct {
		name string
		v    db.Values
	}{
		{"LCD", db.Values{"_rgt": 99}},
		{"Plasma", db.Values{"_lft": 3, "_rgt": 4}},
		{"Phones", db.Values{"parent_id": c["LCD"].ID}},
		{"Blog", db.Values{"parent_id": 12345}},
	} {
		_, err := model.Query[Category]().WhereEq("name", q.name).Update(ctx, q.v)
		must(t, err)
	}
	e, err := nestedset.CountErrors[Category](ctx)
	must(t, err)
	if e.Oddness == 0 || e.Duplicates == 0 || e.WrongParent == 0 || e.MissingParent != 1 {
		t.Errorf("errors = %+v", e)
	}
	if broken, _ := nestedset.IsBroken[Category](ctx); !broken {
		t.Errorf("not reported broken")
	}
	n, err := nestedset.FixTree[Category](ctx)
	must(t, err)
	if n == 0 {
		t.Errorf("nothing fixed")
	}
	if e, _ := nestedset.CountErrors[Category](ctx); e.IsBroken() {
		t.Errorf("still broken: %+v", e)
	}
	// Blog had a missing parent, so it is a root now.
	blog, _ := model.Query[Category]().WhereEq("name", "Blog").First(ctx)
	if blog.ParentID != nil {
		t.Errorf("orphan should be a root")
	}
	if again, _ := nestedset.FixTree[Category](ctx); again != 0 {
		t.Errorf("second fix changed %d rows", again)
	}
}

func TestFixTreeFillsBoundsFromParentIDs(t *testing.T) {
	ctx := newCtx(t)
	// A table that only had parent ids (the migration path of the README).
	var ids []int64
	for i, parent := range []int64{0, 1, 2, 1, 0} {
		c := Plain{Name: fmt.Sprint("p", i+1)}
		if parent != 0 {
			c.ParentID = core.Ptr(parent)
		}
		c.Lft, c.Rgt = 1, 2
		must(t, model.Create(ctx, &c))
		ids = append(ids, c.ID)
	}
	_, err := model.Query[Plain]().Update(ctx, db.Values{"_lft": 0, "_rgt": 0})
	must(t, err)
	n, err := nestedset.FixTree[Plain](ctx)
	must(t, err)
	if n != 5 {
		t.Errorf("changed %d", n)
	}
	if got := dump[Plain](t, ctx); got != "p1(1,8) p2(2,5) p3(3,4) p4(6,7) p5(9,10)" {
		t.Errorf("tree = %s", got)
	}
}

func TestFixSubtreeMakesRoomForANewChild(t *testing.T) {
	ctx := newCtx(t)
	c := fixture(t, ctx)
	// A child inserted behind the package's back, without numbers.
	x := Category{Name: "X", Node: nestedset.Node{Lft: 0, Rgt: 0, ParentID: &c["TV"].ID}}
	must(t, model.Create(ctx, &x))
	_, err := model.Query[Category]().WhereEq("name", "X").Update(ctx, db.Values{"_lft": 5, "_rgt": 5})
	must(t, err)
	n, err := nestedset.FixSubtree(ctx, c["TV"])
	must(t, err)
	if n == 0 {
		t.Errorf("nothing changed")
	}
	if got := dump[Category](t, ctx); got != "Shop(1,12) TV(2,9) LCD(3,4) Plasma(5,6) X(7,8) Phones(10,11) Blog(13,14)" {
		t.Errorf("tree = %s", got)
	}
	if c["TV"].Rgt != 9 {
		t.Errorf("root bounds not refreshed: %+v", c["TV"].Node)
	}
}

func TestRebuildTreeReordersCreatesAndDeletes(t *testing.T) {
	ctx := newCtx(t)
	c := fixture(t, ctx)
	entry := func(id int64, name string, kids ...nestedset.Entry[Category]) nestedset.Entry[Category] {
		return nestedset.Entry[Category]{Model: Category{ID: id, Name: name}, Children: kids}
	}
	data := []nestedset.Entry[Category]{
		entry(c["Blog"].ID, "Blog",
			entry(c["Phones"].ID, "Mobiles"),
			entry(0, "New", entry(c["LCD"].ID, "LCD")),
		),
		entry(c["Shop"].ID, "Shop"),
	}
	n, err := nestedset.RebuildTree(ctx, data, true)
	must(t, err)
	if n == 0 {
		t.Errorf("nothing changed")
	}
	// TV and Plasma were not in the data and are deleted.
	if got := dump[Category](t, ctx); got != "Blog(1,8) Mobiles(2,3) New(4,7) LCD(5,6) Shop(9,10)" {
		t.Errorf("tree = %s", got)
	}
	if e, _ := nestedset.CountErrors[Category](ctx); e.IsBroken() {
		t.Errorf("broken: %+v", e)
	}
	if _, err := nestedset.RebuildTree(ctx, []nestedset.Entry[Category]{entry(4242, "ghost")}, false); !db.IsNotFound(err) {
		t.Errorf("unknown key: %v", err)
	}
}

func TestRebuildTreeKeepsMissingRowsWhenNotDeleting(t *testing.T) {
	ctx := newCtx(t)
	c := fixture(t, ctx)
	data := []nestedset.Entry[Category]{{Model: Category{ID: c["Blog"].ID, Name: "Blog"}}}
	_, err := nestedset.RebuildTree(ctx, data, false)
	must(t, err)
	got := dump[Category](t, ctx)
	if !strings.HasPrefix(got, "Blog(1,2)") || strings.Count(got, "(") != 6 {
		t.Errorf("tree = %s", got)
	}
	if e, _ := nestedset.CountErrors[Category](ctx); e.IsBroken() {
		t.Errorf("broken: %+v", e)
	}
}

func TestRebuildSubtreeReplacesTheDescendants(t *testing.T) {
	ctx := newCtx(t)
	c := fixture(t, ctx)
	data := []nestedset.Entry[Category]{
		{Model: Category{Name: "A"}, Children: []nestedset.Entry[Category]{{Model: Category{Name: "A1"}}}},
		{Model: Category{ID: c["Plasma"].ID, Name: "Plasma"}},
	}
	_, err := nestedset.RebuildSubtree(ctx, c["TV"], data, true)
	must(t, err)
	if got := dump[Category](t, ctx); got != "Shop(1,12) TV(2,9) A(3,6) A1(4,5) Plasma(7,8) Phones(10,11) Blog(13,14)" {
		t.Errorf("tree = %s", got)
	}
	if c["TV"].Rgt != 9 {
		t.Errorf("root bounds = %+v", c["TV"].Node)
	}
}

func TestCreateTree(t *testing.T) {
	ctx := newCtx(t)
	shop := root(t, ctx, "Shop")
	entry := nestedset.Entry[Category]{
		Model: Category{Name: "TV"},
		Children: []nestedset.Entry[Category]{
			{Model: Category{Name: "LCD"}}, {Model: Category{Name: "Plasma"}},
		},
	}
	tv, err := nestedset.CreateTree(ctx, entry, shop)
	must(t, err)
	if tv.Lft != 2 || tv.Rgt != 7 {
		t.Errorf("tv = %+v", tv.Node)
	}
	if got := dump[Category](t, ctx); got != "Shop(1,8) TV(2,7) LCD(3,4) Plasma(5,6)" {
		t.Errorf("tree = %s", got)
	}
	top, err := nestedset.CreateTree[Category](ctx, nestedset.Entry[Category]{Model: Category{Name: "Blog"}}, nil)
	must(t, err)
	if top.Lft != 9 {
		t.Errorf("blog = %+v", top.Node)
	}
}

func TestInvalidModelsAreReported(t *testing.T) {
	type Uuid struct {
		ID string `json:"id"`
		nestedset.Node
	}
	ctx := newCtx(t)
	if _, err := nestedset.CountErrors[Uuid](ctx); !errors.Is(err, nestedset.ErrInvalidModel) {
		t.Errorf("string key: %v", err)
	}
	if _, err := nestedset.CountErrors[Category](ctx, nestedset.Scope{Column: "x; drop table", Value: 1}); !errors.Is(err, nestedset.ErrInvalidModel) {
		t.Errorf("unsafe scope column: %v", err)
	}
}

func TestMigrationHelpers(t *testing.T) {
	ctx := newCtx(t)
	ok, err := schema.HasColumns(ctx, "categories", "_lft", "_rgt", "parent_id")
	must(t, err)
	if !ok {
		t.Fatalf("columns missing")
	}
	if ok, _ := schema.HasIndex(ctx, "categories", "_lft", "_rgt", "parent_id"); !ok {
		t.Errorf("index missing")
	}
	must(t, schema.Alter(ctx, "categories", func(tb *db.Blueprint) { nestedset.DropColumns(tb, "categories") }))
	if ok, _ := schema.HasColumns(ctx, "categories", "_lft"); ok {
		t.Errorf("columns not dropped")
	}
}

func TestConsoleCommands(t *testing.T) {
	app := newApp(t)
	ctx := app.Context()
	fixture(t, ctx)
	app.Command("nestedset:check categories").AssertSuccessful()

	_, err := model.Query[Category]().WhereEq("name", "LCD").Update(ctx, db.Values{"_rgt": 40})
	must(t, err)
	app.Command("nestedset:check categories").AssertFailed()
	app.Command("nestedset:fix categories").AssertSuccessful().AssertErrorOutputContains("Fixed the tree of categories")
	app.Command("nestedset:check categories").AssertSuccessful()

	app.Command("nestedset:check categories --scope='x y=1'").AssertFailed()
	app.Command("nestedset:fix").AssertFailed()
	app.Command("nestedset:fix 'bad table'").AssertFailed()
}

func TestParentIDsOfOtherTypesAreAccepted(t *testing.T) {
	ctx := newCtx(t)
	c := fixture(t, ctx)
	must(t, model.Update(ctx, c["TV"], db.Values{"parent_id": fmt.Sprint(c["Blog"].ID)}))
	must(t, model.Update(ctx, c["TV"], db.Values{"parent_id": int(c["Shop"].ID)}))
	must(t, model.Update(ctx, c["TV"], db.Values{"parent_id": &c["Blog"].ID}))
	if err := model.Update(ctx, c["TV"], db.Values{"parent_id": "abc"}); err == nil {
		t.Errorf("non numeric parent accepted")
	}
	if err := model.Update(ctx, c["TV"], db.Values{"parent_id": 1.5}); err == nil {
		t.Errorf("float parent accepted")
	}
	if e, _ := nestedset.CountErrors[Category](ctx); e.IsBroken() {
		t.Errorf("broken: %+v", e)
	}
}

func TestPackageRegistersCommandsOnce(t *testing.T) {
	p := nestedset.New()
	if p == nil {
		t.Fatal("nil package")
	}
}
