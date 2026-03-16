package coach

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"os"
	"strings"

	claudecode "github.com/jdp/chess/internal/claudesdk"
	"github.com/jdp/chess/internal/engine"
	"github.com/jdp/chess/internal/game"
	"github.com/jdp/chess/internal/model"
	"github.com/jdp/chess/internal/store"
)

// Coach orchestrates Claude interactions for chess coaching.
type Coach struct {
	claudeModel string
	maxTurns    int
}

// New creates a new Coach.
func New(model string, maxTurns int) *Coach {
	return &Coach{
		claudeModel: model,
		maxTurns:    maxTurns,
	}
}

// MoveResult is Claude's response when selecting a move (phase 1).
type MoveResult struct {
	Move      string `json:"move"`
	Reasoning string `json:"reasoning"` // why Claude chose this move from candidates
}

// PlayerMoveAssessment is Claude's brief assessment of a player's move.
type PlayerMoveAssessment struct {
	Assessment string `json:"assessment"` // short analysis stored for post-game review
}

// CommentaryResult is Claude's response when generating commentary (phase 2).
type CommentaryResult struct {
	PublicCommentary  string `json:"public_commentary"`
	PrivateCommentary string `json:"private_commentary"`
}

// CommentaryParams holds verified game state for commentary generation.
type CommentaryParams struct {
	PlayerMoveSAN        string
	OpponentMoveSAN      string
	PositionStatus       string // "Check", "Checkmate", "Game continues", or game result
	GameOver             bool
	GameResult           string
	FEN                  string
	Eval                 float64
	EvalFormatted        string
	Material             string
	MoveNumber           int
	GamePhase            string
	BestMoveBeforePlayer string // Stockfish best move at position before the player moved
	PlayerMoveAssessment string // Claude's brief assessment of the player's move quality
}

// MenuResult is Claude's response when generating the coaching menu.
type MenuResult struct {
	Menu    string       `json:"menu"`
	Options []MenuOption `json:"options"`
}

// MenuOption is a single focus area option from the coaching menu.
type MenuOption struct {
	Label       string `json:"label"`
	Description string `json:"description"`
}

// AnalysisResult is Claude's post-game analysis response.
type AnalysisResult struct {
	Analysis          string `json:"analysis"`
	PrivateCommentary string `json:"private_commentary"`
}

// StartSession begins a new coaching session for a game.
// Returns the session ID, menu result, and any error.
func (c *Coach) StartSession(ctx context.Context, st store.Store, playerID, playerColor string) (sessionID string, menu *MenuResult, err error) {
	// Load player profile for context.
	profile, err := st.GetOrCreateProfile(ctx, playerID)
	if err != nil {
		slog.Warn("failed to load player profile", "error", err)
		profile = &model.PlayerProfile{ID: playerID}
	}

	systemPrompt := FormatGameSystemPrompt(playerColor, profile.DisplayName, profile.Instructions)
	profileJSON, _ := json.MarshalIndent(profile, "", "  ")

	prompt := fmt.Sprintf(`New game starting. Here is the student's profile:

%s

Based on their profile, suggest 3-4 focus areas for today's game. Respond with JSON:
{"menu":"<brief greeting and intro sentence>","options":[{"label":"<short label>","description":"<one sentence explanation>"},...]}}

Focus areas should be specific and actionable based on the student's profile, stats, and instructions. Be warm and encouraging.`, string(profileJSON))

	// First call creates the session; no --resume.
	result, err := c.runClaude(ctx, systemPrompt, prompt, "")
	if err != nil {
		return "", &MenuResult{
			Menu: "What would you like to focus on today?",
			Options: []MenuOption{
				{Label: "Piece Safety", Description: "Practice keeping your pieces protected"},
				{Label: "Tactics", Description: "Spot forks, pins, and skewers"},
				{Label: "Opening Development", Description: "Get your pieces into the game efficiently"},
				{Label: "Endgame", Description: "Convert advantages in the endgame"},
			},
		}, nil
	}

	sessionID = result.SessionID

	var menuResult MenuResult
	if err := json.Unmarshal([]byte(extractJSON(result.Text)), &menuResult); err != nil || menuResult.Menu == "" {
		return sessionID, &MenuResult{Menu: result.Text}, nil
	}

	return sessionID, &menuResult, nil
}

