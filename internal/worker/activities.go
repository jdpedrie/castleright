package worker

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/notnil/chess"
	"go.temporal.io/sdk/activity"

	"github.com/jdp/chess/internal/coach"
	"github.com/jdp/chess/internal/engine"
	"github.com/jdp/chess/internal/game"
	"github.com/jdp/chess/internal/model"
	"github.com/jdp/chess/internal/store"
)

// Activities holds injected dependencies for all activity methods.
type Activities struct {
	Engine *engine.Engine
	Store  store.Store
	Coach  *coach.Coach
}

// SetFocus tells the coaching session what the student chose to focus on.
// Returns the coach's game introduction message.
func (a *Activities) SetFocus(ctx context.Context, input SetFocusInput) (string, error) {
	go heartbeat(ctx)

	// Extract GameID from workflow ID if not set (backwards compat with older workflow histories).
	gameID := input.GameID
	if gameID == "" {
		info := activity.GetInfo(ctx)
		gameID = strings.TrimPrefix(info.WorkflowExecution.ID, "game-")
		activity.GetLogger(ctx).Warn("SetFocus input missing GameID, extracted from workflow ID", "game_id", gameID)
	}

	// Load player profile to pass instructions to Claude.
	var displayName, instructions string
	if input.PlayerID != "" {
		if profile, err := a.Store.GetOrCreateProfile(ctx, input.PlayerID); err == nil {
			displayName = profile.DisplayName
			instructions = profile.Instructions
		}
	}

	introduction, err := a.Coach.SetFocus(ctx, input.SessionID, input.FocusArea, input.PlayerColor, displayName, instructions)
	if err != nil {
		return "", err
	}

	// Save the introduction as a coach chat message so it appears in the timeline.
	if introduction != "" {
		if err := a.Store.SaveChatMessage(ctx, gameID, model.ChatMessage{
			Seq:       input.Seq,
			Role:      "coach",
			Content:   introduction,
			Timestamp: time.Now(),
		}); err != nil {
			activity.GetLogger(ctx).Warn("failed to save introduction message", "error", err)
		}
	}

	return introduction, nil
}

// SelectFirstMove handles Claude's opening move selection when Claude plays white.
// Returns the selected move and verified game state. Commentary is generated separately.
func (a *Activities) SelectFirstMove(ctx context.Context, input SelectFirstMoveInput) (SelectFirstMoveResponse, error) {
	go heartbeat(ctx)

	gm := game.New()
	retryNote := activityRetryNote(ctx)

	moveResult, err := a.Coach.SelectFirstMove(ctx, input.SessionID, gm, a.Engine, input.PlayerRating, retryNote)
	if err != nil {
		activity.GetLogger(ctx).Warn("claude first move failed, using stockfish best", "error", err)
		analysis, aerr := a.Engine.Analyze(gm.Position())
		if aerr != nil {
			return SelectFirstMoveResponse{}, fmt.Errorf("stockfish fallback: %w", aerr)
		}
		moveResult = &coach.MoveResult{Move: analysis.BestMove, Reasoning: "Stockfish fallback"}
	}

	// Apply move — now we have verified state.
	san, err := gm.ApplyMove(moveResult.Move)
	if err != nil {
		return SelectFirstMoveResponse{}, fmt.Errorf("applying first move %s: %w", moveResult.Move, err)
	}

	evalAfter, err := a.Engine.Analyze(gm.Position())
	if err != nil {
		activity.GetLogger(ctx).Warn("failed to evaluate after first move", "error", err)
	}

	opponentEval := 0.0
	var evalFormatted string
	if evalAfter != nil {
		opponentEval = evalAfter.Eval
		evalFormatted = engine.FormatEval(evalAfter.Eval, evalAfter.IsMate, evalAfter.MateIn)
	}

	// Don't save the move here — GenerateCommentary saves it with commentary attached.

	return SelectFirstMoveResponse{
		OpponentMoveUCI: moveResult.Move,
		OpponentMoveSAN: san,
		Reasoning:       moveResult.Reasoning,
		Eval:            opponentEval,
		EvalFormatted:   evalFormatted,
		FEN:             gm.FEN(),
		Material:        gm.MaterialSummary(),
		MoveNumber:      1,
		GamePhase:       gm.GamePhase(),
		PositionStatus:  "Game continues",
	}, nil
}

