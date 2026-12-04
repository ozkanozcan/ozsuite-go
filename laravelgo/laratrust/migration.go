package laratrust

import (
	"context"
	"fmt"

	core "github.com/ozkanozcan/ozsuite-go/laratrust"
	"go.laravel.com/db"
	"go.laravel.com/schema"
)

// MigrationName is the name of the migration the package registers.
const MigrationName = "2026_12_03_000001_create_laratrust_tables"

// migration creates the six Laratrust tables with the table and column names
// (and the teams switch) of the settings, like the migration
// `php artisan laratrust:migration` writes for the PHP package.
func migration(settings core.Settings) db.Migration {
	return db.Migration{Name: MigrationName, Run: func(ctx context.Context) error {
		t, k, teams := settings.Tables, settings.ForeignKeys, settings.Teams
		base := func(table *db.Blueprint) {
			table.ID()
			table.String("name").Unique()
			table.String("display_name").Nullable()
			table.String("description").Nullable()
			table.Timestamps()
		}
		steps := []struct {
			name   string
			define func(*db.Blueprint)
		}{
			{t.Roles, base},
			{t.Permissions, base},
		}
		if teams {
			steps = append(steps, struct {
				name   string
				define func(*db.Blueprint)
			}{t.Teams, base})
		}
		pivot := func(table *db.Blueprint, key, parent string) {
			table.ForeignID(key).Constrained().References(parent, "id").CascadeOnUpdate().CascadeOnDelete()
			table.ForeignID(k.User)
			table.String("user_type")
			if teams {
				table.ForeignID(k.Team).Nullable().Constrained().References(t.Teams, "id").CascadeOnUpdate().CascadeOnDelete()
				table.Unique(k.User, key, "user_type", k.Team)
			} else {
				table.Primary(k.User, key, "user_type")
			}
		}
		steps = append(steps,
			struct {
				name   string
				define func(*db.Blueprint)
			}{t.RoleUser, func(table *db.Blueprint) { pivot(table, k.Role, t.Roles) }},
			struct {
				name   string
				define func(*db.Blueprint)
			}{t.PermissionUser, func(table *db.Blueprint) { pivot(table, k.Permission, t.Permissions) }},
			struct {
				name   string
				define func(*db.Blueprint)
			}{t.PermissionRole, func(table *db.Blueprint) {
				table.ForeignID(k.Permission).Constrained().References(t.Permissions, "id").CascadeOnUpdate().CascadeOnDelete()
				table.ForeignID(k.Role).Constrained().References(t.Roles, "id").CascadeOnUpdate().CascadeOnDelete()
				table.Primary(k.Permission, k.Role)
			}},
		)
		for _, step := range steps {
			if err := schema.Create(ctx, step.name, step.define); err != nil {
				return fmt.Errorf("laratrust: create %s: %w", step.name, err)
			}
		}
		return nil
	}}
}
