package worker

import (
	"fmt"
	"time"

	enums "go.temporal.io/api/enums/v1"
	"go.temporal.io/sdk/temporal"
	"go.temporal.io/sdk/workflow"

	"github.com/jdp/chess/internal/game"
	"github.com/jdp/chess/internal/model"
)

const (
	TaskQueueName     = "chess-coach"
	UpdatePlayerMove  = "player_move"
	UpdateChatMessage = "chat_message"
	UpdateResign      = "resign"
	QueryGameState    = "game_state"
)

// --- Workflow params and state ---

// GameSessionParams starts a new game session. Focus and session are pre-set.
type GameSessionParams struct {
	GameID       string `json:"game_id"`
	PlayerID     string `json:"player_id"`
	PlayerColor  string `json:"player_color"` // "white", "black"
	SessionID    string `json:"session_id"`
	FocusArea    string `json:"focus_area"`
	PlayerRating int    `json:"player_rating"`
}

// GameState is the workflow's internal state.
type GameState struct {
	GameID       string   `json:"game_id"`
	PlayerID     string   `json:"player_id"`
	PlayerColor  string   `json:"player_color"`
	PlayerRating int      `json:"player_rating"`
	SessionID    string   `json:"session_id"`
	FocusArea    string   `json:"focus_area"`
	Moves        []string `json:"moves"` // UCI moves in order
	Seq          int      `json:"seq"`   // game-wide event sequence counter
	Status       string   `json:"status"`
	ThinkingStep string   `json:"thinking_step,omitempty"` // current processing step: "analyzing", "selecting", "commenting"
	Result       string   `json:"result,omitempty"`
}

// nextSeq returns the current seq and increments it.
func (s *GameState) nextSeq() int {
	seq := s.Seq
	s.Seq++
	return seq
}

// --- Update handler types ---

type PlayerMoveInput struct {
	MoveUCI string `json:"move_uci"`
}

type MoveResponse struct {
	PlayerMoveSAN     string  `json:"player_move_san"`
	OpponentMoveUCI   string  `json:"opponent_move_uci"`
	OpponentMoveSAN   string  `json:"opponent_move_san"`
	PublicCommentary  string  `json:"public_commentary"`
	PrivateCommentary string  `json:"private_commentary"`
	Eval              float64 `json:"eval"`
	FEN               string  `json:"fen"`
	GameOver          bool    `json:"game_over"`
	Result            string  `json:"result,omitempty"`
}

type ChatInput struct {
	Message string `json:"message"`
}

type ChatResponse struct {
	Reply string `json:"reply"`
}

// --- Activity input/output types ---

type SetFocusInput struct {
	GameID      string `json:"game_id"`
	SessionID   string `json:"session_id"`
	FocusArea   string `json:"focus_area"`
	Seq         int    `json:"seq"`
	PlayerID    string `json:"player_id"`
	PlayerColor string `json:"player_color"`
}

// AnalyzePlayerMoveInput is the input for the player move assessment activity.
type AnalyzePlayerMoveInput struct {
	GameID       string   `json:"game_id"`
	PlayerID     string   `json:"player_id"`
	PlayerColor  string   `json:"player_color"`
	SessionID    string   `json:"session_id"`
	PlayerRating int      `json:"player_rating"`
	Moves        []string `json:"moves"` // all moves including the player's latest
	Seq          int      `json:"seq"`   // sequence number for the player move
}

// AnalyzePlayerMoveResponse is returned by AnalyzePlayerMove.
type AnalyzePlayerMoveResponse struct {
	PlayerMoveSAN string  `json:"player_move_san"`
	Assessment    string  `json:"assessment"` // Claude's brief assessment for post-game
	Eval          float64 `json:"eval"`       // eval after player's move
	BestMove      string  `json:"best_move"`  // Stockfish best at that position
	FEN           string  `json:"fen"`        // FEN after player's move
	Material      string  `json:"material"`
	MoveNumber    int     `json:"move_number"`
	GamePhase     string  `json:"game_phase"`
	GameOver      bool    `json:"game_over"`
	Result        string  `json:"result,omitempty"`
}

