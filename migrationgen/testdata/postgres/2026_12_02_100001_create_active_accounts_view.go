package migrations

import (
	"context"

	"go.laravel.com/db"
)

func createActiveAccountsView(ctx context.Context) error {
	_, err := db.Unprepared(ctx, `CREATE VIEW "active_accounts" AS SELECT id,
    handle
   FROM accounts
  WHERE (deleted_at IS NULL)`)
	return err
}
