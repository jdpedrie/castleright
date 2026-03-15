package model

import "time"

// Game represents a chess game session.
type Game struct {
	ID          string       `json:"id"`
	PlayerID    string       `json:"player_id"`
	PlayerColor string       `json:"player_color"` // "white", "black"
	Status      GameStatus   `json:"status"`
	Result      string       `json:"result,omitempty"` // "white", "black", "draw"
	Title       string       `json:"title,omitempty"`
	FocusArea   string       `json:"focus_area,omitempty"`
	SessionID   string       `json:"session_id,omitempty"` // Claude session ID for resume
	Moves        []MoveRecord  `json:"moves"`
	ChatMessages []ChatMessage `json:"chat_messages,omitempty"`
	PGN               string        `json:"pgn,omitempty"`
	AnalysisAvailable bool          `json:"analysis_available,omitempty"`
	CreatedAt         time.Time     `json:"created_at"`
	UpdatedAt   time.Time    `json:"updated_at"`
	FinishedAt  *time.Time   `json:"finished_at,omitempty"`
}

type GameStatus string

const (
	GameStatusPending  GameStatus = "pending"  // waiting for focus selection
	GameStatusActive   GameStatus = "active"   // in progress
	GameStatusFinished GameStatus = "finished" // game over
)

// MoveRecord stores data for a single move.
type MoveRecord struct {
	Seq               int       `json:"seq"`      // game-wide sequence number (shared with chat)
	MoveNum           int       `json:"move_num"`
	Side              string    `json:"side"` // "white" or "black"
	UCI               string    `json:"uci"`
	SAN               string    `json:"san"`
	FEN               string    `json:"fen"` // position after move
	Eval              float64   `json:"eval"`
	BestMove          string    `json:"best_move,omitempty"`          // Stockfish's best move
	Reasoning         string    `json:"reasoning,omitempty"`          // Claude's move selection reasoning
	PublicCommentary  string    `json:"public_commentary,omitempty"`  // shown to player
	PrivateCommentary string    `json:"private_commentary,omitempty"` // internal coaching notes
	Timestamp         time.Time `json:"timestamp"`
}

// StockfishAnalysis is the result of analyzing a position.
type StockfishAnalysis struct {
	BestMove   string          `json:"best_move"`
	Eval       float64         `json:"eval"` // in pawns (positive = white advantage)
	Depth      int             `json:"depth"`
	Candidates []CandidateMove `json:"candidates"`
	IsMate     bool            `json:"is_mate"`
	MateIn     int             `json:"mate_in,omitempty"`
}

// CandidateMove is a top engine move with evaluation.
type CandidateMove struct {
	UCI     string  `json:"uci"`
	SAN     string  `json:"san,omitempty"`
	Eval    float64 `json:"eval"`
	Quality string  `json:"quality,omitempty"` // "strong", "reasonable", "instructive"
	Line    []string `json:"line,omitempty"`    // principal variation
}

// PlayerProfile accumulates coaching data across games.
type PlayerProfile struct {
	ID             string          `json:"id"`
	DisplayName    string          `json:"display_name,omitempty"`
	EstimatedRating int            `json:"estimated_rating"`
	RatingHistory  []RatingEntry   `json:"rating_history,omitempty"`
	GamesPlayed    int             `json:"games_played"`
	Stats          PlayerStats     `json:"stats"`
	Patterns       []PatternNote   `json:"patterns,omitempty"`
	Priorities     []string        `json:"priorities,omitempty"` // current coaching focus areas
	Instructions   string          `json:"instructions,omitempty"` // player's custom coaching instructions
	CreatedAt      time.Time       `json:"created_at"`
	UpdatedAt      time.Time       `json:"updated_at"`
}

// RatingEntry tracks rating over time.
type RatingEntry struct {
	Rating    int       `json:"rating"`
	GameID    string    `json:"game_id"`
	Timestamp time.Time `json:"timestamp"`
}

// PlayerStats tracks aggregate performance metrics.
type PlayerStats struct {
	WinRate            float64 `json:"win_rate"`
	DrawRate           float64 `json:"draw_rate"`
	AvgAccuracy        float64 `json:"avg_accuracy"`        // % of moves matching top 3
	AvgCentipawnLoss   float64 `json:"avg_centipawn_loss"`   // average CPL per move
	BlunderRate        float64 `json:"blunder_rate"`         // blunders per game
	MissedTacticsRate  float64 `json:"missed_tactics_rate"`  // missed tactics per game
	OpeningAccuracy    float64 `json:"opening_accuracy"`     // moves 1-10
	MiddlegameAccuracy float64 `json:"middlegame_accuracy"`  // moves 11-25
	EndgameAccuracy    float64 `json:"endgame_accuracy"`     // moves 26+
}

// PatternNote is a coaching observation derived from game analysis.
type PatternNote struct {
	Category    string    `json:"category"` // "opening", "tactics", "endgame", "piece_safety", etc.
	Observation string    `json:"observation"`
	Confidence  float64   `json:"confidence"` // 0-1
	GameIDs     []string  `json:"game_ids"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
}

// GameAnalysis is the post-game analysis result.
type GameAnalysis struct {
	ID              string          `json:"id"`
	GameID          string          `json:"game_id"`
	Accuracy        float64         `json:"accuracy"`        // overall accuracy %
	CentipawnLoss   float64         `json:"centipawn_loss"`  // average CPL
	EstimatedRating int             `json:"estimated_rating"`
	KeyMoments      []KeyMoment     `json:"key_moments"`
	Patterns        []string        `json:"patterns"`        // patterns observed this game
	Strengths       []string        `json:"strengths"`
	Summary         string          `json:"summary"`         // Claude's narrative summary
	TrainingAdvice  string          `json:"training_advice"` // Claude's coaching advice
	CreatedAt       time.Time       `json:"created_at"`
}

// KeyMoment is a critical position in the game.
type KeyMoment struct {
	MoveNum     int     `json:"move_num"`
	Side        string  `json:"side"`
	FEN         string  `json:"fen"`
	Played      string  `json:"played"`      // move that was played (SAN)
	Best        string  `json:"best"`        // best move (SAN)
	EvalBefore  float64 `json:"eval_before"`
	EvalAfter   float64 `json:"eval_after"`
	Category    string  `json:"category"`    // "blunder", "mistake", "missed_tactic", "brilliant"
	Explanation string  `json:"explanation"` // Claude's explanation
}

// ChatMessage is a message in the in-game chat.
type ChatMessage struct {
	Seq       int       `json:"seq"` // game-wide sequence number (shared with moves)
	Role      string    `json:"role"` // "player" or "coach"
	Content   string    `json:"content"`
	Timestamp time.Time `json:"timestamp"`
}
