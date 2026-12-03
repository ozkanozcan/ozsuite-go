# Changelog

## v0.1.0

Initial release.

- `Fake` with `Channel`, `Driver`, `Stack`, `Build`, `ForgetChannel`, `Channels`, `ShareContext`, `AllLogs`,
  `SetDefaultChannel`, `Logger`, `Handler` and `SetDefault`.
- `Channel` that captures lines through `slog` (groups, `With`, `WithGroup`), with `WithContext`, `WithoutContext` and
  the eight level methods.
- Assertions: `AssertLogged`, `AssertLoggedTimes`, `AssertNotLogged`, `AssertNothingLogged`, `AssertWasForgotten`,
  `AssertWasForgottenTimes`, `AssertWasNotForgotten`, `AssertCurrentContext`, `AssertChannelIsCurrentlyForgotten`,
  `AssertHasSharedContext`, and `Dump` and `DumpAll`.
- `Entry` and the levels `LevelNotice`, `LevelCritical`, `LevelAlert` and `LevelEmergency` with `LevelName`.
