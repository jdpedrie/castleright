package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	_ "modernc.org/sqlite"

	"github.com/jdp/chess/internal/model"
	"github.com/jdp/chess/internal/store/sqlc"
)

// SQLiteStore implements Store using SQLite via sqlc.
type SQLiteStore struct {
	db      *sql.DB
	queries *sqlc.Queries
}

var _ Store = (*SQLiteStore)(nil)

func NewSQLite(dbPath string) (*SQLiteStore, error) {
	db, err := sql.Open("sqlite", dbPath)
	if err != nil {
		return nil, fmt.Errorf("opening database: %w", err)
	}

	if _, err := db.Exec("PRAGMA journal_mode=WAL"); err != nil {
		return nil, fmt.Errorf("setting WAL mode: %w", err)
	}

	if err := runMigrations(db); err != nil {
		return nil, fmt.Errorf("running migrations: %w", err)
	}

	return &SQLiteStore{
		db:      db,
		queries: sqlc.New(db),
	}, nil
}

func (s *SQLiteStore) Close() error {
	return s.db.Close()
}

func runMigrations(db *sql.DB) error {
	_, err := db.Exec(`
		CREATE TABLE IF NOT EXISTS games (
			id TEXT PRIMARY KEY,
			player_id TEXT NOT NULL DEFAULT 'default',
			player_color TEXT NOT NULL DEFAULT 'white',
			status TEXT NOT NULL DEFAULT 'pending',
			result TEXT,
			focus_area TEXT,
			title TEXT,
			session_id TEXT,
			pgn TEXT,
			created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
			updated_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
			finished_at DATETIME
		);
		CREATE TABLE IF NOT EXISTS moves (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			game_id TEXT NOT NULL REFERENCES games(id),
			seq INTEGER NOT NULL,
			move_num INTEGER NOT NULL,
			side TEXT NOT NULL,
			uci TEXT NOT NULL,
			san TEXT NOT NULL,
			fen TEXT NOT NULL,
			eval REAL,
			best_move TEXT,
			reasoning TEXT,
			public_commentary TEXT,
			private_commentary TEXT,
			created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
		);
		CREATE INDEX IF NOT EXISTS idx_moves_game_id ON moves(game_id);
		CREATE TABLE IF NOT EXISTS player_profiles (
			id TEXT PRIMARY KEY DEFAULT 'default',
			display_name TEXT,
			estimated_rating INTEGER DEFAULT 0,
			games_played INTEGER DEFAULT 0,
			stats_json TEXT DEFAULT '{}',
			patterns_json TEXT DEFAULT '[]',
			priorities_json TEXT DEFAULT '[]',
			rating_history_json TEXT DEFAULT '[]',
			created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
			updated_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
		);
		CREATE TABLE IF NOT EXISTS game_analyses (
			id TEXT PRIMARY KEY,
			game_id TEXT NOT NULL REFERENCES games(id),
			accuracy REAL,
			centipawn_loss REAL,
			estimated_rating INTEGER,
			analysis_json TEXT NOT NULL,
			created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
		);
		CREATE INDEX IF NOT EXISTS idx_game_analyses_game_id ON game_analyses(game_id);
		CREATE TABLE IF NOT EXISTS chat_messages (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			game_id TEXT NOT NULL REFERENCES games(id),
			seq INTEGER NOT NULL,
			role TEXT NOT NULL,
			content TEXT NOT NULL,
			created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
		);
		CREATE INDEX IF NOT EXISTS idx_chat_messages_game_id ON chat_messages(game_id);
		CREATE TABLE IF NOT EXISTS coach_sessions (
			player_id TEXT PRIMARY KEY,
			session_id TEXT NOT NULL,
			updated_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
		);
	`)
	if err != nil {
		return err
	}

	// Add columns if they don't exist (migration for existing DBs).
	_, _ = db.Exec(`ALTER TABLE games ADD COLUMN title TEXT`)
	_, _ = db.Exec(`ALTER TABLE player_profiles ADD COLUMN instructions TEXT DEFAULT ''`)
	_, _ = db.Exec(`ALTER TABLE moves ADD COLUMN reasoning TEXT`)
	_, _ = db.Exec(`ALTER TABLE moves DROP COLUMN eval_delta`)

	return nil
}

// --- Games ---

func (s *SQLiteStore) CreateGame(ctx context.Context, playerID string, playerColor string) (*model.Game, error) {
	now := time.Now()
	row, err := s.queries.CreateGame(ctx, sqlc.CreateGameParams{
		ID:          uuid.New().String(),
		PlayerID:    playerID,
		PlayerColor: playerColor,
		Status:      string(model.GameStatusPending),
		CreatedAt:   now,
		UpdatedAt:   now,
	})
	if err != nil {
		return nil, fmt.Errorf("creating game: %w", err)
	}
	return gameFromRow(row), nil
}

