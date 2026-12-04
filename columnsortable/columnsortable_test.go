package columnsortable_test

import (
	"errors"
	"fmt"
	"strings"
	"testing"

	cs "github.com/ozkanozcan/ozsuite-go/columnsortable"
)

func users() *cs.Spec {
	return cs.NewSpec("users").
		Sortable("id", "name", "email").
		SortableAs("nick_name", "posts_count").
		Relation(cs.HasOne("detail", "user_details", "user_id", "id").Sortable("address", "phone_number")).
		Relation(cs.BelongsTo("boss", "users", "boss_id", "id").Sortable("name")).
		Relation(cs.MorphOne("image", "images", "imageable_id", "id", "imageable_type", "user").Sortable("src")).
		Relation(cs.Unsupported("posts", "has_many")).
		Hook("address")
}

func plan(t *testing.T, spec *cs.Spec, sort, direction string) cs.Plan {
	t.Helper()
	p, err := spec.Plan(cs.Input{Sort: sort, Direction: direction}, cs.DefaultOptions())
	if err != nil {
		t.Fatalf("plan(%q): %v", sort, err)
	}

	return p
}

func order(t *testing.T, spec *cs.Spec, sort, direction string) string {
	t.Helper()
	p := plan(t, spec, sort, direction)
	if p.Order == nil {
		return ""
	}

	return fmt.Sprintf("%s %s", p.Order.Qualified(), p.Order.Direction)
}

func TestColumnIsQualifiedAndAliasIsNot(t *testing.T) {
	for _, tt := range []struct{ sort, dir, want string }{
		{"name", "asc", "users.name asc"},
		{"name", "DESC", "users.name desc"},
		{"nick_name", "desc", "nick_name desc"},
		{"posts_count", "asc", "posts_count asc"},
		{"name", "sideways", "users.name asc"},
	} {
		if got := order(t, users(), tt.sort, tt.dir); got != tt.want {
			t.Errorf("%s %s = %q, want %q", tt.sort, tt.dir, got, tt.want)
		}
	}

	opts := cs.DefaultOptions()
	opts.DefaultDirection = cs.Desc
	p, _ := users().Plan(cs.Input{Sort: "name"}, opts)
	if p.Order == nil || p.Order.Direction != cs.Desc {
		t.Errorf("default direction not used: %+v", p)
	}
}

func TestColumnOutsideTheAllowlistPlansNothing(t *testing.T) {
	for _, sort := range []string{"password", "", "detail.secret"} {
		if p := plan(t, users(), sort, "asc"); !p.IsEmpty() {
			t.Errorf("%q planned %+v", sort, p)
		}
	}
	if p := plan(t, cs.NewSpec("users"), "name", "asc"); !p.IsEmpty() {
		t.Errorf("nothing is sortable until listed: %+v", p)
	}

	spec := cs.NewSpec("users").SortableWith(func(c string) bool { return strings.HasPrefix(c, "col_") })
	if got := order(t, spec, "col_a", "asc"); got != "users.col_a asc" {
		t.Errorf("predicate = %q", got)
	}
	if got := order(t, spec, "other", "asc"); got != "" {
		t.Errorf("predicate allowed %q", got)
	}
}

func TestHasOneJoinsTheRelatedTable(t *testing.T) {
	p := plan(t, users(), "detail.phone_number", "desc")
	j := p.Join
	if j == nil || j.Type != cs.JoinLeft || j.Table != "user_details" || j.Alias != "" || j.Name() != "user_details" {
		t.Fatalf("join = %+v", j)
	}
	want := cs.JoinOn{Left: cs.ColumnRef{Table: "users", Column: "id"}, Right: cs.ColumnRef{Table: "user_details", Column: "user_id"}}
	if len(j.On) != 1 || j.On[0] != want {
		t.Errorf("on = %+v", j.On)
	}
	if p.Order.Qualified() != "user_details.phone_number" {
		t.Errorf("order = %s", p.Order.Qualified())
	}
}

func TestMorphOneAlsoMatchesTheTypeColumn(t *testing.T) {
	j := plan(t, users(), "image.src", "asc").Join
	if len(j.On) != 2 {
		t.Fatalf("on = %+v", j.On)
	}
	want := cs.JoinOn{Left: cs.ColumnRef{Table: "images", Column: "imageable_type"}, Value: "user", IsValue: true}
	if j.On[1] != want {
		t.Errorf("type condition = %+v", j.On[1])
	}
}

