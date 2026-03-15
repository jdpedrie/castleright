package api

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"time"

	"go.temporal.io/sdk/client"

	"github.com/jdp/chess/internal/model"
	"github.com/jdp/chess/internal/worker"
)

// --- Request / Response types ---

type menuRequest struct {
	PlayerID    string `json:"player_id"`
	PlayerColor string `json:"player_color"`
}

type menuOptionResponse struct {
	Label       string `json:"label"`
	Description string `json:"description"`
}

type menuResponse struct {
	SessionID   string               `json:"session_id"`
	MenuText    string               `json:"menu_text"`
	MenuOptions []menuOptionResponse `json:"menu_options,omitempty"`
	PlayerColor string               `json:"player_color"`
}

type createGameRequest struct {
	PlayerID    string `json:"player_id"`
	PlayerColor string `json:"player_color"`
	SessionID   string `json:"session_id"`
	FocusArea   string `json:"focus_area"`
}

type createGameResponse struct {
	GameID      string `json:"game_id"`
	PlayerColor string `json:"player_color"`
}

type submitMoveRequest struct {
	MoveUCI string `json:"move_uci"`
}

type chatRequest struct {
	Message string `json:"message"`
}

type chatResponse struct {
	Reply string `json:"reply"`
}

type errorResponse struct {
	Error string `json:"error"`
}

// --- Handlers ---

// handleGenerateMenu calls Claude to generate the coaching menu. No DB game or workflow created.
func (s *Server) handleGenerateMenu(w http.ResponseWriter, r *http.Request) {
	var req menuRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, errorResponse{Error: "invalid request body"})
		return
	}
	if req.PlayerID == "" {
		req.PlayerID = "default"
	}
	if req.PlayerColor == "" {
		req.PlayerColor = "white"
	}
	if req.PlayerColor == "auto" {
		profile, err := s.store.GetOrCreateProfile(r.Context(), req.PlayerID)
		if err != nil {
			slog.Warn("failed to load profile for auto color", "error", err)
		}
		req.PlayerColor = s.coach.ChooseColor(r.Context(), profile)
	}

	if req.PlayerColor != "white" && req.PlayerColor != "black" {
		writeJSON(w, http.StatusBadRequest, errorResponse{Error: "player_color must be 'white', 'black', or 'auto'"})
		return
	}

	// Call Claude directly to generate the menu — no Temporal workflow needed.
	sessionID, menu, err := s.coach.StartSession(r.Context(), s.store, req.PlayerID, req.PlayerColor)
	if err != nil {
		slog.Error("failed to generate coaching menu", "error", err)
		writeJSON(w, http.StatusInternalServerError, errorResponse{Error: "failed to generate coaching menu"})
		return
	}

	resp := menuResponse{
		SessionID:   sessionID,
		MenuText:    menu.Menu,
		PlayerColor: req.PlayerColor,
	}
	for _, opt := range menu.Options {
		resp.MenuOptions = append(resp.MenuOptions, menuOptionResponse{
			Label:       opt.Label,
			Description: opt.Description,
		})
	}

	writeJSON(w, http.StatusOK, resp)
}

// handleCreateGame creates a DB game and starts the Temporal workflow with focus pre-set.
func (s *Server) handleCreateGame(w http.ResponseWriter, r *http.Request) {
	var req createGameRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, errorResponse{Error: "invalid request body"})
		return
	}
	if req.PlayerID == "" {
		req.PlayerID = "default"
	}
	if req.PlayerColor == "" {
		req.PlayerColor = "white"
	}
	if req.FocusArea == "" {
		writeJSON(w, http.StatusBadRequest, errorResponse{Error: "focus_area is required"})
		return
	}

	if req.PlayerColor != "white" && req.PlayerColor != "black" {
		writeJSON(w, http.StatusBadRequest, errorResponse{Error: "player_color must be 'white' or 'black'"})
		return
	}

	// Now create the DB game.
	gm, err := s.store.CreateGame(r.Context(), req.PlayerID, req.PlayerColor)
	if err != nil {
		slog.Error("failed to create game", "error", err)
		writeJSON(w, http.StatusInternalServerError, errorResponse{Error: "failed to create game"})
		return
	}

	// Fetch player rating for difficulty scaling.
	var playerRating int
	if profile, err := s.store.GetOrCreateProfile(r.Context(), req.PlayerID); err == nil {
		playerRating = profile.EstimatedRating
	}

	// Start Temporal workflow with focus already set — no waiting phase.
	workflowID := fmt.Sprintf("game-%s", gm.ID)
	_, err = s.temporal.ExecuteWorkflow(r.Context(), client.StartWorkflowOptions{
		ID:        workflowID,
		TaskQueue: s.taskQueue,
	}, worker.GameSessionWorkflow, worker.GameSessionParams{
		GameID:       gm.ID,
		PlayerID:     req.PlayerID,
		PlayerColor:  req.PlayerColor,
		SessionID:    req.SessionID,
		FocusArea:    req.FocusArea,
		PlayerRating: playerRating,
	})
	if err != nil {
		slog.Error("failed to start workflow", "error", err)
		writeJSON(w, http.StatusInternalServerError, errorResponse{Error: "failed to start game session"})
		return
	}

	writeJSON(w, http.StatusCreated, createGameResponse{
		GameID:      gm.ID,
		PlayerColor: req.PlayerColor,
	})
}