// SelectOpponentMoveInput is the input for the move selection activity.
type SelectOpponentMoveInput struct {
	GameID       string   `json:"game_id"`
	PlayerID     string   `json:"player_id"`
	PlayerColor  string   `json:"player_color"`
	SessionID    string   `json:"session_id"`
	PlayerRating int      `json:"player_rating"`
	Moves        []string `json:"moves"` // all moves including the player's latest
	Seq          int      `json:"seq"`   // sequence number for the player move
}

// SelectMoveResponse is returned by SelectOpponentMove with verified game state.
type SelectMoveResponse struct {
	PlayerMoveSAN   string  `json:"player_move_san"`
	OpponentMoveUCI string  `json:"opponent_move_uci"`
	OpponentMoveSAN string  `json:"opponent_move_san"`
	Reasoning       string  `json:"reasoning"`
	Eval            float64 `json:"eval"`             // eval after opponent move
	EvalFormatted   string  `json:"eval_formatted"`   // human-readable eval
	FEN             string  `json:"fen"`               // FEN after opponent move
	Material        string  `json:"material"`          // material summary after opponent move
	MoveNumber      int     `json:"move_number"`
	GamePhase       string  `json:"game_phase"`
	PositionStatus  string  `json:"position_status"`   // "Check", "Checkmate", etc.
	GameOver        bool    `json:"game_over"`
	Result          string  `json:"result,omitempty"`
}

// GenerateCommentaryInput is the input for the commentary generation activity.
type GenerateCommentaryInput struct {
	GameID              string  `json:"game_id"`
	SessionID           string  `json:"session_id"`
	PlayerColor         string  `json:"player_color"`
	Seq                 int     `json:"seq"`               // sequence number for the opponent move
	PlayerMoveSAN       string  `json:"player_move_san"`
	OpponentMoveUCI     string  `json:"opponent_move_uci"`
	OpponentMoveSAN     string  `json:"opponent_move_san"`
	Reasoning           string  `json:"reasoning"`
	Eval                float64 `json:"eval"`
	EvalFormatted       string  `json:"eval_formatted"`
	FEN                 string  `json:"fen"`
	Material            string  `json:"material"`
	MoveNumber          int     `json:"move_number"`
	GamePhase           string  `json:"game_phase"`
	PositionStatus      string  `json:"position_status"`
	GameOver            bool    `json:"game_over"`
	Result              string  `json:"result,omitempty"`
	BestMoveBeforePlayer string `json:"best_move_before_player,omitempty"` // Stockfish best move at the position before the player moved
	PlayerMoveAssessment string `json:"player_move_assessment,omitempty"`  // Claude's assessment of the player's move
}

// CommentaryResponse is returned by GenerateCommentary.
type CommentaryResponse struct {
	PublicCommentary  string `json:"public_commentary"`
	PrivateCommentary string `json:"private_commentary"`
}

// SelectFirstMoveInput is the input for Claude's opening move selection.
type SelectFirstMoveInput struct {
	GameID       string `json:"game_id"`
	PlayerColor  string `json:"player_color"`
	SessionID    string `json:"session_id"`
	PlayerRating int    `json:"player_rating"`
	Seq          int    `json:"seq"`
}

// SelectFirstMoveResponse is returned by SelectFirstMove with verified game state.
type SelectFirstMoveResponse struct {
	OpponentMoveUCI string  `json:"opponent_move_uci"`
	OpponentMoveSAN string  `json:"opponent_move_san"`
	Reasoning       string  `json:"reasoning"`
	Eval            float64 `json:"eval"`
	EvalFormatted   string  `json:"eval_formatted"`
	FEN             string  `json:"fen"`
	Material        string  `json:"material"`
	MoveNumber      int     `json:"move_number"`
	GamePhase       string  `json:"game_phase"`
	PositionStatus  string  `json:"position_status"`
}

type ProcessChatInput struct {
	GameID      string   `json:"game_id"`
	PlayerID    string   `json:"player_id"`
	PlayerColor string   `json:"player_color"`
	SessionID   string   `json:"session_id"`
	FocusArea   string   `json:"focus_area"`
	Moves       []string `json:"moves"`
	Message     string   `json:"message"`
	Seq         int      `json:"seq"`
}

