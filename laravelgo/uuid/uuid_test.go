package uuid_test

import (
	"context"
	"errors"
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

	core "github.com/ozkanozcan/ozsuite-go/uuid"

	"github.com/ozkanozcan/ozsuite-go/laravelgo/uuid"
)

// Account has a string key that this package fills (HasUuids): version 7 by
// default.
type Account struct {
	ID        string    `json:"id"`
	Name      string    `json:"name"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

func (a *Account) UuidFields() []uuid.Field           { return []uuid.Field{uuid.Text(&a.ID)} }
func (a *Account) Creating(ctx context.Context) error { return uuid.Creating(ctx, a) }

// Document has a binary key (HasBinaryUuids), a random public id stored as
// text and a SQL Server style reference.
type Document struct {
	ID        uuid.BinaryUuid    `json:"id"`
	PublicID  uuid.Uuid          `json:"public_id"`
	Ref       uuid.SqlServerGuid `json:"ref"`
	Title     string             `json:"title"`
	CreatedAt time.Time          `json:"created_at"`
	UpdatedAt time.Time          `json:"updated_at"`
}

func (d *Document) UuidFields() []uuid.Field {
	return []uuid.Field{
		uuid.Binary(&d.ID),
		uuid.Value(&d.PublicID).WithVersion(4),
		uuid.SqlServer(&d.Ref).WithVersion(6),
	}
}
func (d *Document) Creating(ctx context.Context) error { return uuid.Creating(ctx, d) }

// Order has an integer key and two UUID columns: a version 4 token and a
// name based reference.
type Order struct {
	ID        int64     `json:"id"`
	Token     string    `json:"token"`
	Ref       []byte    `json:"-"`
	Name      string    `json:"name"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

func (o *Order) UuidFields() []uuid.Field {
	return []uuid.Field{
		uuid.Text(&o.Token).WithVersion(4),
		uuid.Bytes(&o.Ref).WithGenerator(func(context.Context) (uuid.Uuid, error) {
			return core.V5(uuid.NSDNS, o.Name)
		}),
	}
}
func (o *Order) Creating(ctx context.Context) error { return uuid.Creating(ctx, o) }

var migrations = []db.Migration{
	{Name: "2026_01_01_000000_create_uuid_tables", Run: func(ctx context.Context) error {
		if err := schema.Create(ctx, "accounts", func(t *db.Blueprint) {
			t.String("id").Primary()
			t.String("name")
			t.Timestamps()
		}); err != nil {
			return err
		}
		if err := schema.Create(ctx, "documents", func(t *db.Blueprint) {
			uuid.BinaryPrimary(t, "id")
			t.String("public_id").Unique()
			uuid.BinaryColumn(t, "ref")
			t.String("title")
			t.Timestamps()
		}); err != nil {
			return err
		}
		return schema.Create(ctx, "orders", func(t *db.Blueprint) {
			t.ID()
			t.String("token")
			t.Binary("ref")
			t.String("name")
			t.Timestamps()
		})
	}},
}

func options(env map[string]string, configure ...func(*uuid.Config)) laravel.Options {
	vars := map[string]string{"DATABASE_URL": "sqlite::memory:"}
	for k, v := range env {
		vars[k] = v
	}
	return laravel.Options{
		Drivers:    []db.Driver{sqlite.Driver},
		Packages:   []laravel.Package{uuid.New(configure...)},
		Migrations: migrations,
		Env:        config.NewEnv(vars),
	}
}

func newApp(t *testing.T, env map[string]string, configure ...func(*uuid.Config)) context.Context {
	t.Helper()
	return laraveltest.New(t, options(env, configure...), laraveltest.RefreshDatabase, laraveltest.Env(env)).Context()
}

func TestStringKeyIsFilledWithVersion7(t *testing.T) {
	ctx := newApp(t, nil)

	a := Account{Name: "first"}
	if err := model.Create(ctx, &a); err != nil {
		t.Fatal(err)
	}
	id, err := uuid.Parse(a.ID)
	if err != nil || id.Version() != 7 {
		t.Fatalf("id = %q (%v)", a.ID, err)
	}

	found, err := model.Find[Account](ctx, a.ID)
	if err != nil || found.Name != "first" {
		t.Fatalf("find: %+v %v", found, err)
	}
	if !uuid.UsesOrderedUuids(&found) {
		t.Error("UsesOrderedUuids")
	}
	if ts, ok := uuid.UuidTimestamp(&found); !ok || time.Since(time.Unix(int64(ts), 0)) > time.Minute {
		t.Errorf("timestamp %v %v", ts, ok)
	}
	if v, ok := uuid.UuidVersion(&found); !ok || v != 7 {
		t.Errorf("version %d %v", v, ok)
	}
}

func TestKeysCreatedInOrderSortInOrder(t *testing.T) {
	ctx := newApp(t, nil)
	prev := ""
	for range 50 {
		a := Account{Name: "x"}
		if err := model.Create(ctx, &a); err != nil {
			t.Fatal(err)
		}
		if a.ID <= prev {
			t.Fatalf("%s is not after %s", a.ID, prev)
		}
		prev = a.ID
	}
}

func TestAnExistingValueIsKept(t *testing.T) {
	ctx := newApp(t, nil)
	const fixed = "6ba7b810-9dad-11d1-80b4-00c04fd430c8"

	a := Account{ID: fixed, Name: "kept"}
	if err := model.Create(ctx, &a); err != nil || a.ID != fixed {
		t.Fatalf("%s %v", a.ID, err)
	}
}

func TestConfiguredVersionAndNode(t *testing.T) {
	ctx := newApp(t, map[string]string{"UUID_VERSION": "1", "UUID_NODE": "00:1a:2b:3c:4d:5e"})
	a := Account{Name: "v1"}
	if err := model.Create(ctx, &a); err != nil {
		t.Fatal(err)
	}
	id := core.MustParse(a.ID)
	node, _ := id.Node()
	if id.Version() != 1 || node != "001a2b3c4d5e" {
		t.Errorf("%s version %d node %s", a.ID, id.Version(), node)
	}
	if uuid.UsesOrderedUuids(&a) {
		t.Error("a version 1 key is not ordered")
	}

	ctx = newApp(t, nil, func(c *uuid.Config) { c.Version = 6 })
	b := Account{Name: "v6"}
	if err := model.Create(ctx, &b); err != nil || core.MustParse(b.ID).Version() != 6 {
		t.Fatalf("%s %v", b.ID, err)
	}
}

func TestBinaryKeyAndColumns(t *testing.T) {
	ctx := newApp(t, nil)

	d := Document{Title: "report"}
	if err := model.Create(ctx, &d); err != nil {
		t.Fatal(err)
	}
	if d.ID.Version() != 7 || d.PublicID.Version() != 4 || d.Ref.Version() != 6 {
		t.Fatalf("versions %d %d %d", d.ID.Version(), d.PublicID.Version(), d.Ref.Version())
	}

	// The key is stored as 16 bytes: a raw query sees them.
	var raw []byte
	if err := db.From(ctx).QueryRowContext(ctx, "SELECT id FROM documents").Scan(&raw); err != nil {
		t.Fatal(err)
	}
	if string(raw) != string(d.ID.Bytes()) {
		t.Errorf("stored %x, want %x", raw, d.ID.Bytes())
	}
	var rawRef []byte
	if err := db.From(ctx).QueryRowContext(ctx, "SELECT ref FROM documents").Scan(&rawRef); err != nil {
		t.Fatal(err)
	}
	if string(rawRef) != string(d.Ref.ToSqlServerBinary()) {
		t.Errorf("ref stored %x, want %x", rawRef, d.Ref.ToSqlServerBinary())
	}

	got, err := model.Find[Document](ctx, d.ID)
	if err != nil || got.ID != d.ID || got.PublicID != d.PublicID || got.Ref != d.Ref {
		t.Fatalf("find: %+v %v", got, err)
	}
	if uuid.UuidAsString(&got) != d.ID.String() {
		t.Errorf("UuidAsString = %q", uuid.UuidAsString(&got))
	}
}

type request struct {
	context.Context
	params map[string]string
}

func (r request) PathValue(name string) string { return r.params[name] }

func TestRouteParameterBindsABinaryKey(t *testing.T) {
	ctx := newApp(t, nil)
	d := Document{Title: "bound"}
	if err := model.Create(ctx, &d); err != nil {
		t.Fatal(err)
	}

	got, err := model.FromRoute[Document](request{ctx, map[string]string{"document": d.ID.String()}}, "document")
	if err != nil || got.Title != "bound" {
		t.Fatalf("%+v %v", got, err)
	}
	_, err = model.FromRoute[Document](request{ctx, map[string]string{"document": "not-a-uuid"}}, "document")
	if !db.IsNotFound(err) {
		t.Errorf("a bad parameter must be a 404, got %v", err)
	}
	other := core.V4().String()
	_, err = model.FromRoute[Document](request{ctx, map[string]string{"document": other}}, "document")
	if !db.IsNotFound(err) {
		t.Errorf("a missing row must be a 404, got %v", err)
	}
}

func TestVersionAndGeneratorChoices(t *testing.T) {
	ctx := newApp(t, nil)

	o := Order{Name: "example.com"}
	if err := model.Create(ctx, &o); err != nil {
		t.Fatal(err)
	}
	if core.MustParse(o.Token).Version() != 4 {
		t.Errorf("token %s", o.Token)
	}
	want, _ := core.V5(uuid.NSDNS, "example.com")
	if string(o.Ref) != string(want.Bytes()) {
		t.Errorf("name based ref %x, want %x", o.Ref, want.Bytes())
	}
	if s := uuid.UuidAsString(&o); s != o.Token {
		t.Errorf("UuidAsString %q", s)
	}
	if err := uuid.SetUuidFromString(&o, "{bad}"); !errors.Is(err, uuid.ErrInvalidUuid) {
		t.Errorf("SetUuidFromString: %v", err)
	}
	if err := uuid.SetUuidFromString(&o, uuid.NIL); err != nil || o.Token != uuid.NIL {
		t.Errorf("SetUuidFromString: %v %q", err, o.Token)
	}
}

func TestFieldKinds(t *testing.T) {
	id := core.V4()

	var text string
	var value uuid.Uuid
	var bin uuid.BinaryUuid
	var guid uuid.SqlServerGuid
	var raw []byte
	var arr [16]byte
	fields := map[string]uuid.Field{
		"text": uuid.Text(&text), "value": uuid.Value(&value), "binary": uuid.Binary(&bin),
		"sqlserver": uuid.SqlServer(&guid), "bytes": uuid.Bytes(&raw), "array": uuid.Array(&arr),
	}
	for name, f := range fields {
		if !f.IsEmpty() || f.String() != "" {
			t.Errorf("%s: not empty at first", name)
		}
		f.Set(id)
		if f.IsEmpty() {
			t.Errorf("%s: empty after Set", name)
		}
		if got, ok := f.UUID(); !ok || got != id {
			t.Errorf("%s: got %s %v, want %s", name, got, ok, id)
		}
		if f.String() != id.String() {
			t.Errorf("%s: String = %q", name, f.String())
		}
	}
	if guid.Uuid != id || string(raw) != string(id.Bytes()) || arr != [16]byte(id.Bytes()) {
		t.Error("stored forms")
	}
	if err := fields["text"].SetString("nope"); err == nil || text != id.String() {
		t.Error("an invalid string must leave the field unchanged")
	}
}

func TestCreatingWithoutFields(t *testing.T) {
	if err := uuid.SetUuidFromString(&none{}, uuid.NIL); err == nil {
		t.Error("expected an error")
	}
	if _, ok := uuid.UuidVersion(&none{}); ok || uuid.UsesOrderedUuids(&none{}) || uuid.UuidAsString(&none{}) != "" {
		t.Error("a model without fields has no UUID")
	}
	if _, ok := uuid.UuidTimestamp(&none{}); ok {
		t.Error("no timestamp")
	}
	if err := uuid.Creating(context.Background(), &none{}); err != nil {
		t.Error(err)
	}
}

type none struct{}

func (*none) UuidFields() []uuid.Field { return nil }

func TestHooksWorkWithoutThePackage(t *testing.T) {
	opts := options(nil)
	opts.Packages = nil
	ctx := laraveltest.New(t, opts, laraveltest.RefreshDatabase).Context()

	a := Account{Name: "plain"}
	if err := model.Create(ctx, &a); err != nil || core.MustParse(a.ID).Version() != 7 {
		t.Fatalf("%q %v", a.ID, err)
	}
}

func TestServiceAndRegisterErrors(t *testing.T) {
	ctx := newApp(t, map[string]string{"UUID_VERSION": "4"})
	svc := uuid.From(ctx)
	if svc.Config.Version != 4 {
		t.Fatalf("config = %+v", svc.Config)
	}
	if id, err := svc.New(0); err != nil || id.Version() != 4 {
		t.Errorf("New(0): %s %v", id, err)
	}
	if id, err := svc.New(5, uuid.WithName("x"), uuid.WithNamespace(uuid.NSURL)); err != nil || id.Version() != 5 {
		t.Errorf("New(5): %s %v", id, err)
	}

	for name, env := range map[string]map[string]string{
		"version 3":   {"UUID_VERSION": "3"},
		"version abc": {"UUID_VERSION": "abc"},
		"bad node":    {"UUID_NODE": "xyz"},
	} {
		vars := map[string]string{"DATABASE_URL": "sqlite::memory:"}
		for k, v := range env {
			vars[k] = v
		}
		_, err := laravel.New(laravel.Options{Packages: []laravel.Package{uuid.New()}, Env: config.NewEnv(vars)})
		if err == nil {
			t.Errorf("%s: the application must refuse to start", name)
		}
	}
}

type idForm struct {
	ID     string `json:"id"`
	Random string `json:"random"`
	Real   string `json:"real"`
}

func (f *idForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.ID, uuid.Valid{}),
		rule.Field(&f.Random, uuid.Valid{Versions: []int{4}}),
		rule.Field(&f.Real, uuid.Valid{NotNil: true}),
	)
}

