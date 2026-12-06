package migrations

import "go.laravel.com/db"

var All = []db.Migration{
	{Name: "2026_12_06_000000_create_hub_tables", Run: createHubTables},
}
