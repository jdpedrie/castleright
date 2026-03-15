package engine

import (
	"testing"
	"time"

	"github.com/notnil/chess"
)

func TestAnalyzeQuickTiming(t *testing.T) {
	eng, err := New("stockfish", 15, 5, 2, 128)
	if err != nil {
		t.Fatalf("creating engine: %v", err)
	}
	defer eng.Close()

	moves := []string{
		"a2a4", "g8f6", "b2b4", "e7e5", "c2c4", "f8b4",
		"e2e4", "f6e4", "f2f4", "d8h4", "e1e2", "h4f2",
		"e2d3", "f2d4", "d3c2", "d4a1", "c2b3", "a1a2",
		"b3b4", "a7a6", "b4a5", "b8c6",
	}

	gm := chess.NewGame()

	// Time the starting position.
	start := time.Now()
	_, err = eng.AnalyzeQuick(gm.Position(), 15)
	if err != nil {
		t.Fatalf("analyzing starting position: %v", err)
	}
	t.Logf("starting position: %v", time.Since(start))

	totalStart := time.Now()
	for i, uci := range moves {
		notation := chess.UCINotation{}
		move, err := notation.Decode(gm.Position(), uci)
		if err != nil {
			t.Fatalf("decoding move %d (%s): %v", i, uci, err)
		}
		gm.Move(move)

		// Skip terminal positions.
		if len(gm.Position().ValidMoves()) == 0 {
			t.Logf("move %2d (%s): terminal position (checkmate/stalemate)", i+1, uci)
			continue
		}

		moveStart := time.Now()
		analysis, err := eng.AnalyzeQuick(gm.Position(), 15)
		if err != nil {
			t.Fatalf("analyzing after move %d (%s): %v", i, uci, err)
		}
		elapsed := time.Since(moveStart)
		t.Logf("move %2d (%s): %v  eval=%.2f bestMove=%s", i+1, uci, elapsed, analysis.Eval, analysis.BestMove)

		if elapsed > 10*time.Second {
			t.Errorf("move %d took too long: %v", i+1, elapsed)
		}
	}
	t.Logf("total: %v for %d moves", time.Since(totalStart), len(moves))
}

func TestCategorizeMoveQuality(t *testing.T) {
	tests := []struct {
		name      string
		evalDelta float64
		want      string
	}{
		{"brilliant move", 2.5, "good"},
		{"good move", 0.3, "good"},
		{"neutral", 0.0, "good"},
		{"small loss", -0.3, "good"},
		{"inaccuracy", -0.6, "inaccuracy"},
		{"mistake", -1.5, "mistake"},
		{"blunder", -3.5, "blunder"},
		{"large positive (checkmate)", 90.0, "good"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := CategorizeMoveQuality(tt.evalDelta)
			if got != tt.want {
				t.Errorf("CategorizeMoveQuality(%v) = %q, want %q", tt.evalDelta, got, tt.want)
			}
		})
	}
}
