package slug_test

import (
	"context"
	"errors"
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
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"

	"github.com/ozkanozcan/ozsuite-go/laravelgo/slug"
)

// Post is unique per tenant and has a soft-delete column.
type Post struct {
	ID        int64      `json:"id"`
	TenantID  int64      `json:"tenant_id"`
	Title     string     `json:"title"`
	Slug      string     `json:"slug" db:",default"`
	DeletedAt *time.Time `json:"deleted_at"`
	CreatedAt time.Time  `json:"created_at"`
	UpdatedAt time.Time  `json:"updated_at"`
}

func (p *Post) SlugField() *string { return &p.Slug }
func (p *Post) SlugSources() []slug.Source {
	return []slug.Source{slug.Column("title", p.Title)}
}
func (p *Post) SlugScope() []slug.Scope {
	return []slug.Scope{{Column: "tenant_id", Value: p.TenantID}}
}
func (p *Post) SlugTrashedColumn() string                       { return "deleted_at" }
func (p *Post) Creating(ctx context.Context) error              { return slug.Creating(ctx, p) }
func (p *Post) Updating(ctx context.Context, v db.Values) error { return slug.Updating(ctx, p, v) }

// Page follows its sources on update, is capped at 20 characters and
// reserves "new". It builds its slug from two columns.
type Page struct {
	ID        int64     `json:"id"`
	Title     string    `json:"title"`
	Subtitle  *string   `json:"subtitle"`
	Slug      string    `json:"slug" db:",default"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

func (p *Page) SlugField() *string { return &p.Slug }
func (p *Page) SlugSources() []slug.Source {
	return []slug.Source{slug.Column("title", p.Title), slug.Column("subtitle", p.Subtitle)}
}
func (p *Page) SlugSettings(s slug.Settings) slug.Settings {
	s.OnUpdate = true
	s.Options.MaxLength = 20
	s.Options.Reserved = append(s.Options.Reserved, "new")
	return s
}
func (p *Page) Creating(ctx context.Context) error              { return slug.Creating(ctx, p) }
func (p *Page) Updating(ctx context.Context, v db.Values) error { return slug.Updating(ctx, p, v) }

// Tag keeps its slug in "permalink" and does not need unique slugs.
type Tag struct {
	ID        int64     `json:"id"`
	Name      string    `json:"name"`
	Permalink string    `json:"permalink" db:",default"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

func (t *Tag) SlugField() *string         { return &t.Permalink }
func (t *Tag) SlugColumn() string         { return "permalink" }
func (t *Tag) SlugSources() []slug.Source { return []slug.Source{slug.Column("name", t.Name)} }
func (t *Tag) SlugSettings(s slug.Settings) slug.Settings {
	s.Unique = false
	return s
}
func (t *Tag) Creating(ctx context.Context) error { return slug.Creating(ctx, t) }

var migrations = []db.Migration{
	{Name: "2026_01_01_000000_create_slug_tables", Run: func(ctx context.Context) error {
		if err := schema.Create(ctx, "posts", func(t *db.Blueprint) {
			t.ID()
			t.BigInteger("tenant_id").Default(0)
			t.String("title")
			t.String("slug").Default("")
			t.Timestamp("deleted_at").Nullable()
			t.Timestamps()
		}); err != nil {
			return err
		}
		if err := schema.Create(ctx, "pages", func(t *db.Blueprint) {
			t.ID()
			t.String("title")
			t.String("subtitle").Nullable()
			t.String("slug").Default("")
			t.Timestamps()
		}); err != nil {
			return err
		}
		return schema.Create(ctx, "tags", func(t *db.Blueprint) {
			t.ID()
			t.String("name")
			t.String("permalink").Default("")
			t.Timestamps()
		})
	}},
}

func options(env map[string]string, configure ...func(*slug.Config)) laravel.Options {
	vars := map[string]string{"DATABASE_URL": "sqlite::memory:"}
	for k, v := range env {
		vars[k] = v
	}
	return laravel.Options{
		Drivers:    []db.Driver{sqlite.Driver},
		Packages:   []laravel.Package{slug.New(configure...)},
		Migrations: migrations,
		Env:        config.NewEnv(vars),
	}
}

func newApp(t *testing.T, env map[string]string, configure ...func(*slug.Config)) context.Context {
	t.Helper()
	return laraveltest.New(t, options(env, configure...), laraveltest.RefreshDatabase, laraveltest.Env(env)).Context()
}

func createPost(t *testing.T, ctx context.Context, tenant int64, title string) Post {
	t.Helper()
	p := Post{TenantID: tenant, Title: title}
	if err := model.Create(ctx, &p); err != nil {
		t.Fatalf("create %q: %v", title, err)
	}
	return p
}

func stored(t *testing.T, ctx context.Context, id int64) Post {
	t.Helper()
	p, err := model.Find[Post](ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func TestCreateGeneratesAUniqueSlug(t *testing.T) {
	ctx := newApp(t, nil)

	var got []string
	for i := 0; i < 3; i++ {
		got = append(got, stored(t, ctx, createPost(t, ctx, 0, "Same Title").ID).Slug)
	}
	if strings.Join(got, ",") != "same-title,same-title-2,same-title-3" {
		t.Errorf("slugs = %v", got)
	}
	if p := createPost(t, ctx, 0, "Hello, World!"); p.Slug != "hello-world" {
		t.Errorf("slug = %q", p.Slug)
	}
}

func TestCreateContinuesAfterTheHighestSuffix(t *testing.T) {
	ctx := newApp(t, nil)
	createPost(t, ctx, 0, "Gap")
	for _, s := range []string{"gap-2", "gap-7"} {
		p := Post{Title: "x", Slug: s}
		if err := model.Create(ctx, &p); err != nil {
			t.Fatal(err)
		}
	}
	if p := createPost(t, ctx, 0, "Gap"); p.Slug != "gap-8" {
		t.Errorf("slug = %q, want gap-8", p.Slug)
	}
}

func TestCreateTransliteratesTurkishTitles(t *testing.T) {
	ctx := newApp(t, map[string]string{"SLUG_LOCALE": "tr"})
	p := createPost(t, ctx, 0, "Çocuklar İçin Şeker, Öğüt ve Ğ")
	if p.Slug != "cocuklar-icin-seker-ogut-ve-g" {
		t.Errorf("slug = %q", p.Slug)
	}
	if got := stored(t, ctx, p.ID).Slug; got != p.Slug {
		t.Errorf("stored slug = %q", got)
	}
}

func TestSlugsAreUniquePerScope(t *testing.T) {
	ctx := newApp(t, nil)
	first := createPost(t, ctx, 1, "Welcome")
	other := createPost(t, ctx, 2, "Welcome")
	second := createPost(t, ctx, 1, "Welcome")
	if first.Slug != "welcome" || other.Slug != "welcome" || second.Slug != "welcome-2" {
		t.Errorf("slugs = %q %q %q", first.Slug, other.Slug, second.Slug)
	}
}

func TestSoftDeletedRowsAreIgnoredByDefault(t *testing.T) {
	ctx := newApp(t, nil)
	old := createPost(t, ctx, 0, "Old News")
	if _, err := model.Query[Post]().WhereEq("id", old.ID).Update(ctx, db.Values{"deleted_at": time.Now()}); err != nil {
		t.Fatal(err)
	}
	if p := createPost(t, ctx, 0, "Old News"); p.Slug != "old-news" {
		t.Errorf("slug = %q", p.Slug)
	}
}

func TestSoftDeletedRowsCountWhenIncluded(t *testing.T) {
	ctx := newApp(t, map[string]string{"SLUG_INCLUDE_TRASHED": "true"})
	old := createPost(t, ctx, 0, "Old News")
	if _, err := model.Query[Post]().WhereEq("id", old.ID).Update(ctx, db.Values{"deleted_at": time.Now()}); err != nil {
		t.Fatal(err)
	}
	if p := createPost(t, ctx, 0, "Old News"); p.Slug != "old-news-2" {
		t.Errorf("slug = %q", p.Slug)
	}
}

func TestACallerSuppliedSlugIsKept(t *testing.T) {
	ctx := newApp(t, nil)
	p := Post{Title: "Whatever", Slug: "my-own-slug"}
	if err := model.Create(ctx, &p); err != nil {
		t.Fatal(err)
	}
	if got := stored(t, ctx, p.ID).Slug; got != "my-own-slug" {
		t.Errorf("slug = %q", got)
	}
}

func TestEmptySourcesSetNoSlug(t *testing.T) {
	ctx := newApp(t, nil)
	p := createPost(t, ctx, 0, "???")
	if p.Slug != "" || stored(t, ctx, p.ID).Slug != "" {
		t.Errorf("slug = %q, want the database default", p.Slug)
	}
}

func TestUpdateKeepsTheSlug(t *testing.T) {
	ctx := newApp(t, nil)
	p := createPost(t, ctx, 0, "First Title")
	if err := model.Update(ctx, &p, db.Values{"title": "Second Title"}); err != nil {
		t.Fatal(err)
	}
	if got := stored(t, ctx, p.ID); got.Slug != "first-title" || got.Title != "Second Title" {
		t.Errorf("row = %+v", got)
	}
}

func TestAnEmptiedSlugIsRegeneratedOnUpdate(t *testing.T) {
	ctx := newApp(t, nil)
	p := createPost(t, ctx, 0, "First Title")
	if err := model.Update(ctx, &p, db.Values{"title": "Second Title", "slug": ""}); err != nil {
		t.Fatal(err)
	}
	if got := stored(t, ctx, p.ID).Slug; got != "second-title" {
		t.Errorf("slug = %q", got)
	}
	if p.Slug != "second-title" {
		t.Errorf("model slug = %q", p.Slug)
	}
}

func TestASlugSetInAnUpdateIsKept(t *testing.T) {
	ctx := newApp(t, nil)
	p := createPost(t, ctx, 0, "First Title")
	if err := model.Update(ctx, &p, db.Values{"slug": "another-one"}); err != nil {
		t.Fatal(err)
	}
	if got := stored(t, ctx, p.ID).Slug; got != "another-one" {
		t.Errorf("slug = %q", got)
	}
}

func TestSaveRegeneratesOnlyAnEmptiedSlug(t *testing.T) {
	ctx := newApp(t, nil)
	p := createPost(t, ctx, 0, "First Title")

	p.Title = "Second Title"
	if err := model.Save(ctx, &p); err != nil {
		t.Fatal(err)
	}
	if got := stored(t, ctx, p.ID).Slug; got != "first-title" {
		t.Errorf("Save changed the slug to %q", got)
	}

	p.Slug = ""
	if err := model.Save(ctx, &p); err != nil {
		t.Fatal(err)
	}
	if got := stored(t, ctx, p.ID).Slug; got != "second-title" {
		t.Errorf("slug = %q", got)
	}
}

func TestOnUpdateFollowsTheSourcesAndIgnoresTheRowItself(t *testing.T) {
	ctx := newApp(t, nil)
	sub := "Guncel"
	page := Page{Title: "Carsi Rehberi", Subtitle: &sub}
	other := Page{Title: "Yeni Sayfa"}
	for _, p := range []*Page{&page, &other} {
		if err := model.Create(ctx, p); err != nil {
			t.Fatal(err)
		}
	}
	if page.Slug != "carsi-rehberi-guncel" || other.Slug != "yeni-sayfa" {
		t.Fatalf("slugs = %q %q", page.Slug, other.Slug)
	}

	// An unrelated change leaves the slug alone.
	if err := model.Update(ctx, &page, db.Values{"updated_at": time.Now()}); err != nil {
		t.Fatal(err)
	}
	// An unchanged source value is not a change: the row never collides with itself.
	if err := model.Update(ctx, &page, db.Values{"title": "Carsi Rehberi"}); err != nil {
		t.Fatal(err)
	}
	if got, _ := model.Find[Page](ctx, page.ID); got.Slug != "carsi-rehberi-guncel" {
		t.Errorf("slug = %q", got.Slug)
	}

	// A changed source regenerates, mixing the new value with the old one.
	if err := model.Update(ctx, &page, db.Values{"subtitle": "Subat"}); err != nil {
		t.Fatal(err)
	}
	if got, _ := model.Find[Page](ctx, page.ID); got.Slug != "carsi-rehberi-subat" {
		t.Errorf("slug = %q", got.Slug)
	}

	// Regenerating into another row's slug takes a suffix.
	if err := model.Update(ctx, &page, db.Values{"title": "Yeni", "subtitle": "Sayfa"}); err != nil {
		t.Fatal(err)
	}
	if got, _ := model.Find[Page](ctx, page.ID); got.Slug != "yeni-sayfa-2" {
		t.Errorf("slug = %q", got.Slug)
	}
}

func TestModelSettingsCoverMaxLengthAndReservedWords(t *testing.T) {
	ctx := newApp(t, map[string]string{"SLUG_RESERVED": "create, edit"})
	long := Page{Title: "Cok uzun bir baslik burada yazilmis"}
	reserved := Page{Title: "New"}
	envReserved := Page{Title: "Edit"}
	for _, p := range []*Page{&long, &reserved, &envReserved} {
		if err := model.Create(ctx, p); err != nil {
			t.Fatal(err)
		}
	}
	if long.Slug != "cok-uzun-bir-baslik" {
		t.Errorf("long = %q", long.Slug)
	}
	if reserved.Slug != "new-2" {
		t.Errorf("reserved = %q", reserved.Slug)
	}
	if envReserved.Slug != "edit-2" {
		t.Errorf("env reserved = %q", envReserved.Slug)
	}
}

func TestAModelCanOptOutOfUniquenessAndNameItsColumn(t *testing.T) {
	ctx := newApp(t, nil)
	a, b := Tag{Name: "Go Lang"}, Tag{Name: "Go Lang"}
	for _, tag := range []*Tag{&a, &b} {
		if err := model.Create(ctx, tag); err != nil {
			t.Fatal(err)
		}
	}
	if a.Permalink != "go-lang" || b.Permalink != "go-lang" {
		t.Errorf("permalinks = %q %q", a.Permalink, b.Permalink)
	}
}

func TestConfigValuesDriveTheGeneratedSlugs(t *testing.T) {
	ctx := newApp(t, map[string]string{
		"SLUG_SEPARATOR":             "_",
		"SLUG_FIRST_SUFFIX":          "1",
		"SLUG_RESERVED":              "admin",
		"SLUG_LOWERCASE":             "false",
		"SLUG_MAX_LENGTH":            "20",
		"SLUG_MAX_LENGTH_KEEP_WORDS": "false",
	})
	first := createPost(t, ctx, 0, "Big News")
	second := createPost(t, ctx, 0, "Big News")
	reserved := createPost(t, ctx, 0, "Admin")
	long := createPost(t, ctx, 0, "A very long title indeed")
	if first.Slug != "Big_News" || second.Slug != "Big_News_1" || reserved.Slug != "Admin_1" {
		t.Errorf("slugs = %q %q %q", first.Slug, second.Slug, reserved.Slug)
	}
	if long.Slug != "A_very_long_title_in" {
		t.Errorf("long = %q", long.Slug)
	}
}

func TestUniqueCanBeSwitchedOffByEnvironment(t *testing.T) {
	ctx := newApp(t, map[string]string{"SLUG_UNIQUE": "false"})
	if a, b := createPost(t, ctx, 0, "Rust"), createPost(t, ctx, 0, "Rust"); a.Slug != "rust" || b.Slug != "rust" {
		t.Errorf("slugs = %q %q", a.Slug, b.Slug)
	}
}

func TestFindBySlugSkipsTrashedRows(t *testing.T) {
	ctx := newApp(t, nil)
	p := createPost(t, ctx, 0, "Findable")
	got, err := slug.FindBySlug[Post](ctx, "findable")
	if err != nil || got.ID != p.ID {
		t.Fatalf("FindBySlug = %+v, %v", got, err)
	}
	if _, err := slug.FindBySlug[Post](ctx, "missing"); !db.IsNotFound(err) {
		t.Errorf("missing slug error = %v", err)
	}
	if _, err := model.Query[Post]().WhereEq("id", p.ID).Update(ctx, db.Values{"deleted_at": time.Now()}); err != nil {
		t.Fatal(err)
	}
	if _, err := slug.FindBySlug[Post](ctx, "findable"); !db.IsNotFound(err) {
		t.Errorf("trashed slug error = %v", err)
	}
}

func TestFindBySlugUsesTheNamedColumn(t *testing.T) {
	ctx := newApp(t, nil)
	tag := Tag{Name: "Go"}
	if err := model.Create(ctx, &tag); err != nil {
		t.Fatal(err)
	}
	got, err := slug.FindBySlug[Tag](ctx, "go")
	if err != nil || got.ID != tag.ID {
		t.Fatalf("FindBySlug = %+v, %v", got, err)
	}
}

func TestGeneratePreviewsTheUniqueSlug(t *testing.T) {
	ctx := newApp(t, nil)
	post := createPost(t, ctx, 7, "Preview Me")

	taken, err := slug.Generate(ctx, &Post{TenantID: 7}, "Preview Me")
	if err != nil || taken != "preview-me-2" {
		t.Errorf("taken = %q, %v", taken, err)
	}
	otherScope, err := slug.Generate(ctx, &Post{TenantID: 8}, "Preview Me")
	if err != nil || otherScope != "preview-me" {
		t.Errorf("other scope = %q, %v", otherScope, err)
	}
	own, err := slug.Generate(ctx, &post, "Preview Me")
	if err != nil || own != "preview-me" {
		t.Errorf("own row = %q, %v", own, err)
	}
	if _, err := slug.Generate(ctx, &Post{}, "???"); !errors.Is(err, slug.ErrEmptySlug) {
		t.Errorf("empty error = %v", err)
	}
}

func TestAFailedLookupAbortsTheWrite(t *testing.T) {
	ctx := newApp(t, nil)
	cancelled, cancel := context.WithCancel(ctx)
	cancel()
	p := Post{Title: "Never Saved"}
	err := model.Create(cancelled, &p)
	if err == nil {
		t.Fatal("expected an error for a cancelled context")
	}
	if !errors.Is(err, slug.ErrLookup) && !errors.Is(err, context.Canceled) {
		t.Errorf("error = %v", err)
	}
}

func TestHooksWorkWithoutThePackageInstalled(t *testing.T) {
	opts := options(nil)
	opts.Packages = nil
	ctx := laraveltest.New(t, opts, laraveltest.RefreshDatabase).Context()
	a, b := createPost(t, ctx, 0, "No Package"), createPost(t, ctx, 0, "No Package")
	if a.Slug != "no-package" || b.Slug != "no-package-2" {
		t.Errorf("slugs = %q %q", a.Slug, b.Slug)
	}
}

func TestRegisterReadsTheEnvironment(t *testing.T) {
	ctx := newApp(t, map[string]string{
		"SLUG_SEPARATOR":             "_",
		"SLUG_MAX_LENGTH":            "40",
		"SLUG_MAX_LENGTH_KEEP_WORDS": "false",
		"SLUG_LOWERCASE":             "false",
		"SLUG_TRANSLITERATE":         "false",
		"SLUG_LOCALE":                "de-AT",
		"SLUG_RESERVED":              "create,edit",
		"SLUG_FIRST_SUFFIX":          "1",
		"SLUG_UNIQUE":                "false",
		"SLUG_ON_UPDATE":             "true",
		"SLUG_INCLUDE_TRASHED":       "true",
	})
	got := slug.From(ctx).Settings
	o := got.Options
	if o.Separator != "_" || o.MaxLength != 40 || !o.BreakWords || !o.KeepCase || !o.KeepUnicode ||
		o.Locale != slug.LocaleGerman || o.FirstSuffix != 1 ||
		len(o.Reserved) != 2 || o.Reserved[0] != "create" || o.Reserved[1] != "edit" {
		t.Errorf("options = %+v", o)
	}
	if got.Unique || !got.OnUpdate || !got.IncludeTrashed {
		t.Errorf("settings = %+v", got)
	}
}

func TestRegisterDefaultsAndConfigure(t *testing.T) {
	ctx := newApp(t, nil)
	if got, want := slug.From(ctx).Settings.Options, slug.DefaultSettings().Options; got.Separator != want.Separator ||
		got.FirstSuffix != 2 || got.BreakWords || got.KeepCase || got.KeepUnicode || got.MaxLength != 0 {
		t.Errorf("defaults = %+v", got)
	}
	if s := slug.From(ctx).Settings; !s.Unique || s.OnUpdate || s.IncludeTrashed {
		t.Errorf("default settings = %+v", s)
	}

	ctx = newApp(t, map[string]string{"SLUG_LOCALE": "de"}, func(c *slug.Config) {
		c.Locale = slug.LocaleTurkish
		c.MaxLength = 12
	})
	if o := slug.From(ctx).Settings.Options; o.Locale != slug.LocaleTurkish || o.MaxLength != 12 {
		t.Errorf("configured options = %+v", o)
	}
}

func TestRegisterRejectsBadConfiguration(t *testing.T) {
	tests := []struct {
		name string
		env  map[string]string
		conf func(*slug.Config)
	}{
		{"unknown locale", map[string]string{"SLUG_LOCALE": "xx"}, nil},
		{"not a number", map[string]string{"SLUG_MAX_LENGTH": "many"}, nil},
		{"not a bool", map[string]string{"SLUG_UNIQUE": "maybe"}, nil},
		{"negative length", map[string]string{"SLUG_MAX_LENGTH": "-5"}, nil},
		{"negative first suffix", map[string]string{"SLUG_FIRST_SUFFIX": "-1"}, nil},
		{"configure breaks it", nil, func(c *slug.Config) { c.Locale = "zz" }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var configure []func(*slug.Config)
			if tt.conf != nil {
				configure = append(configure, tt.conf)
			}
			opts := options(tt.env, configure...)
			if _, err := laravel.New(opts); err == nil || !strings.Contains(err.Error(), "slug") {
				t.Errorf("laravel.New error = %v", err)
			}
		})
	}
}

type slugForm struct {
	Slug string `json:"slug"`
}

func (f *slugForm) Rules() validation.Rules {
	return validation.For(f, rule.Field(&f.Slug, slug.Format{}))
}

func TestFormatRule(t *testing.T) {
	ctx := newApp(t, map[string]string{"SLUG_RESERVED": "admin"})
	tests := []struct {
		in   string
		ok   bool
		note string
	}{
		{"hello-world", true, ""},
		{"top-10", true, ""},
		{"", true, "empty is left to rule.Required"},
		{"Hello", false, "uppercase"},
		{"hello world", false, "space"},
		{"-hello", false, "leading separator"},
		{"hello--world", false, "double separator"},
		{"çok-güzel", false, "non ascii"},
		{"admin", false, "reserved"},
		{"ADMIN", false, "reserved or uppercase"},
	}
	for _, tt := range tests {
		form := slugForm{Slug: tt.in}
		failed, err := validation.Validate(ctx, &form)
		if err != nil {
			t.Fatalf("%q: %v", tt.in, err)
		}
		if ok := len(failed) == 0; ok != tt.ok {
			t.Errorf("%q (%s): valid = %v, failed = %v", tt.in, tt.note, ok, failed)
		}
	}
}

func TestFormatRuleFollowsTheConfiguredSeparator(t *testing.T) {
	ctx := newApp(t, map[string]string{"SLUG_SEPARATOR": "_"})
	for in, want := range map[string]bool{"a_b": true, "a-b": false} {
		failed, err := validation.Validate(ctx, &slugForm{Slug: in})
		if err != nil || (len(failed) == 0) != want {
			t.Errorf("%q: failed = %v, err = %v", in, failed, err)
		}
	}
}

func TestFormatRuleWithoutThePackage(t *testing.T) {
	opts := options(nil)
	opts.Packages = nil
	ctx := laraveltest.New(t, opts, laraveltest.RefreshDatabase).Context()
	if failed, err := validation.Validate(ctx, &slugForm{Slug: "ok-slug"}); err != nil || len(failed) != 0 {
		t.Errorf("failed = %v, err = %v", failed, err)
	}
	if failed, _ := validation.Validate(ctx, &slugForm{Slug: "Not OK"}); len(failed) == 0 {
		t.Error("expected a failure")
	}
}

func TestReexportedCoreHelpers(t *testing.T) {
	if got := slug.Slugify("Çok Güzel"); got != "cok-guzel" {
		t.Errorf("Slugify = %q", got)
	}
	if got := slug.Transliterate("Über", slug.LocaleGerman); got != "Ueber" {
		t.Errorf("Transliterate = %q", got)
	}
	if l, err := slug.ParseLocale("tr_TR"); err != nil || l != slug.LocaleTurkish {
		t.Errorf("ParseLocale = %q, %v", l, err)
	}
	if _, err := slug.ParseLocale("xx"); !errors.Is(err, slug.ErrUnknownLocale) {
		t.Errorf("ParseLocale error = %v", err)
	}
	s, err := slug.NewSlugifier(slug.Options{Locale: slug.LocaleTurkish})
	if err != nil || s.Slugify("İstanbul") != "istanbul" {
		t.Errorf("NewSlugifier = %v, %v", s, err)
	}
	if _, err := slug.NewSlugifier(slug.Options{MaxLength: -1}); !errors.Is(err, slug.ErrInvalidOptions) {
		t.Errorf("NewSlugifier error = %v", err)
	}
}
