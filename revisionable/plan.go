package revisionable

import (
	"bytes"
	"encoding/json"
)

// FieldChange is one column whose value changed, with both values as text
// (nil is NULL).
type FieldChange struct {
	// Key is the column.
	Key string
	// Old is the value before the update.
	Old *string
	// New is the value after the update.
	New *string
}

// NewRevision is a revision row to store, before it has an id and timestamps.
type NewRevision struct {
	// Key is the column that changed.
	Key string
	// OldValue is the value before.
	OldValue *string
	// NewValue is the value after.
	NewValue *string
	// UserID is the user who made the change, nil when unknown.
	UserID *int64
	// Additional holds the values of the configured additional fields.
	Additional map[string]*string
}

// UpdatePlan says what to do after a model update: delete the Prune oldest
// revisions of the model, then store Revisions.
type UpdatePlan struct {
	// Revisions are the revisions to insert.
	Revisions []NewRevision
	// Prune is how many of the oldest revisions to delete first.
	Prune int
}

// Str returns a pointer to s, for building a [FieldChange].
func Str(s string) *string { return &s }

// NormalizeJSON sorts the keys of every JSON object in text and writes it
// without whitespace. The database normalizes JSON (MySQL reorders keys), so a
// JSON column that only changed its formatting is not a change. Text that is
// not a JSON object or array is returned unchanged.
func NormalizeJSON(text string) string {
	trimmed := bytes.TrimSpace([]byte(text))
	if len(trimmed) == 0 || (trimmed[0] != '{' && trimmed[0] != '[') {
		return text
	}
	var value any
	decoder := json.NewDecoder(bytes.NewReader(trimmed))
	decoder.UseNumber()
	if err := decoder.Decode(&value); err != nil {
		return text
	}
	// encoding/json writes map keys in sorted order.
	out, err := json.Marshal(value)
	if err != nil {
		return text
	}
	return string(out)
}

// LimitReached reports whether existing revisions reach the history limit.
func (o Options) LimitReached(existing int) bool {
	limit, ok := o.Limit()
	return ok && existing >= limit
}

// PlanUpdate decides which of changes become revisions after an update.
//
// A change is kept when its column is revisionable and its old and new value
// differ. When the history limit is reached by existing revisions nothing is
// recorded, unless Cleanup is on: then as many of the oldest revisions as there
// are new ones are pruned. A disabled model records nothing.
func (o Options) PlanUpdate(changes []FieldChange, existing int, userID *int64, additional map[string]*string) UpdatePlan {
	reached := o.LimitReached(existing)
	if o.Disabled || (reached && !o.Cleanup) {
		return UpdatePlan{}
	}

	var revisions []NewRevision
	for _, change := range changes {
		if !o.IsRevisionable(change.Key) || equalText(change.Old, change.New) {
			continue
		}
		revisions = append(revisions, NewRevision{
			Key:        change.Key,
			OldValue:   change.Old,
			NewValue:   change.New,
			UserID:     userID,
			Additional: additional,
		})
	}
	plan := UpdatePlan{Revisions: revisions}
	if reached && len(revisions) > 0 {
		plan.Prune = len(revisions)
	}
	return plan
}

// PlanCreated returns the revision of a creation when CreationsEnabled: the
// created_at column from nothing to the creation time. It is not subject to
// the history limit.
func (o Options) PlanCreated(createdKey string, createdAt *string, userID *int64, additional map[string]*string) *NewRevision {
	if o.Disabled || !o.CreationsEnabled {
		return nil
	}
	return &NewRevision{Key: createdKey, NewValue: createdAt, UserID: userID, Additional: additional}
}

// PlanForceDeleted returns the revision of a hard delete when
// ForceDeleteEnabled: the created_at column from the creation time to nothing.
func (o Options) PlanForceDeleted(createdKey string, createdAt *string, userID *int64, additional map[string]*string) *NewRevision {
	if o.Disabled || !o.ForceDeleteEnabled {
		return nil
	}
	return &NewRevision{Key: createdKey, OldValue: createdAt, UserID: userID, Additional: additional}
}

func equalText(a, b *string) bool {
	if a == nil || b == nil {
		return a == nil && b == nil
	}
	return *a == *b
}
