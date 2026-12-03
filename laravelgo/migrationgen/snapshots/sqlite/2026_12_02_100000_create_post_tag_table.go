package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func createPostTagTable(ctx context.Context) error {
	return schema.Create(ctx, "post_tag", func(table *schema.Blueprint) {
		table.Integer("post_id")
		table.String("tag_name")

		table.Primary("post_id", "tag_name")
	})
}