// SetFocus tells the coach session what the student wants to focus on.
// Returns an introductory message from the coach for the start of the game.
func (c *Coach) SetFocus(ctx context.Context, sessionID, focusArea, playerColor, displayName, instructions string) (string, error) {
	// Don't pass a system prompt when resuming — the session already has one from StartSession.
	// Passing both --resume and --system-prompt can cause Claude Code to error.
	systemPrompt := ""
	if sessionID == "" {
		systemPrompt = FormatGameSystemPrompt(playerColor, displayName, instructions)
	}

	prompt := fmt.Sprintf(`The student has chosen to focus on: %s

Introduce the game! In 2-4 sentences:
- Greet the student and acknowledge their focus choice
- Briefly explain what you'll be working on together this game
- Set expectations for how you'll coach (e.g., "I'll point out key moments" or "Watch for tactical patterns")
- Be warm, encouraging, and specific to the focus area

Respond with JSON:
{"introduction":"<your game introduction>"}`, focusArea)

	result, err := c.runClaude(ctx, systemPrompt, prompt, sessionID)
	if err != nil {
		return "", err
	}

	var resp struct {
		Introduction string `json:"introduction"`
	}
	if err := json.Unmarshal([]byte(extractJSON(result.Text)), &resp); err != nil || resp.Introduction == "" {
		return result.Text, nil
	}

	return resp.Introduction, nil
}



// AnalyzePlayerMove asks Claude to briefly assess the player's move for post-game analysis.
// The assessment is stored on the player's move record but not shown in the game chat.
// retryNote is prepended to the prompt on activity retry.
func (c *Coach) AnalyzePlayerMove(ctx context.Context, sessionID string, playerMoveSAN, playerMoveUCI string, evalFormatted string, eval float64, bestMove string, fen string, material string, moveNumber int, gamePhase string, retryNote string) (*PlayerMoveAssessment, error) {
	prompt := fmt.Sprintf(`The student played: %s (%s)

Position after move (FEN): %s
Move number: %d
Game phase: %s
Material: %s
Eval: %s (raw: %.2f)
Stockfish best move was: %s

Provide a brief internal assessment of this move for the post-game review. Was it accurate, a positional mistake, a missed tactic, a solid choice? One sentence.

Respond with JSON:
{"assessment":"<one-sentence assessment of the student's move>"}`,
		playerMoveSAN, playerMoveUCI,
		fen,
		moveNumber,
		gamePhase,
		material,
		evalFormatted,
		eval,
		bestMove,
	)

	if retryNote != "" {
		prompt = retryNote + "\n\n" + prompt
	}

	result, err := c.runClaude(ctx, "", prompt, sessionID)
	if err != nil {
		return nil, fmt.Errorf("claude player move analysis: %w", err)
	}

	var assessment PlayerMoveAssessment
	if err := json.Unmarshal([]byte(extractJSON(result.Text)), &assessment); err != nil {
		// Fallback: use raw text.
		return &PlayerMoveAssessment{Assessment: result.Text}, nil
	}

	return &assessment, nil
}

