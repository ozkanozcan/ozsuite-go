# Changelog

## v0.1.0

- `New(revisionable.Track[Model]()...)` package: `REVISIONABLE_ENABLED` and `REVISIONABLE_ADDITIONAL_FIELDS`
  configuration, the `revisions` migration (`Migration()`) and the model event listeners.
- Revisions of updates, creations (`CreationsEnabled`) and deletions (`ForceDeleteEnabled`), history limit with
  cleanup, keep and dont-keep lists, JSON normalization, additional fields.
- `Revision` model, `History`, `HistoryFor`, `ClassHistory`, `FieldName`, `OldValue`, `NewValue`, `UserResponsible`,
  `HistoryOf`, `RelatedModel` relations, accessors, identifiable names.
- `WithUser`, `Without`, `CurrentUserID` (reads the authenticated user of go.laravel.com/auth).
- `RevisionsSaved`, `RevisionCreated`, `RevisionDeleted` events.
- NOTICE with the venturecraft/revisionable copyright and license text.
