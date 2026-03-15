package api

import (
	"context"
	"log/slog"
	"net/http"

	"go.temporal.io/sdk/client"

	"github.com/jdp/chess/internal/coach"
	"github.com/jdp/chess/internal/store"
)

// Server is the HTTP API server.
type Server struct {
	httpServer *http.Server
	temporal   client.Client
	store      store.Store
	coach      *coach.Coach
	wsHub      *Hub
	taskQueue  string
}

// New creates a new API server.
func New(addr string, tc client.Client, st store.Store, taskQueue string, c *coach.Coach) *Server {
	s := &Server{
		temporal:  tc,
		store:     st,
		coach:     c,
		wsHub:     newHub(),
		taskQueue: taskQueue,
	}

	mux := http.NewServeMux()

	// Game endpoints.
	mux.HandleFunc("POST /api/coaching/menu", s.handleGenerateMenu)
	mux.HandleFunc("POST /api/games", s.handleCreateGame)
	mux.HandleFunc("GET /api/games", s.handleListGames)
	mux.HandleFunc("GET /api/games/{id}", s.handleGetGame)
	mux.HandleFunc("POST /api/games/{id}/moves", s.handleSubmitMove)
	mux.HandleFunc("POST /api/games/{id}/chat", s.handleChat)
	mux.HandleFunc("POST /api/games/{id}/resign", s.handleResign)
	mux.HandleFunc("GET /api/games/{id}/analysis", s.handleGetAnalysis)

	// Player profile.
	mux.HandleFunc("GET /api/profile", s.handleGetProfile)
	mux.HandleFunc("PUT /api/profile/instructions", s.handleUpdateInstructions)
	mux.HandleFunc("PUT /api/profile/display-name", s.handleUpdateDisplayName)

	// Standalone coach chat (out-of-game).
	mux.HandleFunc("POST /api/coach/chat", s.handleCoachChat)

	// WebSocket.
	mux.HandleFunc("GET /api/games/{id}/stream", s.handleWebSocket)

	s.httpServer = &http.Server{
		Addr:    addr,
		Handler: cors(mux),
	}

	return s
}

// Run starts the HTTP server and the WebSocket hub.
func (s *Server) Run(ctx context.Context) error {
	go s.wsHub.run(ctx)

	slog.Info("api server starting", "addr", s.httpServer.Addr)

	errCh := make(chan error, 1)
	go func() {
		errCh <- s.httpServer.ListenAndServe()
	}()

	select {
	case err := <-errCh:
		if err == http.ErrServerClosed {
			return nil
		}
		return err
	case <-ctx.Done():
		return s.httpServer.Close()
	}
}

// cors adds permissive CORS headers for local development.
func cors(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Access-Control-Allow-Origin", "*")
		w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, DELETE, OPTIONS")
		w.Header().Set("Access-Control-Allow-Headers", "Content-Type, Authorization")
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		next.ServeHTTP(w, r)
	})
}
