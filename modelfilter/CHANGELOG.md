# Changelog

## v0.1.0

- `Filter[Q]`: maps input keys to methods (`company_id` calls `company`, `first_name` calls `firstName`), with
  `DropIDSuffix`, `ConvertToCamelCasedMethods`, `AllowEmptyFilters`, `IncludeInput`, a blacklist, `Setup` (can push
  input), `Handle`, `Clone`.
- `Relation[Q]` with input aliases and relation introspection (`RelatedFilterInput`, `RelationIsFilterable`, ...).
- `Input`: ordered input, `InputFromMap`, `InputFromValues` (query strings), `QueryValues` (http_build_query style).
- Value helpers `String`, `Int`, `Float`, `Bool`, `Strings`; naming helpers `Studly`, `Camel`, `Snake`.
- Generator helpers: `ParseFilterName`, `RenderStub`, `DefaultStub`, `PackageName`.
- NOTICE with the tucker-eric/eloquentfilter copyright and license text.
