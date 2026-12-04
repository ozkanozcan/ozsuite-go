package revisionable

import (
	"context"
	"errors"
	"strconv"
	"time"

	core "github.com/ozkanozcan/ozsuite-go/revisionable"
	"go.laravel.com/db"
	"go.laravel.com/model"
)

// Revision is one stored change: the column Key of one model changed from
// OldValue to NewValue. The revisions table is created by [Migration].
//
// RevisionableType is the model's morph name (model.MorphName, the struct name
// by default) and RevisionableID its integer key. Values are text as the
// database stored them: booleans are "1" and "0", times "2006-01-02 15:04:05"
// in UTC, JSON compact with sorted keys.
type Revision struct {
	ID               int64     `json:"id"`
	RevisionableType string    `json:"revisionable_type"`
	RevisionableID   int64     `json:"revisionable_id"`
	UserID           *int64    `json:"user_id"`
	Key              string    `json:"key"`
	OldValue         *string   `json:"old_value"`
	NewValue         *string   `json:"new_value"`
	CreatedAt        time.Time `json:"created_at"`
	UpdatedAt        time.Time `json:"updated_at"`
}

// OptionsProvider is optionally implemented by tracked models (on the value or
// the pointer, it is called on a zero value) to choose their options.
type OptionsProvider interface {
	// RevisionOptions returns the switches of the model.
	RevisionOptions() Options
}

// IdentifiableNamer is optionally implemented by models that foreign keys
// point at: the name shown instead of the id. The default is the key.
type IdentifiableNamer interface {
	// IdentifiableName returns an identifying name for the model.
	IdentifiableName() string
}

// Relations is optionally implemented by tracked models to say which foreign
// key columns the history shows as names. The PHP package finds the related
// model by calling the relation method; Go has no such reflection.
type Relations interface {
	// RevisionRelations returns the relations of the model.
	RevisionRelations() []Relation
}

// Accessor is optionally implemented by tracked models; it is the counterpart
// of an Eloquent accessor. It returns the text to show for a stored value of
// column, or nil to show the stored value.
type Accessor interface {
	// RevisionAccessor returns the display value of column, or nil.
	RevisionAccessor(column string, value *string) *string
}

// Relation says how the history shows a foreign key column.
type Relation struct {
	// Column is the foreign key column, such as "category_id".
	Column string
	// Find returns the name to show for a stored id, and false when the related
	// row is gone. An error falls back to showing the stored value.
	Find func(ctx context.Context, id string) (name string, found bool, err error)
}

// RelatedModel returns a [Relation] to model R, found by key and shown with
// its IdentifiableName method, or with name when that is not nil.
func RelatedModel[R any](column string, name func(*R) string) Relation {
	return Relation{Column: column, Find: func(ctx context.Context, id string) (string, bool, error) {
		var key any = id
		if n, err := strconv.ParseInt(id, 10, 64); err == nil {
			key = n
		}
		row, err := model.Find[R](ctx, key)
		var missing *db.NotFoundError
		if errors.As(err, &missing) {
			return "", false, nil
		}
		if err != nil {
			return "", false, err
		}
		if name != nil {
			return name(&row), true, nil
		}
		if namer, ok := any(&row).(IdentifiableNamer); ok {
			return namer.IdentifiableName(), true, nil
		}
		if namer, ok := any(row).(IdentifiableNamer); ok {
			return namer.IdentifiableName(), true, nil
		}
		return id, true, nil
	}}
}

// optionsOf returns the options of model type M, with defaults filled in.
func optionsOf[M any]() core.Options {
	var zero M
	if p, ok := any(&zero).(OptionsProvider); ok {
		return p.RevisionOptions().WithDefaults()
	}
	return core.Options{}.WithDefaults()
}

func isNotFound(err error) bool {
	var missing *db.NotFoundError
	return errors.As(err, &missing)
}
