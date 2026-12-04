package revisionable_test

import (
	"context"
	"strings"
	"testing"
	"time"

	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/db"
	"go.laravel.com/db/sqlite"
	"go.laravel.com/event"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"
	"go.laravel.com/schema"

	"github.com/ozkanozcan/ozsuite-go/laravelgo/revisionable"
)

type Category struct {
	ID        int64     `json:"id"`
	Name      string    `json:"name"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

func (c Category) IdentifiableName() string { return c.Name }

// Article uses formatters, a related column and an accessor.
type Article struct {
	ID         int64     `json:"id"`
	Title      string    `json:"title"`
	Body       *string   `json:"body"`
	CategoryID *int64    `json:"category_id"`
	Public     bool      `json:"public" db:",default"`
	Views      int64     `json:"views" db:",default"`
	CreatedAt  time.Time `json:"created_at"`
	UpdatedAt  time.Time `json:"updated_at"`
}

func (Article) RevisionOptions() revisionable.Options {
	return revisionable.Options{
		DontKeep:            []string{"views"},
		FormattedFields:     map[string]string{"public": "boolean:No|Yes", "title": "string:<b>%s</b>"},
		FormattedFieldNames: map[string]string{"body": "Text"},
		NullString:          "no category",
		UnknownString:       "deleted category",
	}
}

func (Article) RevisionRelations() []revisionable.Relation {
	return []revisionable.Relation{revisionable.RelatedModel[Category]("category_id", nil)}
}

func (Article) RevisionAccessor(column string, value *string) *string {
	if column != "body" {
		return nil
	}
	out := ""
	if value != nil {
		out = strings.ToUpper(*value)
	}
	return &out
}

// Page keeps title and account_id only, stores creations and deletions.
type Page struct {
	ID        int64     `json:"id"`
	Title     string    `json:"title"`
	Body      string    `json:"body"`
	AccountID *int64    `json:"account_id"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

func (Page) RevisionOptions() revisionable.Options {
	return revisionable.Options{Keep: []string{"title", "account_id"}, CreationsEnabled: true, ForceDeleteEnabled: true}
}

type Capped struct {
	ID        int64     `json:"id"`
	Name      string    `json:"name"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

func (Capped) RevisionOptions() revisionable.Options { return revisionable.Options{HistoryLimit: 3} }

type Rolling struct {
	ID        int64     `json:"id"`
	Name      string    `json:"name"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

func (Rolling) RevisionOptions() revisionable.Options {
	return revisionable.Options{HistoryLimit: 3, Cleanup: true}
}

type Quiet struct {
	ID        int64     `json:"id"`
	Name      string    `json:"name"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

func (Quiet) RevisionOptions() revisionable.Options { return revisionable.Options{Disabled: true} }

var migrations = []db.Migration{
	{Name: "2026_01_01_000000_create_test_tables", Run: func(ctx context.Context) error {
		for _, name := range []string{"categories", "rollings", "cappeds", "quiets"} {
			if err := schema.Create(ctx, name, func(t *db.Blueprint) {
				t.ID()
				t.String("name")
				t.Timestamps()
			}); err != nil {
				return err
			}
		}
		if err := schema.Create(ctx, "articles", func(t *db.Blueprint) {
			t.ID()
			t.String("title")
			t.Text("body").Nullable()
			t.BigInteger("category_id").Nullable()
			t.Boolean("public").Default(false)
			t.BigInteger("views").Default(0)
			t.Timestamps()
		}); err != nil {
			return err
		}
		return schema.Create(ctx, "pages", func(t *db.Blueprint) {
			t.ID()
			t.String("title")
			t.String("body")
			t.BigInteger("account_id").Nullable()
			t.Timestamps()
		})
	}},
}

func tracked() *revisionable.Package {
	return revisionable.New(
		revisionable.Track[Category](),
		revisionable.Track[Article](),
		revisionable.Track[Page](),
		revisionable.Track[Capped](),
		revisionable.Track[Rolling](),
		revisionable.Track[Quiet](),
	)
}

func newApp(t *testing.T, env map[string]string, extra ...laravel.Package) context.Context {
	t.Helper()
	vars := map[string]string{"DATABASE_URL": "sqlite::memory:"}
	for k, v := range env {
		vars[k] = v
	}
	packages := append([]laravel.Package{tracked()}, extra...)
	return laraveltest.New(t, laravel.Options{
		Drivers:    []db.Driver{sqlite.Driver},
		Packages:   packages,
		Migrations: migrations,
		Env:        config.NewEnv(vars),
	}, laraveltest.RefreshDatabase, laraveltest.Env(env)).Context()
}

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func sp(s string) *string { return &s }

func str(p *string) string {
	if p == nil {
		return "<nil>"
	}
	return *p
}

func history[M any](t *testing.T, ctx context.Context, m M) []revisionable.Revision {
	t.Helper()
	revisions, err := revisionable.History(m).OrderBy("id").Get(ctx)
	must(t, err)
	return revisions
}

func TestUpdateStoresOneRevisionPerChangedColumn(t *testing.T) {
	ctx := newApp(t, nil)
	a := Article{Title: "Something"}
	must(t, model.Create(ctx, &a))
	if n := len(history(t, ctx, a)); n != 0 {
		t.Fatalf("creation stored by default: %d", n)
	}
	must(t, model.Update(ctx, &a, db.Values{"title": "Something else", "body": "Text"}))
	revs := history(t, ctx, a)
	if len(revs) != 2 {
		t.Fatalf("got %d revisions", len(revs))
	}
	got := map[string][2]string{}
	for _, r := range revs {
		got[r.Key] = [2]string{str(r.OldValue), str(r.NewValue)}
		if r.RevisionableType != "article" && r.RevisionableType != model.MorphName[Article]() {
			t.Errorf("type %q", r.RevisionableType)
		}
		if r.RevisionableID != a.ID || r.UserID != nil || r.CreatedAt.IsZero() {
			t.Errorf("revision %+v", r)
		}
	}
	if got["title"] != [2]string{"Something", "Something else"} || got["body"] != [2]string{"<nil>", "Text"} {
		t.Errorf("values %v", got)
	}
}

func TestUntrackedUnchangedAndTimestampColumnsAreNotStored(t *testing.T) {
	ctx := newApp(t, nil)
	a := Article{Title: "Same"}
	must(t, model.Create(ctx, &a))
	must(t, model.Update(ctx, &a, db.Values{"views": 10}))
	if len(history(t, ctx, a)) != 0 {
		t.Error("views is in DontKeep")
	}
	must(t, model.Update(ctx, &a, db.Values{"title": "Same"}))
	if len(history(t, ctx, a)) != 0 {
		t.Error("nothing changed")
	}
	must(t, model.Update(ctx, &a, db.Values{"public": true}))
	revs := history(t, ctx, a)
	if len(revs) != 1 || revs[0].Key != "public" || str(revs[0].OldValue) != "0" || str(revs[0].NewValue) != "1" {
		t.Errorf("revisions %+v", revs)
	}
}

func TestKeepStoresOnlyListedColumns(t *testing.T) {
	ctx := newApp(t, nil)
	p := Page{Title: "A", Body: "x"}
	must(t, model.Create(ctx, &p))
	must(t, model.Update(ctx, &p, db.Values{"title": "B", "body": "y"}))
	for _, r := range history(t, ctx, p) {
		if r.Key == "body" {
			t.Error("body is not kept")
		}
	}
}

func TestDisabledModelAndEnvironmentSwitch(t *testing.T) {
	ctx := newApp(t, nil)
	q := Quiet{Name: "a"}
	must(t, model.Create(ctx, &q))
	must(t, model.Update(ctx, &q, db.Values{"name": "b"}))
	if n, _ := model.Query[revisionable.Revision]().Count(ctx); n != 0 {
		t.Errorf("stored %d", n)
	}

	off := newApp(t, map[string]string{"REVISIONABLE_ENABLED": "false"})
	a := Article{Title: "a"}
	must(t, model.Create(off, &a))
	must(t, model.Update(off, &a, db.Values{"title": "b"}))
	if n, _ := model.Query[revisionable.Revision]().Count(off); n != 0 {
		t.Errorf("env switch stored %d", n)
	}
}

func TestWithoutSkipsRevisions(t *testing.T) {
	ctx := newApp(t, nil)
	a := Article{Title: "a"}
	must(t, model.Create(ctx, &a))
	must(t, model.Update(revisionable.Without(ctx), &a, db.Values{"title": "b"}))
	if n, _ := model.Query[revisionable.Revision]().Count(ctx); n != 0 {
		t.Fatalf("stored %d", n)
	}
	must(t, model.Update(ctx, &a, db.Values{"title": "c"}))
	if n, _ := model.Query[revisionable.Revision]().Count(ctx); n != 1 {
		t.Fatalf("stored %d", n)
	}
}

func TestRecordingStopsAtTheHistoryLimit(t *testing.T) {
	ctx := newApp(t, nil)
	c := Capped{Name: "n0"}
	must(t, model.Create(ctx, &c))
	for i := 1; i <= 6; i++ {
		must(t, model.Update(ctx, &c, db.Values{"name": "n" + string(rune('0'+i))}))
	}
	revs := history(t, ctx, c)
	if len(revs) != 3 || str(revs[0].NewValue) != "n1" || str(revs[2].NewValue) != "n3" {
		t.Errorf("revisions %+v", revs)
	}
}

func TestCleanupKeepsTheNewestRevisions(t *testing.T) {
	ctx := newApp(t, nil)
	r := Rolling{Name: "n0"}
	other := Rolling{Name: "other"}
	must(t, model.Create(ctx, &r))
	must(t, model.Create(ctx, &other))
	must(t, model.Update(ctx, &other, db.Values{"name": "other2"}))
	for i := 1; i <= 6; i++ {
		must(t, model.Update(ctx, &r, db.Values{"name": "n" + string(rune('0'+i))}))
	}
	revs := history(t, ctx, r)
	if len(revs) != 3 || str(revs[0].NewValue) != "n4" || str(revs[1].NewValue) != "n5" || str(revs[2].NewValue) != "n6" {
		t.Errorf("revisions %+v", revs)
	}
	if len(history(t, ctx, other)) != 1 {
		t.Error("another model's history must be untouched")
	}
}

func TestCreationAndDeletionAreStored(t *testing.T) {
	ctx := newApp(t, nil)
	p := Page{Title: "A", Body: "x"}
	must(t, model.Create(ctx, &p))
	revs := history(t, ctx, p)
	if len(revs) != 1 || revs[0].Key != "created_at" || revs[0].OldValue != nil || len(str(revs[0].NewValue)) != 19 {
		t.Fatalf("creation %+v", revs)
	}
	created := revs[0].NewValue
	must(t, model.Delete(ctx, &p))
	all, err := model.Query[revisionable.Revision]().OrderBy("id").Get(ctx)
	must(t, err)
	if len(all) != 2 || all[1].Key != "created_at" || str(all[1].OldValue) != str(created) || all[1].NewValue != nil {
		t.Errorf("deletion %+v", all)
	}

	a := Article{Title: "a"}
	must(t, model.Create(ctx, &a))
	must(t, model.Delete(ctx, &a))
	if n, _ := model.Query[revisionable.Revision]().Count(ctx); n != 2 {
		t.Errorf("articles must not store creations or deletions, have %d", n)
	}
}

func TestAdditionalFields(t *testing.T) {
	ctx := newApp(t, map[string]string{"REVISIONABLE_ADDITIONAL_FIELDS": "account_id, not_a_column,id"})
	must(t, schema.Alter(ctx, "revisions", func(t *db.Blueprint) { t.BigInteger("account_id").Nullable() }))
	acc := int64(42)
	p := Page{Title: "A", Body: "x", AccountID: &acc}
	must(t, model.Create(ctx, &p))
	must(t, model.Update(ctx, &p, db.Values{"title": "B"}))
	rows, err := db.Table("revisions").OrderBy("id").Pluck[int64](ctx, "account_id")
	must(t, err)
	if len(rows) != 2 || rows[0] != 42 || rows[1] != 42 {
		t.Errorf("account ids %v", rows)
	}
}

func TestUserComesFromWithUser(t *testing.T) {
	ctx := newApp(t, nil)
	a := Article{Title: "a"}
	must(t, model.Create(ctx, &a))
	if revisionable.CurrentUserID(ctx) != nil {
		t.Fatal("no user expected")
	}
	id := int64(7)
	must(t, model.Update(revisionable.WithUser(ctx, &id), &a, db.Values{"title": "b"}))
	must(t, model.Update(ctx, &a, db.Values{"title": "c"}))
	revs := history(t, ctx, a)
	if revs[0].UserID == nil || *revs[0].UserID != 7 || revs[1].UserID != nil {
		t.Errorf("users %+v", revs)
	}
}

func TestRevisionEventsReachListeners(t *testing.T) {
	var saved, created, deleted int
	listeners := listenerPackage{listeners: []laravel.Listener{
		laravel.Listen(func(ctx context.Context, e revisionable.RevisionsSaved[Page]) error {
			saved += len(e.Revisions)
			return nil
		}),
		laravel.Listen(func(ctx context.Context, e revisionable.RevisionCreated[Page]) error { created++; return nil }),
		laravel.Listen(func(ctx context.Context, e revisionable.RevisionDeleted[Page]) error { deleted++; return nil }),
	}}
	ctx := newApp(t, nil, listeners)
	p := Page{Title: "A", Body: "x"}
	must(t, model.Create(ctx, &p))
	must(t, model.Update(ctx, &p, db.Values{"title": "B"}))
	must(t, model.Delete(ctx, &p))
	if saved != 1 || created != 1 || deleted != 1 {
		t.Errorf("events saved=%d created=%d deleted=%d", saved, created, deleted)
	}
}

type listenerPackage struct{ listeners []laravel.Listener }

func (l listenerPackage) Register(app *laravel.Registrar) error {
	app.Listeners(l.listeners...)
	return nil
}

func TestHistoryShowsFormattedNamesAndValues(t *testing.T) {
	ctx := newApp(t, nil)
	bronze, gold := Category{Name: "bronze"}, Category{Name: "gold"}
	must(t, model.Create(ctx, &bronze))
	must(t, model.Create(ctx, &gold))
	a := Article{Title: "One", CategoryID: &bronze.ID}
	must(t, model.Create(ctx, &a))
	must(t, model.Update(ctx, &a, db.Values{"title": "Two", "public": true, "body": "hello", "category_id": gold.ID}))
	byKey := map[string]revisionable.Revision{}
	for _, r := range history(t, ctx, a) {
		byKey[r.Key] = r
	}
	check := func(name string, got *string, want string) {
		t.Helper()
		if str(got) != want {
			t.Errorf("%s: got %q want %q", name, str(got), want)
		}
	}
	title := byKey["title"]
	check("title name", sp(revisionable.FieldName[Article](title)), "title")
	check("title old", revisionable.OldValue[Article](ctx, title), "<b>One</b>")
	check("title new", revisionable.NewValue[Article](ctx, title), "<b>Two</b>")
	check("public old", revisionable.OldValue[Article](ctx, byKey["public"]), "No")
	check("public new", revisionable.NewValue[Article](ctx, byKey["public"]), "Yes")
	check("body name", sp(revisionable.FieldName[Article](byKey["body"])), "Text")
	check("body old", revisionable.OldValue[Article](ctx, byKey["body"]), "")
	check("body new", revisionable.NewValue[Article](ctx, byKey["body"]), "HELLO")
	cat := byKey["category_id"]
	if !cat.IsRelated() {
		t.Error("IsRelated")
	}
	check("category name", sp(revisionable.FieldName[Article](cat)), "category")
	check("category old", revisionable.OldValue[Article](ctx, cat), "bronze")
	check("category new", revisionable.NewValue[Article](ctx, cat), "gold")
}

func TestRelatedValuesCanBeEmptyOrGone(t *testing.T) {
	ctx := newApp(t, nil)
	gone := Category{Name: "temporary"}
	must(t, model.Create(ctx, &gone))
	a := Article{Title: "One"}
	must(t, model.Create(ctx, &a))
	must(t, model.Update(ctx, &a, db.Values{"category_id": gone.ID}))
	must(t, model.Delete(ctx, &gone))
	rev := history(t, ctx, a)[0]
	if str(revisionable.OldValue[Article](ctx, rev)) != "no category" || str(revisionable.NewValue[Article](ctx, rev)) != "deleted category" {
		t.Errorf("old %q new %q", str(revisionable.OldValue[Article](ctx, rev)), str(revisionable.NewValue[Article](ctx, rev)))
	}
}

func TestClassHistory(t *testing.T) {
	ctx := newApp(t, nil)
	first, second := Article{Title: "a"}, Article{Title: "x"}
	must(t, model.Create(ctx, &first))
	must(t, model.Create(ctx, &second))
	must(t, model.Update(ctx, &first, db.Values{"title": "b"}))
	must(t, model.Update(ctx, &second, db.Values{"title": "y"}))
	all, err := revisionable.ClassHistory[Article](100).Get(ctx)
	must(t, err)
	limited, err := revisionable.ClassHistory[Article](1).Get(ctx)
	must(t, err)
	if len(all) != 2 || len(limited) != 1 {
		t.Errorf("all %d limited %d", len(all), len(limited))
	}
}

func TestHistoryOfAndUserResponsible(t *testing.T) {
	ctx := newApp(t, nil)
	owner := Category{Name: "owner"}
	must(t, model.Create(ctx, &owner))
	a := Article{Title: "a"}
	must(t, model.Create(ctx, &a))
	must(t, model.Update(revisionable.WithUser(ctx, &owner.ID), &a, db.Values{"title": "b"}))
	rev := history(t, ctx, a)[0]
	found, err := revisionable.HistoryOf[Article](ctx, rev)
	must(t, err)
	user, err := revisionable.UserResponsible[Category](ctx, rev)
	must(t, err)
	if found == nil || found.Title != "b" || user == nil || user.Name != "owner" {
		t.Errorf("found %+v user %+v", found, user)
	}
	other, err := revisionable.HistoryOf[Category](ctx, rev)
	must(t, err)
	if other != nil {
		t.Error("another model type")
	}
}

func TestMutedEventsStoreNothing(t *testing.T) {
	ctx := event.Muted(newApp(t, nil))
	a := Article{Title: "a"}
	must(t, model.Create(ctx, &a))
	must(t, model.Update(ctx, &a, db.Values{"title": "b"}))
	if n, _ := model.Query[revisionable.Revision]().Count(ctx); n != 0 {
		t.Errorf("stored %d", n)
	}
}

func TestMigrationCreatesTheRevisionsTable(t *testing.T) {
	ctx := newApp(t, nil)
	rev := revisionable.Revision{RevisionableType: "x", RevisionableID: 1, Key: "k"}
	must(t, model.Create(ctx, &rev))
	if rev.ID == 0 || rev.UserID != nil {
		t.Errorf("revision %+v", rev)
	}
}
