// Package migrations holds the application's database migrations.
// make:migration writes each one and adds it to All.
package migrations

import "go.laravel.com/db"

// All are the application's migrations, which migrate runs in name order.
var All = []db.Migration{
	{Name: "2026_12_02_100000_create_post_tag_table", Run: createPostTagTable},
	{Name: "2026_12_02_100000_create_posts_table", Run: createPostsTable},
	{Name: "2026_12_02_100000_create_tags_table", Run: createTagsTable},
	{Name: "2026_12_02_100000_create_users_table", Run: createUsersTable},
	{Name: "2026_12_02_100001_create_published_posts_view", Run: createPublishedPostsView},
	{Name: "2026_12_02_100003_add_foreign_keys_to_post_tag_table", Run: addForeignKeysToPostTagTable},
	{Name: "2026_12_02_100003_add_foreign_keys_to_posts_table", Run: addForeignKeysToPostsTable},
}