func TestSelfReferencingRelationJoinsAnAlias(t *testing.T) {
	p := plan(t, users(), "boss.name", "asc")
	if p.Join.Table != "users" || p.Join.Alias != "sortable_users" || p.Join.Source() != "users as sortable_users" {
		t.Errorf("join = %+v", p.Join)
	}
	if p.Order.Qualified() != "sortable_users.name" {
		t.Errorf("order = %s", p.Order.Qualified())
	}
}

func TestJoinTypeFollowsTheOptions(t *testing.T) {
	opts := cs.DefaultOptions()
	opts.JoinType = cs.JoinInner
	p, _ := users().Plan(cs.Input{Sort: "detail.address", Direction: "asc"}, opts)
	// address is a hook only for the plain column, the relation column orders.
	if p.Join == nil || p.Join.Type != cs.JoinInner {
		t.Errorf("join = %+v", p.Join)
	}
}

func TestRelationErrorsHaveThePHPCodes(t *testing.T) {
	for _, tt := range []struct {
		sort string
		is   error
		code int
	}{
		{"detail..phone_number", cs.ErrMalformedSort, 0},
		{"a.b.c", cs.ErrMalformedSort, 0},
		{"nope.name", cs.ErrUnknownRelation, 1},
		{".name", cs.ErrUnknownRelation, 1},
		{"1x.name", cs.ErrUnknownRelation, 1},
		{"det ail.name", cs.ErrUnknownRelation, 1},
		{"posts.title", cs.ErrNotJoinable, 2},
	} {
		_, err := users().Plan(cs.Input{Sort: tt.sort, Direction: "asc"}, cs.DefaultOptions())
		if !errors.Is(err, tt.is) {
			t.Errorf("%s: err = %v", tt.sort, err)
		}
		if code, ok := cs.Code(err); !ok || code != tt.code {
			t.Errorf("%s: code = %d %v", tt.sort, code, ok)
		}
	}
	if _, ok := cs.Code(errors.New("other")); ok {
		t.Error("other errors have no code")
	}
}

func TestCustomSeparator(t *testing.T) {
	opts := cs.DefaultOptions()
	opts.URIRelationColumnSeparator = "__"
	if p, _ := users().Plan(cs.Input{Sort: "detail__address", Direction: "asc"}, opts); p.IsEmpty() {
		t.Error("detail__address not planned")
	}
	if p, _ := users().Plan(cs.Input{Sort: "detail.address", Direction: "asc"}, opts); !p.IsEmpty() {
		t.Error("a dot is an ordinary character now")
	}
}

func TestHookTakesOverAndKeepsTheRelationJoin(t *testing.T) {
	p := plan(t, users(), "address", "desc")
	if p.Hook != "address" || p.Direction != cs.Desc || p.Order != nil || p.Join != nil {
		t.Errorf("hook plan = %+v", p)
	}
	p = plan(t, users().Hook("detail.address"), "detail.address", "asc")
	if p.Hook != "detail.address" || p.Join == nil {
		t.Errorf("relation hook plan = %+v", p)
	}
}

func TestDefaults(t *testing.T) {
	opts := cs.DefaultOptions()

	req := cs.NewRequestState("/users", "")
	p, _ := users().Resolve(req, &cs.DefaultSort{Column: "name"}, opts)
	if p.Order.Qualified() != "users.name" {
		t.Errorf("default = %+v", p)
	}
	if s, _ := req.Sort(); s != "name" {
		t.Error("request not modified")
	}
	if d, _ := req.Direction(); d != "asc" {
		t.Errorf("direction = %q", d)
	}

	req = cs.NewRequestState("/users", "sort=email&direction=")
	p, _ = users().Resolve(req, &cs.DefaultSort{Column: "id", Direction: cs.Desc}, opts)
	if p.Order.Qualified() != "users.id" || p.Order.Direction != cs.Desc {
		t.Errorf("empty direction = %+v", p)
	}

	req = cs.NewRequestState("/users", "sort=email&direction=desc")
	p, _ = users().Resolve(req, &cs.DefaultSort{Column: "id"}, opts)
	if p.Order.Qualified() != "users.email" {
		t.Errorf("request must win: %+v", p)
	}

	if p, _ = users().Resolve(cs.NewRequestState("/users", ""), nil, opts); !p.IsEmpty() {
		t.Errorf("no default: %+v", p)
	}

	first := opts
	first.DefaultFirstColumn, first.DefaultDirection = true, cs.Desc
	p, _ = users().Resolve(cs.NewRequestState("/users", ""), nil, first)
	if p.Order == nil || p.Order.Qualified() != "users.id" || p.Order.Direction != cs.Desc {
		t.Errorf("first column = %+v", p)
	}

	off := opts
	off.AllowRequestModification = false
	req = cs.NewRequestState("/users", "")
	_, _ = users().Resolve(req, &cs.DefaultSort{Column: "name"}, off)
	if _, ok := req.Sort(); ok {
		t.Error("request modified although turned off")
	}
}

