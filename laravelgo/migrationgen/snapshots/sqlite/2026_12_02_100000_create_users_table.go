package migrations

import (
	"context"

	"go.laravel.com/db"
	"go.laravel.com/schema"
)

func createUsersTable(ctx context.Context) error {
	return schema.Create(ctx, "users", func(table *schema.Blueprint) {
		table.ID()
		table.String("name")
		table.String("email").Unique()
		table.Timestamp("email_verified_at").Nullable()
		table.String("password")
		table.Boolean("is_admin").Default(false)
		table.Decimal("balance", 8, 2).Default(0)
		table.Text("settings").Nullable()
		table.String("code").Nullable().Default(db.Raw("(lower('ABC'))"))
		table.Timestamps()
	})
}
