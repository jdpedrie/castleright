package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"os"
	"testing"
	"time"

	"go.temporal.io/sdk/worker"

	"github.com/jdp/chess/internal/api"
	"github.com/jdp/chess/internal/coach"
	"github.com/jdp/chess/internal/config"
	"github.com/jdp/chess/internal/engine"
	"github.com/jdp/chess/internal/store"
	temporalclient "github.com/jdp/chess/internal/temporal"
	w "github.com/jdp/chess/internal/worker"
)

func TestE2E_API(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping e2e test in short mode")
	}

	slog.SetDefault(slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelInfo})))

	cfg, err := config.Load("config.yaml")
	if err != nil {
		t.Fatalf("loading config: %v", err)
	}
	cfg.Database.Path = t.TempDir() + "/test_api.db"

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()

	// --- Setup infrastructure ---
	eng, err := engine.New(cfg.Stockfish.Path, cfg.Stockfish.Depth, cfg.Stockfish.MultiPV, cfg.Stockfish.Threads, cfg.Stockfish.HashMB)
	if err != nil {
		t.Fatalf("starting stockfish: %v", err)
	}
	defer eng.Close()

	st, err := store.NewSQLite(cfg.Database.Path)
	if err != nil {
		t.Fatalf("opening database: %v", err)
	}
	defer st.Close()

	c := coach.New(cfg.Claude.Model, cfg.Claude.MaxTurns)

	tc, err := temporalclient.Dial(ctx, cfg.Temporal.Address, cfg.Temporal.Namespace)
	if err != nil {
		t.Fatalf("connecting to temporal: %v", err)
	}
	defer tc.Close()

	// Start Temporal worker.
	taskQueue := cfg.Temporal.TaskQueue + "-api-test"
	wkr := worker.New(tc, taskQueue, worker.Options{})
	wkr.RegisterWorkflow(w.GameSessionWorkflow)
	wkr.RegisterWorkflow(w.PostGameAnalysisWorkflow)
	wkr.RegisterActivity(&w.Activities{Engine: eng, Store: st, Coach: c})
	go func() {
		if err := wkr.Run(worker.InterruptCh()); err != nil {
			t.Logf("worker error: %v", err)
		}
	}()
	defer wkr.Stop()

	// Pick a free port for the API server.
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("finding free port: %v", err)
	}
	addr := ln.Addr().String()
	ln.Close()

	// Start API server.
	srv := api.New(addr, tc, st, taskQueue, c)
	srvCtx, srvCancel := context.WithCancel(ctx)
	defer srvCancel()
	go func() {
		if err := srv.Run(srvCtx); err != nil {
			t.Logf("server error: %v", err)
		}
	}()

	baseURL := "http://" + addr

	// Wait for server to be ready.
	waitForServer(t, baseURL, 5*time.Second)

	// --- 1. Create a game ---
	t.Log("POST /api/games")
	createResp := postJSON[createGameResp](t, baseURL+"/api/games", map[string]string{
		"player_id":    "test-player",
		"player_color": "white",
	})
	if createResp.GameID == "" {
		t.Fatal("expected game ID")
	}
	t.Logf("Game created: %s", createResp.GameID)
	t.Logf("Menu text: %s", createResp.MenuText)

	gameID := createResp.GameID

	// --- 2. Set focus ---
	t.Log("POST /api/games/{id}/focus")
	focusResp := postJSON[map[string]string](t, fmt.Sprintf("%s/api/games/%s/focus", baseURL, gameID), map[string]string{
		"focus_area": "tactics",
	})
	t.Logf("Focus response: %s", focusResp["message"])

	// --- 3. Wait for game to become active ---
	t.Log("Waiting for game to become active...")
	waitForGameActive(t, baseURL, gameID, 60*time.Second)

	// --- 4. Submit a move ---
	t.Log("POST /api/games/{id}/moves (e2e4)")
	moveResp := postJSON[w.MoveResponse](t, fmt.Sprintf("%s/api/games/%s/moves", baseURL, gameID), map[string]string{
		"move_uci": "e2e4",
	})
	if moveResp.OpponentMoveUCI == "" {
		t.Fatal("expected opponent move")
	}
	t.Logf("Player: e4, Opponent: %s (%s)", moveResp.OpponentMoveSAN, moveResp.OpponentMoveUCI)
	t.Logf("Eval: %.2f", moveResp.Eval)
	t.Logf("Commentary: %s", moveResp.PublicCommentary)

	// --- 5. Send a chat message ---
	t.Log("POST /api/games/{id}/chat")
	chatResp := postJSON[chatReplyResp](t, fmt.Sprintf("%s/api/games/%s/chat", baseURL, gameID), map[string]string{
		"message": "Give me a hint",
	})
	if chatResp.Reply == "" {
		t.Fatal("expected chat reply")
	}
	t.Logf("Chat reply: %s", chatResp.Reply)

	// --- 6. Submit a second move ---
	t.Log("POST /api/games/{id}/moves (d2d4)")
	moveResp2 := postJSON[w.MoveResponse](t, fmt.Sprintf("%s/api/games/%s/moves", baseURL, gameID), map[string]string{
		"move_uci": "d2d4",
	})
	t.Logf("Second move - Opponent: %s, Eval: %.2f", moveResp2.OpponentMoveSAN, moveResp2.Eval)

	// --- 7. GET game state ---
	t.Log("GET /api/games/{id}")
	gameState := getJSON[map[string]any](t, fmt.Sprintf("%s/api/games/%s", baseURL, gameID))
	t.Logf("Game state status: %v, focus: %v", gameState["status"], gameState["focus_area"])

	// --- 8. GET profile ---
	t.Log("GET /api/profile")
	profile := getJSON[map[string]any](t, baseURL+"/api/profile?player_id=test-player")
	t.Logf("Profile ID: %v", profile["id"])

	// --- 9. List games ---
	t.Log("GET /api/games")
	games := getJSON[[]map[string]any](t, baseURL+"/api/games?player_id=test-player")
	if len(games) == 0 {
		t.Fatal("expected at least one game in list")
	}
	t.Logf("Games listed: %d", len(games))

	t.Log("API E2E test passed!")
}

