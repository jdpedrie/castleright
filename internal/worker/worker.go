package worker

import (
	"context"
	"fmt"
	"log/slog"

	"go.temporal.io/sdk/client"
	"go.temporal.io/sdk/worker"

	"github.com/jdp/chess/internal/coach"
	"github.com/jdp/chess/internal/config"
	"github.com/jdp/chess/internal/engine"
	"github.com/jdp/chess/internal/store"
	temporalclient "github.com/jdp/chess/internal/temporal"
)

// Worker manages the Temporal worker and its dependencies.
type Worker struct {
	temporalClient client.Client
	worker         worker.Worker
	engine         *engine.Engine
	store          store.Store
}

// New creates a new Worker with all dependencies.
func New(ctx context.Context, cfg *config.Config) (*Worker, error) {
	// Connect to Temporal.
	tc, err := temporalclient.Dial(ctx, cfg.Temporal.Address, cfg.Temporal.Namespace)
	if err != nil {
		return nil, fmt.Errorf("connecting to temporal: %w", err)
	}

	// Start Stockfish engine.
	eng, err := engine.New(
		cfg.Stockfish.Path,
		cfg.Stockfish.Depth,
		cfg.Stockfish.MultiPV,
		cfg.Stockfish.Threads,
		cfg.Stockfish.HashMB,
	)
	if err != nil {
		return nil, fmt.Errorf("starting stockfish: %w", err)
	}

	// Open database.
	st, err := store.NewSQLite(cfg.Database.Path)
	if err != nil {
		eng.Close()
		return nil, fmt.Errorf("opening database: %w", err)
	}

	// Create coach.
	c := coach.New(cfg.Claude.Model, cfg.Claude.MaxTurns)

	// Create activities with injected dependencies.
	activities := &Activities{
		Engine: eng,
		Store:  st,
		Coach:  c,
	}

	// Create Temporal worker.
	w := worker.New(tc, cfg.Temporal.TaskQueue, worker.Options{})

	// Register workflows.
	w.RegisterWorkflow(GameSessionWorkflow)
	w.RegisterWorkflow(PostGameAnalysisWorkflow)

	// Register activities.
	w.RegisterActivity(activities)

	return &Worker{
		temporalClient: tc,
		worker:         w,
		engine:         eng,
		store:          st,
	}, nil
}

// Run starts the worker and blocks until context is canceled.
func (w *Worker) Run(ctx context.Context) error {
	slog.Info("starting chess coach worker", "task_queue", TaskQueueName)
	return w.worker.Run(worker.InterruptCh())
}

// Close releases all resources.
func (w *Worker) Close() {
	if w.engine != nil {
		w.engine.Close()
	}
	if w.store != nil {
		w.store.Close()
	}
	if w.temporalClient != nil {
		w.temporalClient.Close()
	}
}