func (s *Server) handleListGames(w http.ResponseWriter, r *http.Request) {
	playerID := r.URL.Query().Get("player_id")
	if playerID == "" {
		playerID = "default"
	}

	games, err := s.store.ListGames(r.Context(), playerID, 50)
	if err != nil {
		slog.Error("failed to list games", "error", err)
		writeJSON(w, http.StatusInternalServerError, errorResponse{Error: "failed to list games"})
		return
	}

	// Enrich with analysis availability.
	gameIDs := make([]string, len(games))
	for i := range games {
		gameIDs[i] = games[i].ID
	}
	if analysisMap, err := s.store.GamesWithAnalysis(r.Context(), gameIDs); err == nil {
		for i := range games {
			games[i].AnalysisAvailable = analysisMap[games[i].ID]
		}
	}

	writeJSON(w, http.StatusOK, games)
}

func (s *Server) handleGetGame(w http.ResponseWriter, r *http.Request) {
	gameID := r.PathValue("id")

	gm, err := s.store.GetGame(r.Context(), gameID)
	if err != nil {
		writeJSON(w, http.StatusNotFound, errorResponse{Error: "game not found"})
		return
	}

	// Load chat messages.
	chatMsgs, err := s.store.GetChatMessages(r.Context(), gameID)
	if err == nil {
		gm.ChatMessages = chatMsgs
	}

	// Enrich with workflow state if active.
	workflowID := fmt.Sprintf("game-%s", gameID)
	state, err := s.queryGameState(r.Context(), workflowID)
	if err == nil {
		gm.Status = model.GameStatus(state.Status)
		gm.FocusArea = state.FocusArea
	}

	writeJSON(w, http.StatusOK, gm)
}

func (s *Server) handleSubmitMove(w http.ResponseWriter, r *http.Request) {
	gameID := r.PathValue("id")

	var req submitMoveRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, errorResponse{Error: "invalid request body"})
		return
	}
	if req.MoveUCI == "" {
		writeJSON(w, http.StatusBadRequest, errorResponse{Error: "move_uci is required"})
		return
	}

	workflowID := fmt.Sprintf("game-%s", gameID)

	// Start polling workflow state for thinking step progress, broadcasting via WS.
	pollCtx, pollCancel := context.WithCancel(r.Context())
	defer pollCancel()
	go s.pollThinkingStep(pollCtx, workflowID, gameID)

	handle, err := s.temporal.UpdateWorkflow(r.Context(), client.UpdateWorkflowOptions{
		WorkflowID:   workflowID,
		UpdateName:   worker.UpdatePlayerMove,
		Args:         []any{worker.PlayerMoveInput{MoveUCI: req.MoveUCI}},
		WaitForStage: client.WorkflowUpdateStageCompleted,
	})
	if err != nil {
		slog.Error("failed to send move update", "error", err)
		writeJSON(w, http.StatusInternalServerError, errorResponse{Error: "failed to submit move"})
		return
	}

	var resp worker.MoveResponse
	if err := handle.Get(r.Context(), &resp); err != nil {
		slog.Error("move update failed", "error", err)
		writeJSON(w, http.StatusInternalServerError, errorResponse{Error: fmt.Sprintf("move rejected: %v", err)})
		return
	}

	// Broadcast to WebSocket subscribers.
	s.wsHub.broadcast(gameID, wsMessage{
		Type: "move",
		Data: resp,
	})

	writeJSON(w, http.StatusOK, resp)
}

