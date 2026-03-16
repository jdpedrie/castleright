package engine

import (
	"fmt"
	"math"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/notnil/chess"
	"github.com/notnil/chess/uci"

	"github.com/jdp/chess/internal/model"
)

// Engine wraps Stockfish via UCI protocol.
type Engine struct {
	eng     *uci.Engine
	mu      sync.Mutex
	depth   int
	multiPV int
}

// New creates a new Stockfish engine instance.
func New(stockfishPath string, depth, multiPV, threads, hashMB int) (*Engine, error) {
	eng, err := uci.New(stockfishPath)
	if err != nil {
		return nil, fmt.Errorf("starting stockfish: %w", err)
	}

	if err := eng.Run(uci.CmdUCI, uci.CmdIsReady); err != nil {
		return nil, fmt.Errorf("initializing UCI: %w", err)
	}

	if err := eng.Run(
		uci.CmdSetOption{Name: "Threads", Value: strconv.Itoa(threads)},
		uci.CmdSetOption{Name: "Hash", Value: strconv.Itoa(hashMB)},
		uci.CmdSetOption{Name: "MultiPV", Value: strconv.Itoa(multiPV)},
		uci.CmdIsReady,
	); err != nil {
		return nil, fmt.Errorf("setting options: %w", err)
	}

	return &Engine{
		eng:     eng,
		depth:   depth,
		multiPV: multiPV,
	}, nil
}

// Close shuts down the engine.
func (e *Engine) Close() error {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.eng.Run(uci.CmdQuit)
}

// Analyze evaluates a position and returns analysis.
func (e *Engine) Analyze(pos *chess.Position) (*model.StockfishAnalysis, error) {
	return e.AnalyzeDepth(pos, e.depth)
}

// AnalyzeDepth evaluates a position at a specific depth.
func (e *Engine) AnalyzeDepth(pos *chess.Position, depth int) (*model.StockfishAnalysis, error) {
	e.mu.Lock()
	defer e.mu.Unlock()

	if err := e.eng.Run(
		uci.CmdPosition{Position: pos},
		uci.CmdGo{Depth: depth},
	); err != nil {
		return nil, fmt.Errorf("analyzing position: %w", err)
	}

	return e.buildAnalysis(pos)
}

// AnalyzeTimed evaluates a position for a given duration.
func (e *Engine) AnalyzeTimed(pos *chess.Position, duration time.Duration) (*model.StockfishAnalysis, error) {
	e.mu.Lock()
	defer e.mu.Unlock()

	if err := e.eng.Run(
		uci.CmdPosition{Position: pos},
		uci.CmdGo{MoveTime: duration},
	); err != nil {
		return nil, fmt.Errorf("analyzing position: %w", err)
	}

	return e.buildAnalysis(pos)
}

// AnalyzeQuick evaluates a position for eval and best move only, without
// generating candidate moves. Much faster than Analyze/AnalyzeDepth.
func (e *Engine) AnalyzeQuick(pos *chess.Position, depth int) (*model.StockfishAnalysis, error) {
	e.mu.Lock()
	defer e.mu.Unlock()

	if err := e.eng.Run(
		uci.CmdPosition{Position: pos},
		uci.CmdGo{Depth: depth},
	); err != nil {
		return nil, fmt.Errorf("analyzing position: %w", err)
	}

	// Build analysis without candidate generation.
	results := e.eng.SearchResults()
	info := results.Info

	eval := cpToFloat(info.Score)
	if pos.Turn() == chess.Black {
		eval = -eval
	}

	analysis := &model.StockfishAnalysis{
		Depth: info.Depth,
		Eval:  eval,
	}

	if info.Score.Mate != 0 {
		analysis.IsMate = true
		analysis.MateIn = info.Score.Mate
	}

	if results.BestMove != nil {
		analysis.BestMove = chess.UCINotation{}.Encode(pos, results.BestMove)
	}

	return analysis, nil
}

