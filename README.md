# CastleRight

An AI chess coaching app where Claude acts as both opponent and coach. Claude selects instructive moves from Stockfish candidates, provides real-time coaching commentary, and performs post-game analysis that feeds a long-term player model.

## Prerequisites

- **Go 1.25+**
- **Node.js 20+**
- **Stockfish** — `brew install stockfish` (or ensure `stockfish` is on your PATH)
- **Temporal CLI** — `brew install temporal` (when running a local temporal dev server)
- **[goreman](https://github.com/mattn/goreman)** — `go install github.com/mattn/goreman@latest` (process manager for `start.sh`)
- **Claude Code** — authenticated via `ANTHROPIC_API_KEY` or `CLAUDE_CODE_OAUTH_TOKEN`

## Quick Start

```bash
# Install frontend dependencies (first time only)
cd web && npm install && cd ..

# Start everything (assumes Temporal is already running)
./start.sh

# Or start Temporal too
./start.sh --with-temporal
```

This starts the Go worker, the API server, and the Vite dev server. Add `--with-temporal` to also launch a Temporal dev server. Press Ctrl-C to stop all services.

- **Frontend:** http://localhost:5173
- **API:** http://localhost:8080

## Manual Start

If you prefer to run services individually in separate terminals:

```bash
# Terminal 1: Temporal dev server
temporal server start-dev --namespace chess-coach --db-filename temporal.db

# Terminal 2: Worker (Stockfish + Claude)
go run ./cmd/worker

# Terminal 3: API server
go run ./cmd/server

# Terminal 4: Frontend
cd web && npm run dev
```

## Configuration

Edit `config.yaml`:

```yaml
stockfish:
  path: stockfish      # path to stockfish binary
  depth: 15            # analysis depth
  multi_pv: 5          # candidate moves per position
  threads: 2
  hash_mb: 128

temporal:
  address: localhost:7233
  namespace: chess-coach
  task_queue: chess-coach

api:
  address: ":8080"

database:
  path: chess.db       # SQLite database file

claude:
  model: sonnet        # Claude model (sonnet, opus, haiku)
  max_turns: 10
```

## Architecture

```
Browser (React) ←→ API Server (Go, :8080) ←→ Temporal ←→ Worker
                                                          ├── Stockfish (UCI)
                                                          └── Claude (Agent SDK)
```

- **API Server** — HTTP + WebSocket gateway. Routes moves, chat, and game management to Temporal workflows.
- **Worker** — Runs `GameSessionWorkflow` (signal-driven game loop) and `PostGameAnalysisWorkflow`. Activities call Stockfish for evaluation and Claude for move selection/commentary.
- **SQLite** — Stores games, moves, player profiles, analysis, and chat history.
- **Frontend** — React + Vite with react-chessboard. Supports drag-and-drop, click-to-move, in-game chat, and post-game analysis review.

## How It Works

1. **Start a game** — pick white or black. Claude reviews your profile and suggests coaching focus areas.
2. **Play moves** — each move is evaluated by Stockfish. Claude picks an instructive response and provides commentary.
3. **Chat mid-game** — ask for hints, explanations, or strategy advice.
4. **Post-game analysis** — Claude reviews the full game, identifies key moments, and updates your player model.
5. **Coaching instructions** — set custom instructions on the home screen (e.g., "teach me about pawn structure") that persist across games.

## Project Structure

```
cmd/
  server/     API server entry point
  worker/     Temporal worker entry point
internal/
  api/        HTTP handlers, WebSocket hub
  claudesdk/  Claude Code subprocess SDK
  coach/      Claude prompts, move selection, commentary
  config/     YAML config loading
  engine/     Stockfish UCI wrapper
  game/       Game state manager (wraps notnil/chess)
  model/      Domain types
  store/      SQLite persistence (sqlc-generated queries)
  temporal/   Temporal client connection
  worker/     Workflows and activities
sql/
  schema/     Database migrations
  queries/    sqlc query definitions
web/          React frontend
```