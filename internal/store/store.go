package store

import (
	"context"

	"github.com/jdp/chess/internal/model"
)

// Store defines the persistence interface for the chess coach.
// Implementations can be swapped (SQLite, Postgres, etc.).
type Store interface {
	// Games
	CreateGame(ctx context.Context, playerID string, playerColor string) (*model.Game, error)
	GetGame(ctx context.Context, gameID string) (*model.Game, error)
	ListGames(ctx context.Context, playerID string, limit int) ([]model.Game, error)
	UpdateGameStatus(ctx context.Context, gameID string, status model.GameStatus, result, focusArea, sessionID string) error
	UpdateGamePGN(ctx context.Context, gameID string, pgn string) error
	UpdateGameTitle(ctx context.Context, gameID string, title string) error

	// Moves
	SaveMove(ctx context.Context, gameID string, m model.MoveRecord) error
	GetMoves(ctx context.Context, gameID string) ([]model.MoveRecord, error)

	// Player Profiles
	GetOrCreateProfile(ctx context.Context, playerID string) (*model.PlayerProfile, error)
	UpdateProfile(ctx context.Context, p *model.PlayerProfile) error
	UpdateProfileInstructions(ctx context.Context, playerID, instructions string) error
	UpdateDisplayName(ctx context.Context, playerID, displayName string) error

	// Game Analysis
	SaveAnalysis(ctx context.Context, a *model.GameAnalysis) error
	GetAnalysis(ctx context.Context, gameID string) (*model.GameAnalysis, error)
	GamesWithAnalysis(ctx context.Context, gameIDs []string) (map[string]bool, error)

	// Chat
	SaveChatMessage(ctx context.Context, gameID string, msg model.ChatMessage) error
	GetChatMessages(ctx context.Context, gameID string) ([]model.ChatMessage, error)

	// Coach Sessions (standalone, out-of-game)
	GetCoachSession(ctx context.Context, playerID string) (sessionID string, err error)
	SaveCoachSession(ctx context.Context, playerID, sessionID string) error

	// Close releases resources.
	Close() error
}
