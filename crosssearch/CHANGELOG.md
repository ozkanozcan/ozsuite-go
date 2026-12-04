# Changelog

## v0.1.0

- `Searcher` over several `Source`s (table, key, columns, order column, scope, relations) for SQLite, MySQL/MariaDB
  and PostgreSQL, compiled to one `UNION ALL` query and run over `database/sql` (`Search`, `SearchPage`, `Count`,
  `CountBySource`, `SQL`).
- Matching: LIKE with begin and end wildcards, exact match, ignore case, sound-alike (SOUNDS LIKE, `similarity()`,
  phonetic patterns on SQLite), optional `EscapeLike`, full-text search (`MATCH ... AGAINST`, `to_tsvector`, a LIKE
  simulation on SQLite with `+` and `-` terms).
- Columns through relations (`comments.body`, `comments.author.name`) as `EXISTS` subqueries: has-many, belongs-to,
  many-to-many with a pivot table, nested.
- Ordering by the order column (ascending, descending), by relevance and by model; `Paginate` and `SimplePaginate`.
- Term parsing (`ParseTerms`) with quoted phrases; `Options.Prepare` and `Prepared` for building conditions in other
  query builders.
- Sentinel errors: `ErrNoSources`, `ErrNoColumns`, `ErrUnknownRelation`, `ErrRelevanceRelation`, `ErrUnsupported`,
  `ErrInvalidOption`, `ErrInvalidIdentifier`, `ErrUnsupportedDriver`.
