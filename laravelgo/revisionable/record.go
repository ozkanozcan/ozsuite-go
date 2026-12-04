package revisionable

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"reflect"
	"strconv"
	"time"

	core "github.com/ozkanozcan/ozsuite-go/revisionable"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/event"
	"go.laravel.com/model"
)

// RevisionsSaved is dispatched after the revisions of an update were stored
// (the PHP package's revisionable.saved).
type RevisionsSaved[M any] struct {
	Model     M
	Revisions []NewRevision
}

// RevisionCreated is dispatched after the creation of a model was stored
// (revisionable.created).
type RevisionCreated[M any] struct {
	Model    M
	Revision NewRevision
}

// RevisionDeleted is dispatched after the deletion of a model was stored
// (revisionable.deleted).
type RevisionDeleted[M any] struct {
	Model    M
	Revision NewRevision
}

const timeLayout = "2006-01-02 15:04:05"

// textOf converts a column value to the text the PHP package stores.
func textOf(v any) *string {
	if v == nil {
		return nil
	}
	rv := reflect.ValueOf(v)
	for rv.Kind() == reflect.Pointer || rv.Kind() == reflect.Interface {
		if rv.IsNil() {
			return nil
		}
		rv = rv.Elem()
		v = rv.Interface()
	}
	var out string
	switch x := v.(type) {
	case string:
		out = x
	case bool:
		out = "0"
		if x {
			out = "1"
		}
	case time.Time:
		out = x.UTC().Format(timeLayout)
	case []byte:
		out = string(x)
	case json.RawMessage:
		out = core.NormalizeJSON(string(x))
	case fmt.Stringer:
		out = x.String()
	default:
		switch rv.Kind() {
		case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
			out = strconv.FormatInt(rv.Int(), 10)
		case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
			out = strconv.FormatUint(rv.Uint(), 10)
		case reflect.Float32, reflect.Float64:
			out = strconv.FormatFloat(rv.Float(), 'f', -1, 64)
		case reflect.Map, reflect.Slice, reflect.Struct, reflect.Array:
			encoded, err := json.Marshal(v)
			if err != nil {
				out = fmt.Sprint(v)
			} else {
				out = core.NormalizeJSON(string(bytes.TrimSpace(encoded)))
			}
		default:
			out = fmt.Sprint(v)
		}
	}
	return &out
}

// keyOf returns the integer key of a model value.
func keyOf[M any](m M) (int64, error) {
	t := reflect.TypeFor[M]()
	field, err := model.KeyField(t)
	if err != nil {
		return 0, err
	}
	rv := reflect.ValueOf(m).FieldByIndex(field.Index)
	switch rv.Kind() {
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		return rv.Int(), nil
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		return int64(rv.Uint()), nil
	}
	return 0, fmt.Errorf("revisionable: revisions keep integer keys only, but %s has a %s key", t, rv.Kind())
}

// columnValue reads the value of a database column of m.
func columnValue[M any](m M, column string) (any, bool) {
	rv := reflect.ValueOf(m)
	for _, f := range db.Fields(reflect.TypeFor[M]()) {
		if f.Column == column {
			return rv.FieldByIndex(f.Index).Interface(), true
		}
	}
	return nil, false
}

var reserved = map[string]bool{
	"id": true, "revisionable_type": true, "revisionable_id": true, "user_id": true, "key": true,
	"old_value": true, "new_value": true, "created_at": true, "updated_at": true,
}

// additionalFields returns the configured additional fields the model has,
// read from m (or from the old value when the update changed the column, like
// the PHP package reads the original attributes).
func additionalFields[M any](cfg Config, m M, changes []model.Change) map[string]*string {
	found := map[string]*string{}
	for _, name := range cfg.AdditionalFields {
		if reserved[name] {
			continue
		}
		value, ok := columnValue(m, name)
		if !ok {
			continue
		}
		for _, change := range changes {
			if change.Column == name {
				value = change.Old
			}
		}
		found[name] = textOf(value)
	}
	return found
}

func createdAt[M any](m M) (string, *string) {
	value, _ := columnValue(m, "created_at")
	return "created_at", textOf(value)
}

func insert[M any](ctx context.Context, m M, revisions []NewRevision) error {
	id, err := keyOf(m)
	if err != nil {
		return err
	}
	now := date.Now(ctx).UTC()
	morph := model.MorphName[M]()
	rows := make([]db.Values, 0, len(revisions))
	for _, revision := range revisions {
		row := db.Values{
			"revisionable_type": morph,
			"revisionable_id":   id,
			"user_id":           revision.UserID,
			"key":               revision.Key,
			"old_value":         revision.OldValue,
			"new_value":         revision.NewValue,
			"created_at":        now,
			"updated_at":        now,
		}
		for column, value := range revision.Additional {
			row[column] = value
		}
		rows = append(rows, row)
	}
	return db.Table(tableName()).Insert(ctx, rows...)
}

