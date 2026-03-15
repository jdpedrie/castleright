package game

import (
	"fmt"
	"strings"

	"github.com/notnil/chess"
)

// Manager wraps a chess.Game and provides game state operations.
type Manager struct {
	game *chess.Game
}

// New creates a new game manager with the starting position.
func New() *Manager {
	return &Manager{
		game: chess.NewGame(),
	}
}

// FromMoves reconstructs a game from a list of UCI moves.
func FromMoves(uciMoves []string) (*Manager, error) {
	m := New()
	for i, uci := range uciMoves {
		if _, err := m.ApplyMove(uci); err != nil {
			return nil, fmt.Errorf("applying move %d (%s): %w", i+1, uci, err)
		}
	}
	return m, nil
}

// ApplyMove applies a move in UCI notation (e.g., "e2e4").
// Returns the SAN notation of the move.
func (m *Manager) ApplyMove(uci string) (string, error) {
	pos := m.game.Position()

	// Find the matching move.
	notation := chess.UCINotation{}
	var move *chess.Move
	for _, legal := range pos.ValidMoves() {
		if notation.Encode(pos, legal) == uci {
			move = legal
			break
		}
	}
	if move == nil {
		return "", fmt.Errorf("illegal move: %s", uci)
	}

	san := chess.AlgebraicNotation{}.Encode(pos, move)
	if err := m.game.Move(move); err != nil {
		return "", fmt.Errorf("applying move: %w", err)
	}
	return san, nil
}

// Position returns the current position.
func (m *Manager) Position() *chess.Position {
	return m.game.Position()
}

// FEN returns the current position as a FEN string.
func (m *Manager) FEN() string {
	return m.game.Position().String()
}

// PGN returns the game in PGN format.
func (m *Manager) PGN() string {
	return m.game.String()
}

// Turn returns whose turn it is ("white" or "black").
func (m *Manager) Turn() string {
	if m.game.Position().Turn() == chess.White {
		return "white"
	}
	return "black"
}

// MoveNumber returns the current full move number.
func (m *Manager) MoveNumber() int {
	moves := m.game.Moves()
	return (len(moves) / 2) + 1
}

// PositionStatus returns a verified status string after a move.
// Uses SAN notation to detect check/checkmate since notnil/chess encodes these.
func PositionStatus(san string, gameOver bool, gameResult string) string {
	if gameOver {
		return gameResult // e.g. "white wins (Checkmate)", "draw (Stalemate)"
	}
	if strings.HasSuffix(san, "#") {
		return "Checkmate"
	}
	if strings.HasSuffix(san, "+") {
		return "Check"
	}
	return "Game continues"
}

// IsGameOver returns whether the game has ended and the reason.
func (m *Manager) IsGameOver() (bool, string) {
	outcome := m.game.Outcome()
	if outcome == chess.NoOutcome {
		return false, ""
	}

	method := m.game.Method().String()
	switch outcome {
	case chess.WhiteWon:
		return true, fmt.Sprintf("white wins (%s)", method)
	case chess.BlackWon:
		return true, fmt.Sprintf("black wins (%s)", method)
	case chess.Draw:
		return true, fmt.Sprintf("draw (%s)", method)
	}
	return false, ""
}

// Result returns the game result for storage ("white", "black", "draw", or "").
func (m *Manager) Result() string {
	switch m.game.Outcome() {
	case chess.WhiteWon:
		return "white"
	case chess.BlackWon:
		return "black"
	case chess.Draw:
		return "draw"
	default:
		return ""
	}
}

// LegalMoves returns all legal moves in UCI notation.
func (m *Manager) LegalMoves() []string {
	pos := m.game.Position()
	validMoves := pos.ValidMoves()
	moves := make([]string, len(validMoves))
	for i, move := range validMoves {
		moves[i] = chess.UCINotation{}.Encode(pos, move)
	}
	return moves
}

