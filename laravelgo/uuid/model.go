package uuid

import (
	"context"
	"errors"
	"fmt"

	core "github.com/ozkanozcan/ozsuite-go/uuid"
)

// Uuidable is implemented, on the pointer receiver, by models that have a UUID
// key or column that this package fills in. It is the counterpart of the
// HasUuids and HasBinaryUuids traits.
//
//	func (u *User) UuidFields() []uuid.Field {
//		return []uuid.Field{uuid.Text(&u.ID)}                  // HasUuids, string key
//	}
//	func (d *Document) UuidFields() []uuid.Field {
//		return []uuid.Field{
//			uuid.Binary(&d.ID).WithVersion(7),                 // HasBinaryUuids
//			uuid.Text(&d.PublicID).WithVersion(4),             // a second, random column
//		}
//	}
//	func (u *User) Creating(ctx context.Context) error { return uuid.Creating(ctx, u) }
//
// Laravel Go already generates a version 7 key for a uuid.UUID ID field (and
// for a string ID tagged db:",uuid"); use this package when the key or column
// needs another version, a binary column, or is not the key at all.
type Uuidable interface {
	// UuidFields returns the fields of the model that hold a UUID, built
	// with [Text], [Value], [Binary], [Bytes], [SqlServer] or [Array]. The
	// first one is the one the helper functions of this package read.
	UuidFields() []Field
}

// Field is one UUID field of a model, see [Uuidable].
type Field struct {
	empty     func() bool
	get       func() (Uuid, bool)
	set       func(Uuid)
	version   int
	generator func(context.Context) (Uuid, error)
}

// Text is a string field holding the 8-4-4-4-12 form: a char(36), varchar or
// text column, or a native uuid column.
func Text(p *string) Field {
	return Field{
		empty: func() bool { return *p == "" },
		get: func() (Uuid, bool) {
			u, err := core.Import(*p)

			return u, err == nil
		},
		set: func(u Uuid) { *p = u.String() },
	}
}

// Value is a [Uuid] field, stored as text.
func Value(p *Uuid) Field {
	return Field{
		empty: func() bool { return p.IsNil() },
		get:   func() (Uuid, bool) { return *p, !p.IsNil() },
		set:   func(u Uuid) { *p = u },
	}
}

// Binary is a [BinaryUuid] field, stored as 16 bytes (HasBinaryUuids).
func Binary(p *BinaryUuid) Field {
	return Field{
		empty: func() bool { return p.IsNil() },
		get:   func() (Uuid, bool) { return p.Uuid, !p.IsNil() },
		set:   func(u Uuid) { *p = core.NewBinaryUuid(u) },
	}
}

// SqlServer is a [SqlServerGuid] field, stored in SQL Server's byte order.
func SqlServer(p *SqlServerGuid) Field {
	return Field{
		empty: func() bool { return p.IsNil() },
		get:   func() (Uuid, bool) { return p.Uuid, !p.IsNil() },
		set:   func(u Uuid) { *p = core.NewSqlServerGuid(u) },
	}
}

// Bytes is a []byte field holding the 16 bytes of the UUID in RFC order.
func Bytes(p *[]byte) Field {
	return Field{
		empty: func() bool { return len(*p) == 0 },
		get: func() (Uuid, bool) {
			u, err := core.FromBytes(*p)

			return u, err == nil
		},
		set: func(u Uuid) { *p = u.Bytes() },
	}
}

// Array is a field of an array type with 16 bytes, such as github.com/google/uuid's
// UUID.
func Array[T ~[16]byte](p *T) Field {
	return Field{
		empty: func() bool { return *p == T{} },
		get: func() (Uuid, bool) {
			raw := [16]byte(*p)
			u, _ := core.FromBytes(raw[:])

			return u, *p != T{}
		},
		set: func(u Uuid) {
			var raw [16]byte
			copy(raw[:], u.Bytes())
			*p = T(raw)
		},
	}
}

// WithVersion makes the field generate this version (1, 4, 6, 7 or 8) instead
// of the configured default, which is 7. It is the choice the PHP traits offer
// by overriding newUniqueId().
func (f Field) WithVersion(version int) Field {
	f.version = version

	return f
}

