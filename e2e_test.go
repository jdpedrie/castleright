package main

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"testing"
	"time"

	"go.temporal.io/sdk/client"
	"go.temporal.io/sdk/worker"

	"github.com/jdp/chess/internal/coach"
	"github.com/jdp/chess/internal/config"
	"github.com/jdp/chess/internal/engine"
	"github.com/jdp/chess/internal/store"
	temporalclient "github.com/jdp/chess/internal/temporal"
	w "github.com/jdp/chess/internal/worker"
)

func TestE2E_GameSession(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping e2e test in short mode")
	}

	slog.SetDefault(slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelInfo})))

	cfg, err := config.Load("config.yaml")
	if err != nil {
		t.Fatalf("loading config: %v", err)
	}
	// Use a temp database for the test.
	cfg.Database.Path = t.TempDir() + "/test.db"

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()

	// --- 1. Start Stockfish ---
	t.Log("Starting Stockfish...")
	eng, err := engine.New(cfg.Stockfish.Path, cfg.Stockfish.Depth, cfg.Stockfish.MultiPV, cfg.Stockfish.Threads, cfg.Stockfish.HashMB)
	if err != nil {
		t.Fatalf("starting stockfish: %v", err)
	}
	defer eng.Close()
	t.Log("Stockfish started")

	// --- 2. Open database ---
	st, err := store.NewSQLite(cfg.Database.Path)
	if err != nil {
		t.Fatalf("opening database: %v", err)
	}
	defer st.Close()
	t.Log("Database opened")

	// --- 3. Create coach ---
	c := coach.New(cfg.Claude.Model, cfg.Claude.MaxTurns)

	// --- 4. Connect to Temporal ---
	t.Log("Connecting to Temporal...")
	tc, err := temporalclient.Dial(ctx, cfg.Temporal.Address, cfg.Temporal.Namespace)
	if err != nil {
		t.Fatalf("connecting to temporal: %v", err)
	}
	defer tc.Close()
	t.Log("Temporal connected")

	// --- 5. Start worker ---
	taskQueue := cfg.Temporal.TaskQueue + "-test"
	wkr := worker.New(tc, taskQueue, worker.Options{})
	wkr.RegisterWorkflow(w.GameSessionWorkflow)
	wkr.RegisterWorkflow(w.PostGameAnalysisWorkflow)
	activities := &w.Activities{
		Engine: eng,
		Store:  st,
		Coach:  c,
	}
	wkr.RegisterActivity(activities)

	go func() {
		if err := wkr.Run(worker.InterruptCh()); err != nil {
			t.Logf("worker error: %v", err)
		}
	}()
	defer wkr.Stop()
	t.Log("Worker started")

	// --- 6. Start a game workflow ---
	gameID := fmt.Sprintf("test-game-%d", time.Now().UnixMilli())
	game, err := st.CreateGame(ctx, "default", "white")
	if err != nil {
		t.Fatalf("creating game: %v", err)
	}
	gameID = game.ID
	t.Logf("Game created: %s", gameID)

	workflowID := fmt.Sprintf("game-%s", gameID)
	run, err := tc.ExecuteWorkflow(ctx, client.StartWorkflowOptions{
		ID:        workflowID,
		TaskQueue: taskQueue,
	}, w.GameSessionWorkflow, w.GameSessionParams{
		GameID:      gameID,
		PlayerID:    "default",
		PlayerColor: "white",
	})
	if err != nil {
		t.Fatalf("starting workflow: %v", err)
	}
	t.Logf("Workflow started: %s (run: %s)", run.GetID(), run.GetRunID())

	// Give the workflow a moment to register handlers and generate the menu.
	time.Sleep(2 * time.Second)

	// --- 7. Query game state to see the coaching menu ---
	t.Log("Querying game state for coaching menu...")
	var state w.GameState
	resp, err := tc.QueryWorkflow(ctx, workflowID, "", w.QueryGameState)
	if err != nil {
		t.Logf("query failed (menu may still be generating): %v", err)
	} else if err := resp.Get(&state); err != nil {
		t.Logf("decoding state: %v", err)
	} else {
		t.Logf("Game status: %s", state.Status)
		if state.MenuText != "" {
			t.Logf("Coaching menu:\n%s", state.MenuText)
		}
	}

	// --- 8. Set focus area ---
	t.Log("Setting focus area to 'piece_safety'...")
	updateHandle, err := tc.UpdateWorkflow(ctx, client.UpdateWorkflowOptions{
		WorkflowID:   workflowID,
		UpdateName:   w.UpdateSetFocus,
		Args:         []interface{}{w.FocusInput{FocusArea: "piece_safety"}},
		WaitForStage: client.WorkflowUpdateStageCompleted,
	})
	if err != nil {
		t.Fatalf("sending set_focus update: %v", err)
	}
	var focusResp string
	if err := updateHandle.Get(ctx, &focusResp); err != nil {
		t.Fatalf("set_focus result: %v", err)
	}
	t.Logf("Focus response: %s", focusResp)

	// --- 9. Wait for game to become active ---
	t.Log("Waiting for game to become active...")
	for {
		var pollState w.GameState
		qr, qerr := tc.QueryWorkflow(ctx, workflowID, "", w.QueryGameState)
		if qerr == nil {
			if err := qr.Get(&pollState); err == nil && pollState.Status == "active" {
				t.Log("Game is active")
				break
			}
		}
		time.Sleep(500 * time.Millisecond)
	}

	// --- 10. Submit a player move (e2e4) ---
	t.Log("Submitting player move: e2e4...")
	moveHandle, err := tc.UpdateWorkflow(ctx, client.UpdateWorkflowOptions{
		WorkflowID:   workflowID,
		UpdateName:   w.UpdatePlayerMove,
		Args:         []interface{}{w.PlayerMoveInput{MoveUCI: "e2e4"}},
		WaitForStage: client.WorkflowUpdateStageCompleted,
	})
	if err != nil {
		t.Fatalf("sending player_move update: %v", err)
	}

	var moveResp w.MoveResponse
	if err := moveHandle.Get(ctx, &moveResp); err != nil {
		t.Fatalf("player_move result: %v", err)
	}

	t.Logf("Player move: %s", moveResp.PlayerMoveSAN)
	t.Logf("Opponent move: %s (%s)", moveResp.OpponentMoveSAN, moveResp.OpponentMoveUCI)
	t.Logf("Eval: %.2f", moveResp.Eval)
	t.Logf("Public commentary: %s", moveResp.PublicCommentary)
	t.Logf("Private commentary: %s", moveResp.PrivateCommentary)
	t.Logf("FEN: %s", moveResp.FEN)
	t.Logf("Game over: %v", moveResp.GameOver)

	// --- 10. Verify results ---
	if moveResp.OpponentMoveUCI == "" {
		t.Fatal("expected opponent move, got empty string")
	}
	if moveResp.FEN == "" {
		t.Fatal("expected FEN, got empty string")
	}
	t.Logf("Public commentary present: %v", moveResp.PublicCommentary != "")

	// --- 11. Send a chat message ---
	t.Log("Sending chat message: 'Why did you play that?'...")
	chatHandle, err := tc.UpdateWorkflow(ctx, client.UpdateWorkflowOptions{
		WorkflowID:   workflowID,
		UpdateName:   w.UpdateChatMessage,
		Args:         []interface{}{w.ChatInput{Message: "Why did you play that?"}},
		WaitForStage: client.WorkflowUpdateStageCompleted,
	})
	if err != nil {
		t.Fatalf("sending chat update: %v", err)
	}

	var chatResp w.ChatResponse
	if err := chatHandle.Get(ctx, &chatResp); err != nil {
		t.Fatalf("chat result: %v", err)
	}
	t.Logf("Chat reply: %s", chatResp.Reply)

	if chatResp.Reply == "" {
		t.Fatal("expected chat reply, got empty string")
	}

	// --- 12. Submit a second move ---
	t.Log("Submitting second move...")
	// Query state to see what moves have been played so we can pick a legal one.
	resp2, err := tc.QueryWorkflow(ctx, workflowID, "", w.QueryGameState)
	if err != nil {
		t.Fatalf("querying state: %v", err)
	}
	if err := resp2.Get(&state); err != nil {
		t.Fatalf("decoding state: %v", err)
	}
	t.Logf("Moves so far: %v", state.Moves)

	// Play d2d4 as the second move.
	moveHandle2, err := tc.UpdateWorkflow(ctx, client.UpdateWorkflowOptions{
		WorkflowID:   workflowID,
		UpdateName:   w.UpdatePlayerMove,
		Args:         []interface{}{w.PlayerMoveInput{MoveUCI: "d2d4"}},
		WaitForStage: client.WorkflowUpdateStageCompleted,
	})
	if err != nil {
		t.Fatalf("sending second move update: %v", err)
	}

	var moveResp2 w.MoveResponse
	if err := moveHandle2.Get(ctx, &moveResp2); err != nil {
		t.Fatalf("second move result: %v", err)
	}
	t.Logf("Second move - Opponent: %s, Eval: %.2f", moveResp2.OpponentMoveSAN, moveResp2.Eval)
	t.Logf("Second move public commentary: %s", moveResp2.PublicCommentary)
	t.Logf("Second move private commentary: %s", moveResp2.PrivateCommentary)

	// --- 13. Verify database state ---
	dbGame, err := st.GetGame(ctx, gameID)
	if err != nil {
		t.Fatalf("getting game from db: %v", err)
	}
	t.Logf("DB game status: %s, color: %s, focus: %s, session: %s, moves stored: %d",
		dbGame.Status, dbGame.PlayerColor, dbGame.FocusArea, dbGame.SessionID, len(dbGame.Moves))

	if dbGame.Status != "active" {
		t.Fatalf("expected DB status 'active', got %q", dbGame.Status)
	}
	if dbGame.FocusArea != "piece_safety" {
		t.Fatalf("expected DB focus 'piece_safety', got %q", dbGame.FocusArea)
	}
	if dbGame.SessionID == "" {
		t.Fatal("expected DB session ID to be set")
	}
	if dbGame.PlayerColor != "white" {
		t.Fatalf("expected DB player color 'white', got %q", dbGame.PlayerColor)
	}
	if len(dbGame.Moves) < 2 {
		t.Fatalf("expected at least 2 moves in DB, got %d", len(dbGame.Moves))
	}

	// Check chat messages.
	chatMsgs, err := st.GetChatMessages(ctx, gameID)
	if err != nil {
		t.Fatalf("getting chat messages: %v", err)
	}
	t.Logf("Chat messages stored: %d", len(chatMsgs))
	if len(chatMsgs) < 2 {
		t.Fatalf("expected at least 2 chat messages (player + coach), got %d", len(chatMsgs))
	}

	t.Log("E2E test passed!")
}
