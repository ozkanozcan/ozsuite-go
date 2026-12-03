package migrations

import (
	"context"

	"go.laravel.com/db"
	"go.laravel.com/schema"
)

func createPostsTable(ctx context.Context) error {
	if err := schema.Create(ctx, "posts", func(table *schema.Blueprint) {
		table.ID()
		table.Integer("user_id")
		table.String("title")
		table.String("slug").Unique()
		table.Enum("status", "draft", "published").Default("draft")
		table.Text("body").Nullable()
		table.Integer("views").Default(0)
		table.Integer("views_doubled").VirtualAs(`"views" * 2`)
		table.Float("rating").Nullable()
		table.Float("score").Default(1.5)
		table.Timestamp("published_at").Nullable().UseCurrent()
		table.SoftDeletes()
		table.Timestamps()

		table.Index("title").Name("posts_title_lookup")
		table.Index("user_id", "published_at")
	}); err != nil {
		return err
	}

	_, err := db.Unprepared(ctx, `CREATE INDEX "posts_lower_title" on "posts" (lower("title"))`)
	return err
}