func TestQueryStringsParseAndBuildLikePHP(t *testing.T) {
	q := cs.ParseQuery("a=1&b[c]=2&b[d][]=x&b[d][]=y&e=&f=%C3%A7+z&g[]=1&g[]=2&=skipped")
	if v, _ := q.GetString("f"); v != "ç z" {
		t.Errorf("f = %q", v)
	}
	if v, ok := q.GetString("e"); !ok || v != "" {
		t.Errorf("e = %q %v", v, ok)
	}
	want := "a=1&b%5Bc%5D=2&b%5Bd%5D%5B0%5D=x&b%5Bd%5D%5B1%5D=y&e=&f=%C3%A7+z&g%5B0%5D=1&g%5B1%5D=2"
	if got := q.Build(); got != want {
		t.Errorf("build = %s", got)
	}

	built := cs.Query{}.Set("q", "a b&c").Set("n", 5).Set("t", true).Set("gone", nil)
	if got := built.Build(); got != "q=a+b%26c&n=5&t=1" {
		t.Errorf("built = %s", got)
	}
	if got := cs.ParseQuery("a[b=1").Build(); got != "a%5Bb=1" {
		t.Errorf("unclosed = %s", got)
	}
	if v, _ := cs.ParseQuery("a=%zz%").GetString("a"); v != "%zz%" {
		t.Errorf("invalid escape = %q", v)
	}
}

func TestQueryParserIsBounded(t *testing.T) {
	var many strings.Builder
	for i := range 5000 {
		fmt.Fprintf(&many, "k%d=1&", i)
	}
	if n := cs.ParseQuery(many.String()).Len(); n != 1000 {
		t.Errorf("pairs = %d", n)
	}
	if got := cs.ParseQuery("a" + strings.Repeat("[x]", 500) + "=1").Build(); len(got) > 10000 {
		t.Errorf("nesting not bounded: %d", len(got))
	}
}

func link(t *testing.T, column, query string) string {
	t.Helper()
	html, err := cs.NewLink(column).Render(cs.NewRequestState("/users", query), cs.DefaultOptions())
	if err != nil {
		t.Fatal(err)
	}

	return html
}

func TestLinks(t *testing.T) {
	for _, tt := range []struct{ column, query, want string }{
		{"name", "", `<a href="/users?sort=name&amp;direction=asc">Name</a> <i class="fa fa-sort"></i>`},
		{"name", "sort=name&direction=asc", `<a href="/users?sort=name&amp;direction=desc">Name</a> <i class="fa fa-sort-alpha-asc"></i>`},
		{"name", "sort=name&direction=desc", `<a href="/users?sort=name&amp;direction=asc">Name</a> <i class="fa fa-sort-alpha-desc"></i>`},
		{"price", "sort=price&direction=asc", `<a href="/users?sort=price&amp;direction=desc">Price</a> <i class="fa fa-sort-amount-asc"></i>`},
		{"id", "sort=id&direction=desc", `<a href="/users?sort=id&amp;direction=asc">Id</a> <i class="fa fa-sort-numeric-desc"></i>`},
		{"stock", "sort=stock&direction=asc", `<a href="/users?sort=stock&amp;direction=desc">Stock</a> <i class="fa fa-sort-asc"></i>`},
		{"name", "sort=name&direction=ASC", `<a href="/users?sort=name&amp;direction=asc">Name</a> <i class="fa fa-sort"></i>`},
		{
			"name", "tab=users&page=3&sort=email&direction=asc&filter[role]=admin&empty=&tags[]=a",
			`<a href="/users?tab=users&amp;filter%5Brole%5D=admin&amp;tags%5B0%5D=a&amp;sort=name&amp;direction=asc">Name</a> <i class="fa fa-sort"></i>`,
		},
		{
			"detail.phone_number", "sort=detail.phone_number&direction=asc",
			`<a href="/users?sort=detail.phone_number&amp;direction=desc">Phone_number</a> <i class="fa fa-sort-numeric-asc"></i>`,
		},
	} {
		if got := link(t, tt.column, tt.query); got != tt.want {
			t.Errorf("%s ? %s\n got  %s\n want %s", tt.column, tt.query, got, tt.want)
		}
	}

	if _, err := cs.NewLink("a.b.c").Render(cs.NewRequestState("/", ""), cs.DefaultOptions()); !errors.Is(err, cs.ErrMalformedSort) {
		t.Errorf("err = %v", err)
	}
}