// MaterialCount returns piece counts for both sides.
func (m *Manager) MaterialCount() map[string]int {
	counts := map[string]int{
		"white_pawns":   0, "white_knights": 0, "white_bishops": 0,
		"white_rooks":   0, "white_queens":  0,
		"black_pawns":   0, "black_knights": 0, "black_bishops": 0,
		"black_rooks":   0, "black_queens":  0,
	}

	fen := m.FEN()
	// Parse the piece placement from FEN (first field).
	parts := strings.Fields(fen)
	if len(parts) == 0 {
		return counts
	}
	placement := parts[0]

	for _, ch := range placement {
		switch ch {
		case 'P':
			counts["white_pawns"]++
		case 'N':
			counts["white_knights"]++
		case 'B':
			counts["white_bishops"]++
		case 'R':
			counts["white_rooks"]++
		case 'Q':
			counts["white_queens"]++
		case 'p':
			counts["black_pawns"]++
		case 'n':
			counts["black_knights"]++
		case 'b':
			counts["black_bishops"]++
		case 'r':
			counts["black_rooks"]++
		case 'q':
			counts["black_queens"]++
		}
	}
	return counts
}

// MaterialSummary returns a human-readable material balance summary.
// This is pre-computed so Claude doesn't need to parse FEN.
func (m *Manager) MaterialSummary() string {
	counts := m.MaterialCount()

	format := func(color string) string {
		prefix := color + "_"
		var parts []string
		if q := counts[prefix+"queens"]; q > 0 {
			parts = append(parts, fmt.Sprintf("%dQ", q))
		}
		if r := counts[prefix+"rooks"]; r > 0 {
			parts = append(parts, fmt.Sprintf("%dR", r))
		}
		if b := counts[prefix+"bishops"]; b > 0 {
			parts = append(parts, fmt.Sprintf("%dB", b))
		}
		if n := counts[prefix+"knights"]; n > 0 {
			parts = append(parts, fmt.Sprintf("%dN", n))
		}
		if p := counts[prefix+"pawns"]; p > 0 {
			parts = append(parts, fmt.Sprintf("%dP", p))
		}
		if len(parts) == 0 {
			return "King only"
		}
		return strings.Join(parts, " ")
	}

	white := format("white")
	black := format("black")

	// Compute material advantage.
	pieceValues := map[string]int{"queens": 9, "rooks": 5, "bishops": 3, "knights": 3, "pawns": 1}
	whiteTotal, blackTotal := 0, 0
	for piece, val := range pieceValues {
		whiteTotal += counts["white_"+piece] * val
		blackTotal += counts["black_"+piece] * val
	}

	var advantage string
	diff := whiteTotal - blackTotal
	switch {
	case diff > 0:
		advantage = fmt.Sprintf("White is up %d points of material", diff)
	case diff < 0:
		advantage = fmt.Sprintf("Black is up %d points of material", -diff)
	default:
		advantage = "Material is equal"
	}

	return fmt.Sprintf("White: %s | Black: %s | %s", white, black, advantage)
}

// MoveHistory returns all moves played so far as UCI strings.
func (m *Manager) MoveHistory() []string {
	moves := m.game.Moves()
	positions := m.game.Positions()
	result := make([]string, len(moves))
	for i, move := range moves {
		result[i] = chess.UCINotation{}.Encode(positions[i], move)
	}
	return result
}

// MoveHistorySAN returns all moves played so far as SAN strings.
func (m *Manager) MoveHistorySAN() []string {
	moves := m.game.Moves()
	positions := m.game.Positions()
	result := make([]string, len(moves))
	for i, move := range moves {
		result[i] = chess.AlgebraicNotation{}.Encode(positions[i], move)
	}
	return result
}

// GamePhase estimates the current game phase.
func (m *Manager) GamePhase() string {
	moveCount := len(m.game.Moves())
	material := m.MaterialCount()

	totalPieces := 0
	for _, v := range material {
		totalPieces += v
	}

	switch {
	case moveCount <= 10:
		return "opening"
	case totalPieces <= 10:
		return "endgame"
	default:
		return "middlegame"
	}
}
