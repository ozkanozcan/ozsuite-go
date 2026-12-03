package migrations

import (
	"context"

	"go.laravel.com/db"
)

func createPaidOrdersView(ctx context.Context) error {
	_, err := db.Unprepared(ctx, "CREATE VIEW `paid_orders` AS select `orders`.`id` AS `id` from `orders` where (`orders`.`paid` = 1)")
	return err
}
