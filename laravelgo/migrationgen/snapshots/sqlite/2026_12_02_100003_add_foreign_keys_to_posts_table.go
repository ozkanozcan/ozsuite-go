package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func addForeignKeysToPostsTable(ctx context.Context) error {
	return schema.Alter(ctx, "posts", func(table *schema.Blueprint) {
		table.Foreign("user_id").References("users", "id").CascadeOnDelete()
	})
}
