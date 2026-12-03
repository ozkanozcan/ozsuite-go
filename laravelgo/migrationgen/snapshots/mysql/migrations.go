// Package migrations holds the application's database migrations.
// make:migration writes each one and adds it to All.
package migrations

import "go.laravel.com/db"

// All are the application's migrations, which migrate runs in name order.
var All = []db.Migration{
	{Name: "2026_12_02_100000_create_customers_table", Run: createCustomersTable},
	{Name: "2026_12_02_100000_create_orders_table", Run: createOrdersTable},
	{Name: "2026_12_02_100001_create_paid_orders_view", Run: createPaidOrdersView},
	{Name: "2026_12_02_100002_create_archive_orders_proc", Run: createArchiveOrdersProc},
	{Name: "2026_12_02_100003_add_foreign_keys_to_orders_table", Run: addForeignKeysToOrdersTable},
}
