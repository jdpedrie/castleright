-- name: GetProfile :one
SELECT * FROM player_profiles WHERE id = ?;

-- name: CreateProfile :exec
INSERT INTO player_profiles (id, created_at, updated_at) VALUES (?, ?, ?);

-- name: UpdateProfile :exec
UPDATE player_profiles
SET display_name = ?, estimated_rating = ?, games_played = ?,
    stats_json = ?, patterns_json = ?, priorities_json = ?,
    rating_history_json = ?, updated_at = ?
WHERE id = ?;

-- name: UpdateProfileInstructions :exec
UPDATE player_profiles SET instructions = ?, updated_at = ? WHERE id = ?;

-- name: UpdateDisplayName :exec
UPDATE player_profiles SET display_name = ?, updated_at = ? WHERE id = ?;