func TestValidRule(t *testing.T) {
	ctx := newApp(t, nil)
	v4, v7 := core.V4().String(), core.V7().String()

	tests := []struct {
		name string
		form idForm
		bad  []string
	}{
		{"all good", idForm{ID: v7, Random: v4, Real: v7}, nil},
		{"empty is left to rule.Required", idForm{}, nil},
		{"uppercase", idForm{ID: "550E8400-E29B-41D4-A716-446655440000"}, nil},
		{"nil is a valid format", idForm{ID: uuid.NIL}, nil},
		{"not a uuid", idForm{ID: "nope"}, []string{"id"}},
		{"no hyphens", idForm{ID: "550e8400e29b41d4a716446655440000"}, []string{"id"}},
		{"braces", idForm{ID: "{550e8400-e29b-41d4-a716-446655440000}"}, []string{"id"}},
		{"wrong version", idForm{Random: v7}, []string{"random"}},
		{"nil rejected", idForm{Real: uuid.NIL}, []string{"real"}},
		{"several", idForm{ID: "x", Random: v7, Real: uuid.NIL}, []string{"id", "random", "real"}},
	}
	for _, tt := range tests {
		failed, err := validation.Validate(ctx, &tt.form)
		if err != nil {
			t.Fatalf("%s: %v", tt.name, err)
		}
		if len(failed) != len(tt.bad) {
			t.Errorf("%s: failed = %v, want fields %v", tt.name, failed, tt.bad)
		}
	}
}

