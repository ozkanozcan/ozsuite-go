// Package slug builds URL slugs: transliteration that is correct for
// Turkish, German and Cyrillic text, optional Unicode slugs, length limits,
// reserved words and unique slugs (post, post-2, post-3).
//
// It uses only the standard library and does not need a web framework or a
// database. It is the Go counterpart of the laravel-slug Rust crate and of
// the PHP packages spatie/laravel-sluggable and cviebrock/eloquent-sluggable
// (the slug engine and the uniqueness logic; model integration lives in the
// laravelgo/slug adapter).
//
//	s, _ := slug.New(slug.Options{Locale: slug.LocaleTurkish, MaxLength: 40})
//	s.Slugify("İstanbul'da Çarşı, Şeker ve Öğüt") // istanbulda-carsi-seker-ve-ogut
//
// Uniqueness goes through a callback, so any store works:
//
//	slugStr, err := s.Unique(ctx, title, func(ctx context.Context, candidate string) (bool, error) {
//		return repo.SlugExists(ctx, candidate)
//	})
//
// It is a community package, not an official Laravel package.
package slug
