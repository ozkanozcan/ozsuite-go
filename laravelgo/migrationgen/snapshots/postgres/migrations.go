// Package migrations holds the application's database migrations.
// make:migration writes each one and adds it to All.
package migrations

import "go.laravel.com/db"

// All are the application's migrations, which migrate runs in name order.
var All = []db.Migration{
	{Name: "2026_12_02_100000_create_accounts_table", Run: createAccountsTable},
	{Name: "2026_12_02_100000_create_analytics_events_table", Run: createAnalyticsEventsTable},
	{Name: "2026_12_02_100001_create_active_accounts_view", Run: createActiveAccountsView},
	{Name: "2026_12_02_100002_create_touch_account_proc", Run: createTouchAccountProc},
	{Name: "2026_12_02_100003_add_foreign_keys_to_analytics_events_table", Run: addForeignKeysToAnalyticsEventsTable},
}
