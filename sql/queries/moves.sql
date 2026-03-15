-- name: SaveMove :exec
INSERT INTO moves (game_id, seq, move_num, side, uci, san, fen, eval, best_move, reasoning, public_commentary, private_commentary, created_at)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?);

-- name: GetMoves :many
SELECT seq, move_num, side, uci, san, fen, eval, best_move, reasoning, public_commentary, private_commentary, created_at
FROM moves WHERE game_id = ? ORDER BY seq;
