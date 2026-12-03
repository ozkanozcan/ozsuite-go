package migrations

import (
	"context"

	"go.laravel.com/db"
)

func createArchiveOrdersProc(ctx context.Context) error {
	_, err := db.Unprepared(ctx, `CREATE PROCEDURE `+"`"+`archive_orders`+"`"+`(in days int)
BEGIN
  DELETE FROM orders WHERE placed_at < NOW() - INTERVAL days DAY;
END`)
	return err
}
