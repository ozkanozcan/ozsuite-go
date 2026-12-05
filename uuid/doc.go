// Package uuid generates, parses and converts universally unique identifiers
// according to RFC 4122 and RFC 9562, and mirrors the API of the PHP packages
// webpatser/uuid and webpatser/laravel-uuid (the Str macros, the SQL Server
// GUID helpers and the binary UUID helpers).
//
// It supports versions 1, 3, 4, 5, 6, 7 and 8:
//
//	id := uuid.V7()                                 // time ordered, for database keys
//	id = uuid.V4()                                  // random
//	id, _ = uuid.V5(uuid.NSDNS, "example.com")      // name based, SHA-1
//	id, _ = uuid.Generate(3, uuid.WithName("example.com"), uuid.WithNamespace(uuid.NSDNS))
//
//	id.String()  // 8-4-4-4-12 text
//	id.Version() // 7
//	id.Time()    // unix time of a version 1, 6 or 7 value
//
// A [Uuid] is a comparable 16 byte value. It implements encoding.TextMarshaler,
// json.Marshaler, driver.Valuer and sql.Scanner, so it works as a struct field
// and a database column. [BinaryUuid] and [SqlServerGuid] are the counterparts
// of the Eloquent casts BinaryUuidCast and the SQL Server byte order.
//
// Generation uses only the standard library. Version 1 and 6 values come from
// a process-wide strictly increasing clock and version 7 values from a
// monotonic counter, so values created by one process are unique and sort in
// creation order.
//
// The package is safe for concurrent use.
package uuid
