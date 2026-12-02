package slug

import (
	"context"
	"fmt"
	"strconv"
	"strings"
)

// maxProbes bounds the exists-based search for a free suffix.
const maxProbes = 10000

// ExistsFunc reports whether a candidate slug is already taken. A database
// implementation runs one cheap query per call, for example
// SELECT 1 FROM posts WHERE slug = ?.
type ExistsFunc func(ctx context.Context, candidate string) (bool, error)

// SimilarFunc returns the existing slugs that equal base or start with base
// followed by separator. A database answers this with a single query
// (slug = base OR slug LIKE 'base-%'). Returning more slugs than that is
// harmless; returning fewer can produce duplicates.
type SimilarFunc func(ctx context.Context, base, separator string) ([]string, error)

// ExistsIn returns an ExistsFunc over a fixed set of slugs, for tests and
// small in-memory sets.
func ExistsIn(existing ...string) ExistsFunc {
	set := make(map[string]struct{}, len(existing))
	for _, e := range existing {
		set[e] = struct{}{}
	}
	return func(_ context.Context, candidate string) (bool, error) {
		_, ok := set[candidate]
		return ok, nil
	}
}

// SimilarIn returns a SimilarFunc over a fixed set of slugs, for tests and
// small in-memory sets.
func SimilarIn(existing ...string) SimilarFunc {
	return func(_ context.Context, base, separator string) ([]string, error) {
		prefix := base + separator
		var out []string
		for _, e := range existing {
			if e == base || strings.HasPrefix(e, prefix) {
				out = append(out, e)
			}
		}
		return out, nil
	}
}

// Unique slugifies text, then makes the result unique with exists. A free
// slug is returned as it is; a taken or reserved one gets the first free
// suffix: "post", "post-2", "post-3". Gaps are filled: if "post" and "post-3"
// exist, the answer is "post-2". Use UniqueSimilar to continue after the
// highest suffix instead, in one lookup.
//
// It returns ErrEmptySlug when text has nothing to build a slug from, and an
// error wrapping ErrLookup when exists fails. The suffix is not counted in
// Options.MaxLength: leave a few characters of room in the column.
func (s *Slugifier) Unique(ctx context.Context, text string, exists ExistsFunc) (string, error) {
	return s.MakeUnique(ctx, s.Slugify(text), exists)
}

// UniqueParts is like Unique for several source values joined with a space.
func (s *Slugifier) UniqueParts(ctx context.Context, exists ExistsFunc, parts ...string) (string, error) {
	return s.MakeUnique(ctx, s.SlugifyParts(parts...), exists)
}

// MakeUnique makes an already built base slug unique with exists. The base is
// not slugified again. See Unique.
func (s *Slugifier) MakeUnique(ctx context.Context, base string, exists ExistsFunc) (string, error) {
	if base == "" {
		return "", ErrEmptySlug
	}

	check := func(candidate string) (bool, error) {
		if s.opts.isReserved(candidate) {
			return true, nil
		}
		taken, err := exists(ctx, candidate)
		if err != nil {
			return false, fmt.Errorf("%w: %w", ErrLookup, err)
		}
		return taken, nil
	}

	taken, err := check(base)
	if err != nil {
		return "", err
	}
	if !taken {
		return base, nil
	}

	sep := s.opts.suffixSeparator()
	if s.opts.Suffix != nil {
		candidate := base + sep + s.opts.Suffix(SuffixContext{Base: base, Separator: sep, FirstSuffix: s.opts.firstSuffix()})
		taken, err := check(candidate)
		if err != nil {
			return "", err
		}
		if taken {
			return "", fmt.Errorf("%w: %q", ErrSuffixTaken, candidate)
		}
		return candidate, nil
	}

	number := s.opts.firstSuffix()
	for i := 0; i < maxProbes; i++ {
		if err := ctx.Err(); err != nil {
			return "", err
		}
		candidate := base + sep + strconv.Itoa(number+i)
		taken, err := check(candidate)
		if err != nil {
			return "", err
		}
		if !taken {
			return candidate, nil
		}
	}
	return "", fmt.Errorf("%w: tried %d suffixes after %q", ErrSuffixExhausted, maxProbes, base)
}

// UniqueSimilar slugifies text, then makes the result unique with similar,
// which is called once. A free base is returned as it is, even when
// "post-2" exists. Otherwise the suffix is one more than the highest numeric
// suffix in use (never below Options.FirstSuffix), like the PHP packages.
//
// It returns ErrEmptySlug when text has nothing to build a slug from, and an
// error wrapping ErrLookup when similar fails.
func (s *Slugifier) UniqueSimilar(ctx context.Context, text string, similar SimilarFunc) (string, error) {
	return s.MakeUniqueSimilar(ctx, s.Slugify(text), similar)
}

// UniqueSimilarParts is like UniqueSimilar for several source values joined
// with a space.
func (s *Slugifier) UniqueSimilarParts(ctx context.Context, similar SimilarFunc, parts ...string) (string, error) {
	return s.MakeUniqueSimilar(ctx, s.SlugifyParts(parts...), similar)
}

// MakeUniqueSimilar makes an already built base slug unique with similar. The
// base is not slugified again. See UniqueSimilar.
func (s *Slugifier) MakeUniqueSimilar(ctx context.Context, base string, similar SimilarFunc) (string, error) {
	if base == "" {
		return "", ErrEmptySlug
	}

	sep := s.opts.suffixSeparator()
	existing, err := similar(ctx, base, sep)
	if err != nil {
		return "", fmt.Errorf("%w: %w", ErrLookup, err)
	}
	set := make(map[string]struct{}, len(existing))
	for _, e := range existing {
		set[e] = struct{}{}
	}

	_, baseTaken := set[base]
	if !baseTaken && !s.opts.isReserved(base) {
		return base, nil
	}

	if s.opts.Suffix != nil {
		candidate := base + sep + s.opts.Suffix(SuffixContext{
			Base: base, Separator: sep, Similar: existing, FirstSuffix: s.opts.firstSuffix(),
		})
		if _, taken := set[candidate]; taken || s.opts.isReserved(candidate) {
			return "", fmt.Errorf("%w: %q", ErrSuffixTaken, candidate)
		}
		return candidate, nil
	}

	prefix := base + sep
	number := uint64(s.opts.firstSuffix())
	for _, e := range existing {
		rest, ok := strings.CutPrefix(e, prefix)
		if !ok || rest == "" || strings.Trim(rest, "0123456789") != "" {
			continue
		}
		if n, err := strconv.ParseUint(rest, 10, 64); err == nil && n < ^uint64(0) && n+1 > number {
			number = n + 1
		}
	}
	for ; ; number++ {
		candidate := prefix + strconv.FormatUint(number, 10)
		if _, taken := set[candidate]; !taken && !s.opts.isReserved(candidate) {
			return candidate, nil
		}
	}
}