func TestReexportedCoreHelpers(t *testing.T) {
	id, err := uuid.Generate(5, uuid.WithName("python.org"), uuid.WithNamespace(uuid.NSDNS))
	if err != nil || id.String() != "886313e1-3b8a-5372-9b90-0c9aee199e5d" {
		t.Errorf("Generate = %s %v", id, err)
	}
	if _, err := uuid.Generate(2); !errors.Is(err, uuid.ErrUnsupportedVersion) {
		t.Errorf("v2: %v", err)
	}
	if !uuid.Validate(id.String()) {
		t.Error("Validate")
	}
	if u, err := uuid.Import("urn:uuid:" + id.String()); err != nil || u != id {
		t.Errorf("Import = %s %v", u, err)
	}
	if _, err := uuid.Parse("x"); !errors.Is(err, uuid.ErrInvalidUuid) {
		t.Errorf("Parse: %v", err)
	}
}

func TestBlueprintHelpers(t *testing.T) {
	ctx := newApp(t, nil)
	err := schema.Create(ctx, "folders", func(t *db.Blueprint) {
		uuid.BinaryPrimary(t, "")
		uuid.BinaryColumn(t, "owner_id").Nullable().Index()
		uuid.BinaryForeign(t, "parent_id", "folders", "id").NullOnDelete()
	})
	if err != nil {
		t.Fatal(err)
	}
}
