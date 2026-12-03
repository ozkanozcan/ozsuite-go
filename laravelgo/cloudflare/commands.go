package cloudflare

import (
	"context"
	"fmt"

	"go.laravel.com/console"
)

// reloadCommand is cloudflare:reload.
type reloadCommand struct{ service *Service }

func (*reloadCommand) Name() string        { return "cloudflare:reload" }
func (*reloadCommand) Description() string { return "Reload trust proxies IPs and store in cache." }

func (c *reloadCommand) Run(ctx context.Context, out *console.Console) error {
	if c.service == nil {
		return errNotRegistered
	}
	if !c.service.Enabled() {
		return nil
	}

	if _, err := c.service.Reload(ctx); err != nil {
		return fmt.Errorf("could not reload Cloudflare's IP blocks: %w", err)
	}
	out.Info("Cloudflare's IP blocks have been reloaded.")

	return nil
}

// viewCommand is cloudflare:view.
type viewCommand struct{ service *Service }

func (*viewCommand) Name() string        { return "cloudflare:view" }
func (*viewCommand) Description() string { return "View list of trust proxies IPs stored in cache." }

func (c *viewCommand) Run(ctx context.Context, out *console.Console) error {
	if c.service == nil {
		return errNotRegistered
	}

	proxies, _, err := c.service.Cached(ctx)
	if err != nil {
		return fmt.Errorf("could not read Cloudflare's IP blocks from the cache: %w", err)
	}

	rows := make([][]string, 0, len(proxies))
	for _, proxy := range proxies {
		rows = append(rows, []string{proxy})
	}
	out.Table([]string{"Address"}, rows)

	return nil
}
