package slug

import (
	"context"
	"fmt"
	"reflect"
	"strconv"
	"strings"

	core "github.com/ozkanozcan/ozsuite-go/slug"
	"go.laravel.com/db"
	"go.laravel.com/model"
)

// Sluggable is implemented, on the pointer receiver, by models that have a
// slug column.
type Sluggable interface {
	// SlugField returns a pointer to the struct field that holds the slug.
	SlugField() *string
	// SlugSources lists the values the slug is built from, in order. Several
	// sources are joined with a space.
	SlugSources() []Source
}

// ColumnNamer is optionally implemented by models whose slug column is not
// "slug".
type ColumnNamer interface {
	// SlugColumn returns the database column of the slug.
	SlugColumn() string
}

// Scoper is optionally implemented by models whose slugs are unique within a
// group of rows, such as a tenant, instead of the whole table.
type Scoper interface {
	// SlugScope returns the columns that bound the uniqueness check.
	SlugScope() []Scope
}

// SoftDeleter is optionally implemented by models with a soft-delete column.
// Rows whose column is not NULL are ignored for uniqueness unless
// Settings.IncludeTrashed is on, and [FindBySlug] skips them.
type SoftDeleter interface {
	// SlugTrashedColumn returns the nullable timestamp column, for example
	// "deleted_at".
	SlugTrashedColumn() string
}

// Configurer is optionally implemented by models with their own settings. It
// receives the application defaults and returns the settings to use:
//
//	func (p *Post) SlugSettings(s slug.Settings) slug.Settings {
//		s.Options.MaxLength = 80
//		return s
//	}
type Configurer interface {
	// SlugSettings returns the settings of the model, starting from the
	// application defaults.
	SlugSettings(defaults Settings) Settings
}

// Source is one value a slug is built from.
type Source struct {
	// Column is the database column the value comes from. On update, the
	// value in the pending changes takes the place of Value, and a changed
	// column triggers regeneration when Settings.OnUpdate is on. Empty for a
	// computed value.
	Column string
	// Value is the current value: a string, *string, fmt.Stringer, number or
	// bool. nil and empty values contribute nothing.
	Value any
}

// Column returns a Source read from a database column. Pass the current
// field value.
func Column(name string, value any) Source { return Source{Column: name, Value: value} }

// Text returns a Source that is not a column, for a computed value. It never
// counts as changed on update.
func Text(value any) Source { return Source{Value: value} }

// Scope bounds uniqueness to rows whose column equals Value. A nil Value
// matches rows where the column is NULL. On update the value in the pending
// changes takes the place of Value.
type Scope struct {
	// Column is the database column.
	Column string
	// Value is the current value of the column.
	Value any
}

// textOf converts a source value to text.
func textOf(v any) string {
	switch x := v.(type) {
	case nil:
		return ""
	case string:
		return x
	case *string:
		if x == nil {
			return ""
		}
		return *x
	case fmt.Stringer:
		if rv := reflect.ValueOf(x); rv.Kind() == reflect.Pointer && rv.IsNil() {
			return ""
		}
		return x.String()
	case bool:
		return strconv.FormatBool(x)
	}
	rv := reflect.ValueOf(v)
	if rv.Kind() == reflect.Pointer {
		if rv.IsNil() {
			return ""
		}
		return textOf(rv.Elem().Interface())
	}
	return strings.TrimSpace(fmt.Sprint(v))
}

func columnOf(m any) string {
	if c, ok := m.(ColumnNamer); ok {
		return c.SlugColumn()
	}
	return "slug"
}

func settingsOf(ctx context.Context, m any) Settings {
	settings := settingsFrom(ctx)
	if c, ok := m.(Configurer); ok {
		settings = c.SlugSettings(settings)
	}
	return settings
}

// keyOf returns the primary key column and value of m, and false when the
// key is the zero value (a row that is not saved yet).
func keyOf[M any](m *M) (column string, value any, ok bool) {
	field, err := model.KeyField(reflect.TypeFor[M]())
	if err != nil {
		return "", nil, false
	}
	rv := reflect.ValueOf(m).Elem().FieldByIndex(field.Index)
	if rv.IsZero() {
		return "", nil, false
	}
	column = strings.ToLower(field.Name)
	if name, _, _ := strings.Cut(field.Tag.Get("db"), ","); name != "" && name != "-" {
		column = name
	}
	return column, rv.Interface(), true
}

// lookup describes the rows a slug must be unique among.
type lookup[M any] struct {
	column  string
	scopes  []Scope
	trashed string // column to require NULL, "" for none
	exclude *M     // row whose own slug does not count, nil for none
}

// similar implements core.SimilarFunc with one query.
func (l lookup[M]) similar(ctx context.Context, base, separator string) ([]string, error) {
	q := model.Query[M]().WhereGroup(func(b *model.Builder[M]) *model.Builder[M] {
		return b.WhereEq(l.column, base).OrWhereLike(l.column, base+separator+"%", true)
	})
	for _, s := range l.scopes {
		if s.Value == nil {
			q = q.WhereNull(s.Column)
		} else {
			q = q.WhereEq(s.Column, s.Value)
		}
	}
	if l.trashed != "" {
		q = q.WhereNull(l.trashed)
	}
	if l.exclude != nil {
		if col, val, ok := keyOf(l.exclude); ok {
			q = q.WhereNe(col, val)
		}
	}
	return q.Pluck[string](ctx, l.column)
}

// resolve builds the final slug from base. It returns "" when base is empty.
func resolve[M any](ctx context.Context, base string, l lookup[M], st Settings) (string, error) {
	if base == "" {
		return "", nil
	}
	s, err := core.New(st.Options)
	if err != nil {
		return "", fmt.Errorf("slug: %w", err)
	}
	if !st.Unique {
		return base, nil
	}
	return s.MakeUniqueSimilar(ctx, base, l.similar)
}