// SelectMove asks Claude to select a move given the current position and Stockfish analysis.
// Phase 1: Returns just the move and Claude's reasoning for choosing it.
// retryNote is prepended to the prompt on activity retry to inform Claude its previous response failed.
func (c *Coach) SelectMove(ctx context.Context, sessionID string, gm *game.Manager, eng *engine.Engine, playerMoveUCI, playerMoveSAN string, playerRating int, retryNote string) (*MoveResult, error) {
	analysis, err := eng.AnalyzeForRating(gm.Position(), playerRating)
	if err != nil {
		return nil, fmt.Errorf("stockfish analysis: %w", err)
	}

	candidatesJSON, _ := json.MarshalIndent(analysis.Candidates, "", "  ")

	prompt := fmt.Sprintf(`The student played: %s (%s)

Current position (FEN): %s
Move number: %d
Game phase: %s
Material: %s
Eval after student's move: %s (raw: %.2f)
Student's estimated rating: %d

Stockfish candidate moves for your response:
%s

%s

Select your move. Respond with JSON:
{"move":"<UCI>","reasoning":"<why you chose this move from the candidates — pedagogical reasoning, difficulty calibration, and how it relates to the focus area>"}

The "move" field MUST be one of the candidate UCI moves listed above.
Do NOT include commentary about the position or the student's move — that comes in a separate step after the move is verified.`,
		playerMoveSAN, playerMoveUCI,
		gm.FEN(),
		gm.MoveNumber(),
		gm.GamePhase(),
		gm.MaterialSummary(),
		engine.FormatEval(analysis.Eval, analysis.IsMate, analysis.MateIn),
		analysis.Eval,
		playerRating,
		string(candidatesJSON),
		difficultyGuidance(playerRating),
	)

	if retryNote != "" {
		prompt = retryNote + "\n\n" + prompt
	}

	result, err := c.runClaude(ctx, "", prompt, sessionID)
	if err != nil {
		return nil, fmt.Errorf("claude move selection: %w", err)
	}

	var moveResult MoveResult
	if err := json.Unmarshal([]byte(extractJSON(result.Text)), &moveResult); err != nil {
		return nil, fmt.Errorf("parsing move response: %w (raw: %s)", err, result.Text)
	}
	if moveResult.Move == "" {
		return nil, fmt.Errorf("claude did not select a move (raw: %s)", result.Text)
	}

	return &moveResult, nil
}

// SelectFirstMove asks Claude to make the first move (when Claude plays white).
// Phase 1: Returns just the move and reasoning.
// retryNote is prepended to the prompt on activity retry to inform Claude its previous response failed.
func (c *Coach) SelectFirstMove(ctx context.Context, sessionID string, gm *game.Manager, eng *engine.Engine, playerRating int, retryNote string) (*MoveResult, error) {
	analysis, err := eng.AnalyzeForRating(gm.Position(), playerRating)
	if err != nil {
		return nil, fmt.Errorf("stockfish analysis: %w", err)
	}

	candidatesJSON, _ := json.MarshalIndent(analysis.Candidates, "", "  ")

	prompt := fmt.Sprintf(`You play first. Make your opening move.

Current position (FEN): %s
Eval: %s
Student's estimated rating: %d

Stockfish candidate moves:
%s

%s

Select your opening move. Respond with JSON:
{"move":"<UCI>","reasoning":"<why you chose this opening>"}`,
		gm.FEN(),
		engine.FormatEval(analysis.Eval, analysis.IsMate, analysis.MateIn),
		playerRating,
		string(candidatesJSON),
		difficultyGuidance(playerRating),
	)

	if retryNote != "" {
		prompt = retryNote + "\n\n" + prompt
	}

	result, err := c.runClaude(ctx, "", prompt, sessionID)
	if err != nil {
		return nil, err
	}

	var moveResult MoveResult
	if err := json.Unmarshal([]byte(extractJSON(result.Text)), &moveResult); err != nil {
		return nil, fmt.Errorf("parsing move response: %w (raw: %s)", err, result.Text)
	}
	if moveResult.Move == "" {
		return nil, fmt.Errorf("claude did not select a move (raw: %s)", result.Text)
	}

	return &moveResult, nil
}

