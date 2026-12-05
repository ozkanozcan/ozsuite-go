# Changelog

## v0.1.0 - Initial release

- `Message` with the fields of the PHP object (`Message`, `Level`, `Title`, `Important`, `Overlay`) and the levels
  `LevelInfo`, `LevelSuccess`, `LevelWarning`, `LevelDanger`.
- `Notifier`: `Message`, `Info`, `Success`, `Warning`, `Error`, `Overlay`, `Add`, the modifiers `Level`, `Title`,
  `Important`, `AsOverlay` and `AsHTML`, and `Clear`. Several messages chain in one request.
- `Store` (the `SessionStore` interface) and `MemoryStore`, which ages flash data like a session.
- HTML for the bundled views: `Render`, `Message.Render`, `HTMLOptions`, `Style` (Bootstrap 3 as in the PHP views,
  Bootstrap 5). Messages, titles and levels are escaped; `AsHTML` marks trusted markup.
- `ParseStyle` and `ErrUnknownStyle`.
