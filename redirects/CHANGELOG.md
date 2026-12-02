# Changelog

## v0.1.0 - Initial release

- Rules with exact path matching, `{name}` segment parameters, optional `{name?}`, named catch-all `{name*}` and `*` wildcards (exact rules first, then most specific), `{name}` substitution into the target with URL escaping and open-redirect protection, status 301, 302, 303, 307, 308 and 410, safe-target and loop validation.
- `Source` interface, `MemorySource`, optional `HitCounter`.
- `Redirector` with `Resolve` and a `net/http` middleware that turns a 404 into the matching redirect.
- Ignore patterns (`fnmatch`), missing URL `Recorder` and `MemoryRecorder`, `slog` logging of unhandled 404s.
- Configurable trigger statuses (`RedirectStatusCodes`, `RedirectAllErrors`, `ShouldRedirect`), default 404 only.
