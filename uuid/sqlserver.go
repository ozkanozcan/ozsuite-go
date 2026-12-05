package uuid

import (
	"encoding/hex"
	"strings"
)

// swapGuid converts between the RFC byte order and the one SQL Server uses for
// a uniqueidentifier: the first three fields are little endian. The conversion
// is its own inverse.
func swapGuid(b [16]byte) [16]byte {
	b[0], b[1], b[2], b[3] = b[3], b[2], b[1], b[0]
	b[4], b[5] = b[5], b[4]
	b[6], b[7] = b[7], b[6]

	return b
}

// ImportFromSqlServer reads the text form of a SQL Server uniqueidentifier and
// corrects its byte order: "825B076B-44EC-E511-80DC-00155D0ABC54" is
// 6b075b82-ec44-11e5-80dc-00155d0abc54. Like the PHP library it ignores every
// character that is not a hexadecimal digit and needs exactly 32 digits.
func ImportFromSqlServer(guid string) (Uuid, error) {
	digits := make([]byte, 0, 32)
	for i := 0; i < len(guid); i++ {
		if isHex(guid[i]) {
			digits = append(digits, guid[i])
		}
	}
	if len(digits) != 32 {
		return Uuid{}, ErrInvalidGuid
	}
	var raw [16]byte
	if _, err := hex.Decode(raw[:], digits); err != nil {
		return Uuid{}, ErrInvalidGuid
	}

	return Uuid{swapGuid(raw)}, nil
}

// ImportFromSqlServerBinary reads the 16 bytes of a uniqueidentifier as SQL
// Server stores them and corrects their byte order.
func ImportFromSqlServerBinary(b []byte) (Uuid, error) {
	if len(b) != 16 {
		return Uuid{}, ErrInvalidLength
	}
	var raw [16]byte
	copy(raw[:], b)

	return Uuid{swapGuid(raw)}, nil
}

// ToSqlServer returns the text form SQL Server shows for this UUID, in
// uppercase with its mixed byte order.
func (u Uuid) ToSqlServer() string {
	return strings.ToUpper(Uuid{swapGuid(u.b)}.String())
}

// ToSqlServerBinary returns the 16 bytes SQL Server stores for this UUID in a
// uniqueidentifier column.
func (u Uuid) ToSqlServerBinary() []byte {
	swapped := swapGuid(u.b)

	return swapped[:]
}