// RebuildMoveList loads moves from the database and returns UCI strings in order.
// Used as a fallback when the workflow's in-memory move list gets corrupted.
func (a *Activities) RebuildMoveList(ctx context.Context, gameID string) ([]string, error) {
	moves, err := a.Store.GetMoves(ctx, gameID)
	if err != nil {
		return nil, fmt.Errorf("loading moves from DB: %w", err)
	}
	uciMoves := make([]string, len(moves))
	for i, m := range moves {
		uciMoves[i] = m.UCI
	}
	return uciMoves, nil
}

// UpdateGameStatus persists game state changes to the store.
func (a *Activities) UpdateGameStatus(ctx context.Context, input UpdateGameStatusInput) error {
	return a.Store.UpdateGameStatus(ctx, input.GameID, input.Status, input.Result, input.FocusArea, input.SessionID)
}

// AnalyzePlayerMove evaluates the player's move, asks Claude for a brief assessment,
// and saves the player's move record. The assessment is stored for post-game analysis
// but not shown in the game chat.
func (a *Activities) AnalyzePlayerMove(ctx context.Context, input AnalyzePlayerMoveInput) (AnalyzePlayerMoveResponse, error) {
	go heartbeat(ctx)

	retryNote := activityRetryNote(ctx)

	// Reconstruct game from moves (all moves BEFORE the player's latest).
	prevMoves := input.Moves[:len(input.Moves)-1]
	playerUCI := input.Moves[len(input.Moves)-1]

	gm, err := game.FromMoves(prevMoves)
	if err != nil {
		// Workflow move list may be corrupted — fall back to DB.
		activity.GetLogger(ctx).Warn("move list corrupted, rebuilding from DB", "error", err)
		var dbMoves []string
		gm, dbMoves, err = a.rebuildMovesFromDB(ctx, input.GameID)
		if err != nil {
			return AnalyzePlayerMoveResponse{}, fmt.Errorf("reconstructing game (DB fallback): %w", err)
		}
		prevMoves = dbMoves
	}

	// Apply the player's move to get SAN.
	playerSAN, err := gm.ApplyMove(playerUCI)
	if err != nil {
		return AnalyzePlayerMoveResponse{}, fmt.Errorf("applying player move %s: %w", playerUCI, err)
	}

	// Evaluate position after player's move.
	evalAfterPlayer, err := a.Engine.Analyze(gm.Position())
	if err != nil {
		return AnalyzePlayerMoveResponse{}, fmt.Errorf("evaluating position: %w", err)
	}

	evalFormatted := engine.FormatEval(evalAfterPlayer.Eval, evalAfterPlayer.IsMate, evalAfterPlayer.MateIn)

	// Ask Claude to assess the player's move (short, for post-game analysis).
	var assessment string
	assessResult, err := a.Coach.AnalyzePlayerMove(ctx, input.SessionID,
		playerSAN, playerUCI, evalFormatted, evalAfterPlayer.Eval, evalAfterPlayer.BestMove,
		gm.FEN(), gm.MaterialSummary(), gm.MoveNumber(), gm.GamePhase(), retryNote)
	if err != nil {
		activity.GetLogger(ctx).Warn("claude player move assessment failed", "error", err)
	} else {
		assessment = assessResult.Assessment
	}

	// Save player's move to store (with assessment in public_commentary).
	playerMoveRecord := model.MoveRecord{
		Seq:              input.Seq,
		MoveNum:          gm.MoveNumber(),
		Side:             input.PlayerColor,
		UCI:              playerUCI,
		SAN:              playerSAN,
		FEN:              gm.FEN(),
		Eval:             evalAfterPlayer.Eval,
		BestMove:         evalAfterPlayer.BestMove,
		PublicCommentary: assessment,
		Timestamp:        time.Now(),
	}
	if err := a.Store.SaveMove(ctx, input.GameID, playerMoveRecord); err != nil {
		activity.GetLogger(ctx).Warn("failed to save player move", "error", err)
	}

	// Check if game is over after player's move.
	gameOver := false
	gameResult := ""
	if over, reason := gm.IsGameOver(); over {
		gameOver = true
		gameResult = reason
	}

	return AnalyzePlayerMoveResponse{
		PlayerMoveSAN: playerSAN,
		Assessment:    assessment,
		Eval:          evalAfterPlayer.Eval,
		BestMove:      evalAfterPlayer.BestMove,
		FEN:           gm.FEN(),
		Material:      gm.MaterialSummary(),
		MoveNumber:    gm.MoveNumber(),
		GamePhase:     gm.GamePhase(),
		GameOver:      gameOver,
		Result:        gameResult,
	}, nil
}