func newLookup[M any](m any, scopes []Scope, st Settings, exclude *M) lookup[M] {
	l := lookup[M]{column: columnOf(m), scopes: scopes, exclude: exclude}
	if sd, ok := m.(SoftDeleter); ok && !st.IncludeTrashed {
		l.trashed = sd.SlugTrashedColumn()
	}
	return l
}

func scopesOf(m any, override db.Values) []Scope {
	sc, ok := m.(Scoper)
	if !ok {
		return nil
	}
	scopes := append([]Scope(nil), sc.SlugScope()...)
	for i, s := range scopes {
		if v, ok := override[s.Column]; ok {
			scopes[i].Value = v
		}
	}
	return scopes
}

// Creating fills the slug of a model that is about to be inserted. Call it
// from the model's Creating hook:
//
//	func (p *Post) Creating(ctx context.Context) error { return slug.Creating(ctx, p) }
//
// A slug that is already set is kept as it is. When the sources produce
// nothing (an empty title, punctuation only) no slug is set, so keep a
// database default on the column. Uniqueness is checked with one query that
// runs inside the insert transaction.
func Creating[M any, PT interface {
	*M
	Sluggable
}](ctx context.Context, m PT) error {
	field := m.SlugField()
	if *field != "" {
		return nil
	}

	st := settingsOf(ctx, m)
	s, err := core.New(st.Options)
	if err != nil {
		return fmt.Errorf("slug: %w", err)
	}
	texts := make([]string, 0, len(m.SlugSources()))
	for _, src := range m.SlugSources() {
		texts = append(texts, textOf(src.Value))
	}
	base := s.SlugifyParts(texts...)

	slug, err := resolve(ctx, base, newLookup[M](m, scopesOf(m, nil), st, nil), st)
	if err != nil {
		return err
	}
	if slug != "" {
		*field = slug
	}
	return nil
}

// Updating keeps the slug of a model that is about to be updated. Call it
// from the model's Updating hook:
//
//	func (p *Post) Updating(ctx context.Context, v db.Values) error { return slug.Updating(ctx, p, v) }
//
// By default an update never changes a non-empty slug. To regenerate one,
// update it to an empty string together with the other changes:
// model.Update(ctx, &post, db.Values{"title": "New", "slug": ""}). With
// Settings.OnUpdate the slug follows its source columns when one of them
// changes. The row itself is ignored when checking uniqueness, so an unchanged
// title never turns "post" into "post-2". A non-empty slug set explicitly in
// the changes is kept.
//
// OnUpdate works with model.Update, where the receiver still holds the old
// values. With model.Save the receiver already holds the new ones, so a
// change cannot be detected: regenerate by setting the slug field to "" before
// saving.
func Updating[M any, PT interface {
	*M
	Sluggable
}](ctx context.Context, m PT, values db.Values) error {
	column := columnOf(m)
	field := m.SlugField()

	current := *field
	pending, has := values[column]
	if has {
		current = textOf(pending)
	}
	if has && current != "" {
		return nil
	}

	st := settingsOf(ctx, m)
	sources := m.SlugSources()
	follows := false
	if st.OnUpdate {
		for _, src := range sources {
			if v, ok := values[src.Column]; ok && src.Column != "" && textOf(v) != textOf(src.Value) {
				follows = true
			}
		}
	}
	if current != "" && !follows {
		return nil
	}

	s, err := core.New(st.Options)
	if err != nil {
		return fmt.Errorf("slug: %w", err)
	}
	texts := make([]string, 0, len(sources))
	for _, src := range sources {
		value := src.Value
		if v, ok := values[src.Column]; ok && src.Column != "" {
			value = v
		}
		texts = append(texts, textOf(value))
	}
	base := s.SlugifyParts(texts...)

	slug, err := resolve(ctx, base, newLookup(m, scopesOf(m, values), st, (*M)(m)), st)
	if err != nil {
		return err
	}
	if slug != "" {
		values[column] = slug
		*field = slug
	}
	return nil
}

// Generate returns the slug text would get for the row m, for previews and
// for writes that run no hooks (model.Upsert, model.InsertMany, query
// updates). It uses m's settings, scope and soft-delete column, and ignores
// m's own row when m has a primary key, so a saved row keeps its slug. For a
// row that is not saved yet pass a model with only the scope fields set. It
// returns ErrEmptySlug when text has nothing to build a slug from.
func Generate[M any, PT interface {
	*M
	Sluggable
}](ctx context.Context, m PT, text string) (string, error) {
	st := settingsOf(ctx, m)
	s, err := core.New(st.Options)
	if err != nil {
		return "", fmt.Errorf("slug: %w", err)
	}
	base := s.Slugify(text)
	if base == "" {
		return "", ErrEmptySlug
	}
	return resolve(ctx, base, newLookup(m, scopesOf(m, nil), st, (*M)(m)), st)
}

// FindBySlug returns the row with the given slug, skipping soft-deleted rows
// when the model implements [SoftDeleter]. A missing row returns
// *db.NotFoundError, which the framework answers with 404; check it with
// db.IsNotFound.
func FindBySlug[M any, PT interface {
	*M
	Sluggable
}](ctx context.Context, slug string) (M, error) {
	probe := PT(new(M))
	q := model.Query[M]().WhereEq(columnOf(probe), slug)
	if sd, ok := any(probe).(SoftDeleter); ok {
		q = q.WhereNull(sd.SlugTrashedColumn())
	}
	return q.First(ctx)
}
