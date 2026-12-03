package migrations

import (
	"context"

	"go.laravel.com/db"
	"go.laravel.com/schema"
)

func createCustomersTable(ctx context.Context) error {
	if err := schema.Create(ctx, "customers", func(table *schema.Blueprint) {
		table.Charset("utf8mb4")
		table.Collation("utf8mb4_unicode_ci")
		table.Comment("People who buy")

		table.Increments("id")
		table.String("email").Length(191).Charset("utf8mb4").Collation("utf8mb4_bin").Unique()
		table.String("name").Length(100).Charset("utf8mb4").Collation("utf8mb4_unicode_ci").Comment("Full name")
		table.MediumText("notes").Charset("utf8mb4").Collation("utf8mb4_unicode_ci").Nullable()
		table.Timestamp("created_at").Precision(0).Nullable()
		table.Timestamp("updated_at").Precision(0).Nullable()
	}); err != nil {
		return err
	}

	if _, err := db.Unprepared(ctx, "ALTER TABLE `customers` ADD COLUMN `location` point COMMENT 'Where they live'"); err != nil {
		return err
	}

	return schema.Alter(ctx, "customers", func(table *schema.Blueprint) {
		table.SpatialIndex("location").Name("customers_location_index")
	})
}
