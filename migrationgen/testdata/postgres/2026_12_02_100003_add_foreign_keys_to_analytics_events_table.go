package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func addForeignKeysToAnalyticsEventsTable(ctx context.Context) error {
	return schema.Alter(ctx, "analytics.events", func(table *schema.Blueprint) {
		table.Foreign("account_id").References("accounts", "id").Name("events_account_id_foreign").NullOnDelete().CascadeOnUpdate()
	})
}