// buildAnalysis constructs a StockfishAnalysis from the latest search results.
// Must be called with e.mu held.
func (e *Engine) buildAnalysis(pos *chess.Position) (*model.StockfishAnalysis, error) {
	results := e.eng.SearchResults()
	info := results.Info

	eval := cpToFloat(info.Score)
	if pos.Turn() == chess.Black {
		eval = -eval
	}

	analysis := &model.StockfishAnalysis{
		Depth: info.Depth,
		Eval:  eval,
	}

	if info.Score.Mate != 0 {
		analysis.IsMate = true
		analysis.MateIn = info.Score.Mate
	}

	if results.BestMove != nil {
		analysis.BestMove = chess.UCINotation{}.Encode(pos, results.BestMove)

		candidate := model.CandidateMove{
			UCI:  analysis.BestMove,
			SAN:  chess.AlgebraicNotation{}.Encode(pos, results.BestMove),
			Eval: eval,
		}
		if len(info.PV) > 0 {
			line := make([]string, len(info.PV))
			for i, m := range info.PV {
				line[i] = chess.UCINotation{}.Encode(pos, m)
			}
			candidate.Line = line
		}
		analysis.Candidates = []model.CandidateMove{candidate}
	}

	// Generate additional candidates by evaluating other legal moves
	// at reduced depth. This gives Claude options beyond just the best move.
	if e.multiPV > 1 && results.BestMove != nil {
		e.addCandidates(pos, analysis)
	}

	return analysis, nil
}

// addCandidates evaluates additional legal moves at reduced depth.
// Must be called with e.mu held.
func (e *Engine) addCandidates(pos *chess.Position, analysis *model.StockfishAnalysis) {
	legalMoves := pos.ValidMoves()
	reducedDepth := e.depth - 3
	if reducedDepth < 5 {
		reducedDepth = 5
	}

	for _, move := range legalMoves {
		if len(analysis.Candidates) >= e.multiPV {
			break
		}

		moveUCI := chess.UCINotation{}.Encode(pos, move)
		if moveUCI == analysis.BestMove {
			continue
		}

		// Evaluate the position after this move.
		newPos := pos.Update(move)
		if err := e.eng.Run(
			uci.CmdPosition{Position: newPos},
			uci.CmdGo{Depth: reducedDepth},
		); err != nil {
			continue
		}

		res := e.eng.SearchResults()
		eval := cpToFloat(res.Info.Score)
		// The eval is from the perspective of the side to move in newPos.
		// We want it from white's perspective.
		if newPos.Turn() == chess.White {
			eval = -eval
		}

		analysis.Candidates = append(analysis.Candidates, model.CandidateMove{
			UCI:  moveUCI,
			SAN:  chess.AlgebraicNotation{}.Encode(pos, move),
			Eval: eval,
		})
	}
}

// DepthForRating returns an appropriate Stockfish search depth for a player rating.
// Lower-rated players get shallower searches, producing more human-like candidate moves.
func DepthForRating(rating int) int {
	switch {
	case rating <= 0:
		return 6 // unrated — treat as beginner
	case rating < 600:
		return 6
	case rating < 900:
		return 8
	case rating < 1200:
		return 10
	case rating < 1500:
		return 12
	case rating < 1800:
		return 14
	case rating < 2100:
		return 16
	default:
		return 18
	}
}

// AnalyzeForRating evaluates a position with depth and candidate breadth scaled to the player's rating.
// Returns a broad set of candidates labeled by quality tier.
func (e *Engine) AnalyzeForRating(pos *chess.Position, rating int) (*model.StockfishAnalysis, error) {
	depth := DepthForRating(rating)
	analysis, err := e.AnalyzeDepth(pos, depth)
	if err != nil {
		return nil, err
	}

	// Label existing candidates as "strong".
	for i := range analysis.Candidates {
		analysis.Candidates[i].Quality = "strong"
	}

	// Add weaker "reasonable" and "instructive" candidates for lower-rated players.
	// These give Claude more pedagogically interesting options.
	if rating < 1800 {
		e.addTieredCandidates(pos, analysis, depth)
	}

	return analysis, nil
}

