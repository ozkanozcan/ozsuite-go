package migrations

import (
	"context"

	"go.laravel.com/db"
	"go.laravel.com/schema"
)

func createMainTable(ctx context.Context) error {
	if exists, err := schema.HasTable(ctx, "post_tag"); err != nil {
		return err
	} else if !exists {
		if err := schema.Create(ctx, "post_tag", func(table *schema.Blueprint) {
			table.Integer("post_id")
			table.String("tag_name")

			table.Primary("post_id", "tag_name")
		}); err != nil {
			return err
		}
	}

	if exists, err := schema.HasTable(ctx, "posts"); err != nil {
		return err
	} else if !exists {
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
		if _, err := db.Unprepared(ctx, `CREATE INDEX "posts_lower_title" on "posts" (lower("title"))`); err != nil {
			return err
		}
	}

	if exists, err := schema.HasTable(ctx, "tags"); err != nil {
		return err
	} else if !exists {
		if err := schema.Create(ctx, "tags", func(table *schema.Blueprint) {
			table.String("name").Primary()
			table.String("color").Default("#ffffff")
		}); err != nil {
			return err
		}
	}

	if exists, err := schema.HasTable(ctx, "users"); err != nil {
		return err
	} else if !exists {
		if err := schema.Create(ctx, "users", func(table *schema.Blueprint) {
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
		}); err != nil {
			return err
		}
	}

	if _, err := db.Unprepared(ctx, `CREATE VIEW "published_posts" as select "id", "title" from "posts" where "status" = 'published'`); err != nil {
		return err
	}

	if err := schema.Alter(ctx, "post_tag", func(table *schema.Blueprint) {
		table.Foreign("post_id").References("posts", "id").CascadeOnDelete().CascadeOnUpdate()
		table.Foreign("tag_name").References("tags", "name")
	}); err != nil {
		return err
	}

	return schema.Alter(ctx, "posts", func(table *schema.Blueprint) {
		table.Foreign("user_id").References("users", "id").CascadeOnDelete()
	})
}
