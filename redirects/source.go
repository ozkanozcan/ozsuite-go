package redirects

import (
	"context"
	"sort"
	"strings"
	"sync"
)

// Source looks up the active redirect rule of a request path. Implement it on
// top of a database, a file or a remote service; MemorySource is the built-in
// one.
type Source interface {
	// Find returns the active rule that matches path, which is already
	// normalized with NormalizePath: the rule whose From equals it or, when
	// From is a pattern, matches it (see ParsePattern). The Redirector
	// captures the parameters again from the returned rule's From. found is
	// false when there is none. A disabled rule is never returned.
	Find(ctx context.Context, path string) (rule Rule, found bool, err error)
}

// HitCounter is an optional interface of a Source. The Redirector calls Hit
// every time one of the source's rules redirected a request.
type HitCounter interface {
	// Hit counts one use of rule.
	Hit(ctx context.Context, rule Rule) error
}

// MemorySource is a Source that keeps its rules in memory. It counts hits and
// is safe for concurrent use. The zero value is ready to use.
type MemorySource struct {
	mu    sync.RWMutex
	rules map[string]Rule
	hits  map[string]int64
	// patterns holds the compiled pattern rules, most specific first.
	patterns []patternRule
}

type patternRule struct {
	pat  *Pattern
	rule Rule
}

// NewMemorySource returns a source holding rules. It returns the first
// validation error of Rule.Validate.
func NewMemorySource(rules ...Rule) (*MemorySource, error) {
	s := &MemorySource{}
	for _, rule := range rules {
		if err := s.Set(rule); err != nil {
			return nil, err
		}
	}

	return s, nil
}

// Set validates rule and stores it, replacing a rule with the same From. The
// hit counter of a replaced rule is kept.
func (s *MemorySource) Set(rule Rule) error {
	if err := rule.Validate(); err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.rules == nil {
		s.rules = map[string]Rule{}
	}
	s.rules[rule.From] = rule
	s.rebuild()

	return nil
}

// Delete removes the rule with this From and its hit counter.
func (s *MemorySource) Delete(from string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.rules, from)
	delete(s.hits, from)
	s.rebuild()
}

// rebuild recompiles the pattern rules. The caller holds the write lock.
func (s *MemorySource) rebuild() {
	s.patterns = s.patterns[:0]
	for _, r := range s.rules {
		if !IsPattern(r.From) {
			continue
		}
		if pat, err := ParsePattern(r.From); err == nil {
			s.patterns = append(s.patterns, patternRule{pat: pat, rule: r})
		}
	}
	sort.Slice(s.patterns, func(i, j int) bool {
		return s.patterns[i].pat.moreSpecific(s.patterns[j].pat)
	})
}

// Rules returns a copy of all rules, disabled ones included, sorted by From.
func (s *MemorySource) Rules() []Rule {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]Rule, 0, len(s.rules))
	for _, r := range s.rules {
		out = append(out, r)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].From < out[j].From })

	return out
}

// Find implements Source.
func (s *MemorySource) Find(_ context.Context, path string) (Rule, bool, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if r, ok := s.rules[path]; ok && !IsPattern(r.From) {
		if r.Disabled {
			return Rule{}, false, nil
		}

		return r, true, nil
	}
	for _, pr := range s.patterns {
		if pr.rule.Disabled {
			continue
		}
		if _, ok := pr.pat.Match(path); ok {
			return pr.rule, true, nil
		}
	}

	return Rule{}, false, nil
}

// Hit implements HitCounter.
func (s *MemorySource) Hit(_ context.Context, rule Rule) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.hits == nil {
		s.hits = map[string]int64{}
	}
	s.hits[rule.From]++

	return nil
}

// Hits returns how many requests the rule with this From redirected.
func (s *MemorySource) Hits(from string) int64 {
	s.mu.RLock()
	defer s.mu.RUnlock()

	return s.hits[from]
}

// FindLoop follows the active rules of src starting at the target to and
// reports a loop that leads back to from, one that revisits a path, or a chain
// longer than MaxChain hops. Paths are compared with trailing slash, query
// string and fragment ignored. A rule that points at its own path is
// ErrCircular, anything longer is a *LoopError (which matches ErrLoop).
// Absolute URLs end the chain. It returns nil when there is no loop, or the
// first error src returns.
func FindLoop(ctx context.Context, src Source, from, to string) error {
	chain := []string{NormalizeRulePath(from)}
	next, ok := TargetPath(to)

	for ok {
		if strings.ContainsAny(next, "{}") {
			return nil // the target depends on the request, the chain cannot be followed
		}
		seen := false
		for _, p := range chain {
			if p == next {
				seen = true
			}
		}
		chain = append(chain, next)

		if seen || len(chain) > MaxChain+1 {
			if len(chain) == 2 {
				return wrap(ErrCircular, "from and to are identical [%s]", from)
			}

			return &LoopError{Chain: chain}
		}

		rule, found, err := src.Find(ctx, next)
		if err != nil {
			return err
		}
		if !found {
			return nil
		}
		next, ok = TargetPath(rule.To)
	}

	return nil
}
