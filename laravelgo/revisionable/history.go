package revisionable

import (
	"context"

	core "github.com/ozkanozcan/ozsuite-go/revisionable"
	"go.laravel.com/model"
)

// History returns the query for the revisions of one model (the PHP package's
// revisionHistory): history, err := revisionable.History(article).OrderBy("id").Get(ctx).
// It needs an integer key; use [HistoryFor] to get an error for other keys.
func History[M any](m M) *model.Builder[Revision] {
	id, _ := keyOf(m)
	return model.Query[Revision]().
		WhereEq("revisionable_type", model.MorphName[M]()).
		WhereEq("revisionable_id", id)
}

// HistoryFor is like [History] but reports a non-integer key as an error.
func HistoryFor[M any](m M) (*model.Builder[Revision], error) {
	if _, err := keyOf(m); err != nil {
		return nil, err
	}
	return History(m), nil
}

// ClassHistory returns the latest limit revisions made to any model of type M
// (the PHP package's classRevisionHistory), newest first by updated_at.
func ClassHistory[M any](limit int) *model.Builder[Revision] {
	return model.Query[Revision]().
		WhereEq("revisionable_type", model.MorphName[M]()).
		OrderByDesc("updated_at").
		Limit(limit)
}

// IsRelated reports whether the revision changed a foreign key column.
func (r Revision) IsRelated() bool { return core.IsRelatedKey(r.Key) }

// FieldName returns the name to show for the changed column of a revision of
// model M: its FormattedFieldNames entry, else the column without "_id".
func FieldName[M any](r Revision) string { return core.FieldName(r.Key, optionsOf[M]()) }

// OldValue returns the value before, ready to show: a foreign key shows the
// related row's name, a formatted column its formatter's output.
func OldValue[M any](ctx context.Context, r Revision) *string {
	return displayValue[M](ctx, r, r.OldValue)
}

// NewValue returns the value after, ready to show. See [OldValue].
func NewValue[M any](ctx context.Context, r Revision) *string {
	return displayValue[M](ctx, r, r.NewValue)
}

func displayValue[M any](ctx context.Context, r Revision, raw *string) *string {
	opts := optionsOf[M]()
	var accessor *string
	var zero M
	if a, ok := any(&zero).(Accessor); ok {
		accessor = a.RevisionAccessor(r.Key, raw)
	}
	return core.DisplayValue(r.Key, raw, opts, relatedValue[M](ctx, r, raw), accessor)
}

func relatedValue[M any](ctx context.Context, r Revision, raw *string) core.Related {
	if !r.IsRelated() {
		return core.Related{}
	}
	var zero M
	provider, ok := any(&zero).(Relations)
	if !ok {
		return core.Related{}
	}
	for _, relation := range provider.RevisionRelations() {
		if relation.Column != r.Key {
			continue
		}
		if raw == nil || *raw == "" {
			return core.Related{Kind: core.Empty}
		}
		name, found, err := relation.Find(ctx, *raw)
		switch {
		case err != nil:
			return core.Related{}
		case !found:
			return core.Related{Kind: core.Missing}
		}
		return core.Related{Kind: core.Named, Name: name}
	}
	return core.Related{}
}

// UserResponsible loads the user who made the change (the PHP package's
// userResponsible) as model U. It returns nil when the change had no user or
// the user is gone.
func UserResponsible[U any](ctx context.Context, r Revision) (*U, error) {
	if r.UserID == nil {
		return nil, nil
	}
	return findOrNil[U](ctx, *r.UserID)
}

// HistoryOf loads the model a revision belongs to (the PHP package's
// historyOf). It returns nil when the revision belongs to another model type
// or the row is gone.
func HistoryOf[M any](ctx context.Context, r Revision) (*M, error) {
	if r.RevisionableType != model.MorphName[M]() {
		return nil, nil
	}
	return findOrNil[M](ctx, r.RevisionableID)
}

func findOrNil[T any](ctx context.Context, id int64) (*T, error) {
	row, err := model.Find[T](ctx, id)
	if err != nil {
		if isNotFound(err) {
			return nil, nil
		}
		return nil, err
	}
	return &row, nil
}
