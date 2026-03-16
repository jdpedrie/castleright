# CastleRight — Native Mobile UI Specification

Version 1.0 — 2026-03-15

This document describes every screen, interaction, data requirement, and edge case for a native mobile client (iOS/Android) that connects to the existing CastleRight API server. The backend, Temporal workflows, Stockfish engine, and Claude coaching layer are unchanged — the mobile client is a pure consumer of the HTTP + WebSocket API.

---

## Table of Contents

1. [Architecture & Communication](#1-architecture--communication)
2. [Navigation Structure](#2-navigation-structure)
3. [Screen 1: Home / Dashboard](#3-screen-1-home--dashboard)
4. [Screen 2: Pre-Game Focus Selection](#4-screen-2-pre-game-focus-selection)
5. [Screen 3: Active Game](#5-screen-3-active-game)
6. [Screen 4: Post-Game Analysis](#6-screen-4-post-game-analysis)
7. [Screen 5: Coach Chat (Standalone)](#7-screen-5-coach-chat-standalone)
8. [Screen 6: Profile / Settings](#8-screen-6-profile--settings)
9. [API Reference](#9-api-reference)
10. [WebSocket Protocol](#10-websocket-protocol)
11. [Data Models](#11-data-models)
12. [Interaction Patterns](#12-interaction-patterns)
13. [Error Handling](#13-error-handling)
14. [Accessibility](#14-accessibility)
15. [Platform Considerations](#15-platform-considerations)

---

## 1. Architecture & Communication

### System Topology

```
┌──────────────┐        HTTP + WS        ┌──────────────────┐
│ Mobile Client │ ◄────────────────────► │  Go API Server    │
│ (iOS/Android) │     JSON over HTTPS    │  :8080            │
└──────────────┘                         └────────┬─────────┘
                                                  │ Temporal
                                         ┌────────▼─────────┐
                                         │  Temporal Worker   │
                                         │  Stockfish + Claude│
                                         └──────────────────┘
```

### Communication Channels

| Channel | Purpose | Format |
|---------|---------|--------|
| HTTP REST | All mutations and data fetches | JSON request/response |
| WebSocket | Real-time game events during active play | JSON frames, one connection per active game |

### Authentication

Current: single-player, `player_id = "default"` hardcoded. The mobile client should pass `player_id` on all requests. Design the networking layer to accept a bearer token header for future auth.

### Base URL

Configurable via app settings. Default: `http://localhost:8080`. Production deployments will use HTTPS.

---

## 2. Navigation Structure

### Tab Bar (persistent, bottom of screen)

| Tab | Icon | Destination |
|-----|------|-------------|
| Play | Chess piece (knight) | Home / Dashboard |
| Coach | Speech bubble | Standalone Coach Chat |
| Profile | Person silhouette | Profile & Settings |

The tab bar is hidden during active gameplay to maximize board space. It reappears when the game ends or the player navigates away.

### Navigation Stack

```
Play Tab
  └─ Home (game list + quick start)
       ├─ Pre-Game Focus Selection (modal/push)
       │    └─ Active Game (full-screen, hides tabs)
       │         └─ Post-Game Analysis (push)
       └─ Post-Game Analysis (from game list tap)

Coach Tab
  └─ Coach Chat (standalone, out-of-game)

Profile Tab
  └─ Profile & Settings
```

---

## 3. Screen 1: Home / Dashboard

### Layout (top to bottom)

#### Header Bar
- App title: "CastleRight"
- No back button (root screen)

#### Player Card
- Display name (tappable to edit inline, or links to Profile tab)
- Estimated rating (large, prominent number)
- Games played count

#### Quick Start Section
Three large buttons, vertically stacked or in a 2+1 grid:

| Button | Label | Action |
|--------|-------|--------|
| White pieces icon | "Play as White" | `POST /api/coaching/menu` with `player_color: "white"` |
| Black pieces icon | "Play as Black" | `POST /api/coaching/menu` with `player_color: "black"` |
| Shuffle icon | "Coach's Choice" | `POST /api/coaching/menu` with `player_color: "auto"` |

Each button triggers the coaching menu API call, shows a loading spinner on the button, then pushes to the Focus Selection screen.

#### Stats Grid (compact, 2 columns)

| Stat | Source field |
|------|-------------|
| Win Rate | `stats.win_rate` (format as %) |
| Accuracy | `stats.avg_accuracy` (format as %) |
| Avg CPL | `stats.avg_centipawn_loss` (format as number) |
| Blunders/Game | `stats.blunder_rate` (1 decimal) |

#### Recent Games List

Scrollable list. Each row contains:

| Element | Source | Notes |
|---------|--------|-------|
| Result badge | `status` + `result` | Color-coded: green (won), red (lost), gray (draw), blue (active) |
| Title | `title` | Falls back to "Game vs Coach" if null |
| Date | `created_at` | Relative: "2h ago", "Yesterday", "Mar 12" |
| Focus area | `focus_area` | Subtitle text, dimmed |
| Analysis indicator | `analysis_available` | Small chart icon if true; spinner if game finished but analysis not yet available |

**Tap behavior:**
- Active game → push to Active Game screen (resume)
- Finished game with analysis → push to Analysis screen
- Finished game without analysis → push to Analysis screen (shows "Analysis in progress..." placeholder)

### Data Requirements

| API Call | Trigger |
|----------|---------|
| `GET /api/profile?player_id=default` | On screen appear / pull-to-refresh |
| `GET /api/games?player_id=default` | On screen appear / pull-to-refresh |

### Empty State
When no games exist: illustration of a chess board with text "Start your first game to begin training with your AI coach."

---

## 4. Screen 2: Pre-Game Focus Selection

### Presentation
Push navigation from Home. Can also be presented as a bottom sheet / modal.

### Layout

#### Coach Introduction
Scrollable text area showing Claude's personalized coaching message. Rendered as Markdown (support bold, italic, bullet lists). Source: `menu_text` from the coaching menu response.

#### Focus Options
Vertical list of tappable cards. Each card shows:
- **Label**: `menu_options[].label` (e.g., "Piece Development & Coordination")
- **Description**: `menu_options[].description` (1-2 sentence explanation)
- Selection indicator (radio button or checkmark)

If `menu_options` is null/empty, display defaults:
1. Piece Safety
2. Tactics & Combinations
3. Opening Development
4. Endgame Technique

#### Custom Focus Input
Below the options list:
- Text field with placeholder "Or describe your own focus..."
- When the user types here, deselect any option card

#### Start Game Button
- Fixed at bottom of screen (above safe area)
- Label: "Start Game"
- Disabled until a focus option is selected or custom text entered
- On tap:
  1. `POST /api/games` with `{ player_id, player_color, session_id, focus_area }`
  2. Show full-screen loading state with animated chess piece
  3. Poll `GET /api/games/:id` every 500ms (max 60s) until `status != "pending"`
  4. Push to Active Game screen

### State Carried Forward
- `session_id` (from coaching menu response) — required for game creation
- `player_color` (from coaching menu response — may differ from request if "auto")

### Error States
- Coaching menu API failure → show retry button over the coach introduction area
- Game creation failure → show alert dialog with retry option
- Poll timeout (60s) → show "Game setup is taking longer than expected. Please wait..." with cancel button

---

## 5. Screen 3: Active Game

This is the most complex screen. It is presented full-screen with the tab bar hidden.

### Layout Regions

```
┌──────────────────────────┐
│ Nav Bar                  │  44pt
├──────────────────────────┤
│ Opponent Info Bar        │  40pt
├────┬────────────────┬────┤
│ CP │                │ EB │
│    │   Chess Board   │    │  square, fills width
│    │                │    │
├────┴────────────────┴────┤
│ Player Info Bar          │  40pt
├──────────────────────────┤
│ Game Panel (scrollable)  │  remaining
│  - Timeline / Chat       │
│  - Chat Input            │
├──────────────────────────┤
│ [hidden tab bar]         │
└──────────────────────────┘

CP = Captured Pieces column (narrow, ~28pt)
EB = Eval Bar (narrow, ~24pt)
```

### 5.1 Nav Bar

| Element | Position | Action |
|---------|----------|--------|
| Back arrow | Left | Confirm dialog: "Leave game? You can resume later." → pop to Home |
| Title | Center | "Game" or the focus area name, truncated |
| Resign button | Right | Confirm dialog → `POST /api/games/:id/resign` |

### 5.2 Opponent / Player Info Bars

Each bar shows:
- **Piece icon** (king, colored for side)
- **Label**: "Coach" (opponent) / "You" (player)
- **Captured pieces**: inline row of small piece images captured by this side, ordered Q > R > B > N > P

Captured pieces are computed by diffing the current FEN against the starting position's piece counts.

The opponent bar is always at the top, player bar at the bottom — the board is oriented so the player's pieces start at the bottom regardless of color.

### 5.3 Chess Board

#### Sizing
The board is square. Width = `screen_width - captured_pieces_column - eval_bar_width - horizontal_padding`. The board must not exceed `screen_height - nav - info_bars - panel_min_height`.

#### Rendering
- 8x8 grid with alternating light/dark squares
- Piece images on occupied squares
- Board orientation: player's color at bottom (white at bottom if playing white, black at bottom if playing black)
- Coordinate labels (a-h along bottom, 1-8 along left) — can be toggled in settings

#### Piece Interaction

**Drag-and-drop (primary):**
1. User touches a piece of their color
2. Piece lifts with slight scale-up (1.1x) and shadow
3. Legal destination squares are highlighted:
   - Empty legal square: small translucent dot at center
   - Capture square: translucent ring around the square
4. Origin square: highlighted yellow
5. User drags to destination and releases
6. If legal: animate piece to square, trigger move submission
7. If illegal: animate piece back to origin with haptic feedback (light impact)

**Tap-to-move (secondary):**
1. User taps a piece of their color
2. Origin square highlights yellow, legal moves shown (dots/rings)
3. User taps destination square
4. If legal: animate piece, trigger move submission
5. If user taps another own piece: switch selection
6. If user taps an empty non-legal square: deselect

**Castling:**
- Dragging the king to the rook's square OR to the king's destination square (g1/c1/g8/c8) both work
- If the user drags king to rook, convert to the correct king destination:
  - King to h-file rook → king goes to g-file (kingside)
  - King to a-file rook → king goes to c-file (queenside)
- Animate both king and rook to their final squares

**Pawn Promotion:**
- When a pawn reaches the last rank, show a promotion picker overlay:
  - Four piece options (Queen, Rook, Bishop, Knight) in a horizontal row
  - Overlay positioned near the promotion square
  - Default highlight on Queen
  - Tap to select, then submit move with promotion suffix (e.g., `e7e8q`)
- The web client auto-promotes to queen; the mobile client should offer the choice

**Board disabled states:**
- Opponent's turn: pieces not draggable, taps show no highlights
- Move being processed (thinking state): board dimmed slightly, interaction disabled
- Game finished: board frozen, no interaction

#### Last Move Highlight
After each move (player or opponent), highlight the origin and destination squares of the last move with a subtle colored overlay (e.g., light blue at 30% opacity).

#### Check Indicator
When the side to move is in check, highlight the king's square with a red radial gradient.

### 5.4 Eval Bar

Vertical bar to the right of the board, same height as the board.

| Property | Value |
|----------|-------|
| Width | 24pt |
| Fill | White fills from bottom up; black fills from top down |
| Range | Maps eval from -10.0 to +10.0 to 0%-100% white fill |
| Label | Centered text showing formatted eval (e.g., "+1.5", "-0.3", "M3", "-M2") |
| Animation | Fill percentage animates smoothly on eval changes (300ms ease) |
| Mate | Eval of ±100 (mate) fills bar to 100%/0% |

Formatting rules:
- Mate: `M{n}` or `-M{n}` where n = moves to mate
- Positive eval: `+{value}` (two decimal places)
- Negative eval: `{value}` (two decimal places, sign included)
- Zero: `0.00`

### 5.5 Game Panel

Occupies the space below the board. Minimum height: 120pt. Scrollable.

#### Segment Control (top of panel)
Three segments: **Moves** | **Coach** | **Chat**

Unread badge (small red dot) on Coach or Chat segment when new entries arrive while that segment is not active.

#### Moves Segment
Displays the move list in standard chess notation format.

Each row represents one full move (white + black):
```
 1.  e4      e5
 2.  Nf3     Nc6
 3.  Bb5     ...
```

- Move number left-aligned
- White move in left column, black in right column
- Current move highlighted with background color
- Tapping a move could (future) navigate the board to that position

#### Coach Segment
Displays coaching commentary entries in chronological order.

Each entry:
- Small label: "After move 3" (derived from sequence position)
- Commentary text rendered as Markdown (bold, italic, bullet points)
- Collapsible: show first 3 lines with "Read more" expander
- Most recent entry auto-expanded

#### Chat Segment
In-game coaching chat. Layout:

- Message bubbles:
  - Player messages: right-aligned, accent color background
  - Coach messages: left-aligned, neutral background
  - Both render Markdown inline
- Auto-scrolls to bottom on new message

**Chat Input (fixed at bottom of panel):**
- Text field with placeholder "Ask your coach..."
- Send button (arrow icon), disabled when empty or while awaiting response
- Keyboard avoidance: panel scrolls up when keyboard appears

### 5.6 Thinking State

When a move is submitted and the backend is processing:

1. Board dims slightly, interaction disabled
2. Thinking indicator appears below the board (or overlaid on the panel):
   - Animated dots (three dots pulsing sequentially)
   - Step label sourced from WebSocket `thinking_step` messages:
     - `"analyzing"` → "Analyzing your move..."
     - `"selecting"` → "Choosing a response..."
     - `"commenting"` → "Writing commentary..."
     - `""` or missing → "Thinking..."
3. Duration: typically 5-15 seconds

### 5.7 Move Submission Flow

```
User completes drag/tap
  │
  ├─ Validate move locally (chess library)
  │   ├─ Invalid → haptic feedback + brief error toast (4s auto-dismiss)
  │   │            Examples: "Illegal move", "Your king is in check",
  │   │            "Can't castle: king has moved"
  │   └─ Valid → continue
  │
  ├─ Apply move to local board state (optimistic update)
  ├─ Add player move to Moves timeline
  ├─ Enter thinking state
  ├─ Connect WebSocket if not connected (ws://host/api/games/:id/stream)
  │
  ├─ POST /api/games/:id/moves  { move_uci: "e2e4" }
  │   │
  │   ├─ Success (MoveResponse):
  │   │   ├─ Apply opponent move to board (animate piece)
  │   │   ├─ Update eval bar
  │   │   ├─ Update captured pieces
  │   │   ├─ Add opponent move to Moves timeline
  │   │   ├─ Add commentary to Coach timeline (if non-empty)
  │   │   ├─ Exit thinking state
  │   │   ├─ If game_over:
  │   │   │   ├─ Show game over banner overlay
  │   │   │   ├─ Show result text (e.g., "Checkmate — Black wins")
  │   │   │   ├─ Show "View Analysis" button
  │   │   │   └─ Re-show tab bar
  │   │   └─ Enable board for next move
  │   │
  │   └─ Error:
  │       ├─ Revert optimistic board update
  │       ├─ Exit thinking state
  │       ├─ Show error toast
  │       └─ Enable board
  │
  └─ WebSocket messages during processing:
      └─ thinking_step → update thinking indicator label
```

### 5.8 Game Over State

When `game_over` is true in a move response or a `game_over` WebSocket message arrives:

- **Banner overlay** slides down from top of board area:
  - Semi-transparent dark background
  - Result text in large font: "Checkmate", "Stalemate", "Resignation"
  - Winner: "White wins" / "Black wins" / "Draw"
  - Two buttons:
    - "View Analysis" → push to Analysis screen (primary)
    - "Back to Home" → pop to Home (secondary)
- Board remains visible but frozen under the overlay
- Tab bar reappears

### 5.9 Game Resume

When navigating to an active game from the game list:

1. `GET /api/games/:id` → returns full game state including `moves[]` and `chat_messages[]`
2. Reconstruct board position by replaying all moves through chess library
3. Populate timeline from `moves[]` (SAN, commentary) and `chat_messages[]`
4. Connect WebSocket for real-time updates
5. Set board orientation based on `player_color`
6. If it's the player's turn: enable board interaction
7. If it's the opponent's turn and the workflow is processing: show thinking state

---

## 6. Screen 4: Post-Game Analysis

### Presentation
Push navigation from Home (game list tap) or Active Game (game over banner).

### Layout

#### Nav Bar
- Back arrow → pop
- Title: game title or "Game Analysis"
- Share button (right) → exports analysis as text or image (future)

#### Stats Cards (horizontal scroll or 3-column grid)

| Card | Value | Format |
|------|-------|--------|
| Accuracy | `accuracy` | `XX.X%` |
| Avg CPL | `centipawn_loss` | `XX.X` |
| Est. Rating | `estimated_rating` | integer |

Cards use color coding:
- Accuracy: green (>80%), yellow (60-80%), red (<60%)
- CPL: green (<30), yellow (30-60), red (>60)
- Rating: neutral

#### Summary Section
- Section header: "Summary"
- Markdown-rendered text from `summary` field
- Full-width, scrollable within the page

#### Key Moments Section
- Section header: "Key Moments"
- List of expandable cards, one per `key_moments[]` entry

Each Key Moment card:

```
┌────────────────────────────────────┐
│ [category badge]  Move 9 (white)   │
│                                    │
│  Played: Kb3     Best: Qg4        │
│  Eval: -6.50 → -7.87              │
│                                    │
│  ▼ Show explanation                │
│  [expanded: Markdown text]         │
│                                    │
│  [Mini board showing position]     │ (optional, future)
└────────────────────────────────────┘
```

Category badges with colors:
- `"blunder"` — red background, "Blunder" text
- `"mistake"` — orange background, "Mistake" text
- `"missed_tactic"` — yellow background, "Missed Tactic" text
- `"brilliant"` — cyan/teal background, "Brilliant" text
- `"inaccuracy"` — light orange background, "Inaccuracy" text

### Loading State
If analysis is not yet available (`GET /api/games/:id/analysis` returns 404):
- Show placeholder with animated chess piece icon
- Text: "Your coach is analyzing the game..."
- Poll every 3 seconds until analysis appears
- Estimated wait: 30-60 seconds

### Data Requirements

| API Call | Trigger |
|----------|---------|
| `GET /api/games/:id/analysis` | On screen appear |
| Poll same endpoint every 3s | If 404 (analysis not ready) |

---

## 7. Screen 5: Coach Chat (Standalone)

### Purpose
Out-of-game coaching conversation. The player can ask general chess questions, discuss strategy, review concepts, etc. Not tied to any specific game.

### Layout

#### Nav Bar
- Title: "Coach"

#### Message List
- Scrollable, newest at bottom
- Initial message from coach: greeting/intro (generated on first visit)
- Message bubbles:
  - Player: right-aligned, accent color
  - Coach: left-aligned, neutral color with small coach avatar icon
  - Markdown rendering for all messages

#### Input Bar (fixed at bottom)
- Text field with placeholder "Ask your coach anything..."
- Send button, disabled when empty or awaiting response
- Typing indicator (three dots) shown while waiting for coach response

### Data Flow

```
User sends message
  → POST /api/coach/chat { player_id, message }
  → Show typing indicator
  → Response: { reply }
  → Add both messages to list
  → Scroll to bottom
```

### Persistence
Chat history is stored server-side per player via coach sessions. On screen appear, load any existing session. The API handles session continuity.

---

## 8. Screen 6: Profile / Settings

### Layout

#### Player Section
- **Avatar**: placeholder icon (future: photo upload)
- **Display name**: editable text field, debounced auto-save (800ms)
  - `PUT /api/profile/display-name { player_id, display_name }`
- **Estimated rating**: large number, read-only
- **Games played**: read-only

#### Stats Section
Detailed stats in a grouped list:

| Group | Stats |
|-------|-------|
| Performance | Win Rate, Draw Rate |
| Accuracy | Overall Accuracy, Opening Accuracy, Middlegame Accuracy, Endgame Accuracy |
| Precision | Avg Centipawn Loss, Blunders/Game, Missed Tactics/Game |

Each stat shows value + optional trend arrow (future, based on rating_history).

Format all rates as percentages, CPL as decimal, blunder/tactics as 1-decimal float.

#### Coaching Instructions Section
- Section header: "Coaching Instructions"
- Subtitle: "Tell your coach about yourself — your experience, goals, and what you'd like to focus on."
- Multi-line text area, pre-filled with current `instructions` value
- Debounced auto-save (800ms): `PUT /api/profile/instructions { player_id, instructions }`
- "Saved" indicator briefly flashes after successful save

#### App Settings (future)
- Board theme (wood, green, blue)
- Piece set selection
- Coordinate labels on/off
- Sound effects on/off
- Haptic feedback on/off
- Server URL configuration

### Data Requirements

| API Call | Trigger |
|----------|---------|
| `GET /api/profile?player_id=default` | On screen appear |
| `PUT /api/profile/display-name` | On name change (debounced 800ms) |
| `PUT /api/profile/instructions` | On instructions change (debounced 800ms) |

---

## 9. API Reference

### Base URL
Configurable. Default `http://localhost:8080`.

### Endpoints

#### Coaching Menu
```
POST /api/coaching/menu
Request:  { player_id: string, player_color: "white"|"black"|"auto" }
Response: {
  session_id: string,
  menu_text: string,          // Markdown
  menu_options: [{ label: string, description: string }] | null,
  player_color: "white"|"black"  // resolved color (matters for "auto")
}
```

#### Create Game
```
POST /api/games
Request:  { player_id: string, player_color: "white"|"black", session_id: string, focus_area: string }
Response: { game_id: string, player_color: string }
```

#### List Games
```
GET /api/games?player_id=default
Response: Game[]  (see Data Models)
```

#### Get Game
```
GET /api/games/:id
Response: Game  (includes moves[], chat_messages[], enriched with workflow state)
```

#### Submit Move
```
POST /api/games/:id/moves
Request:  { move_uci: string }   // e.g. "e2e4", "e7e8q"
Response: {
  player_move_san: string,
  opponent_move_uci: string,
  opponent_move_san: string,
  public_commentary: string,    // Markdown
  private_commentary: string,   // Markdown (internal reasoning, may be hidden)
  eval: number,                 // position eval from white's perspective
  fen: string,                  // FEN after opponent's move
  game_over: boolean,
  result?: string               // e.g. "white wins (Checkmate)"
}
```

#### In-Game Chat
```
POST /api/games/:id/chat
Request:  { message: string }
Response: { reply: string }      // Markdown
```

#### Resign
```
POST /api/games/:id/resign
Response: { result: string }     // e.g. "black wins (Resignation)"
```

#### Standalone Coach Chat
```
POST /api/coach/chat
Request:  { player_id: string, message: string }
Response: { reply: string }      // Markdown
```

#### Get Analysis
```
GET /api/games/:id/analysis
Response: GameAnalysis  (see Data Models)
404 if analysis not yet available
```

#### Get Profile
```
GET /api/profile?player_id=default
Response: PlayerProfile  (see Data Models)
```

#### Update Display Name
```
PUT /api/profile/display-name
Request:  { player_id: string, display_name: string }
Response: { status: "ok" }
```

#### Update Coaching Instructions
```
PUT /api/profile/instructions
Request:  { player_id: string, instructions: string }
Response: { status: "ok" }
```

---

## 10. WebSocket Protocol

### Connection
```
WS /api/games/:id/stream
```

Connect when entering an active game. Reconnect on drop with exponential backoff (1s, 2s, 4s, max 30s). Disconnect when leaving the game screen.

### Message Format
All messages are JSON with a `type` field.

#### Server → Client

**State (initial)**
```json
{
  "type": "state",
  "data": {
    "game_id": "uuid",
    "player_id": "default",
    "player_color": "white",
    "session_id": "uuid",
    "focus_area": "Piece Development",
    "moves": ["e2e4", "e7e5"],
    "status": "active",
    "thinking_step": ""
  }
}
```

**Thinking Step**
```json
{
  "type": "thinking_step",
  "data": { "step": "analyzing" }
}
```
Values: `"analyzing"`, `"selecting"`, `"commenting"`, `""` (empty = done).

**Move Response**
```json
{
  "type": "move",
  "data": { /* MoveResponse object */ }
}
```

**Chat Response**
```json
{
  "type": "chat",
  "data": { "reply": "string" }
}
```

**Game Over**
```json
{
  "type": "game_over",
  "data": { "result": "black wins (Checkmate)" }
}
```

#### Client → Server
The WebSocket is read-only from the client's perspective. All mutations go through HTTP endpoints.

---

## 11. Data Models

### Game
```
{
  id: string
  player_id: string
  player_color: "white" | "black"
  status: "pending" | "active" | "finished"
  result?: string                    // e.g. "white wins (Checkmate)"
  title?: string                     // generated post-game
  focus_area?: string
  moves?: MoveRecord[]
  chat_messages?: ChatMessage[]
  analysis_available?: boolean
  created_at: string                 // ISO 8601
}
```

### MoveRecord
```
{
  seq: number                        // global sequence (for ordering with chat)
  move_num: number                   // chess move number (1, 2, 3...)
  side: "white" | "black"
  uci: string                       // "e2e4"
  san: string                       // "e4"
  fen: string                       // position after move
  eval: number                      // position eval, white's perspective
  public_commentary?: string        // Markdown
}
```

### ChatMessage
```
{
  seq: number                        // global sequence
  role: "player" | "coach"
  content: string                    // Markdown
}
```

### PlayerProfile
```
{
  id: string
  display_name?: string
  estimated_rating: number
  games_played: number
  stats: PlayerStats
  instructions?: string
}
```

### PlayerStats
```
{
  win_rate: number                   // 0.0 - 1.0
  draw_rate: number
  avg_accuracy: number               // 0.0 - 100.0
  avg_centipawn_loss: number
  blunder_rate: number               // per game
  missed_tactics_rate: number        // per game
  opening_accuracy: number           // 0.0 - 100.0
  middlegame_accuracy: number
  endgame_accuracy: number
}
```

### GameAnalysis
```
{
  id: string
  game_id: string
  accuracy: number                   // 0.0 - 100.0
  centipawn_loss: number
  estimated_rating: number
  summary: string                    // Markdown
  key_moments: KeyMoment[]
}
```

### KeyMoment
```
{
  move_num: number
  side: "white" | "black"
  fen: string
  played: string                     // SAN of played move
  best: string                       // SAN or UCI of best move
  eval_before: number
  eval_after: number
  category: "blunder" | "mistake" | "inaccuracy" | "missed_tactic" | "brilliant"
  explanation?: string               // Markdown
}
```

---

## 12. Interaction Patterns

### Haptic Feedback

| Event | Haptic Type |
|-------|-------------|
| Piece pickup (drag start) | Light impact |
| Piece drop on legal square | Medium impact |
| Piece drop on illegal square | Error (triple light) |
| Opponent move arrives | Light impact |
| Game over | Notification (success or failure) |
| Capture move | Heavy impact |
| Check delivered | Medium impact (double) |

### Animations

| Animation | Duration | Easing |
|-----------|----------|--------|
| Piece slide (opponent move) | 300ms | ease-out |
| Piece snap-back (illegal) | 200ms | ease-in-out |
| Eval bar fill change | 300ms | ease |
| Thinking dots pulse | 600ms per dot | linear loop |
| Game over banner slide-in | 400ms | spring |
| Focus option selection | 150ms | ease-out |
| Commentary expand/collapse | 250ms | ease |

### Gestures

| Gesture | Location | Action |
|---------|----------|--------|
| Pull down | Home screen | Refresh games list + profile |
| Long press | Game list row | Context menu: Resume / View Analysis / Delete (future) |
| Swipe left | Game list row | Quick action: View Analysis |
| Pinch | Board (future) | Zoom board |
| Two-finger pan | Board (future) | Pan zoomed board |

### Keyboard Behavior
- Chat input: keyboard appears, view scrolls up to keep input visible
- Coaching instructions: keyboard appears, content scrolls
- Display name: keyboard appears inline, return key saves and dismisses
- Dismiss: tap outside text field, or swipe down on keyboard (iOS)

---

## 13. Error Handling

### Network Errors

| Scenario | Behavior |
|----------|----------|
| No connection | Banner at top: "No internet connection" (persistent until resolved) |
| API request timeout (15s) | Toast: "Request timed out. Please try again." |
| API 5xx error | Toast: "Something went wrong. Please try again." |
| API 4xx error | Toast with specific message from response body if available |
| WebSocket disconnect | Auto-reconnect with backoff; small indicator dot in nav bar |

### Game-Specific Errors

| Scenario | Behavior |
|----------|----------|
| Move rejected by server | Revert board, show error toast with reason |
| Game no longer active | Show alert: "This game has ended." → navigate to Analysis or Home |
| Workflow not found | Show alert: "Game session expired." → navigate to Home |
| Analysis 404 | Show loading state with poll (not an error for user) |

### Offline Considerations
The app requires an active connection for all features (no offline play). If connection is lost during a game, the board freezes and a reconnection banner appears. The game state is fully server-side, so reconnection restores exact state.

---

## 14. Accessibility

### VoiceOver / TalkBack Support

| Element | Accessibility Label |
|---------|-------------------|
| Board square | "{piece} on {square}" or "Empty {square}" (e.g., "White knight on f3") |
| Move in timeline | "Move {n}: {san}" (e.g., "Move 3: Bishop to b5") |
| Eval bar | "Evaluation: {formatted eval}" (e.g., "Evaluation: plus 1 point 5") |
| Result badge | "Game result: {result}" |
| Thinking indicator | "Coach is thinking" |
| Captured piece | "Captured {color} {piece}" |

### Dynamic Type
All text should respect system font size preferences. The board and pieces use fixed sizing (not affected by Dynamic Type).

### Color Contrast
All text meets WCAG AA contrast ratios (4.5:1 for body text, 3:1 for large text). Category badges use both color AND text labels. Do not rely on color alone to convey information.

### Reduce Motion
When the system "Reduce Motion" setting is enabled:
- Disable piece slide animations (instant placement)
- Disable thinking dots animation (show static "...")
- Disable eval bar animation (instant fill change)
- Keep functional transitions (screen push/pop)

---

## 15. Platform Considerations

### iOS-Specific
- Safe area insets: respect top (notch/Dynamic Island) and bottom (home indicator)
- Keyboard avoidance: use `UIKeyboardWillShow` / `UIKeyboardWillHide` notifications
- Haptics: use `UIImpactFeedbackGenerator`, `UINotificationFeedbackGenerator`
- Board rendering: consider Metal-backed rendering for smooth piece dragging
- State restoration: save current screen + game ID to restore on cold launch

### Android-Specific
- Edge-to-edge: handle system bar insets (status bar, navigation bar)
- Keyboard: use `WindowInsetsCompat` for keyboard avoidance
- Haptics: use `VibrationEffect` with amplitude control
- Back gesture: handle predictive back for game screen (show confirmation)
- Board rendering: consider `SurfaceView` or Compose Canvas for smooth dragging

### Shared Considerations
- Chess library: use a native chess library for move validation and board state (equivalent to chess.js). Candidates: [chess-swift](https://github.com/aperechnev/ChessKit) (iOS), [chesslib](https://github.com/bhlangonijr/chesslib) (Android/JVM)
- Markdown rendering: use platform-native Markdown renderer for coach commentary
- WebSocket: use platform-native WebSocket client with auto-reconnect wrapper
- Image caching: cache piece images locally (they're static assets)
- Deep linking: support `castleright://game/{id}` and `castleright://game/{id}/analysis` for notification taps (future)
