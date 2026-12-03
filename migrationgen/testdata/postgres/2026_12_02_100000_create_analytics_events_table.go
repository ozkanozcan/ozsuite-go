package migrations

import (
	"context"

	"go.laravel.com/db"
	"go.laravel.com/schema"
)

func createAnalyticsEventsTable(ctx context.Context) error {
	return schema.Create(ctx, "analytics.events", func(table *schema.Blueprint) {
		table.Comment("Raw event stream")

		table.Increments("id")
		table.BigInteger("account_id")
		table.Text("name")
		table.JSON("payload").Nullable()
		table.Timestamp("happened_at").UseCurrent()
		table.Double("score").Default(0.5)
		table.Float("ratio").Precision(24).Nullable()
		table.Boolean("flag").Default(true)
		table.Text("pattern").Nullable().Default("{a,b}?")
		table.Text("path").Nullable().Default(db.Raw("concat('/', 'x?')"))

		table.Index("account_id", "happened_at").Name("events_account_id_happened_at_index")
		table.Index("name").Name("events_name_hash").Algorithm("hash")
	})
}
