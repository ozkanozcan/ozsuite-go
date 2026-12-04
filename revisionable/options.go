package revisionable

import "slices"

// Options are the per-model switches of revision history, with the names of
// the PHP package's model properties.
//
//	$revisionEnabled             Disabled (the zero value keeps revisions on)
//	$revisionCreationsEnabled    CreationsEnabled
//	$revisionForceDeleteEnabled  ForceDeleteEnabled
//	$keepRevisionOf              Keep
//	$dontKeepRevisionOf          DontKeep
//	$historyLimit                HistoryLimit
//	$revisionCleanup             Cleanup
//	$revisionFormattedFields     FormattedFields
//	$revisionFormattedFieldNames FormattedFieldNames
//	$revisionNullString          NullString
//	$revisionUnknownString       UnknownString
type Options struct {
	// Disabled turns revisions off for the model.
	Disabled bool
	// CreationsEnabled stores the creation of a model as a revision of its
	// created_at column.
	CreationsEnabled bool
	// ForceDeleteEnabled stores the deletion of a model as a revision of its
	// created_at column (old value the creation date, new value nil).
	ForceDeleteEnabled bool
	// Keep tracks only these columns. It takes precedence over DontKeep.
	Keep []string
	// DontKeep tracks every column except these.
	DontKeep []string
	// HistoryLimit stops recording once the model has this many revisions, or
	// prunes the oldest ones when Cleanup is on. Zero is unlimited; use
	// HasLimit to express a limit of zero.
	HistoryLimit int
	// HasLimit makes HistoryLimit apply even when it is zero.
	HasLimit bool
	// Cleanup deletes the oldest revisions when the limit is reached instead
	// of stopping.
	Cleanup bool
	// FormattedFields maps a column to a formatter such as "boolean:No|Yes".
	// See [FormatValue].
	FormattedFields map[string]string
	// FormattedFieldNames maps a column to the name shown for it.
	FormattedFieldNames map[string]string
	// NullString is shown for an empty related value (default "nothing").
	NullString string
	// UnknownString is shown for a related value whose row is gone (default
	// "unknown").
	UnknownString string
}

// WithDefaults fills NullString and UnknownString when they are empty.
func (o Options) WithDefaults() Options {
	if o.NullString == "" {
		o.NullString = "nothing"
	}
	if o.UnknownString == "" {
		o.UnknownString = "unknown"
	}
	return o
}

// Limit returns the history limit and whether one is set.
func (o Options) Limit() (int, bool) {
	if o.HistoryLimit > 0 || o.HasLimit {
		return o.HistoryLimit, true
	}
	return 0, false
}

// DisableField stops tracking column (the PHP package's disableRevisionField).
func (o *Options) DisableField(column string) {
	o.DontKeep = append(o.DontKeep, column)
}

// IsRevisionable reports whether a change of column is stored. A column in
// Keep is always stored, a column in DontKeep never, and any other column
// only when Keep is empty.
func (o Options) IsRevisionable(column string) bool {
	if slices.Contains(o.Keep, column) {
		return true
	}
	if slices.Contains(o.DontKeep, column) {
		return false
	}
	return len(o.Keep) == 0
}
