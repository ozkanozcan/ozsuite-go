# Changelog

## v0.1.0 - 2026-12-05

- UUID versions 1, 3, 4, 5, 6, 7 and 8 with `Generate`, `V1` to `V8`, the namespaces `NSDNS`, `NSURL`, `NSOID`,
  `NSX500`, the nil UUID, lenient `Import`, strict `Parse`, `Validate` and `Compare`.
- Field accessors: `String`, `Hex`, `Bytes`, `URN`, `Version`, `Variant`, `Time`, `Node`, `UUIDOrdered`.
- Process-wide monotonic clocks: version 1 and 6 values never repeat and version 6 and 7 values sort in creation order.
- SQL Server GUID byte order conversion for text and binary.
- The `Str` macro helpers of `webpatser/laravel-uuid` as plain functions, `BinaryUuid` and `SqlServerGuid` column types,
  `ConversionSQL` and `DatabaseInfo`.
- `Uuid` implements `encoding.TextMarshaler`, `driver.Valuer` and `sql.Scanner`.
