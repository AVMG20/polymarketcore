package migrations

import "go.laravel.com/db"

var All = []db.Migration{
	{Name: "2026_12_06_000000_create_hub_tables", Run: createHubTables},
	{Name: "2026_12_25_120000_add_video_to_games", Run: addVideoToGames},
	{Name: "2026_12_26_140000_add_manifest_to_games", Run: addManifestToGames},
	{Name: "2026_12_31_120000_create_game_feedback_tables", Run: createGameFeedbackTables},
	{Name: "2026_12_31_150000_create_notifications_table", Run: createNotificationsTable},
	{Name: "2026_12_31_180000_add_outcomes_to_feedback", Run: addOutcomesToFeedback},
}
