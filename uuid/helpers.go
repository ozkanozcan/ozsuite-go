package uuid

// The functions below are the counterparts of the Str macros of
// webpatser/laravel-uuid (Str::fastUuid() and so on). They work with the
// string and binary forms and need no framework.

// FastUuid returns a random UUID (version 4) as text. PHP: Str::fastUuid().
func FastUuid() string { return V4().String() }

// FastOrderedUuid returns a time ordered UUID (version 7) as text.
// PHP: Str::fastOrderedUuid().
func FastOrderedUuid() string { return V7().String() }

// FastIsUuid reports whether s is in the 8-4-4-4-12 form, like [Validate].
// PHP: Str::fastIsUuid().
func FastIsUuid(s string) bool { return Validate(s) }

// TimeBasedUuid returns a version 1 UUID as text. PHP: Str::timeBasedUuid().
func TimeBasedUuid() string { return V1("").String() }

// ReorderedTimeUuid returns a version 6 UUID as text. PHP: Str::reorderedTimeUuid().
func ReorderedTimeUuid() string { return V6("").String() }

// CustomUuid returns a version 8 UUID as text, see [V8]. PHP: Str::customUuid().
func CustomUuid(data []byte) string { return V8(data).String() }

// NameUuidMd5 returns the version 3 UUID of name. An empty namespace means
// NSDNS. PHP: Str::nameUuidMd5().
func NameUuidMd5(name, namespace string) (string, error) {
	u, err := V3(defaultNamespace(namespace), name)

	return u.String(), err
}

// NameUuidSha1 returns the version 5 UUID of name. An empty namespace means
// NSDNS. PHP: Str::nameUuidSha1().
func NameUuidSha1(name, namespace string) (string, error) {
	u, err := V5(defaultNamespace(namespace), name)

	return u.String(), err
}

// UuidVersion returns the version of a valid UUID string, and false when s is
// not valid. PHP: Str::uuidVersion().
func UuidVersion(s string) (int, bool) {
	u, err := Parse(s)
	if err != nil {
		return 0, false
	}

	return u.Version(), true
}

// UuidTimestamp returns the Unix time of a valid version 1, 6 or 7 UUID
// string, and false for any other input. PHP: Str::uuidTimestamp().
func UuidTimestamp(s string) (float64, bool) {
	u, err := Parse(s)
	if err != nil {
		return 0, false
	}

	return u.Time()
}

// NilUuid returns the nil UUID as text. PHP: Str::nilUuid().
func NilUuid() string { return NIL }

// IsNilUuid reports whether s is the nil UUID. It reads s with [Import] and
// returns false for input that is not a UUID, where PHP throws.
// PHP: Str::isNilUuid().
func IsNilUuid(s string) bool {
	u, err := Import(s)

	return err == nil && u.IsNil()
}

// FastBinaryUuid returns a random UUID as 16 bytes. PHP: Str::fastBinaryUuid().
func FastBinaryUuid() []byte { return V4().Bytes() }

// FastBinaryOrderedUuid returns a version 7 UUID as 16 bytes.
// PHP: Str::fastBinaryOrderedUuid().
func FastBinaryOrderedUuid() []byte { return V7().Bytes() }

// UuidToBinary converts a UUID in the 8-4-4-4-12 form to 16 bytes. It returns
// [ErrInvalidUuid] for anything else. PHP: Str::uuidToBinary().
func UuidToBinary(s string) ([]byte, error) {
	u, err := Parse(s)
	if err != nil {
		return nil, err
	}

	return u.Bytes(), nil
}

// BinaryToUuid converts 16 bytes to the text form. It returns
// [ErrInvalidLength] for any other length. PHP: Str::binaryToUuid().
func BinaryToUuid(b []byte) (string, error) {
	u, err := FromBytes(b)
	if err != nil {
		return "", err
	}

	return u.String(), nil
}

// IsValidBinaryUuid reports whether b is 16 bytes long. PHP: Str::isValidBinaryUuid().
func IsValidBinaryUuid(b []byte) bool { return len(b) == 16 }

// BinaryTimeBasedUuid returns a version 1 UUID as 16 bytes.
// PHP: Str::binaryTimeBasedUuid().
func BinaryTimeBasedUuid() []byte { return V1("").Bytes() }

// BinaryReorderedTimeUuid returns a version 6 UUID as 16 bytes.
// PHP: Str::binaryReorderedTimeUuid().
func BinaryReorderedTimeUuid() []byte { return V6("").Bytes() }

// BinaryCustomUuid returns a version 8 UUID as 16 bytes, see [V8].
// PHP: Str::binaryCustomUuid().
func BinaryCustomUuid(data []byte) []byte { return V8(data).Bytes() }

// UuidFromSqlServer converts the text of a SQL Server uniqueidentifier to the
// standard UUID text. PHP: Str::uuidFromSqlServer().
func UuidFromSqlServer(guid string) (string, error) {
	u, err := ImportFromSqlServer(guid)
	if err != nil {
		return "", err
	}

	return u.String(), nil
}

// UuidToSqlServer converts a UUID to the text SQL Server shows.
// PHP: Str::uuidToSqlServer().
func UuidToSqlServer(s string) (string, error) {
	u, err := Parse(s)
	if err != nil {
		return "", err
	}

	return u.ToSqlServer(), nil
}

// UuidToSqlServerBinary converts a UUID to the 16 bytes SQL Server stores.
// PHP: Str::uuidToSqlServerBinary().
func UuidToSqlServerBinary(s string) ([]byte, error) {
	u, err := Parse(s)
	if err != nil {
		return nil, err
	}

	return u.ToSqlServerBinary(), nil
}

// SqlServerBinaryToUuid converts the 16 bytes of a uniqueidentifier to the
// standard UUID text. PHP: Str::sqlServerBinaryToUuid().
func SqlServerBinaryToUuid(b []byte) (string, error) {
	u, err := ImportFromSqlServerBinary(b)
	if err != nil {
		return "", err
	}

	return u.String(), nil
}

// IsSqlServerGuid reports whether s is a well formed GUID. The text form of a
// uniqueidentifier is the 8-4-4-4-12 form, only the stored bytes differ, so
// this is [Validate]. PHP: Str::isSqlServerGuid().
func IsSqlServerGuid(s string) bool { return Validate(s) }

func defaultNamespace(namespace string) string {
	if namespace == "" {
		return NSDNS
	}

	return namespace
}
