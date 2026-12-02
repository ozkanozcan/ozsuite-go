# Changelog

## v0.1.0 - Initial release

- `Registry` of named breadcrumb definitions with parents, parameters and a `context.Context`.
- `Trail` generation, with `ErrNotDefined`, `ErrTooDeep` and `ErrDefinition` errors.
- HTML rendering in Bootstrap 5 and Tailwind styles, with escaping and unsafe URL protection.
- schema.org `BreadcrumbList` JSON-LD as a struct and as a safe `<script>` element.
