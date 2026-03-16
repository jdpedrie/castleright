package api

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"sync"

	"github.com/gorilla/websocket"
)

var upgrader = websocket.Upgrader{
	CheckOrigin: func(r *http.Request) bool { return true }, // permissive for dev
}

// wsMessage is a message sent to WebSocket clients.
type wsMessage struct {
	Type string `json:"type"`
	Data any    `json:"data"`
}

// wsClient is a single WebSocket connection subscribed to a game.
type wsClient struct {
	conn   *websocket.Conn
	gameID string
	send   chan []byte
}

// Hub manages WebSocket connections grouped by game ID.
type Hub struct {
	mu      sync.RWMutex
	clients map[string]map[*wsClient]struct{} // gameID -> set of clients
}

func newHub() *Hub {
	return &Hub{
		clients: make(map[string]map[*wsClient]struct{}),
	}
}

// run processes context cancellation to shut down cleanly.
func (h *Hub) run(ctx context.Context) {
	<-ctx.Done()
	h.mu.Lock()
	defer h.mu.Unlock()
	for _, clients := range h.clients {
		for c := range clients {
			close(c.send)
		}
	}
	h.clients = make(map[string]map[*wsClient]struct{})
}

func (h *Hub) register(c *wsClient) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.clients[c.gameID] == nil {
		h.clients[c.gameID] = make(map[*wsClient]struct{})
	}
	h.clients[c.gameID][c] = struct{}{}
}

func (h *Hub) unregister(c *wsClient) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if clients, ok := h.clients[c.gameID]; ok {
		delete(clients, c)
		if len(clients) == 0 {
			delete(h.clients, c.gameID)
		}
	}
}

// broadcast sends a message to all clients subscribed to a game.
func (h *Hub) broadcast(gameID string, msg wsMessage) {
	data, err := json.Marshal(msg)
	if err != nil {
		slog.Error("failed to marshal ws message", "error", err)
		return
	}

	h.mu.RLock()
	defer h.mu.RUnlock()

	clients := h.clients[gameID]
	for c := range clients {
		select {
		case c.send <- data:
		default:
			// Client too slow, drop message.
			slog.Warn("dropping ws message for slow client", "game_id", gameID)
		}
	}
}

// handleWebSocket upgrades to WebSocket and streams game events.
func (s *Server) handleWebSocket(w http.ResponseWriter, r *http.Request) {
	gameID := r.PathValue("id")

	conn, err := upgrader.Upgrade(w, r, nil)
	if err != nil {
		slog.Error("websocket upgrade failed", "error", err)
		return
	}

	c := &wsClient{
		conn:   conn,
		gameID: gameID,
		send:   make(chan []byte, 64),
	}

	s.wsHub.register(c)

	// Send current game state on connect.
	// Use a background context — the HTTP request context can be cancelled
	// after the WebSocket upgrade, which would break the Temporal query.
	workflowID := "game-" + gameID
	if state, err := s.queryGameState(context.Background(), workflowID); err == nil {
		data, _ := json.Marshal(wsMessage{Type: "state", Data: state})
		conn.WriteMessage(websocket.TextMessage, data)
	}

	// Writer goroutine: sends messages from the send channel.
	go func() {
		defer conn.Close()
		defer s.wsHub.unregister(c)
		for msg := range c.send {
			if err := conn.WriteMessage(websocket.TextMessage, msg); err != nil {
				return
			}
		}
	}()

	// Reader goroutine: reads (and discards) client messages to detect disconnect.
	for {
		if _, _, err := conn.ReadMessage(); err != nil {
			close(c.send)
			break
		}
	}
}
