-- name: SaveAnalysis :exec
INSERT OR REPLACE INTO game_analyses (id, game_id, accuracy, centipawn_loss, estimated_rating, analysis_json, created_at)
VALUES (?, ?, ?, ?, ?, ?, ?);

-- name: GetAnalysis :one
SELECT * FROM game_analyses WHERE game_id = ?;
