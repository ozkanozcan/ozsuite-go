# Changelog

## v0.1.0

Unreleased. Initial release.

- Laravel Go package: `agent.New()` registers the package service, the `Middleware` (web and API stacks, switch
  `AGENT_MIDDLEWARE`) and the template functions.
- `Request(r)` is the Agent facade: the Agent the middleware parsed, or one parsed from the request. `FromContext`,
  `FromHTTP`, `From(ctx)` and the `Parse` service method.
- Template functions `agent`, `isMobile`, `isTablet`, `isPhone`, `isDesktop`, `isRobot`, `deviceType`, `browser`,
  `platform` and `agentIs`.
- Core types and constructors re-exported from `github.com/ozkanozcan/ozsuite-go/agent`.