// GenerateCommentary asks Claude to comment on the position after moves are verified.
// Phase 2: Called after both moves are applied and game state is authoritatively known.
// retryNote is prepended to the prompt on activity retry to inform Claude its previous response failed.
func (c *Coach) GenerateCommentary(ctx context.Context, sessionID string, params CommentaryParams, retryNote string) (*CommentaryResult, error) {
	var statusLine string
	if params.GameOver {
		statusLine = fmt.Sprintf("GAME OVER: %s", params.GameResult)
	} else if params.PositionStatus == "Check" {
		statusLine = "Your move gives CHECK (not checkmate — the game continues)."
	} else {
		statusLine = "The game continues."
	}

	// Build optional move quality context.
	var moveQualitySection string
	if params.BestMoveBeforePlayer != "" || params.PlayerMoveAssessment != "" {
		moveQualitySection = "\nStudent's move quality:\n"
		if params.BestMoveBeforePlayer != "" {
			moveQualitySection += fmt.Sprintf("- Best move in that position was: %s\n", params.BestMoveBeforePlayer)
		}
		if params.PlayerMoveAssessment != "" {
			moveQualitySection += fmt.Sprintf("- Assessment: %s\n", params.PlayerMoveAssessment)
		}
	}

	prompt := fmt.Sprintf(`Moves played:
- Student: %s
- You: %s

VERIFIED position after your move:
FEN: %s
Move number: %d
Game phase: %s
Material: %s
Eval: %s (raw: %.2f)
Status: %s
%s
Now provide coaching commentary for this move pair. Respond with JSON:
{"public_commentary":"<shown to student — 1-3 sentences>","private_commentary":"<internal coaching notes — observations about student's play, patterns, your reasoning>"}

IMPORTANT guidelines:
- The status line above is authoritative. If it says "The game continues" or "Check", do NOT claim checkmate. Only reference checkmate if the status says "GAME OVER" with checkmate.
- If the student's move left pieces undefended or missed a major threat, mention it in the public commentary so they can learn from it.
- If the best move was significantly different from what the student played (e.g., the student missed a capture, left a piece hanging, or ignored a tactic), point this out constructively.
- NEVER suggest the student resign, offer a draw, or end the game early. Even in lost positions, encourage them to play on — every position is a learning opportunity.`,
		params.PlayerMoveSAN,
		params.OpponentMoveSAN,
		params.FEN,
		params.MoveNumber,
		params.GamePhase,
		params.Material,
		params.EvalFormatted,
		params.Eval,
		statusLine,
		moveQualitySection,
	)

	if retryNote != "" {
		prompt = retryNote + "\n\n" + prompt
	}

	result, err := c.runClaude(ctx, "", prompt, sessionID)
	if err != nil {
		return nil, fmt.Errorf("claude commentary: %w", err)
	}

	var commentary CommentaryResult
	if err := json.Unmarshal([]byte(extractJSON(result.Text)), &commentary); err != nil {
		// Fallback: use raw text as public commentary.
		return &CommentaryResult{PublicCommentary: result.Text}, nil
	}

	return &commentary, nil
}

// Chat sends a player message and gets Claude's response.
func (c *Coach) Chat(ctx context.Context, sessionID string, message string, moves []string, focusArea string, eng *engine.Engine) (string, error) {
	// Build game context so Claude can reference the current position.
	var gameCtx string
	if len(moves) > 0 {
		gm, err := game.FromMoves(moves)
		if err == nil {
			gameCtx = fmt.Sprintf("\nCurrent position (FEN): %s\nMoves so far: %s\nMove number: %d\nMaterial: %s\n",
				gm.FEN(), strings.Join(moves, " "), gm.MoveNumber(), gm.MaterialSummary())

			// Include Stockfish eval so Claude can reference the score.
			if eng != nil {
				if analysis, err := eng.Analyze(gm.Position()); err == nil {
					gameCtx += fmt.Sprintf("Current Stockfish eval: %s (raw: %.2f, positive = white advantage)\n",
						engine.FormatEval(analysis.Eval, analysis.IsMate, analysis.MateIn),
						analysis.Eval)
					if len(analysis.Candidates) > 0 {
						candidatesJSON, _ := json.MarshalIndent(analysis.Candidates[:min(3, len(analysis.Candidates))], "", "  ")
						gameCtx += fmt.Sprintf("Top Stockfish lines:\n%s\n", string(candidatesJSON))
					}
				}
			}
		}
	}
	if focusArea != "" {
		gameCtx += fmt.Sprintf("Focus area: %s\n", focusArea)
	}

	prompt := fmt.Sprintf(`The student says: "%s"
%s
Respond in plain text (no JSON).
IMPORTANT: Your assessment of the position MUST be consistent with the Stockfish eval above. If the eval is +4.0 or higher, White is winning decisively — do NOT describe the position as "equal", "roughly balanced", or "both sides have chances." If the eval is -4.0 or lower, Black is winning decisively. Be honest about who is ahead and by how much.
Never suggest the student resign, offer a draw, or end the game early.`, message, gameCtx)

	result, err := c.runClaude(ctx, "", prompt, sessionID)
	if err != nil {
		return "", err
	}

	return result.Text, nil
}

