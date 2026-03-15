-- name: SaveChatMessage :exec
INSERT INTO chat_messages (game_id, seq, role, content, created_at) VALUES (?, ?, ?, ?, ?);

-- name: GetChatMessages :many
SELECT seq, role, content, created_at FROM chat_messages WHERE game_id = ? ORDER BY seq;
