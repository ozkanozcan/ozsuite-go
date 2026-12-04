package querycache

import (
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"strconv"
)

// Key holds the parts of a query that make its cache key: the counterpart of
// generatePlainCacheKey(). Two queries share a cache entry only when all
// parts are equal.
type Key struct {
	// Connection is the database connection name.
	Connection string
	// Method is what reads the result: get, first, count and so on.
	Method string
	// ID tells apart two reads of the same query (the $id argument of
	// getCacheKey()).
	ID string
	// SQL is the query text.
	SQL string
	// Bindings are the bound values as text, in placeholder order.
	Bindings []string
	// Appends is a suffix (the $appends argument of getCacheKey()).
	Appends string
}

// Plain returns the readable key, used with [Cache.WithPlainKey].
func (k Key) Plain() string {
	bindings := k.Bindings
	if bindings == nil {
		bindings = []string{}
	}
	encoded, _ := json.Marshal(bindings)
	return k.Connection + "|" + k.Method + "|" + k.ID + "|" + k.SQL + "|" + string(encoded) + "|" + k.Appends
}

// Hashed returns the SHA-256 of the key as 64 hex characters, the default form
// in the cache. Every part is length-prefixed (8 bytes, little endian) before
// hashing, so ("ab", "c") and ("a", "bc") never collide. The Rust crate
// laravel-query-cache hashes the same way, so both produce the same value.
func (k Key) Hashed() string {
	h := sha256.New()
	part := func(s string) {
		var n [8]byte
		binary.LittleEndian.PutUint64(n[:], uint64(len(s)))
		h.Write(n[:])
		h.Write([]byte(s))
	}
	part(k.Connection)
	part(k.Method)
	part(k.ID)
	part(k.SQL)
	part(strconv.Itoa(len(k.Bindings)))
	for _, b := range k.Bindings {
		part(b)
	}
	part(k.Appends)
	return hex.EncodeToString(h.Sum(nil))
}