// SelectOpponentMove asks Claude to pick a response move, applies it, and returns verified game state.
// The player's move has already been analyzed and saved by AnalyzePlayerMove.
// Commentary is generated by the separate GenerateCommentary activity.
func (a *Activities) SelectOpponentMove(ctx context.Context, input SelectOpponentMoveInput) (SelectMoveResponse, error) {
	go heartbeat(ctx)

	retryNote := activityRetryNote(ctx)

	// Reconstruct game from all moves (player's move is already included).
	moves := input.Moves
	gm, err := game.FromMoves(moves)
	if err != nil {
		// Workflow move list may be corrupted — fall back to DB and re-add the player's move.
		activity.GetLogger(ctx).Warn("move list corrupted in SelectOpponentMove, rebuilding from DB", "error", err)
		var dbMoves []string
		gm, dbMoves, err = a.rebuildMovesFromDB(ctx, input.GameID)
		if err != nil {
			return SelectMoveResponse{}, fmt.Errorf("reconstructing game (DB fallback): %w", err)
		}
		// The DB may not have the player's latest move yet (it's saved by AnalyzePlayerMove).
		// If DB has fewer moves, apply the player's move from the input.
		if len(dbMoves) < len(input.Moves) {
			playerUCI := input.Moves[len(input.Moves)-1]
			if _, applyErr := gm.ApplyMove(playerUCI); applyErr != nil {
				return SelectMoveResponse{}, fmt.Errorf("applying player move after DB rebuild: %w", applyErr)
			}
			dbMoves = append(dbMoves, playerUCI)
		}
		moves = dbMoves
	}

	// Get the player's move SAN for the prompt (last move applied).
	playerUCI := moves[len(moves)-1]
	// Re-derive SAN by reconstructing without the last move and applying it.
	gmBefore, _ := game.FromMoves(moves[:len(moves)-1])
	playerSAN, _ := gmBefore.ApplyMove(playerUCI)

	// Claude selects move + reasoning.
	moveResult, err := a.Coach.SelectMove(ctx, input.SessionID, gm, a.Engine, playerUCI, playerSAN, input.PlayerRating, retryNote)
	if err != nil {
		activity.GetLogger(ctx).Warn("claude move selection failed, using stockfish best", "error", err)
		analysis, aerr := a.Engine.Analyze(gm.Position())
		if aerr != nil {
			return SelectMoveResponse{}, fmt.Errorf("stockfish fallback: %w", aerr)
		}
		moveResult = &coach.MoveResult{
			Move:      analysis.BestMove,
			Reasoning: "Stockfish fallback — Claude move selection failed",
		}
	}

	// Apply opponent's move — now we have verified game state.
	opponentSAN, err := gm.ApplyMove(moveResult.Move)
	if err != nil {
		return SelectMoveResponse{}, fmt.Errorf("applying opponent move %s: %w", moveResult.Move, err)
	}

	// Evaluate position after opponent's move.
	evalAfterOpponent, err := a.Engine.Analyze(gm.Position())
	if err != nil {
		activity.GetLogger(ctx).Warn("failed to evaluate after opponent move", "error", err)
	}

	opponentEval := 0.0
	var evalFormatted string
	if evalAfterOpponent != nil {
		opponentEval = evalAfterOpponent.Eval
		evalFormatted = engine.FormatEval(evalAfterOpponent.Eval, evalAfterOpponent.IsMate, evalAfterOpponent.MateIn)
	}

	// Check game state — this is authoritative.
	gameOver := false
	gameResult := ""
	if over, reason := gm.IsGameOver(); over {
		gameOver = true
		gameResult = reason
	}
	posStatus := game.PositionStatus(opponentSAN, gameOver, gameResult)

	return SelectMoveResponse{
		PlayerMoveSAN:   playerSAN,
		OpponentMoveUCI: moveResult.Move,
		OpponentMoveSAN: opponentSAN,
		Reasoning:       moveResult.Reasoning,
		Eval:            opponentEval,
		EvalFormatted:   evalFormatted,
		FEN:             gm.FEN(),
		Material:        gm.MaterialSummary(),
		MoveNumber:      gm.MoveNumber(),
		GamePhase:       gm.GamePhase(),
		PositionStatus:  posStatus,
		GameOver:        gameOver,
		Result:          gameResult,
	}, nil
}

