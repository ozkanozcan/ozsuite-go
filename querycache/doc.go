// Package querycache caches query results: the framework-independent core of
// the Go counterpart of rennokki/laravel-eloquent-query-cache (Apache-2.0,
// created by Alex Renoki). It builds cache keys, emulates cache tags on any
// store and remembers results in any [Backend].
//
// It is a community package, not an official Laravel package. The Laravel Go
// adapter (github.com/ozkanozcan/ozsuite-go/laravelgo/querycache) wraps the
// framework's model queries on top of it.
//
//	c := querycache.New(querycache.NewMemoryBackend()).
//		CacheFor(querycache.Minutes(10)).
//		CacheBaseTags("posts")
//
//	key := querycache.Key{Connection: "app", Method: "get", SQL: "select * from posts"}
//	posts, err := querycache.Remember(ctx, c, key, loadPosts)
//
//	// Something changed: forget everything tagged "posts".
//	_, err = c.FlushQueryCache(ctx)
//
// Tags work on every backend. Like Laravel's tagged cache, each tag has a
// random id kept in the backend, an entry is stored under a hash of the ids
// of its tags, and flushing a tag replaces its id, which orphans every entry
// that carried the tag.
package querycache