// pollThinkingStep queries the workflow for its current thinking step and
// broadcasts changes to WebSocket subscribers. Runs until ctx is cancelled.
func (s *Server) pollThinkingStep(ctx context.Context, workflowID, gameID string) {
	var lastStep string
	ticker := time.NewTicker(400 * time.Millisecond)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			// Send a clear message so the frontend stops showing the step.
			s.wsHub.broadcast(gameID, wsMessage{
				Type: "thinking_step",
				Data: map[string]string{"step": ""},
			})
			return
		case <-ticker.C:
			state, err := s.queryGameState(ctx, workflowID)
			if err != nil {
				continue
			}
			if state.ThinkingStep != lastStep {
				lastStep = state.ThinkingStep
				s.wsHub.broadcast(gameID, wsMessage{
					Type: "thinking_step",
					Data: map[string]string{"step": state.ThinkingStep},
				})
			}
		}
	}
}

func (s *Server) handleChat(w http.ResponseWriter, r *http.Request) {
	gameID := r.PathValue("id")

	var req chatRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, errorResponse{Error: "invalid request body"})
		return
	}
	if req.Message == "" {
		writeJSON(w, http.StatusBadRequest, errorResponse{Error: "message is required"})
		return
	}

	workflowID := fmt.Sprintf("game-%s", gameID)
	handle, err := s.temporal.UpdateWorkflow(r.Context(), client.UpdateWorkflowOptions{
		WorkflowID:   workflowID,
		UpdateName:   worker.UpdateChatMessage,
		Args:         []any{worker.ChatInput{Message: req.Message}},
		WaitForStage: client.WorkflowUpdateStageCompleted,
	})
	if err != nil {
		slog.Error("failed to send chat update", "error", err)
		writeJSON(w, http.StatusInternalServerError, errorResponse{Error: "failed to send message"})
		return
	}

	var chatResp worker.ChatResponse
	if err := handle.Get(r.Context(), &chatResp); err != nil {
		slog.Error("chat update failed", "error", err)
		writeJSON(w, http.StatusInternalServerError, errorResponse{Error: "chat failed"})
		return
	}

	// Broadcast to WebSocket subscribers.
	s.wsHub.broadcast(gameID, wsMessage{
		Type: "chat",
		Data: chatResp,
	})

	writeJSON(w, http.StatusOK, chatResponse{Reply: chatResp.Reply})
}

func (s *Server) handleResign(w http.ResponseWriter, r *http.Request) {
	gameID := r.PathValue("id")

	workflowID := fmt.Sprintf("game-%s", gameID)
	handle, err := s.temporal.UpdateWorkflow(r.Context(), client.UpdateWorkflowOptions{
		WorkflowID:   workflowID,
		UpdateName:   worker.UpdateResign,
		WaitForStage: client.WorkflowUpdateStageCompleted,
	})
	if err != nil {
		slog.Error("failed to send resign update", "error", err)
		writeJSON(w, http.StatusInternalServerError, errorResponse{Error: "failed to resign"})
		return
	}

	var result string
	if err := handle.Get(r.Context(), &result); err != nil {
		slog.Error("resign update failed", "error", err)
		writeJSON(w, http.StatusInternalServerError, errorResponse{Error: fmt.Sprintf("resign failed: %v", err)})
		return
	}

	s.wsHub.broadcast(gameID, wsMessage{
		Type: "game_over",
		Data: map[string]string{"result": result},
	})

	writeJSON(w, http.StatusOK, map[string]string{"result": result})
}

func (s *Server) handleGetAnalysis(w http.ResponseWriter, r *http.Request) {
	gameID := r.PathValue("id")

	analysis, err := s.store.GetAnalysis(r.Context(), gameID)
	if err != nil {
		writeJSON(w, http.StatusNotFound, errorResponse{Error: "analysis not found"})
		return
	}

	writeJSON(w, http.StatusOK, analysis)
}

