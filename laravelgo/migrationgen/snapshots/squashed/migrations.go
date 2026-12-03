// Package migrations holds the application's database migrations.
// make:migration writes each one and adds it to All.
package migrations

import "go.laravel.com/db"

// All are the application's migrations, which migrate runs in name order.
var All = []db.Migration{
	{Name: "2026_12_02_100000_create_main_table", Run: createMainTable},
}
