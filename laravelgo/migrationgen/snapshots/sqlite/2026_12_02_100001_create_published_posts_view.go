package migrations

import (
	"context"

	"go.laravel.com/db"
)

func createPublishedPostsView(ctx context.Context) error {
	_, err := db.Unprepared(ctx, `CREATE VIEW "published_posts" as select "id", "title" from "posts" where "status" = 'published'`)
	return err
}
