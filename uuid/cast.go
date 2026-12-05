package uuid

import (
	"database/sql/driver"
	"fmt"
)

// MarshalText implements encoding.TextMarshaler. It returns the 8-4-4-4-12
// form, which is also the JSON form of a Uuid, like the string form of the
// PHP UuidCast and BinaryUuidCast.
func (u Uuid) MarshalText() ([]byte, error) { return []byte(u.String()), nil }

// UnmarshalText implements encoding.TextUnmarshaler. It accepts only the
// strict 8-4-4-4-12 form, so request input and route parameters are checked.
func (u *Uuid) UnmarshalText(text []byte) error {
	parsed, err := Parse(string(text))
	if err != nil {
		return err
	}
	*u = parsed

	return nil
}

// Value implements driver.Valuer. A Uuid is stored as text, which is a char or
// text column everywhere and a native uuid column on PostgreSQL. Use
// [BinaryUuid] for a 16 byte column.
func (u Uuid) Value() (driver.Value, error) { return u.String(), nil }

// Scan implements sql.Scanner. It reads the text form (any form [Import]
// reads) or 16 bytes, so a column can change from text to binary and back
// without breaking reads, like BinaryUuidCast. NULL gives the nil UUID; scan
// into a *Uuid to tell NULL apart.
func (u *Uuid) Scan(src any) error {
	switch v := src.(type) {
	case nil:
		*u = Uuid{}
	case string:
		return u.scanText(v)
	case []byte:
		if len(v) == 16 {
			copy(u.b[:], v)

			return nil
		}

		return u.scanText(string(v))
	case Uuid:
		*u = v
	default:
		return fmt.Errorf("uuid: can't scan %T into a Uuid", src)
	}

	return nil
}

func (u *Uuid) scanText(s string) error {
	parsed, err := Import(s)
	if err != nil {
		return err
	}
	*u = parsed

	return nil
}

// BinaryUuid is a Uuid stored as 16 bytes in a binary column (BINARY(16),
// BLOB, bytea): 55 percent smaller than the text form. It is the counterpart
// of BinaryUuidCast and HasBinaryUuids. In JSON, text and URLs it is the
// 8-4-4-4-12 form. Reading also accepts the text form, so a column can be
// migrated gradually.
type BinaryUuid struct {
	Uuid
}

// NewBinaryUuid returns u as a BinaryUuid.
func NewBinaryUuid(u Uuid) BinaryUuid { return BinaryUuid{u} }

// Value implements driver.Valuer. It returns the 16 bytes.
func (b BinaryUuid) Value() (driver.Value, error) { return b.Bytes(), nil }

// Scan implements sql.Scanner. It reads 16 bytes, or the text form.
func (b *BinaryUuid) Scan(src any) error { return b.Uuid.Scan(src) }

// SqlServerGuid is a Uuid stored the way SQL Server stores a uniqueidentifier:
// 16 bytes with the first three fields little endian. Use it when a column of
// a SQL Server database is shared with other databases or PHP code that uses
// Uuid::toSqlServerBinary(). In JSON, text and URLs it is the standard
// 8-4-4-4-12 form of the UUID, not the form SQL Server shows.
type SqlServerGuid struct {
	Uuid
}

// NewSqlServerGuid returns u as a SqlServerGuid.
func NewSqlServerGuid(u Uuid) SqlServerGuid { return SqlServerGuid{u} }

// Value implements driver.Valuer. It returns the 16 bytes in SQL Server order.
func (g SqlServerGuid) Value() (driver.Value, error) { return g.ToSqlServerBinary(), nil }

// Scan implements sql.Scanner. It reads 16 bytes in SQL Server order, or the
// text SQL Server shows.
func (g *SqlServerGuid) Scan(src any) error {
	switch v := src.(type) {
	case nil:
		g.Uuid = Uuid{}
	case []byte:
		if len(v) == 16 {
			u, err := ImportFromSqlServerBinary(v)
			g.Uuid = u

			return err
		}
		u, err := ImportFromSqlServer(string(v))
		g.Uuid = u

		return err
	case string:
		u, err := ImportFromSqlServer(v)
		g.Uuid = u

		return err
	default:
		return fmt.Errorf("uuid: can't scan %T into a SqlServerGuid", src)
	}

	return nil
}
