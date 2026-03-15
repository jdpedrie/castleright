package main

import (
	"context"
	"log/slog"
	"os"
	"os/signal"
	"syscall"

	"github.com/jdp/chess/internal/api"
	"github.com/jdp/chess/internal/coach"
	"github.com/jdp/chess/internal/config"
	"github.com/jdp/chess/internal/store"
	temporalclient "github.com/jdp/chess/internal/temporal"
)

func main() {
	slog.SetDefault(slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{
		Level: slog.LevelInfo,
	})))

	configPath := "config.yaml"
	if len(os.Args) > 1 {
		configPath = os.Args[1]
	}

	cfg, err := config.Load(configPath)
	if err != nil {
		slog.Error("failed to load config", "error", err)
		os.Exit(1)
	}

	ctx, cancel := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer cancel()

	// Connect to Temporal as a client (not a worker).
	tc, err := temporalclient.Dial(ctx, cfg.Temporal.Address, cfg.Temporal.Namespace)
	if err != nil {
		slog.Error("failed to connect to temporal", "error", err)
		os.Exit(1)
	}
	defer tc.Close()

	// Open database (read-only queries for listing games, profiles, analysis).
	st, err := store.NewSQLite(cfg.Database.Path)
	if err != nil {
		slog.Error("failed to open database", "error", err)
		os.Exit(1)
	}
	defer st.Close()

	c := coach.New(cfg.Claude.Model, cfg.Claude.MaxTurns)

	srv := api.New(cfg.API.Address, tc, st, cfg.Temporal.TaskQueue, c)
	if err := srv.Run(ctx); err != nil {
		slog.Error("server error", "error", err)
		os.Exit(1)
	}
}