// StandaloneChat handles out-of-game coaching conversations.
// If sessionID is empty, a new session is created and its ID is returned.
func (c *Coach) StandaloneChat(ctx context.Context, sessionID string, message string, profile *model.PlayerProfile) (reply string, newSessionID string, err error) {
	var profileCtx string
	if profile != nil {
		profileJSON, _ := json.MarshalIndent(profile, "", "  ")
		profileCtx = fmt.Sprintf("\nStudent profile:\n%s\n", string(profileJSON))
	}

	prompt := fmt.Sprintf(`%s
%s
Respond in plain text (no JSON).`, message, profileCtx)

	systemPrompt := ""
	if sessionID == "" {
		systemPrompt = StandaloneChatSystemPrompt
	}

	result, err := c.runClaude(ctx, systemPrompt, prompt, sessionID)
	if err != nil {
		return "", "", err
	}

	return result.Text, result.SessionID, nil
}

// PostGameAnalysis asks Claude for a full game review.
func (c *Coach) PostGameAnalysis(ctx context.Context, sessionID string, moveEvals []model.MoveRecord, criticalMoments []model.KeyMoment) (*AnalysisResult, error) {
	evalsJSON, _ := json.MarshalIndent(moveEvals, "", "  ")
	momentsJSON, _ := json.MarshalIndent(criticalMoments, "", "  ")

	prompt := fmt.Sprintf(`%s

Detailed Stockfish analysis of every position:
%s

Critical moments (eval swings > 1.0):
%s

Respond with JSON:
{"analysis":"<full review>","private_commentary":"<observations for player model>"}`,
		PostGameAnalysisPrompt,
		string(evalsJSON),
		string(momentsJSON),
	)

	result, err := c.runClaude(ctx, "", prompt, sessionID)
	if err != nil {
		return nil, err
	}

	var analysisResult AnalysisResult
	if err := json.Unmarshal([]byte(extractJSON(result.Text)), &analysisResult); err != nil {
		return &AnalysisResult{Analysis: result.Text}, nil
	}

	return &analysisResult, nil
}

// GenerateGameTitle asks Claude for a short, creative game title.
func (c *Coach) GenerateGameTitle(ctx context.Context, sessionID string, result string, moveCount int) (string, error) {
	prompt := fmt.Sprintf(`The game just ended. Result: %s. Total moves: %d.

Give this game a short, memorable title (2-5 words) that captures the character of the game.
Examples: "The Knight's Gambit", "Rook Endgame Grind", "Kingside Attack Gone Wrong", "Quiet Italian Blunder"

Respond with ONLY the title text, nothing else.`, result, moveCount)

	res, err := c.runClaude(ctx, "", prompt, sessionID)
	if err != nil {
		return "", err
	}

	// Clean up any quotes or whitespace
	title := strings.TrimSpace(res.Text)
	title = strings.Trim(title, `"'`)
	return title, nil
}

// ChooseColor asks Claude to pick the best color for the player based on their profile.
// Falls back to "white" if Claude fails.
func (c *Coach) ChooseColor(ctx context.Context, profile *model.PlayerProfile) string {
	if profile == nil {
		return "white"
	}

	profileJSON, _ := json.MarshalIndent(profile, "", "  ")
	prompt := fmt.Sprintf(`You are a chess coach deciding which color your student should play next.

Here is the student's profile:
%s

Based on their history, weaknesses, and what would be most instructive, choose "white" or "black".
Consider: beginners benefit from playing white (initiative); if the student always plays one color, assign the other; if they struggle with defending, assign black.

Respond with ONLY "white" or "black", nothing else.`, string(profileJSON))

	result, err := c.runClaude(ctx, "", prompt, "")
	if err != nil {
		slog.Warn("claude color selection failed, defaulting to white", "error", err)
		return "white"
	}

	choice := strings.TrimSpace(strings.ToLower(result.Text))
	if choice == "black" {
		return "black"
	}
	return "white"
}

