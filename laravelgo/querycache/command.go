package querycache

import (
	"context"
	"errors"
	"flag"
	"strings"

	laravel "go.laravel.com"
	"go.laravel.com/console"
)

// flushCommand is query-cache:flush.
type flushCommand struct {
	store string
}

// Name implements laravel.Command.
func (*flushCommand) Name() string { return "query-cache:flush" }

// Description implements laravel.Command.
func (*flushCommand) Description() string {
	return "Flush the query cache entries that carry the given tags"
}

// Flags implements the optional flags method.
func (c *flushCommand) Flags(flags *flag.FlagSet) {
	flags.StringVar(&c.store, "store", "", "The cache `store` to flush, instead of the configured one")
}

// Arguments implements the optional arguments method.
func (*flushCommand) Arguments() []laravel.Argument {
	return []laravel.Argument{{
		Name:        "TAGS",
		Description: "The tags to flush. A model's tag is its type name, such as Post",
		Required:    true,
		Many:        true,
	}}
}

// Run implements laravel.Command.
func (c *flushCommand) Run(ctx context.Context, out *console.Console) error {
	tags := out.Args
	if len(tags) == 0 {
		return errors.New("pass at least one tag to flush")
	}
	n, err := flushIn(ctx, c.store, tags)
	if err != nil {
		return err
	}
	out.Successf("Flushed %d query cache tag(s): %s.", n, strings.Join(tags, ", "))
	return nil
}