// addTieredCandidates adds weaker but potentially instructive moves, labeled by quality.
// Must be called with e.mu NOT held (AnalyzeDepth already released it).
func (e *Engine) addTieredCandidates(pos *chess.Position, analysis *model.StockfishAnalysis, depth int) {
	e.mu.Lock()
	defer e.mu.Unlock()

	bestEval := 0.0
	if len(analysis.Candidates) > 0 {
		bestEval = analysis.Candidates[0].Eval
	}

	// Track existing candidate UCIs to avoid duplicates.
	seen := make(map[string]bool)
	for _, c := range analysis.Candidates {
		seen[c.UCI] = true
	}

	legalMoves := pos.ValidMoves()
	weakDepth := depth / 2
	if weakDepth < 3 {
		weakDepth = 3
	}

	maxCandidates := 8 // total including existing strong candidates

	for _, move := range legalMoves {
		if len(analysis.Candidates) >= maxCandidates {
			break
		}

		moveUCI := chess.UCINotation{}.Encode(pos, move)
		if seen[moveUCI] {
			continue
		}

		newPos := pos.Update(move)
		if err := e.eng.Run(
			uci.CmdPosition{Position: newPos},
			uci.CmdGo{Depth: weakDepth},
		); err != nil {
			continue
		}

		res := e.eng.SearchResults()
		eval := cpToFloat(res.Info.Score)
		if newPos.Turn() == chess.White {
			eval = -eval
		}

		// Classify relative to the best move.
		diff := math.Abs(eval - bestEval)
		quality := "reasonable"
		if diff > 1.5 {
			quality = "instructive"
		}

		// Skip moves that are truly terrible (> 4 pawns worse).
		if diff > 4.0 {
			continue
		}

		analysis.Candidates = append(analysis.Candidates, model.CandidateMove{
			UCI:     moveUCI,
			SAN:     chess.AlgebraicNotation{}.Encode(pos, move),
			Eval:    eval,
			Quality: quality,
		})
		seen[moveUCI] = true
	}
}

// CategorizeMoveQuality classifies a move based on centipawn loss (>= 0).
// 0 = perfect move, higher = worse.
func CategorizeMoveQuality(cpLoss float64) string {
	switch {
	case cpLoss >= 3.0:
		return "blunder"
	case cpLoss >= 1.0:
		return "mistake"
	case cpLoss >= 0.5:
		return "inaccuracy"
	default:
		return "good"
	}
}

// cpToFloat converts centipawn score to float (pawns).
func cpToFloat(score uci.Score) float64 {
	if score.Mate != 0 {
		if score.Mate > 0 {
			return 100.0
		}
		return -100.0
	}
	return float64(score.CP) / 100.0
}

// FormatEval formats an eval for display.
func FormatEval(eval float64, isMate bool, mateIn int) string {
	if isMate {
		if mateIn > 0 {
			return fmt.Sprintf("M%d", mateIn)
		}
		return fmt.Sprintf("-M%d", -mateIn)
	}
	sign := ""
	if eval > 0 {
		sign = "+"
	}
	return fmt.Sprintf("%s%.2f", sign, eval)
}

// EstimateRating estimates a player rating from average centipawn loss and
// average position quality. avgCPL measures per-move precision; avgEvalLoss
// measures how bad the positions were that the player created (0 = even,
// higher = worse). Blending both compensates for CPL's blind spot in
// lopsided games where all moves are equally bad.
func EstimateRating(avgCPL float64, avgEvalLoss float64) int {
	if avgCPL <= 0 && avgEvalLoss <= 0 {
		return 2800
	}
	// CPL component: per-move precision.
	cplRating := 2800.0 - (avgCPL * 25)

	// Position quality component: how bad were the positions the player created?
	// avgEvalLoss of 0 = perfectly even, 5.0 = losing by 5 pawns on average.
	evalRating := 2800.0 - (avgEvalLoss * 500)

	// Use the worse of the two — prevents a lopsided game from hiding behind
	// low CPL, and prevents a tight game with one blunder from hiding behind
	// good position averages.
	r := cplRating
	if evalRating < r {
		r = evalRating
	}

	rating := int(r)
	if rating < 400 {
		return 400
	}
	if rating > 2800 {
		return 2800
	}
	return rating
}

// AnalyzePositionString analyzes a FEN string.
func (e *Engine) AnalyzePositionString(fen string) (*model.StockfishAnalysis, error) {
	fn, err := chess.FEN(fen)
	if err != nil {
		return nil, fmt.Errorf("parsing FEN: %w", err)
	}
	g := chess.NewGame(fn)
	return e.Analyze(g.Position())
}

// GamePhaseFromFEN determines the game phase from a FEN string.
func GamePhaseFromFEN(fen string) string {
	parts := strings.Fields(fen)
	if len(parts) == 0 {
		return "unknown"
	}
	pieces := 0
	for _, ch := range parts[0] {
		switch ch {
		case 'N', 'B', 'R', 'Q', 'n', 'b', 'r', 'q':
			pieces++
		}
	}
	if pieces <= 4 {
		return "endgame"
	}
	return "middlegame"
}
