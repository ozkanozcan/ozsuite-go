# Changelog

## v0.1.0 - Initial release

- Laravel Go package: reads `BREADCRUMBS_STYLE`, `BREADCRUMBS_LINK_CURRENT`, `BREADCRUMBS_ARIA_LABEL` and
  `BREADCRUMBS_STRICT`, builds a registry from your definitions and registers it as a service (`From(ctx)`).
- Current trail from the matched route (route name, `Registry.Bind` or URI pattern) with the route's path parameters.
- Template functions `breadcrumbs`, `breadcrumbsWith`, `breadcrumbsJsonLd` and `breadcrumbsTrail`.
- Inertia: `breadcrumbs.Share` adds the trail as the `breadcrumbs` prop.
- `PushRoute` adds crumbs that link to named routes.
