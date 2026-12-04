package geocoder

import (
	"context"
	"log/slog"
)

// Chain asks its providers in order and returns the first non-empty answer.
//
// A provider that fails is logged and skipped, like the Chain provider of
// the PHP library. When every provider failed (none answered, not even with
// an empty list) the chain returns a *ChainError instead of pretending nothing
// was found; when at least one answered with an empty list the result is empty.
type Chain struct {
	providers []Provider
	logger    *slog.Logger
}

// NewChain returns a chain of providers, asked in this order. A nil logger
// uses slog.Default().
func NewChain(logger *slog.Logger, providers ...Provider) *Chain {
	if logger == nil {
		logger = slog.Default()
	}

	return &Chain{providers: providers, logger: logger}
}

// Name returns "chain".
func (c *Chain) Name() string { return ProviderChain }

// ProviderNames returns the names of the providers, in order.
func (c *Chain) ProviderNames() []string {
	names := make([]string, len(c.providers))
	for i, p := range c.providers {
		names[i] = p.Name()
	}

	return names
}

// Geocode implements Provider.
func (c *Chain) Geocode(ctx context.Context, query GeocodeQuery) ([]Address, error) {
	return c.run(ctx, "geocoding", func(p Provider) ([]Address, error) { return p.Geocode(ctx, query) })
}

// Reverse implements Provider.
func (c *Chain) Reverse(ctx context.Context, query ReverseQuery) ([]Address, error) {
	return c.run(ctx, "reverse geocoding", func(p Provider) ([]Address, error) { return p.Reverse(ctx, query) })
}

func (c *Chain) run(ctx context.Context, what string, ask func(Provider) ([]Address, error)) ([]Address, error) {
	var failures []*ProviderError
	answered := false

	for _, p := range c.providers {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		results, err := ask(p)
		switch {
		case err != nil:
			c.logger.WarnContext(ctx, what+" provider failed, trying the next one", "provider", p.Name(), "error", err)
			failures = append(failures, &ProviderError{Provider: p.Name(), Err: err})
		case len(results) > 0:
			return results, nil
		default:
			answered = true
		}
	}

	if answered || len(failures) == 0 {
		return nil, nil
	}

	return nil, &ChainError{Failures: failures}
}