// GenerateCommentary asks Claude to comment on the move pair using verified game state.
// Also saves the opponent's move record (with commentary) to the store.
func (a *Activities) GenerateCommentary(ctx context.Context, input GenerateCommentaryInput) (CommentaryResponse, error) {
	go heartbeat(ctx)

	retryNote := activityRetryNote(ctx)

	commentary, err := a.Coach.GenerateCommentary(ctx, input.SessionID, coach.CommentaryParams{
		PlayerMoveSAN:        input.PlayerMoveSAN,
		OpponentMoveSAN:      input.OpponentMoveSAN,
		PositionStatus:       input.PositionStatus,
		GameOver:             input.GameOver,
		GameResult:           input.Result,
		FEN:                  input.FEN,
		Eval:                 input.Eval,
		EvalFormatted:        input.EvalFormatted,
		Material:             input.Material,
		MoveNumber:           input.MoveNumber,
		GamePhase:            input.GamePhase,
		BestMoveBeforePlayer: input.BestMoveBeforePlayer,
		PlayerMoveAssessment: input.PlayerMoveAssessment,
	}, retryNote)
	if err != nil {
		activity.GetLogger(ctx).Warn("claude commentary failed", "error", err)
		commentary = &coach.CommentaryResult{}
	}

	// Determine opponent side.
	opponentSide := "black"
	if input.PlayerColor == "black" {
		opponentSide = "white"
	}

	// Save opponent's move to store (seq is player's seq + 1).
	opponentMoveRecord := model.MoveRecord{
		Seq:               input.Seq,
		MoveNum:           input.MoveNumber,
		Side:              opponentSide,
		UCI:               input.OpponentMoveUCI,
		SAN:               input.OpponentMoveSAN,
		FEN:               input.FEN,
		Eval:              input.Eval,
		Reasoning:         input.Reasoning,
		PublicCommentary:  commentary.PublicCommentary,
		PrivateCommentary: commentary.PrivateCommentary,
		Timestamp:         time.Now(),
	}
	if err := a.Store.SaveMove(ctx, input.GameID, opponentMoveRecord); err != nil {
		activity.GetLogger(ctx).Warn("failed to save opponent move", "error", err)
	}

	return CommentaryResponse{
		PublicCommentary:  commentary.PublicCommentary,
		PrivateCommentary: commentary.PrivateCommentary,
	}, nil
}