func tableName() string { return db.TableName("Revision") }

func count[M any](ctx context.Context, id int64) (int, error) {
	return model.Query[Revision]().
		WhereEq("revisionable_type", model.MorphName[M]()).
		WhereEq("revisionable_id", id).
		Count(ctx)
}

// prune deletes the n oldest revisions of one model.
func prune[M any](ctx context.Context, id int64, n int) error {
	ids, err := model.Query[Revision]().
		WhereEq("revisionable_type", model.MorphName[M]()).
		WhereEq("revisionable_id", id).
		OrderBy("id").
		Limit(n).
		Pluck[int64](ctx, "id")
	if err != nil || len(ids) == 0 {
		return err
	}
	_, err = model.Query[Revision]().WhereIn("id", ids).Delete(ctx)
	return err
}

// RecordUpdate stores the revisions of an update, as the listener of [Track]
// does, and returns them. Call it yourself for a write that dispatches no model
// event.
func RecordUpdate[M any](ctx context.Context, e model.Updated[M]) ([]NewRevision, error) {
	cfg := configFrom(ctx)
	opts := optionsOf[M]()
	if !cfg.Enabled || opts.Disabled || silenced(ctx) {
		return nil, nil
	}

	changes := make([]core.FieldChange, 0, len(e.Changes))
	for _, change := range e.Changes {
		if change.Column == "updated_at" && !contains(opts.Keep, change.Column) {
			continue
		}
		changes = append(changes, core.FieldChange{Key: change.Column, Old: textOf(change.Old), New: textOf(change.New)})
	}
	if len(changes) == 0 {
		return nil, nil
	}

	id, err := keyOf(e.Model)
	if err != nil {
		return nil, err
	}
	existing := 0
	if _, limited := opts.Limit(); limited {
		if existing, err = count[M](ctx, id); err != nil {
			return nil, err
		}
	}
	plan := opts.PlanUpdate(changes, existing, CurrentUserID(ctx), additionalFields(cfg, e.Model, e.Changes))
	if len(plan.Revisions) == 0 {
		return nil, nil
	}
	if plan.Prune > 0 {
		if err := prune[M](ctx, id, plan.Prune); err != nil {
			return nil, err
		}
	}
	if err := insert(ctx, e.Model, plan.Revisions); err != nil {
		return nil, err
	}
	if err := event.Dispatch(ctx, RevisionsSaved[M]{Model: e.Model, Revisions: plan.Revisions}); err != nil {
		return nil, err
	}
	return plan.Revisions, nil
}

func contains(list []string, s string) bool {
	for _, item := range list {
		if item == s {
			return true
		}
	}
	return false
}

// RecordCreated stores the revision of a creation when the model's options
// turn creations on, as the listener of [Track] does. It returns nil when
// nothing was stored.
func RecordCreated[M any](ctx context.Context, m M) (*NewRevision, error) {
	cfg := configFrom(ctx)
	opts := optionsOf[M]()
	if !cfg.Enabled || silenced(ctx) {
		return nil, nil
	}
	key, created := createdAt(m)
	revision := opts.PlanCreated(key, created, CurrentUserID(ctx), additionalFields(cfg, m, nil))
	if revision == nil {
		return nil, nil
	}
	if err := insert(ctx, m, []NewRevision{*revision}); err != nil {
		return nil, err
	}
	if err := event.Dispatch(ctx, RevisionCreated[M]{Model: m, Revision: *revision}); err != nil {
		return nil, err
	}
	return revision, nil
}

// RecordDeleted stores the revision of a deletion when the model's options turn
// force deletes on: created_at from the creation time to nothing. Soft deletes
// are updates of the model's deleted_at column and are stored by
// [RecordUpdate] like any other change.
func RecordDeleted[M any](ctx context.Context, m M) (*NewRevision, error) {
	cfg := configFrom(ctx)
	opts := optionsOf[M]()
	if !cfg.Enabled || silenced(ctx) {
		return nil, nil
	}
	key, created := createdAt(m)
	revision := opts.PlanForceDeleted(key, created, CurrentUserID(ctx), additionalFields(cfg, m, nil))
	if revision == nil {
		return nil, nil
	}
	if err := insert(ctx, m, []NewRevision{*revision}); err != nil {
		return nil, err
	}
	if err := event.Dispatch(ctx, RevisionDeleted[M]{Model: m, Revision: *revision}); err != nil {
		return nil, err
	}
	return revision, nil
}
