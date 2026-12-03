package migrations

import (
	"context"

	"go.laravel.com/db"
)

func addForeignKeysToOrdersTable(ctx context.Context) error {
	_, err := db.Unprepared(ctx, "ALTER TABLE `orders` ADD CONSTRAINT `orders_customer_id_foreign` FOREIGN KEY (`customer_id`) REFERENCES `customers` (`id`) ON DELETE RESTRICT ON UPDATE SET DEFAULT")
	return err
}
