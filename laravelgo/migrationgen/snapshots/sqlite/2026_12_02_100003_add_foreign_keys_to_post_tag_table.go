package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func addForeignKeysToPostTagTable(ctx context.Context) error {
	return schema.Alter(ctx, "post_tag", func(table *schema.Blueprint) {
		table.Foreign("post_id").References("posts", "id").CascadeOnDelete().CascadeOnUpdate()
		table.Foreign("tag_name").References("tags", "name")
	})
}
