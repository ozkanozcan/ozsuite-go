package migrations

import (
	"context"

	"go.laravel.com/db"
	"go.laravel.com/schema"
)

func createOrdersTable(ctx context.Context) error {
	return schema.Create(ctx, "orders", func(table *schema.Blueprint) {
		table.Charset("utf8mb4")
		table.Collation("utf8mb4_unicode_ci")

		table.BigInteger("id").AutoIncrement()
		table.Integer("customer_id").Unsigned()
		table.Char("reference").Length(12).Charset("utf8mb4").Collation("utf8mb4_unicode_ci")
		table.Enum("status", "new", "paid", "shipped").Charset("utf8mb4").Collation("utf8mb4_unicode_ci").Default("new")
		table.Set("flags", "gift", "rush").Charset("utf8mb4").Collation("utf8mb4_unicode_ci").Nullable()
		table.Decimal("total", 10, 2).Default("0.00")
		table.Float("weight").Precision(24).Nullable()
		table.Boolean("paid").Default(false)
		table.Binary("token").Length(16).Fixed().Nullable()
		table.DateTime("placed_at").Precision(3).UseCurrent().UseCurrentOnUpdate()
		table.String("code").Length(20).Charset("utf8mb4").Collation("utf8mb4_unicode_ci").Nullable().Default(db.Raw("(lower(_utf8mb4'ABC'))"))
		table.BigInteger("total_cents").StoredAs("(`total` * 100)")
		table.Year("year").Nullable()
		table.JSON("meta").Nullable()

		table.Index("customer_id").Name("orders_customer_id_foreign")
		table.Unique("reference", "status")
		table.Index("code").Name("orders_code_hash").Algorithm("hash")
		table.FullText("status").Name("status")
		table.Index("code").Name("orders_code_prefix")
	})
}