// claudeResult holds the text response and session ID from a Claude call.
type claudeResult struct {
	Text      string
	SessionID string
}

// runClaude executes a one-shot Claude query, optionally resuming a session.
func (c *Coach) runClaude(ctx context.Context, systemPrompt, userPrompt, sessionID string) (claudeResult, error) {
	opts := []claudecode.Option{
		claudecode.WithModel(c.claudeModel),
		claudecode.WithMaxTurns(c.maxTurns),
		claudecode.WithTools(), // no tools — text-only responses
	}

	if systemPrompt != "" {
		opts = append(opts, claudecode.WithSystemPrompt(systemPrompt))
	}
	if sessionID != "" {
		opts = append(opts, claudecode.WithResume(sessionID))
	}

	// Pass through auth credentials.
	if token := os.Getenv("CLAUDE_CODE_OAUTH_TOKEN"); token != "" {
		opts = append(opts, claudecode.WithEnvVar("CLAUDE_CODE_OAUTH_TOKEN", token))
	} else if apiKey := os.Getenv("ANTHROPIC_API_KEY"); apiKey != "" {
		opts = append(opts, claudecode.WithEnvVar("ANTHROPIC_API_KEY", apiKey))
	}

	opts = append(opts, claudecode.WithStderrCallback(func(line string) {
		slog.Debug("claude stderr", "line", line)
	}))

	iter, err := claudecode.Query(ctx, userPrompt, opts...)
	if err != nil {
		return claudeResult{}, fmt.Errorf("starting claude query: %w", err)
	}
	defer iter.Close()

	var lastText string
	for {
		msg, err := iter.Next(ctx)
		if err != nil {
			if err == io.EOF {
				break
			}
			return claudeResult{}, fmt.Errorf("reading claude message: %w", err)
		}

		switch m := msg.(type) {
		case *claudecode.AssistantMessage:
			var text string
			for _, block := range m.Content {
				if tb, ok := block.(*claudecode.TextBlock); ok {
					text += tb.Text
				}
			}
			if text != "" {
				lastText = text
			}
		case *claudecode.ResultMessage:
			if m.IsError {
				errMsg := ""
				if m.Result != nil {
					errMsg = *m.Result
				}
				return claudeResult{}, fmt.Errorf("claude error: %s", errMsg)
			}
			text := lastText
			if m.Result != nil && *m.Result != "" {
				text = *m.Result
			}
			return claudeResult{Text: text, SessionID: m.SessionID}, nil
		}
	}

	if lastText != "" {
		return claudeResult{Text: lastText}, nil
	}
	return claudeResult{}, fmt.Errorf("claude stream ended without result")
}

// extractJSON extracts a JSON object from text that may contain surrounding prose
// or markdown code blocks. Returns the original string if no JSON object is found.
func extractJSON(s string) string {
	// Try direct parse first.
	s = strings.TrimSpace(s)
	if len(s) > 0 && s[0] == '{' {
		return s
	}

	// Look for JSON inside markdown code blocks: ```json ... ``` or ``` ... ```
	for _, prefix := range []string{"```json", "```"} {
		if idx := strings.Index(s, prefix); idx >= 0 {
			start := idx + len(prefix)
			if end := strings.Index(s[start:], "```"); end >= 0 {
				candidate := strings.TrimSpace(s[start : start+end])
				if len(candidate) > 0 && candidate[0] == '{' {
					return candidate
				}
			}
		}
	}

	// Look for first { ... last } as fallback.
	if start := strings.Index(s, "{"); start >= 0 {
		if end := strings.LastIndex(s, "}"); end > start {
			return s[start : end+1]
		}
	}

	return s
}