func (s *SQLiteStore) GetGame(ctx context.Context, gameID string) (*model.Game, error) {
	row, err := s.queries.GetGame(ctx, gameID)
	if err != nil {
		return nil, fmt.Errorf("getting game: %w", err)
	}
	g := gameFromRow(row)

	moves, err := s.GetMoves(ctx, gameID)
	if err != nil {
		return nil, err
	}
	g.Moves = moves
	return g, nil
}

func (s *SQLiteStore) ListGames(ctx context.Context, playerID string, limit int) ([]model.Game, error) {
	rows, err := s.queries.ListGames(ctx, sqlc.ListGamesParams{
		PlayerID: playerID,
		Limit:    int64(limit),
	})
	if err != nil {
		return nil, fmt.Errorf("listing games: %w", err)
	}
	games := make([]model.Game, len(rows))
	for i, row := range rows {
		games[i] = *gameFromRow(row)
	}
	return games, nil
}

func (s *SQLiteStore) UpdateGameStatus(ctx context.Context, gameID string, status model.GameStatus, result, focusArea, sessionID string) error {
	now := time.Now()
	var finishedAt sql.NullTime
	if status == model.GameStatusFinished {
		finishedAt = sql.NullTime{Time: now, Valid: true}
	}
	return s.queries.UpdateGameStatus(ctx, sqlc.UpdateGameStatusParams{
		Status:     string(status),
		Result:     sql.NullString{String: result, Valid: result != ""},
		FocusArea:  sql.NullString{String: focusArea, Valid: focusArea != ""},
		SessionID:  sql.NullString{String: sessionID, Valid: sessionID != ""},
		UpdatedAt:  now,
		FinishedAt: finishedAt,
		ID:         gameID,
	})
}

func (s *SQLiteStore) UpdateGameTitle(ctx context.Context, gameID string, title string) error {
	return s.queries.UpdateGameTitle(ctx, sqlc.UpdateGameTitleParams{
		Title:     sql.NullString{String: title, Valid: title != ""},
		UpdatedAt: time.Now(),
		ID:        gameID,
	})
}

func (s *SQLiteStore) UpdateGamePGN(ctx context.Context, gameID string, pgn string) error {
	return s.queries.UpdateGamePGN(ctx, sqlc.UpdateGamePGNParams{
		Pgn:       sql.NullString{String: pgn, Valid: pgn != ""},
		UpdatedAt: time.Now(),
		ID:        gameID,
	})
}

// --- Moves ---

func (s *SQLiteStore) SaveMove(ctx context.Context, gameID string, m model.MoveRecord) error {
	return s.queries.SaveMove(ctx, sqlc.SaveMoveParams{
		GameID:            gameID,
		Seq:               int64(m.Seq),
		MoveNum:           int64(m.MoveNum),
		Side:              m.Side,
		Uci:               m.UCI,
		San:               m.SAN,
		Fen:               m.FEN,
		Eval:              sql.NullFloat64{Float64: m.Eval, Valid: true},
		BestMove:          sql.NullString{String: m.BestMove, Valid: m.BestMove != ""},
		Reasoning:         sql.NullString{String: m.Reasoning, Valid: m.Reasoning != ""},
		PublicCommentary:  sql.NullString{String: m.PublicCommentary, Valid: m.PublicCommentary != ""},
		PrivateCommentary: sql.NullString{String: m.PrivateCommentary, Valid: m.PrivateCommentary != ""},
		CreatedAt:         m.Timestamp,
	})
}

func (s *SQLiteStore) GetMoves(ctx context.Context, gameID string) ([]model.MoveRecord, error) {
	rows, err := s.queries.GetMoves(ctx, gameID)
	if err != nil {
		return nil, fmt.Errorf("getting moves: %w", err)
	}
	moves := make([]model.MoveRecord, len(rows))
	for i, row := range rows {
		moves[i] = model.MoveRecord{
			Seq:               int(row.Seq),
			MoveNum:           int(row.MoveNum),
			Side:              row.Side,
			UCI:               row.Uci,
			SAN:               row.San,
			FEN:               row.Fen,
			Eval:              row.Eval.Float64,
			BestMove:          row.BestMove.String,
			Reasoning:         row.Reasoning.String,
			PublicCommentary:  row.PublicCommentary.String,
			PrivateCommentary: row.PrivateCommentary.String,
			Timestamp:         row.CreatedAt,
		}
	}
	return moves, nil
}