func (s *Server) handleGetProfile(w http.ResponseWriter, r *http.Request) {
	playerID := r.URL.Query().Get("player_id")
	if playerID == "" {
		playerID = "default"
	}

	profile, err := s.store.GetOrCreateProfile(r.Context(), playerID)
	if err != nil {
		slog.Error("failed to get profile", "error", err)
		writeJSON(w, http.StatusInternalServerError, errorResponse{Error: "failed to get profile"})
		return
	}

	writeJSON(w, http.StatusOK, profile)
}

type updateInstructionsRequest struct {
	PlayerID     string `json:"player_id"`
	Instructions string `json:"instructions"`
}

func (s *Server) handleUpdateInstructions(w http.ResponseWriter, r *http.Request) {
	var req updateInstructionsRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, errorResponse{Error: "invalid request body"})
		return
	}
	if req.PlayerID == "" {
		req.PlayerID = "default"
	}

	// Ensure profile exists.
	if _, err := s.store.GetOrCreateProfile(r.Context(), req.PlayerID); err != nil {
		slog.Error("failed to get profile", "error", err)
		writeJSON(w, http.StatusInternalServerError, errorResponse{Error: "failed to get profile"})
		return
	}

	if err := s.store.UpdateProfileInstructions(r.Context(), req.PlayerID, req.Instructions); err != nil {
		slog.Error("failed to update instructions", "error", err)
		writeJSON(w, http.StatusInternalServerError, errorResponse{Error: "failed to update instructions"})
		return
	}

	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

type updateDisplayNameRequest struct {
	PlayerID    string `json:"player_id"`
	DisplayName string `json:"display_name"`
}

func (s *Server) handleUpdateDisplayName(w http.ResponseWriter, r *http.Request) {
	var req updateDisplayNameRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, errorResponse{Error: "invalid request body"})
		return
	}
	if req.PlayerID == "" {
		req.PlayerID = "default"
	}

	if _, err := s.store.GetOrCreateProfile(r.Context(), req.PlayerID); err != nil {
		slog.Error("failed to get profile", "error", err)
		writeJSON(w, http.StatusInternalServerError, errorResponse{Error: "failed to get profile"})
		return
	}

	if err := s.store.UpdateDisplayName(r.Context(), req.PlayerID, req.DisplayName); err != nil {
		slog.Error("failed to update display name", "error", err)
		writeJSON(w, http.StatusInternalServerError, errorResponse{Error: "failed to update display name"})
		return
	}

	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

type coachChatRequest struct {
	PlayerID string `json:"player_id"`
	Message  string `json:"message"`
}

type coachChatResponse struct {
	Reply string `json:"reply"`
}

func (s *Server) handleCoachChat(w http.ResponseWriter, r *http.Request) {
	var req coachChatRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, errorResponse{Error: "invalid request body"})
		return
	}
	if req.Message == "" {
		writeJSON(w, http.StatusBadRequest, errorResponse{Error: "message is required"})
		return
	}
	if req.PlayerID == "" {
		req.PlayerID = "default"
	}

	// Load player profile for context.
	profile, err := s.store.GetOrCreateProfile(r.Context(), req.PlayerID)
	if err != nil {
		slog.Warn("failed to load profile for coach chat", "error", err)
	}

	// Look up existing session for this player.
	sessionID, err := s.store.GetCoachSession(r.Context(), req.PlayerID)
	if err != nil {
		slog.Warn("failed to look up coach session", "error", err)
	}

	reply, newSessionID, err := s.coach.StandaloneChat(r.Context(), sessionID, req.Message, profile)
	if err != nil {
		slog.Error("coach chat failed", "error", err)
		writeJSON(w, http.StatusInternalServerError, errorResponse{Error: "coach chat failed"})
		return
	}

	// Persist session ID if it's new or changed.
	if newSessionID != "" && newSessionID != sessionID {
		if err := s.store.SaveCoachSession(r.Context(), req.PlayerID, newSessionID); err != nil {
			slog.Warn("failed to save coach session", "error", err)
		}
	}

	writeJSON(w, http.StatusOK, coachChatResponse{Reply: reply})
}

// queryGameState queries the workflow for current game state.
func (s *Server) queryGameState(ctx context.Context, workflowID string) (*worker.GameState, error) {
	resp, err := s.temporal.QueryWorkflow(ctx, workflowID, "", worker.QueryGameState)
	if err != nil {
		return nil, err
	}
	var state worker.GameState
	if err := resp.Get(&state); err != nil {
		return nil, err
	}
	return &state, nil
}

// --- Helpers ---

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(v)
}
