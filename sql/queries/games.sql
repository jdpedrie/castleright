-- name: CreateGame :one
INSERT INTO games (id, player_id, player_color, status, created_at, updated_at)
VALUES (?, ?, ?, ?, ?, ?)
RETURNING *;

-- name: GetGame :one
SELECT * FROM games WHERE id = ?;

-- name: ListGames :many
SELECT * FROM games WHERE player_id = ? ORDER BY created_at DESC LIMIT ?;

-- name: UpdateGameStatus :exec
UPDATE games SET status = ?, result = ?, focus_area = ?, session_id = ?, updated_at = ?, finished_at = ? WHERE id = ?;

-- name: UpdateGamePGN :exec
UPDATE games SET pgn = ?, updated_at = ? WHERE id = ?;

-- name: UpdateGameTitle :exec
UPDATE games SET title = ?, updated_at = ? WHERE id = ?;