// --- Player Profiles ---

func (s *SQLiteStore) GetOrCreateProfile(ctx context.Context, playerID string) (*model.PlayerProfile, error) {
	row, err := s.queries.GetProfile(ctx, playerID)
	if err == sql.ErrNoRows {
		now := time.Now()
		if err := s.queries.CreateProfile(ctx, sqlc.CreateProfileParams{
			ID:        playerID,
			CreatedAt: now,
			UpdatedAt: now,
		}); err != nil {
			return nil, fmt.Errorf("creating profile: %w", err)
		}
		return &model.PlayerProfile{
			ID:              playerID,
			EstimatedRating: 0,
			CreatedAt:       now,
			UpdatedAt:       now,
		}, nil
	}
	if err != nil {
		return nil, fmt.Errorf("getting profile: %w", err)
	}
	return profileFromRow(row), nil
}

func (s *SQLiteStore) UpdateProfile(ctx context.Context, p *model.PlayerProfile) error {
	statsJSON, _ := json.Marshal(p.Stats)
	patternsJSON, _ := json.Marshal(p.Patterns)
	prioritiesJSON, _ := json.Marshal(p.Priorities)
	ratingHistoryJSON, _ := json.Marshal(p.RatingHistory)

	return s.queries.UpdateProfile(ctx, sqlc.UpdateProfileParams{
		DisplayName:       sql.NullString{String: p.DisplayName, Valid: p.DisplayName != ""},
		EstimatedRating:   sql.NullInt64{Int64: int64(p.EstimatedRating), Valid: true},
		GamesPlayed:       sql.NullInt64{Int64: int64(p.GamesPlayed), Valid: true},
		StatsJson:         sql.NullString{String: string(statsJSON), Valid: true},
		PatternsJson:      sql.NullString{String: string(patternsJSON), Valid: true},
		PrioritiesJson:    sql.NullString{String: string(prioritiesJSON), Valid: true},
		RatingHistoryJson: sql.NullString{String: string(ratingHistoryJSON), Valid: true},
		UpdatedAt:         time.Now(),
		ID:                p.ID,
	})
}

func (s *SQLiteStore) UpdateProfileInstructions(ctx context.Context, playerID, instructions string) error {
	return s.queries.UpdateProfileInstructions(ctx, sqlc.UpdateProfileInstructionsParams{
		Instructions: sql.NullString{String: instructions, Valid: true},
		UpdatedAt:    time.Now(),
		ID:           playerID,
	})
}

func (s *SQLiteStore) UpdateDisplayName(ctx context.Context, playerID, displayName string) error {
	return s.queries.UpdateDisplayName(ctx, sqlc.UpdateDisplayNameParams{
		DisplayName: sql.NullString{String: displayName, Valid: displayName != ""},
		UpdatedAt:   time.Now(),
		ID:          playerID,
	})
}

// --- Analysis ---

func (s *SQLiteStore) SaveAnalysis(ctx context.Context, a *model.GameAnalysis) error {
	analysisJSON, err := json.Marshal(a)
	if err != nil {
		return fmt.Errorf("marshaling analysis: %w", err)
	}
	return s.queries.SaveAnalysis(ctx, sqlc.SaveAnalysisParams{
		ID:              a.ID,
		GameID:          a.GameID,
		Accuracy:        sql.NullFloat64{Float64: a.Accuracy, Valid: true},
		CentipawnLoss:   sql.NullFloat64{Float64: a.CentipawnLoss, Valid: true},
		EstimatedRating: sql.NullInt64{Int64: int64(a.EstimatedRating), Valid: true},
		AnalysisJson:    string(analysisJSON),
		CreatedAt:       a.CreatedAt,
	})
}

func (s *SQLiteStore) GetAnalysis(ctx context.Context, gameID string) (*model.GameAnalysis, error) {
	row, err := s.queries.GetAnalysis(ctx, gameID)
	if err != nil {
		return nil, fmt.Errorf("getting analysis: %w", err)
	}
	var a model.GameAnalysis
	if err := json.Unmarshal([]byte(row.AnalysisJson), &a); err != nil {
		return nil, fmt.Errorf("unmarshaling analysis: %w", err)
	}
	return &a, nil
}