// --- Helper types ---

type createGameResp struct {
	GameID   string `json:"game_id"`
	MenuText string `json:"menu_text"`
}

type chatReplyResp struct {
	Reply string `json:"reply"`
}

// --- Helper functions ---

func waitForServer(t *testing.T, baseURL string, timeout time.Duration) {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		resp, err := http.Get(baseURL + "/api/profile?player_id=_probe")
		if err == nil {
			resp.Body.Close()
			return
		}
		time.Sleep(100 * time.Millisecond)
	}
	t.Fatal("server did not become ready")
}

func waitForGameActive(t *testing.T, baseURL, gameID string, timeout time.Duration) {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		resp, err := http.Get(fmt.Sprintf("%s/api/games/%s", baseURL, gameID))
		if err == nil {
			var game map[string]any
			json.NewDecoder(resp.Body).Decode(&game)
			resp.Body.Close()
			if game["status"] == "active" {
				t.Log("Game is active")
				return
			}
		}
		time.Sleep(500 * time.Millisecond)
	}
	t.Fatal("game did not become active within timeout")
}

func postJSON[T any](t *testing.T, url string, body any) T {
	t.Helper()
	data, err := json.Marshal(body)
	if err != nil {
		t.Fatalf("marshaling request: %v", err)
	}
	resp, err := http.Post(url, "application/json", bytes.NewReader(data))
	if err != nil {
		t.Fatalf("POST %s: %v", url, err)
	}
	defer resp.Body.Close()
	respBody, _ := io.ReadAll(resp.Body)
	if resp.StatusCode >= 400 {
		t.Fatalf("POST %s returned %d: %s", url, resp.StatusCode, string(respBody))
	}
	var result T
	if err := json.Unmarshal(respBody, &result); err != nil {
		t.Fatalf("decoding response from %s: %v (body: %s)", url, err, string(respBody))
	}
	return result
}

func getJSON[T any](t *testing.T, url string) T {
	t.Helper()
	resp, err := http.Get(url)
	if err != nil {
		t.Fatalf("GET %s: %v", url, err)
	}
	defer resp.Body.Close()
	respBody, _ := io.ReadAll(resp.Body)
	if resp.StatusCode >= 400 {
		t.Fatalf("GET %s returned %d: %s", url, resp.StatusCode, string(respBody))
	}
	var result T
	if err := json.Unmarshal(respBody, &result); err != nil {
		t.Fatalf("decoding response from %s: %v (body: %s)", url, err, string(respBody))
	}
	return result
}