func TestFixedDirectionNeverToggles(t *testing.T) {
	req := cs.NewRequestState("/users", "sort=tag&direction=asc")
	opts := cs.DefaultOptions()

	for _, tt := range []struct{ dir, want string }{
		{"asc", `<a href="/users?sort=tag&amp;direction=asc">Tag</a> <i class="fa fa-sort-asc"></i>`},
		{"desc", `<a href="/users?sort=tag&amp;direction=desc">Tag</a> <i class="fa fa-sort-asc"></i>`},
		{"up", `<a href="/users?sort=tag&amp;direction=desc">Tag</a> <i class="fa fa-sort-asc"></i>`},
	} {
		got, _ := cs.NewLink("tag").QueryParam("direction", tt.dir).Render(req, opts)
		if got != tt.want {
			t.Errorf("%s: %s", tt.dir, got)
		}
	}
}

func TestOverrideQueryString(t *testing.T) {
	req := cs.NewRequestState("/users", "tab=users&keep=1")
	opts := cs.DefaultOptions()
	l := cs.NewLink("name").QueryParam("tab", "orders").QueryParam("extra", "x").QueryParam("keep", nil)

	got, _ := l.Render(req, opts)
	want := `<a href="/users?tab=users&amp;extra=x&amp;keep=1&amp;sort=name&amp;direction=asc">Name</a> <i class="fa fa-sort"></i>`
	if got != want {
		t.Errorf("default:\n%s", got)
	}

	opts.OverrideQueryString = true
	got, _ = l.Render(req, opts)
	want = `<a href="/users?tab=orders&amp;extra=x&amp;sort=name&amp;direction=asc">Name</a> <i class="fa fa-sort"></i>`
	if got != want {
		t.Errorf("override:\n%s", got)
	}
}

func TestHrefTakesTheQueryStringAndKeepsTheFragmentLast(t *testing.T) {
	for _, tt := range []struct{ href, want string }{
		{"/people", `href="/people?tab=1&amp;sort=name&amp;direction=asc"`},
		{"/people?x=1", `href="/people?x=1&amp;tab=1&amp;sort=name&amp;direction=asc"`},
		{"/people#list", `href="/people?tab=1&amp;sort=name&amp;direction=asc#list"`},
		{"#users", `href="/users?tab=1&amp;sort=name&amp;direction=asc#users"`},
		{"https://x.test/p", `href="https://x.test/p?tab=1&amp;sort=name&amp;direction=asc"`},
		{"page", `href="/page?tab=1&amp;sort=name&amp;direction=asc"`},
	} {
		got, _ := cs.NewLink("name").Href(tt.href).Render(cs.NewRequestState("/users", "tab=1"), cs.DefaultOptions())
		if !strings.Contains(got, tt.want) {
			t.Errorf("%s: %s", tt.href, got)
		}
	}
}

func TestHostilePathStaysRootRelativeAndAttributesAreEscaped(t *testing.T) {
	req := cs.NewRequestState("/javascript://x/\"><script>", "")
	got, _ := cs.NewLink("name").
		Attribute("rel", `no"follow`).Attribute("data-x", "").Attribute("bad name", "x").Attribute(`onclick"`, "x").
		Render(req, cs.DefaultOptions())
	want := `<a href="/javascript://x/&quot;&gt;&lt;script&gt;?sort=name&amp;direction=asc" rel="no&quot;follow" data-x>Name</a> <i class="fa fa-sort"></i>`
	if got != want {
		t.Errorf("got %s", got)
	}
}