type UpdateGameStatusInput struct {
	GameID    string           `json:"game_id"`
	Status    model.GameStatus `json:"status"`
	Result    string           `json:"result"`
	FocusArea string           `json:"focus_area"`
	SessionID string           `json:"session_id"`
}

type GenerateGameTitleInput struct {
	GameID    string `json:"game_id"`
	SessionID string `json:"session_id"`
	Result    string `json:"result"`
	MoveCount int    `json:"move_count"`
}

type PostGameAnalysisInput struct {
	GameID      string   `json:"game_id"`
	PlayerID    string   `json:"player_id"`
	PlayerColor string   `json:"player_color"`
	SessionID   string   `json:"session_id"`
	Moves       []string `json:"moves"`
	Result      string   `json:"result"`
}

type ClaudeAnalysisInput struct {
	GameID          string           `json:"game_id"`
	PlayerID        string           `json:"player_id"`
	SessionID       string           `json:"session_id"`
	MoveEvals       []MoveEvalRecord `json:"move_evals"`
	CriticalMoments []CriticalMoment `json:"critical_moments"`
}

type StoreAnalysisInput struct {
	GameID          string           `json:"game_id"`
	AnalysisText    string           `json:"analysis_text"`
	MoveEvals       []MoveEvalRecord `json:"move_evals"`
	CriticalMoments []CriticalMoment `json:"critical_moments"`
	Accuracy        float64          `json:"accuracy"`
	AvgCPL          float64          `json:"avg_cpl"`
	EstimatedRating int              `json:"estimated_rating"`
}

type BatchAnalysisResult struct {
	MoveEvals       []MoveEvalRecord `json:"move_evals"`
	CriticalMoments []CriticalMoment `json:"critical_moments"`
	Accuracy        float64          `json:"accuracy"`
	AvgCPL          float64          `json:"avg_cpl"`
	EstimatedRating int              `json:"estimated_rating"`
}

type MoveEvalRecord struct {
	MoveNum   int     `json:"move_num"`
	Side      string  `json:"side"`
	UCI       string  `json:"uci"`
	SAN       string  `json:"san"`
	FEN       string  `json:"fen"`
	Eval      float64 `json:"eval"`
	BestMove  string  `json:"best_move"`
	EvalDelta float64 `json:"eval_delta"`
	Quality   string  `json:"quality"`
}

type UpdatePlayerProfileInput struct {
	PlayerID        string  `json:"player_id"`
	GameID          string  `json:"game_id"`
	Result          string  `json:"result"`
	PlayerColor     string  `json:"player_color"`
	Accuracy        float64 `json:"accuracy"`
	AvgCPL          float64 `json:"avg_cpl"`
	EstimatedRating int     `json:"estimated_rating"`
}

type CriticalMoment struct {
	MoveNum    int     `json:"move_num"`
	Side       string  `json:"side"`
	FEN        string  `json:"fen"`
	Played     string  `json:"played"`
	Best       string  `json:"best"`
	EvalBefore float64 `json:"eval_before"`
	EvalAfter  float64 `json:"eval_after"`
	Category   string  `json:"category"`
}

// persistFinished saves the finished game status to the database.
func persistFinished(ctx workflow.Context, logger interface{ Warn(string, ...any) }, state *GameState) {
	dbCtx := workflow.WithActivityOptions(ctx, workflow.ActivityOptions{
		StartToCloseTimeout: 10 * time.Second,
		RetryPolicy:         &temporal.RetryPolicy{MaximumAttempts: 2},
	})
	if err := workflow.ExecuteActivity(dbCtx, "UpdateGameStatus", UpdateGameStatusInput{
		GameID:    state.GameID,
		Status:    model.GameStatusFinished,
		Result:    state.Result,
		FocusArea: state.FocusArea,
		SessionID: state.SessionID,
	}).Get(ctx, nil); err != nil {
		logger.Warn("failed to persist finished status", "error", err)
	}
}

// --- Workflows ---