func (s *SQLiteStore) GamesWithAnalysis(ctx context.Context, gameIDs []string) (map[string]bool, error) {
	if len(gameIDs) == 0 {
		return nil, nil
	}
	// Build placeholders for IN clause.
	placeholders := make([]string, len(gameIDs))
	args := make([]any, len(gameIDs))
	for i, id := range gameIDs {
		placeholders[i] = "?"
		args[i] = id
	}
	query := "SELECT game_id FROM game_analyses WHERE game_id IN (" + strings.Join(placeholders, ",") + ")"
	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("querying analyses: %w", err)
	}
	defer rows.Close()

	result := make(map[string]bool)
	for rows.Next() {
		var gid string
		if err := rows.Scan(&gid); err != nil {
			return nil, err
		}
		result[gid] = true
	}
	return result, rows.Err()
}

// --- Chat ---

func (s *SQLiteStore) SaveChatMessage(ctx context.Context, gameID string, msg model.ChatMessage) error {
	return s.queries.SaveChatMessage(ctx, sqlc.SaveChatMessageParams{
		GameID:    gameID,
		Seq:       int64(msg.Seq),
		Role:      msg.Role,
		Content:   msg.Content,
		CreatedAt: msg.Timestamp,
	})
}

func (s *SQLiteStore) GetChatMessages(ctx context.Context, gameID string) ([]model.ChatMessage, error) {
	rows, err := s.queries.GetChatMessages(ctx, gameID)
	if err != nil {
		return nil, err
	}
	messages := make([]model.ChatMessage, len(rows))
	for i, row := range rows {
		messages[i] = model.ChatMessage{
			Seq:       int(row.Seq),
			Role:      row.Role,
			Content:   row.Content,
			Timestamp: row.CreatedAt,
		}
	}
	return messages, nil
}

// --- Coach Sessions ---

func (s *SQLiteStore) GetCoachSession(ctx context.Context, playerID string) (string, error) {
	var sessionID string
	err := s.db.QueryRowContext(ctx,
		"SELECT session_id FROM coach_sessions WHERE player_id = ?", playerID,
	).Scan(&sessionID)
	if err == sql.ErrNoRows {
		return "", nil
	}
	return sessionID, err
}

func (s *SQLiteStore) SaveCoachSession(ctx context.Context, playerID, sessionID string) error {
	_, err := s.db.ExecContext(ctx,
		`INSERT INTO coach_sessions (player_id, session_id, updated_at) VALUES (?, ?, ?)
		 ON CONFLICT(player_id) DO UPDATE SET session_id = excluded.session_id, updated_at = excluded.updated_at`,
		playerID, sessionID, time.Now(),
	)
	return err
}

// --- Conversion helpers ---

func gameFromRow(row sqlc.Game) *model.Game {
	g := &model.Game{
		ID:          row.ID,
		PlayerID:    row.PlayerID,
		PlayerColor: row.PlayerColor,
		Status:      model.GameStatus(row.Status),
		CreatedAt:   row.CreatedAt,
		UpdatedAt:   row.UpdatedAt,
	}
	if row.Result.Valid {
		g.Result = row.Result.String
	}
	if row.Title.Valid {
		g.Title = row.Title.String
	}
	if row.FocusArea.Valid {
		g.FocusArea = row.FocusArea.String
	}
	if row.SessionID.Valid {
		g.SessionID = row.SessionID.String
	}
	if row.Pgn.Valid {
		g.PGN = row.Pgn.String
	}
	if row.FinishedAt.Valid {
		g.FinishedAt = &row.FinishedAt.Time
	}
	return g
}

func profileFromRow(row sqlc.PlayerProfile) *model.PlayerProfile {
	p := &model.PlayerProfile{
		ID:        row.ID,
		CreatedAt: row.CreatedAt,
		UpdatedAt: row.UpdatedAt,
	}
	if row.DisplayName.Valid {
		p.DisplayName = row.DisplayName.String
	}
	if row.EstimatedRating.Valid {
		p.EstimatedRating = int(row.EstimatedRating.Int64)
	}
	if row.GamesPlayed.Valid {
		p.GamesPlayed = int(row.GamesPlayed.Int64)
	}
	if row.StatsJson.Valid {
		json.Unmarshal([]byte(row.StatsJson.String), &p.Stats)
	}
	if row.PatternsJson.Valid {
		json.Unmarshal([]byte(row.PatternsJson.String), &p.Patterns)
	}
	if row.PrioritiesJson.Valid {
		json.Unmarshal([]byte(row.PrioritiesJson.String), &p.Priorities)
	}
	if row.RatingHistoryJson.Valid {
		json.Unmarshal([]byte(row.RatingHistoryJson.String), &p.RatingHistory)
	}
	if row.Instructions.Valid {
		p.Instructions = row.Instructions.String
	}
	return p
}