// ProcessChatMessage handles a free-form chat message from the player.
func (a *Activities) ProcessChatMessage(ctx context.Context, input ProcessChatInput) (string, error) {
	go heartbeat(ctx)

	// Save player's message.
	if err := a.Store.SaveChatMessage(ctx, input.GameID, model.ChatMessage{
		Seq:       input.Seq,
		Role:      "player",
		Content:   input.Message,
		Timestamp: time.Now(),
	}); err != nil {
		activity.GetLogger(ctx).Warn("failed to save player chat message", "error", err)
	}

	// Get Claude's response via the existing session.
	reply, err := a.Coach.Chat(ctx, input.SessionID, input.Message, input.Moves, input.FocusArea, a.Engine)
	if err != nil {
		return "", fmt.Errorf("chat response: %w", err)
	}

	// Save coach's response.
	if err := a.Store.SaveChatMessage(ctx, input.GameID, model.ChatMessage{
		Seq:       input.Seq + 1,
		Role:      "coach",
		Content:   reply,
		Timestamp: time.Now(),
	}); err != nil {
		activity.GetLogger(ctx).Warn("failed to save coach chat message", "error", err)
	}

	return reply, nil
}

// GenerateGameTitle asks Claude to name the game.
func (a *Activities) GenerateGameTitle(ctx context.Context, input GenerateGameTitleInput) (string, error) {
	go heartbeat(ctx)

	title, err := a.Coach.GenerateGameTitle(ctx, input.SessionID, input.Result, input.MoveCount)
	if err != nil {
		return "", fmt.Errorf("generating title: %w", err)
	}

	if err := a.Store.UpdateGameTitle(ctx, input.GameID, title); err != nil {
		activity.GetLogger(ctx).Warn("failed to save game title", "error", err)
	}

	return title, nil
}