// GameSessionWorkflow manages a single chess game session.
func GameSessionWorkflow(ctx workflow.Context, params GameSessionParams) error {
	logger := workflow.GetLogger(ctx)
	logger.Info("game session started", "game_id", params.GameID, "player_color", params.PlayerColor)

	state := &GameState{
		GameID:       params.GameID,
		PlayerID:     params.PlayerID,
		PlayerColor:  params.PlayerColor,
		SessionID:    params.SessionID,
		FocusArea:    params.FocusArea,
		PlayerRating: params.PlayerRating,
		Status:       "pending",
	}

	// Register query handler for game state.
	if err := workflow.SetQueryHandler(ctx, QueryGameState, func() (*GameState, error) {
		return state, nil
	}); err != nil {
		return fmt.Errorf("registering query handler: %w", err)
	}

	// Register update handlers.

	// Register player_move update handler.
	workflow.SetUpdateHandlerWithOptions(ctx, UpdatePlayerMove,
		func(ctx workflow.Context, input PlayerMoveInput) (MoveResponse, error) {
			// Validate the move against the Go chess library BEFORE mutating state.
			// This prevents state corruption if chess.js (frontend) and notnil/chess (backend)
			// disagree on move legality — without this, an illegal move gets permanently
			// stuck in state.Moves and corrupts all subsequent activity calls.
			candidateMoves := append(state.Moves, input.MoveUCI)
			if _, validErr := game.FromMoves(candidateMoves); validErr != nil {
				// state.Moves may be corrupted from a previous discrepancy.
				// Rebuild from the database and retry validation.
				logger.Warn("move validation failed, attempting DB rebuild",
					"move", input.MoveUCI,
					"move_count", len(state.Moves),
					"error", validErr,
				)

				rebuildCtx := workflow.WithActivityOptions(ctx, workflow.ActivityOptions{
					StartToCloseTimeout: 10 * time.Second,
					RetryPolicy:         &temporal.RetryPolicy{MaximumAttempts: 2},
				})
				var dbMoves []string
				if rebuildErr := workflow.ExecuteActivity(rebuildCtx, "RebuildMoveList", state.GameID).Get(ctx, &dbMoves); rebuildErr != nil {
					return MoveResponse{}, fmt.Errorf("illegal move (DB rebuild also failed): %w", validErr)
				}

				// Retry with the DB-sourced move list.
				candidateMoves = append(dbMoves, input.MoveUCI)
				if _, validErr2 := game.FromMoves(candidateMoves); validErr2 != nil {
					// Log the FEN so we can reproduce the discrepancy.
					if pre, preErr := game.FromMoves(dbMoves); preErr == nil {
						logger.Warn("move rejected after DB rebuild",
							"move", input.MoveUCI,
							"fen", pre.FEN(),
							"legal_moves", pre.LegalMoves(),
							"move_count", len(dbMoves),
							"error", validErr2,
						)
					}
					return MoveResponse{}, fmt.Errorf("illegal move: %w", validErr2)
				}

				logger.Info("DB rebuild recovered corrupted move list",
					"old_count", len(state.Moves),
					"db_count", len(dbMoves),
				)
			}

			// Move is valid — now safe to mutate state.
			state.Moves = candidateMoves
			seq := state.nextSeq() // seq for the player move; opponent gets seq+1

			claudeCtx := workflow.WithActivityOptions(ctx, workflow.ActivityOptions{
				StartToCloseTimeout: 2 * time.Minute,
				HeartbeatTimeout:    60 * time.Second,
				RetryPolicy:         &temporal.RetryPolicy{MaximumAttempts: 2},
			})

			// Activity 1: Analyze the player's move (eval + Claude assessment).
			state.ThinkingStep = "analyzing"
			var analyzeResp AnalyzePlayerMoveResponse
			err := workflow.ExecuteActivity(claudeCtx, "AnalyzePlayerMove", AnalyzePlayerMoveInput{
				GameID:       state.GameID,
				PlayerID:     state.PlayerID,
				PlayerColor:  state.PlayerColor,
				SessionID:    state.SessionID,
				PlayerRating: state.PlayerRating,
				Moves:        state.Moves,
				Seq:          seq,
			}).Get(ctx, &analyzeResp)
			if err != nil {
				return MoveResponse{}, fmt.Errorf("analyzing player move: %w", err)
			}

			// If game ended on the player's move, no opponent move or commentary needed.
			if analyzeResp.GameOver {
				state.ThinkingStep = ""
				state.Status = "finished"
				state.Result = analyzeResp.Result
				persistFinished(ctx, logger, state)
				return MoveResponse{
					PlayerMoveSAN: analyzeResp.PlayerMoveSAN,
					Eval:          analyzeResp.Eval,
					FEN:           analyzeResp.FEN,
					GameOver:      true,
					Result:        analyzeResp.Result,
				}, nil
			}

			// Activity 2: Select opponent's move.
			state.ThinkingStep = "selecting"
			var selectResp SelectMoveResponse
			err = workflow.ExecuteActivity(claudeCtx, "SelectOpponentMove", SelectOpponentMoveInput{
				GameID:       state.GameID,
				PlayerID:     state.PlayerID,
				PlayerColor:  state.PlayerColor,
				SessionID:    state.SessionID,
				PlayerRating: state.PlayerRating,
				Moves:        state.Moves,
				Seq:          seq,
			}).Get(ctx, &selectResp)
			if err != nil {
				return MoveResponse{}, fmt.Errorf("selecting move: %w", err)
			}

			// Opponent move was selected — increment seq and record it.
			opponentSeq := state.nextSeq()
			state.Moves = append(state.Moves, selectResp.OpponentMoveUCI)

			// Activity 3: Generate commentary with verified game state.
			state.ThinkingStep = "commenting"
			var commentaryResp CommentaryResponse
			err = workflow.ExecuteActivity(claudeCtx, "GenerateCommentary", GenerateCommentaryInput{
				GameID:               state.GameID,
				SessionID:            state.SessionID,
				PlayerColor:          state.PlayerColor,
				Seq:                  opponentSeq,
				PlayerMoveSAN:        selectResp.PlayerMoveSAN,
				OpponentMoveUCI:      selectResp.OpponentMoveUCI,
				OpponentMoveSAN:      selectResp.OpponentMoveSAN,
				Reasoning:            selectResp.Reasoning,
				Eval:                 selectResp.Eval,
				EvalFormatted:        selectResp.EvalFormatted,
				FEN:                  selectResp.FEN,
				Material:             selectResp.Material,
				MoveNumber:           selectResp.MoveNumber,
				GamePhase:            selectResp.GamePhase,
				PositionStatus:       selectResp.PositionStatus,
				GameOver:             selectResp.GameOver,
				Result:               selectResp.Result,
				BestMoveBeforePlayer: analyzeResp.BestMove,
				PlayerMoveAssessment: analyzeResp.Assessment,
			}).Get(ctx, &commentaryResp)
			if err != nil {
				// Commentary failure is non-fatal — the move was already selected and saved.
				logger.Warn("commentary generation failed", "error", err)
			}

			state.ThinkingStep = ""

			if selectResp.GameOver {
				state.Status = "finished"
				state.Result = selectResp.Result
				persistFinished(ctx, logger, state)
			}

			return MoveResponse{
				PlayerMoveSAN:     selectResp.PlayerMoveSAN,
				OpponentMoveUCI:   selectResp.OpponentMoveUCI,
				OpponentMoveSAN:   selectResp.OpponentMoveSAN,
				PublicCommentary:  commentaryResp.PublicCommentary,
				PrivateCommentary: commentaryResp.PrivateCommentary,
				Eval:              selectResp.Eval,
				FEN:               selectResp.FEN,
				GameOver:          selectResp.GameOver,
				Result:            selectResp.Result,
			}, nil
		},
		workflow.UpdateHandlerOptions{
			Validator: func(ctx workflow.Context, input PlayerMoveInput) error {
				if input.MoveUCI == "" {
					return fmt.Errorf("move_uci is required")
				}
				if state.Status != "active" {
					return fmt.Errorf("game is not active (status: %s)", state.Status)
				}
				return nil
			},
		},
	)

	// Register chat_message update handler.
	workflow.SetUpdateHandlerWithOptions(ctx, UpdateChatMessage,
		func(ctx workflow.Context, input ChatInput) (ChatResponse, error) {
			seq := state.nextSeq() // player message seq; coach reply gets seq+1

			actCtx := workflow.WithActivityOptions(ctx, workflow.ActivityOptions{
				StartToCloseTimeout: 2 * time.Minute,
				HeartbeatTimeout:    60 * time.Second,
				RetryPolicy:         &temporal.RetryPolicy{MaximumAttempts: 2},
			})

			var reply string
			err := workflow.ExecuteActivity(actCtx, "ProcessChatMessage", ProcessChatInput{
				GameID:      state.GameID,
				PlayerID:    state.PlayerID,
				PlayerColor: state.PlayerColor,
				SessionID:   state.SessionID,
				FocusArea:   state.FocusArea,
				Moves:       state.Moves,
				Message:     input.Message,
				Seq:         seq,
			}).Get(ctx, &reply)
			if err != nil {
				return ChatResponse{}, fmt.Errorf("processing chat: %w", err)
			}

			// Increment seq for the coach reply.
			state.nextSeq()

			return ChatResponse{Reply: reply}, nil
		},
		workflow.UpdateHandlerOptions{},
	)

	// Register resign update handler.
	// The handler persists the result to the DB and stores it in state,
	// then signals resignCh so the main loop can set status="finished" AFTER
	// the update has returned its response to the caller.
	resignCh := workflow.NewChannel(ctx)
	workflow.SetUpdateHandlerWithOptions(ctx, UpdateResign,
		func(ctx workflow.Context) (string, error) {
			// Determine result: the player who resigns loses.
			winner := "white"
			if state.PlayerColor == "white" {
				winner = "black"
			}
			result := fmt.Sprintf("%s wins by resignation", winner)

			state.Result = result

			// Persist finished status to DB.
			dbCtx := workflow.WithActivityOptions(ctx, workflow.ActivityOptions{
				StartToCloseTimeout: 10 * time.Second,
				RetryPolicy:         &temporal.RetryPolicy{MaximumAttempts: 2},
			})
			if err := workflow.ExecuteActivity(dbCtx, "UpdateGameStatus", UpdateGameStatusInput{
				GameID:    state.GameID,
				Status:    model.GameStatusFinished,
				Result:    result,
				FocusArea: state.FocusArea,
				SessionID: state.SessionID,
			}).Get(ctx, nil); err != nil {
				logger.Warn("failed to persist resign status", "error", err)
			}

			// Signal the main loop — do NOT set state.Status here,
			// because that would wake Await and race the workflow to exit
			// before this handler returns the response to the caller.
			resignCh.Send(ctx, true)

			return result, nil
		},
		workflow.UpdateHandlerOptions{
			Validator: func(ctx workflow.Context) error {
				if state.Status != "active" {
					return fmt.Errorf("game is not active (status: %s)", state.Status)
				}
				return nil
			},
		},
	)

	// Tell the session about the focus area choice and get introduction.
	focusCtx := workflow.WithActivityOptions(ctx, workflow.ActivityOptions{
		StartToCloseTimeout: 2 * time.Minute,
		HeartbeatTimeout:    60 * time.Second,
		RetryPolicy:         &temporal.RetryPolicy{MaximumAttempts: 2},
	})
	introSeq := state.nextSeq()
	var introduction string
	if err := workflow.ExecuteActivity(focusCtx, "SetFocus", SetFocusInput{
		GameID:      state.GameID,
		SessionID:   state.SessionID,
		FocusArea:   state.FocusArea,
		Seq:         introSeq,
		PlayerID:    params.PlayerID,
		PlayerColor: params.PlayerColor,
	}).Get(ctx, &introduction); err != nil {
		logger.Warn("failed to set focus in session", "error", err)
	}

	// Now that session is fully initialized, accept moves.
	state.Status = "active"

	// If player is black, Claude makes the first move (two activities).
	if state.PlayerColor == "black" {
		claudeCtx := workflow.WithActivityOptions(ctx, workflow.ActivityOptions{
			StartToCloseTimeout: 2 * time.Minute,
			HeartbeatTimeout:    60 * time.Second,
			RetryPolicy:         &temporal.RetryPolicy{MaximumAttempts: 2},
		})
		seq := state.nextSeq()

		// Activity 1: Select opening move.
		var selectResp SelectFirstMoveResponse
		if err := workflow.ExecuteActivity(claudeCtx, "SelectFirstMove", SelectFirstMoveInput{
			GameID:       state.GameID,
			PlayerColor:  state.PlayerColor,
			SessionID:    state.SessionID,
			PlayerRating: state.PlayerRating,
			Seq:          seq,
		}).Get(ctx, &selectResp); err != nil {
			return fmt.Errorf("claude first move selection: %w", err)
		}
		state.Moves = append(state.Moves, selectResp.OpponentMoveUCI)

		// Activity 2: Generate commentary for the opening move.
		commentarySeq := state.nextSeq()
		var commentaryResp CommentaryResponse
		if err := workflow.ExecuteActivity(claudeCtx, "GenerateCommentary", GenerateCommentaryInput{
			GameID:          state.GameID,
			SessionID:       state.SessionID,
			PlayerColor:     state.PlayerColor,
			Seq:             commentarySeq,
			PlayerMoveSAN:   "(game start)",
			OpponentMoveUCI: selectResp.OpponentMoveUCI,
			OpponentMoveSAN: selectResp.OpponentMoveSAN,
			Reasoning:       selectResp.Reasoning,
			Eval:            selectResp.Eval,
			EvalFormatted:   selectResp.EvalFormatted,
			FEN:             selectResp.FEN,
			Material:        selectResp.Material,
			MoveNumber:      selectResp.MoveNumber,
			GamePhase:       selectResp.GamePhase,
			PositionStatus:  selectResp.PositionStatus,
		}).Get(ctx, &commentaryResp); err != nil {
			logger.Warn("first move commentary failed", "error", err)
		}

		logger.Info("claude opening move", "move", selectResp.OpponentMoveSAN)
	}

	// Persist active status + focus + sessionID to DB.
	quickCtx := workflow.WithActivityOptions(ctx, workflow.ActivityOptions{
		StartToCloseTimeout: 10 * time.Second,
		RetryPolicy:         &temporal.RetryPolicy{MaximumAttempts: 2},
	})
	if err := workflow.ExecuteActivity(quickCtx, "UpdateGameStatus", UpdateGameStatusInput{
		GameID:    state.GameID,
		Status:    model.GameStatusActive,
		FocusArea: state.FocusArea,
		SessionID: state.SessionID,
	}).Get(ctx, nil); err != nil {
		logger.Warn("failed to persist game status", "error", err)
	}

	// Wait for game to end. Two paths:
	// 1. player_move handler sets state.Status = "finished" (checkmate, stalemate)
	// 2. resign handler sends on resignCh after persisting + returning result
	//
	// We spawn a coroutine to drain resignCh and set status there, so both
	// paths converge on the same Await condition.
	workflow.Go(ctx, func(gCtx workflow.Context) {
		var v bool
		resignCh.Receive(gCtx, &v)
		state.Status = "finished"
	})

	if err := workflow.Await(ctx, func() bool { return state.Status == "finished" }); err != nil {
		return fmt.Errorf("waiting for game to finish: %w", err)
	}

	logger.Info("game finished", "result", state.Result, "moves", len(state.Moves))

	// Start post-game analysis as a child workflow (fire-and-forget so parent can complete).
	childCtx := workflow.WithChildOptions(ctx, workflow.ChildWorkflowOptions{
		WorkflowID:            fmt.Sprintf("analysis-%s", state.GameID),
		ParentClosePolicy:     enums.PARENT_CLOSE_POLICY_ABANDON,
		WorkflowIDReusePolicy: enums.WORKFLOW_ID_REUSE_POLICY_ALLOW_DUPLICATE,
	})

	childFuture := workflow.ExecuteChildWorkflow(childCtx, PostGameAnalysisWorkflow, PostGameAnalysisInput{
		GameID:      state.GameID,
		PlayerID:    state.PlayerID,
		PlayerColor: state.PlayerColor,
		SessionID:   state.SessionID,
		Moves:       state.Moves,
		Result:      state.Result,
	})

	// Wait until the child workflow is scheduled by the server before exiting.
	// Without this, the parent can complete before the child is registered,
	// causing it to be cancelled despite PARENT_CLOSE_POLICY_ABANDON.
	if err := childFuture.GetChildWorkflowExecution().Get(ctx, nil); err != nil {
		logger.Warn("failed to start post-game analysis", "error", err)
	}

	return nil
}

