package migrations

import (
	"context"

	"go.laravel.com/db"
	"go.laravel.com/schema"
)

func createAccountsTable(ctx context.Context) error {
	if err := schema.Create(ctx, "accounts", func(table *schema.Blueprint) {
		table.ID()
		table.UUID("uuid").Default(db.Raw("gen_random_uuid()")).Unique()
		table.String("handle").Length(40)
		table.Enum("plan", "free", "pro").Default("free")
		table.JSONB("settings").Default("{}")
		table.Decimal("balance", 12, 4).Default(0)
		table.TimeTZ("opens_at").Precision(0).Nullable()
		table.Vector("embedding", 3).Nullable()
		table.RememberToken()
		table.Timestamp("created_at").Precision(0).Nullable()
		table.Timestamp("updated_at").Precision(0).Nullable()
		table.Timestamp("deleted_at").Precision(0).Nullable()
		table.Text("handle_lower").StoredAs("lower((handle)::text)")

		table.Index("settings").Algorithm("gin")
	}); err != nil {
		return err
	}

	if _, err := db.Unprepared(ctx, `ALTER TABLE "accounts" ADD COLUMN "mood" mood`); err != nil {
		return err
	}

	if _, err := db.Unprepared(ctx, `ALTER TABLE "accounts" ADD COLUMN "ip" inet`); err != nil {
		return err
	}

	if _, err := db.Unprepared(ctx, `COMMENT ON COLUMN "accounts"."ip" IS 'Last login address'`); err != nil {
		return err
	}

	if _, err := db.Unprepared(ctx, `ALTER TABLE "accounts" ADD COLUMN "synced_at" timestamp with time zone DEFAULT now()`); err != nil {
		return err
	}

	if _, err := db.Unprepared(ctx, `ALTER TABLE "accounts" ADD COLUMN "tags" text[] NOT NULL DEFAULT '{}'::text[]`); err != nil {
		return err
	}

	if err := schema.Alter(ctx, "accounts", func(table *schema.Blueprint) {
		table.Index("tags").Algorithm("gin")
	}); err != nil {
		return err
	}

	_, err := db.Unprepared(ctx, `CREATE INDEX accounts_active_handle ON public.accounts USING btree (handle) WHERE (deleted_at IS NULL)`)
	return err
}