func TestTitles(t *testing.T) {
	req := cs.NewRequestState("/", "")
	opts := cs.DefaultOptions()
	render := func(l *cs.Link) string { s, _ := l.Render(req, opts); return s }

	if got := render(cs.NewLink("name").Title("user <name>")); !strings.Contains(got, ">User &lt;name&gt;</a>") {
		t.Error(got)
	}
	if got := render(cs.NewLink("name").HTMLTitle("<b>x</b>")); !strings.Contains(got, "><b>x</b></a>") {
		t.Error(got)
	}

	opts.FormatCustomTitles = false
	if got := render(cs.NewLink("name").Title("user")); !strings.Contains(got, ">user</a>") {
		t.Error(got)
	}
	if got := render(cs.NewLink("name")); !strings.Contains(got, ">Name</a>") {
		t.Error(got)
	}

	opts.FormattingFunction = nil
	if got := render(cs.NewLink("name")); !strings.Contains(got, ">name</a>") {
		t.Error(got)
	}

	opts.FormattingFunction, opts.FormatCustomTitles = cs.Ucwords, true
	if got := render(cs.NewLink("name").Title("first last")); !strings.Contains(got, ">First Last</a>") {
		t.Error(got)
	}
	opts.FormattingFunction = strings.ToUpper
	if got := render(cs.NewLink("name").Title("shout")); !strings.Contains(got, ">SHOUT</a>") {
		t.Error(got)
	}
}

func TestParseTitleFormat(t *testing.T) {
	f, err := cs.ParseTitleFormat("strtoupper")
	if err != nil || f("a") != "A" {
		t.Errorf("strtoupper: %v", err)
	}
	if f, err := cs.ParseTitleFormat("none"); err != nil || f != nil {
		t.Errorf("none: %v", err)
	}
	if _, err := cs.ParseTitleFormat("nope"); !errors.Is(err, cs.ErrInvalidOption) {
		t.Errorf("nope: %v", err)
	}
	if _, err := cs.ParseJoinType("sideways"); !errors.Is(err, cs.ErrInvalidOption) {
		t.Errorf("join: %v", err)
	}
}

func TestInjectTitle(t *testing.T) {
	opts := cs.DefaultOptions()
	opts.InjectTitleAs = "t"
	req := cs.NewRequestState("/users", "")

	got, _ := cs.NewLink("name").Title("User name").Render(req, opts)
	if !strings.Contains(got, `href="/users?t=User+name&amp;sort=name&amp;direction=asc"`) {
		t.Error(got)
	}
	if v, _ := req.Params().GetString("t"); v != "User name" {
		t.Errorf("t = %q", v)
	}
}

func TestClassesIconsAndSeparators(t *testing.T) {
	opts := cs.DefaultOptions()
	opts.AnchorClass, opts.ActiveAnchorClass, opts.DirectionAnchorClassPrefix = "sortable", "active", "sort"
	req := cs.NewRequestState("/users", "sort=name&direction=desc")

	got, _ := cs.NewLink("name").Attribute("class", "btn  btn-link").Render(req, opts)
	want := `<a class="sortable active sort-desc btn btn-link" href="/users?sort=name&amp;direction=asc">Name</a> <i class="fa fa-sort-alpha-desc"></i>`
	if got != want {
		t.Errorf("got %s", got)
	}
	if other, _ := cs.NewLink("email").Render(req, opts); !strings.HasPrefix(other, `<a class="sortable" href=`) {
		t.Error(other)
	}

	opts.ClickableIcon, opts.IconTextSeparator = true, "&nbsp;"
	if c, _ := cs.NewLink("email").Render(req, opts); !strings.HasSuffix(c, `>Email&nbsp;<i class="fa fa-sort"></i></a>`) {
		t.Error(c)
	}
	opts.EnableIcons = false
	if c, _ := cs.NewLink("email").Render(req, opts); !strings.HasSuffix(c, ">Email</a>") {
		t.Error(c)
	}
	if fa5, _ := cs.NewLink("name").Render(req, cs.DefaultOptions().FontAwesome5()); !strings.Contains(fa5, "fa fa-sort-alpha-down") {
		t.Error(fa5)
	}
}

func TestSortURL(t *testing.T) {
	req := cs.NewRequestState("/users", "tab=1&page=2").WithBaseURL("https://example.com/")
	opts := cs.DefaultOptions()

	if got, _ := cs.NewLink("name").URL(req, opts); got != "https://example.com/users?tab=1&sort=name&direction=asc" {
		t.Error(got)
	}
	got, _ := cs.NewLink("name").QueryParam("direction", "desc").Href("/people#x").URL(req, opts)
	if got != "https://example.com/people?tab=1&sort=name&direction=desc#x" {
		t.Error(got)
	}
}

func TestUnsortedDirection(t *testing.T) {
	opts := cs.DefaultOptions()
	opts.DefaultDirectionUnsorted = cs.Desc
	got, _ := cs.NewLink("created_at").Render(cs.NewRequestState("/", ""), opts)
	if !strings.Contains(got, "direction=desc") {
		t.Error(got)
	}
}
