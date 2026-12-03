package migrations

import (
	"context"

	"go.laravel.com/db"
)

func createTouchAccountProc(ctx context.Context) error {
	_, err := db.Unprepared(ctx, `CREATE OR REPLACE PROCEDURE public.touch_account(IN account bigint)
 LANGUAGE sql
AS $procedure$UPDATE accounts SET updated_at = now() WHERE id = account$procedure$`)
	return err
}