// WithGenerator makes the field use fn to create its value, for name based
// UUIDs or any custom scheme. It takes the place of the version.
func (f Field) WithGenerator(fn func(ctx context.Context) (Uuid, error)) Field {
	f.generator = fn

	return f
}

// IsEmpty reports whether the field has no value yet.
func (f Field) IsEmpty() bool { return f.empty() }

// UUID returns the value of the field, and false when it is empty or does not
// hold a UUID.
func (f Field) UUID() (Uuid, bool) {
	if f.empty() {
		return Uuid{}, false
	}

	return f.get()
}

// String returns the text form of the value, or "" when there is none
// (getUuidAsString).
func (f Field) String() string {
	if u, ok := f.UUID(); ok {
		return u.String()
	}

	return ""
}

// Set stores u in the field.
func (f Field) Set(u Uuid) { f.set(u) }

// SetString stores the UUID written as 8-4-4-4-12 text in the field, in the
// field's own storage form (setUuidFromString). It returns [ErrInvalidUuid]
// and leaves the field unchanged for anything else.
func (f Field) SetString(s string) error {
	u, err := core.Parse(s)
	if err != nil {
		return err
	}
	f.set(u)

	return nil
}

// generate creates the value for the field.
func (f Field) generate(ctx context.Context) (Uuid, error) {
	if f.generator != nil {
		return f.generator(ctx)
	}

	return serviceFrom(ctx).New(f.version)
}

// Creating fills the empty UUID fields of a model that is about to be
// inserted. Call it from the model's Creating hook:
//
//	func (u *User) Creating(ctx context.Context) error { return uuid.Creating(ctx, u) }
//
// A field that already has a value is kept as it is, like HasUuids does. The
// hook runs inside the insert transaction.
func Creating(ctx context.Context, m Uuidable) error {
	for i, field := range m.UuidFields() {
		if !field.IsEmpty() {
			continue
		}
		id, err := field.generate(ctx)
		if err != nil {
			return fmt.Errorf("uuid: generating field %d: %w", i, err)
		}
		field.Set(id)
	}

	return nil
}

// errNoFields is returned by helpers of a model without UUID fields.
var errNoFields = errors.New("uuid: the model has no UUID fields")

func firstField(m Uuidable) (Field, bool) {
	fields := m.UuidFields()
	if len(fields) == 0 {
		return Field{}, false
	}

	return fields[0], true
}

// UuidVersion returns the version of the model's first UUID field, and false
// when it is empty (getUuidVersion).
func UuidVersion(m Uuidable) (int, bool) {
	f, ok := firstField(m)
	if !ok {
		return 0, false
	}
	u, ok := f.UUID()

	return u.Version(), ok
}

// UsesOrderedUuids reports whether the model's first UUID field holds a version
// 7 UUID, which sorts by creation time (usesOrderedUuids).
func UsesOrderedUuids(m Uuidable) bool {
	v, ok := UuidVersion(m)

	return ok && v == 7
}

// UuidTimestamp returns the Unix time in the model's first UUID field when it
// is a version 1, 6 or 7 UUID (getUuidTimestamp).
func UuidTimestamp(m Uuidable) (float64, bool) {
	f, ok := firstField(m)
	if !ok {
		return 0, false
	}
	u, ok := f.UUID()
	if !ok {
		return 0, false
	}

	return u.Time()
}

// UuidAsString returns the text form of the model's first UUID field, or ""
// (getUuidAsString). For a [BinaryUuid] field it converts the 16 bytes.
func UuidAsString(m Uuidable) string {
	f, ok := firstField(m)
	if !ok {
		return ""
	}

	return f.String()
}

// SetUuidFromString stores a UUID written as text in the model's first UUID
// field, converting it to the field's storage form (setUuidFromString).
func SetUuidFromString(m Uuidable, s string) error {
	f, ok := firstField(m)
	if !ok {
		return errNoFields
	}

	return f.SetString(s)
}