// PostGameAnalysisWorkflow runs deep analysis after a game ends.
func PostGameAnalysisWorkflow(ctx workflow.Context, input PostGameAnalysisInput) error {
	logger := workflow.GetLogger(ctx)
	logger.Info("post-game analysis started", "game_id", input.GameID)

	// Generate a title for the game (quick, non-blocking).
	titleCtx := workflow.WithActivityOptions(ctx, workflow.ActivityOptions{
		StartToCloseTimeout: 1 * time.Minute,
		HeartbeatTimeout:    60 * time.Second,
		RetryPolicy:         &temporal.RetryPolicy{MaximumAttempts: 2},
	})
	var title string
	if err := workflow.ExecuteActivity(titleCtx, "GenerateGameTitle", GenerateGameTitleInput{
		GameID:    input.GameID,
		SessionID: input.SessionID,
		Result:    input.Result,
		MoveCount: len(input.Moves),
	}).Get(ctx, &title); err != nil {
		logger.Warn("failed to generate game title", "error", err)
	} else {
		logger.Info("game titled", "title", title)
	}

	longCtx := workflow.WithActivityOptions(ctx, workflow.ActivityOptions{
		StartToCloseTimeout: 10 * time.Minute,
		HeartbeatTimeout:    60 * time.Second,
		RetryPolicy:         &temporal.RetryPolicy{MaximumAttempts: 2},
	})

	// Step 1: Batch Stockfish analysis.
	var analysisData BatchAnalysisResult
	if err := workflow.ExecuteActivity(longCtx, "BatchStockfishAnalysis", input).Get(ctx, &analysisData); err != nil {
		return fmt.Errorf("batch analysis: %w", err)
	}

	// Step 2: Claude game analysis (uses existing session).
	var analysisText string
	if err := workflow.ExecuteActivity(longCtx, "ClaudeGameAnalysis", ClaudeAnalysisInput{
		GameID:          input.GameID,
		PlayerID:        input.PlayerID,
		SessionID:       input.SessionID,
		MoveEvals:       analysisData.MoveEvals,
		CriticalMoments: analysisData.CriticalMoments,
	}).Get(ctx, &analysisText); err != nil {
		return fmt.Errorf("claude analysis: %w", err)
	}

	// Step 3: Store analysis.
	quickCtx := workflow.WithActivityOptions(ctx, workflow.ActivityOptions{
		StartToCloseTimeout: 30 * time.Second,
		RetryPolicy:         &temporal.RetryPolicy{MaximumAttempts: 2},
	})

	if err := workflow.ExecuteActivity(quickCtx, "StoreGameAnalysis", StoreAnalysisInput{
		GameID:          input.GameID,
		AnalysisText:    analysisText,
		MoveEvals:       analysisData.MoveEvals,
		CriticalMoments: analysisData.CriticalMoments,
		Accuracy:        analysisData.Accuracy,
		AvgCPL:          analysisData.AvgCPL,
		EstimatedRating: analysisData.EstimatedRating,
	}).Get(ctx, nil); err != nil {
		return fmt.Errorf("storing analysis: %w", err)
	}

	// Step 4: Update player profile with game stats.
	logger.Info("starting player profile update", "player_id", input.PlayerID, "estimated_rating", analysisData.EstimatedRating)
	if err := workflow.ExecuteActivity(quickCtx, "UpdatePlayerProfile", UpdatePlayerProfileInput{
		PlayerID:        input.PlayerID,
		GameID:          input.GameID,
		Result:          input.Result,
		PlayerColor:     input.PlayerColor,
		Accuracy:        analysisData.Accuracy,
		AvgCPL:          analysisData.AvgCPL,
		EstimatedRating: analysisData.EstimatedRating,
	}).Get(ctx, nil); err != nil {
		logger.Warn("failed to update player profile", "error", err)
	}

	logger.Info("post-game analysis complete", "game_id", input.GameID)
	return nil
}
