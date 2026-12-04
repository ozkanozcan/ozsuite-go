# Changelog

## v0.1.0 - Initial release

- `Options`: the per-model switches of venturecraft/revisionable (`Disabled`, `CreationsEnabled`,
  `ForceDeleteEnabled`, `Keep`, `DontKeep`, `HistoryLimit`, `Cleanup`, `FormattedFields`, `FormattedFieldNames`,
  `NullString`, `UnknownString`, `DisableField`) with the PHP precedence (`Keep` wins over `DontKeep`).
- `PlanUpdate`, `PlanCreated`, `PlanForceDeleted`: which changes become revisions, the history limit and the
  cleanup of the oldest revisions, additional fields; `NormalizeJSON`.
- `FormatValue`: `string`, `boolean`, `options`, `datetime` (PHP date formats) and `isEmpty` formatters.
- `FieldName`, `DisplayValue`, `IsRelatedKey`, `RelatedName`, `Related`.
- NOTICE with the venturecraft/revisionable copyright and license text.