// BatchStockfishAnalysis evaluates positions in the game to assess move quality.
// Optimizations:
//   - Only analyzes positions before the player's moves (opponent is already strong)
//   - Uses shallow pre-filter (depth 6): skips deep analysis if eval change is small
//   - Depth 12 for deep analysis (sufficient for coaching)
//   - No candidate move generation (AnalyzeQuick)
func (a *Activities) BatchStockfishAnalysis(ctx context.Context, input PostGameAnalysisInput) (BatchAnalysisResult, error) {
	go heartbeat(ctx)

	const analysisDepth = 12

	// Validate the move list. If corrupted, rebuild from DB.
	moves := input.Moves
	if _, validErr := game.FromMoves(moves); validErr != nil {
		activity.GetLogger(ctx).Warn("move list corrupted in BatchStockfishAnalysis, rebuilding from DB", "error", validErr)
		_, dbMoves, dbErr := a.rebuildMovesFromDB(ctx, input.GameID)
		if dbErr != nil {
			return BatchAnalysisResult{}, fmt.Errorf("batch analysis move list corrupted and DB rebuild failed: %w", validErr)
		}
		moves = dbMoves
	}

	gm := game.New()

	type posAnalysis struct {
		Eval              float64
		BestMove          string
		BestMoveResultEval float64 // eval after applying best move (when played != best)
		HasBestComparison bool
	}
	positions := make([]posAnalysis, 0, len(moves)+1)

	// Analyze starting position.
	startAn, err := a.Engine.AnalyzeQuick(gm.Position(), analysisDepth)
	if err != nil {
		return BatchAnalysisResult{}, fmt.Errorf("analyzing starting position: %w", err)
	}
	positions = append(positions, posAnalysis{Eval: startAn.Eval, BestMove: startAn.BestMove})

	playerIsWhite := input.PlayerColor == "white"

	for i, uci := range moves {
		pos := gm.Position()

		// For player moves where played != best, evaluate the best move's result
		// BEFORE applying the played move (we need the pre-move position).
		isPlayerMove := (i%2 == 0) == playerIsWhite
		prevAnalysis := positions[len(positions)-1]

		if isPlayerMove && prevAnalysis.BestMove != "" && prevAnalysis.BestMove != uci {
			// Decode best move and evaluate the position it would create.
			notation := chess.UCINotation{}
			bestMove, decErr := notation.Decode(pos, prevAnalysis.BestMove)
			if decErr == nil {
				bestPos := pos.Update(bestMove)
				if len(bestPos.ValidMoves()) > 0 {
					bestAn, anErr := a.Engine.AnalyzeQuick(bestPos, analysisDepth)
					if anErr == nil {
						positions[len(positions)-1].BestMoveResultEval = bestAn.Eval
						positions[len(positions)-1].HasBestComparison = true
					}
				}
			}
		}

		if _, err := gm.ApplyMove(uci); err != nil {
			return BatchAnalysisResult{}, fmt.Errorf("applying move %d (%s): %w", i, uci, err)
		}

		afterPos := gm.Position()

		// Terminal position (checkmate/stalemate): no engine call needed.
		if len(afterPos.ValidMoves()) == 0 {
			var eval float64
			if strings.Contains(strings.ToLower(input.Result), "checkmate") {
				// Last move delivered checkmate. The side that just moved won.
				if i%2 == 0 {
					// White just moved and won.
					eval = 100.0
				} else {
					// Black just moved and won.
					eval = -100.0
				}
			}
			positions = append(positions, posAnalysis{Eval: eval})
			activity.RecordHeartbeat(ctx, map[string]any{"move": i + 1, "total": len(moves)})
			continue
		}

		// Evaluate position after the move at consistent depth.
		an, err := a.Engine.AnalyzeQuick(afterPos, analysisDepth)
		if err != nil {
			activity.GetLogger(ctx).Warn("analysis failed", "move", i, "error", err)
			positions = append(positions, posAnalysis{Eval: positions[len(positions)-1].Eval})
		} else {
			positions = append(positions, posAnalysis{Eval: an.Eval, BestMove: an.BestMove})
		}

		activity.RecordHeartbeat(ctx, map[string]any{"move": i + 1, "total": len(moves)})
	}

	// Build move evals from position analyses.
	gm2 := game.New()
	var moveEvals []MoveEvalRecord
	var criticalMoments []CriticalMoment
	var totalCPL float64
	var totalEvalLoss float64
	var playerMoves int

	for i, uci := range moves {
		side := "white"
		if i%2 == 1 {
			side = "black"
		}
		moveNum := (i / 2) + 1

		san, err := gm2.ApplyMove(uci)
		if err != nil {
			return BatchAnalysisResult{}, fmt.Errorf("replaying move %d (%s): %w", i, uci, err)
		}

		evalAfter := positions[i+1].Eval
		bestMove := positions[i].BestMove

		// Centipawn loss: how much worse is the played move vs. the best move?
		// When we have a best-move comparison (played != best and we evaluated
		// the best move's result), use that for accurate cpLoss.
		// Otherwise fall back to evalBefore - evalAfter.
		var cpLoss float64
		if positions[i].HasBestComparison {
			// True opportunity cost: eval after best move vs eval after played move.
			bestResultEval := positions[i].BestMoveResultEval
			if side == "white" {
				cpLoss = bestResultEval - evalAfter
			} else {
				cpLoss = evalAfter - bestResultEval
			}
		} else {
			evalBefore := positions[i].Eval
			if side == "white" {
				cpLoss = evalBefore - evalAfter
			} else {
				cpLoss = evalAfter - evalBefore
			}
		}
		if cpLoss < 0 {
			cpLoss = 0
		}

		quality := engine.CategorizeMoveQuality(cpLoss)

		record := MoveEvalRecord{
			MoveNum:   moveNum,
			Side:      side,
			UCI:       uci,
			SAN:       san,
			FEN:       gm2.FEN(),
			Eval:      evalAfter,
			BestMove:  bestMove,
			EvalDelta: cpLoss,
			Quality:   quality,
		}
		moveEvals = append(moveEvals, record)

		if side == input.PlayerColor {
			playerMoves++
			totalCPL += cpLoss * 100

			// Track how bad the position is after the player's move.
			clampedEval := evalAfter
			if clampedEval > 10 {
				clampedEval = 10
			} else if clampedEval < -10 {
				clampedEval = -10
			}
			if input.PlayerColor == "white" {
				totalEvalLoss += -clampedEval
			} else {
				totalEvalLoss += clampedEval
			}
		}

		// Critical moments: significant centipawn loss.
		if cpLoss > 1.0 {
			criticalMoments = append(criticalMoments, CriticalMoment{
				MoveNum:    moveNum,
				Side:       side,
				FEN:        gm2.FEN(),
				Played:     san,
				Best:       bestMove,
				EvalBefore: positions[i].Eval,
				EvalAfter:  evalAfter,
				Category:   quality,
			})
		}
	}

	avgCPL := 0.0
	avgEvalLoss := 0.0
	if playerMoves > 0 {
		avgCPL = totalCPL / float64(playerMoves)
		avgEvalLoss = totalEvalLoss / float64(playerMoves)
		if avgEvalLoss < 0 {
			avgEvalLoss = 0
		}
	}

	return BatchAnalysisResult{
		MoveEvals:       moveEvals,
		CriticalMoments: criticalMoments,
		Accuracy:        calculateAccuracy(moveEvals, input.PlayerColor),
		AvgCPL:          avgCPL,
		EstimatedRating: engine.EstimateRating(avgCPL, avgEvalLoss),
	}, nil
}

