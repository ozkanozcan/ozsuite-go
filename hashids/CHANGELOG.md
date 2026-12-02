# Changelog

## v0.1.0 - Initial release

- Hashids algorithm in pure Go, compatible with PHP `hashids/hashids` (salt, minimum length, custom alphabet,
  `uint64` numbers, hex encoding, multibyte alphabets and salts).
- `Manager` with named connections, like `HashidsManager` in `vinkla/laravel-hashids`.
- Sentinel errors, redacted `String` and `GoString` for key material, PHP test suite vectors and a fuzz test.
