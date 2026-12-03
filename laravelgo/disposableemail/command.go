package disposableemail

import (
	"context"

	"go.laravel.com/console"
)

const updateCommandName = "disposable:update"

// updateCommand is disposable:update: it fetches the sources and stores the
// merged list.
type updateCommand struct {
	pkg *Package
}

// Name implements laravel.Command.
func (*updateCommand) Name() string { return updateCommandName }

// Description implements laravel.Command.
func (*updateCommand) Description() string {
	return "Updates to the latest disposable email domains list"
}

// Run implements laravel.Command.
func (c *updateCommand) Run(ctx context.Context, out *console.Console) error {
	out.Info("Fetching from source...")

	report, err := c.pkg.Update(ctx)
	if err != nil {
		return err
	}
	out.Successf("Disposable domains list updated successfully (%d domains, stored in %s).", report.Domains, report.Path)

	return nil
}