// ClaudeGameAnalysis runs Claude's post-game analysis using the existing session.
func (a *Activities) ClaudeGameAnalysis(ctx context.Context, input ClaudeAnalysisInput) (string, error) {
	go heartbeat(ctx)

	moveRecords := make([]model.MoveRecord, len(input.MoveEvals))
	for i, me := range input.MoveEvals {
		moveRecords[i] = model.MoveRecord{
			MoveNum:  me.MoveNum,
			Side:     me.Side,
			UCI:      me.UCI,
			SAN:      me.SAN,
			FEN:      me.FEN,
			Eval:     me.Eval,
			BestMove: me.BestMove,
		}
	}

	keyMoments := make([]model.KeyMoment, len(input.CriticalMoments))
	for i, cm := range input.CriticalMoments {
		keyMoments[i] = model.KeyMoment{
			MoveNum:    cm.MoveNum,
			Side:       cm.Side,
			FEN:        cm.FEN,
			Played:     cm.Played,
			Best:       cm.Best,
			EvalBefore: cm.EvalBefore,
			EvalAfter:  cm.EvalAfter,
			Category:   cm.Category,
		}
	}

	result, err := a.Coach.PostGameAnalysis(ctx, input.SessionID, moveRecords, keyMoments)
	if err != nil {
		return "", err
	}
	return result.Analysis, nil
}

// StoreGameAnalysis persists the game analysis.
func (a *Activities) StoreGameAnalysis(ctx context.Context, input StoreAnalysisInput) error {
	analysis := &model.GameAnalysis{
		ID:              fmt.Sprintf("analysis-%s", input.GameID),
		GameID:          input.GameID,
		Accuracy:        input.Accuracy,
		CentipawnLoss:   input.AvgCPL,
		EstimatedRating: input.EstimatedRating,
		Summary:         input.AnalysisText,
		CreatedAt:       time.Now(),
	}

	for _, cm := range input.CriticalMoments {
		analysis.KeyMoments = append(analysis.KeyMoments, model.KeyMoment{
			MoveNum:    cm.MoveNum,
			Side:       cm.Side,
			FEN:        cm.FEN,
			Played:     cm.Played,
			Best:       cm.Best,
			EvalBefore: cm.EvalBefore,
			EvalAfter:  cm.EvalAfter,
			Category:   cm.Category,
		})
	}

	return a.Store.SaveAnalysis(ctx, analysis)
}

