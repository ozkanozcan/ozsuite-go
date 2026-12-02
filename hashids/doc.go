// Package hashids is a pure Go implementation of the Hashids algorithm
// (https://hashids.org), compatible with the ids that the PHP library
// hashids/hashids (the engine of vinkla/hashids and vinkla/laravel-hashids)
// produces for the same salt, minimum length and alphabet.
//
// Like the PHP library it works on Unicode characters, so multibyte alphabets
// and salts give the same ids as PHP. Numbers are uint64.
//
// Hashids is obfuscation, not encryption. Do not use it to protect sensitive
// data. The newer Sqids algorithm fixes known Hashids weaknesses; use this
// package when ids must match an existing Hashids deployment.
//
// A [Hashids] value is immutable and safe for concurrent use. [Manager] holds
// several named [Connection] values, the counterpart of HashidsManager in
// vinkla/hashids.
package hashids