// UpdatePlayerProfile updates the player profile with post-game stats.
func (a *Activities) UpdatePlayerProfile(ctx context.Context, input UpdatePlayerProfileInput) error {
	profile, err := a.Store.GetOrCreateProfile(ctx, input.PlayerID)
	if err != nil {
		return fmt.Errorf("loading profile: %w", err)
	}

	// Increment games played.
	profile.GamesPlayed++

	// Determine win/draw/loss.
	var isWin, isDraw bool
	if strings.Contains(input.Result, "draw") || strings.Contains(input.Result, "stalemate") {
		isDraw = true
	} else if strings.Contains(input.Result, input.PlayerColor+" wins") {
		isWin = true
	}

	// Update rolling averages for stats.
	n := float64(profile.GamesPlayed)
	if n == 1 {
		profile.Stats.AvgAccuracy = input.Accuracy
		profile.Stats.AvgCentipawnLoss = input.AvgCPL
		if isWin {
			profile.Stats.WinRate = 1.0
		} else if isDraw {
			profile.Stats.DrawRate = 1.0
		}
	} else {
		profile.Stats.AvgAccuracy += (input.Accuracy - profile.Stats.AvgAccuracy) / n
		profile.Stats.AvgCentipawnLoss += (input.AvgCPL - profile.Stats.AvgCentipawnLoss) / n

		oldWins := profile.Stats.WinRate * (n - 1)
		oldDraws := profile.Stats.DrawRate * (n - 1)
		if isWin {
			oldWins++
		} else if isDraw {
			oldDraws++
		}
		profile.Stats.WinRate = oldWins / n
		profile.Stats.DrawRate = oldDraws / n
	}

	// Update estimated rating.
	profile.EstimatedRating = input.EstimatedRating

	// Add rating history entry.
	profile.RatingHistory = append(profile.RatingHistory, model.RatingEntry{
		Rating:    input.EstimatedRating,
		GameID:    input.GameID,
		Timestamp: time.Now(),
	})

	if err := a.Store.UpdateProfile(ctx, profile); err != nil {
		return fmt.Errorf("saving profile: %w", err)
	}

	activity.GetLogger(ctx).Info("player profile updated",
		"player_id", input.PlayerID,
		"games_played", profile.GamesPlayed,
		"estimated_rating", input.EstimatedRating,
		"accuracy", input.Accuracy,
	)
	return nil
}

// calculateAccuracy computes what percentage of player moves were good.
// EvalDelta now represents centipawn loss (>= 0), where 0 is perfect.
func calculateAccuracy(evals []MoveEvalRecord, playerColor string) float64 {
	var good, total int
	for _, e := range evals {
		if e.Side != playerColor {
			continue
		}
		total++
		if e.EvalDelta < 0.5 {
			good++
		}
	}
	if total == 0 {
		return 0
	}
	return float64(good) / float64(total) * 100
}

// rebuildMovesFromDB loads moves from the database and validates them with the Go chess library.
// Returns a valid game manager or an error. Used as a fallback when the workflow's
// in-memory move list is corrupted (e.g., from a chess.js/notnil discrepancy).
func (a *Activities) rebuildMovesFromDB(ctx context.Context, gameID string) (*game.Manager, []string, error) {
	moves, err := a.Store.GetMoves(ctx, gameID)
	if err != nil {
		return nil, nil, fmt.Errorf("loading moves from DB: %w", err)
	}
	uciMoves := make([]string, len(moves))
	for i, m := range moves {
		uciMoves[i] = m.UCI
	}
	gm, err := game.FromMoves(uciMoves)
	if err != nil {
		return nil, nil, fmt.Errorf("replaying DB moves: %w", err)
	}
	return gm, uciMoves, nil
}

// activityRetryNote returns a correction note for Claude when an activity is being retried.
// On the first attempt it returns empty string. On retries, it returns a message that
// tells Claude its previous response couldn't be processed, so it can adjust.
func activityRetryNote(ctx context.Context) string {
	info := activity.GetInfo(ctx)
	if info.Attempt <= 0 {
		return ""
	}
	return fmt.Sprintf("[RETRY — attempt %d] Your previous response to this prompt could not be processed. The system encountered an error after your last reply. Please respond again carefully, ensuring valid JSON and a legal move from the candidate list.", info.Attempt+1)
}

// heartbeat sends periodic heartbeats to keep the activity alive.
func heartbeat(ctx context.Context) {
	ticker := time.NewTicker(30 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			activity.RecordHeartbeat(ctx, map[string]string{"stage": "running"})
		}
	}
}
