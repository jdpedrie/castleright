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

	const analysisDepth = 12

	start := time.Now()
	startAn, err := eng.AnalyzeQuick(gm.Position(), analysisDepth)
	if err != nil {
		t.Fatalf("analyzing starting position: %v", err)
	}
	t.Logf("starting position: %v eval=%.2f bestMove=%s", time.Since(start), startAn.Eval, startAn.BestMove)

	// Simulate the batch analysis approach: evaluate every position at consistent
	// depth, plus evaluate best-move result for player moves where played != best.
	playerIsWhite := true
	prevBestMove := startAn.BestMove
	var evalCount int

	totalStart := time.Now()
	for i, uci := range moves {
		pos := gm.Position()

		// For player moves where played != best, evaluate the best move's result too.
		isPlayerMove := (i%2 == 0) == playerIsWhite
		if isPlayerMove && prevBestMove != "" && prevBestMove != uci {
			notation := chess.UCINotation{}
			bestMove, decErr := notation.Decode(pos, prevBestMove)
			if decErr == nil {
				bestPos := pos.Update(bestMove)
				bestAn, anErr := eng.AnalyzeQuick(bestPos, analysisDepth)
				if anErr == nil {
					evalCount++
					_ = bestAn
				}
			}
		}

		notation := chess.UCINotation{}
		move, err := notation.Decode(pos, uci)
		if err != nil {
			t.Fatalf("decoding move %d (%s): %v", i, uci, err)
		}
		gm.Move(move)

		if len(gm.Position().ValidMoves()) == 0 {
			t.Logf("move %2d (%s): terminal position", i+1, uci)
			continue
		}

		moveStart := time.Now()
		an, err := eng.AnalyzeQuick(gm.Position(), analysisDepth)
		if err != nil {
			t.Fatalf("analysis failed move %d: %v", i, err)
		}
		elapsed := time.Since(moveStart)
		evalCount++
		prevBestMove = an.BestMove

		t.Logf("move %2d (%s): %v  eval=%.2f bestMove=%s", i+1, uci, elapsed, an.Eval, an.BestMove)
	}
	total := time.Since(totalStart)
	t.Logf("total: %v for %d moves (%d engine evals)", total, len(moves), evalCount)

	if total > 5*time.Second {
		t.Errorf("batch analysis took too long: %v (should be <5s)", total)
	}
}

func TestCategorizeMoveQuality(t *testing.T) {
	tests := []struct {
		name   string
		cpLoss float64
		want   string
	}{
		{"perfect move", 0.0, "good"},
		{"small loss", 0.3, "good"},
		{"inaccuracy", 0.6, "inaccuracy"},
		{"mistake", 1.5, "mistake"},
		{"blunder", 3.5, "blunder"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := CategorizeMoveQuality(tt.cpLoss)
			if got != tt.want {
				t.Errorf("CategorizeMoveQuality(%v) = %q, want %q", tt.cpLoss, got, tt.want)
			}
		})
	}
}

// TestBatchEvalDeltaLogic simulates the eval delta calculation from BatchStockfishAnalysis
// using the actual game data to verify categorization is correct.
func TestBatchEvalDeltaLogic(t *testing.T) {
	// Position evals from white's perspective (from AnalyzeQuick results).
	// Index 0 = starting position, index N = position after move N.
	positionEvals := []float64{
		0.0,     // starting position
		-0.55,   // after a4
		-0.89,   // after Nf6
		-0.65,   // after b4
		-1.65,   // after e5
		-1.18,   // after c4
		-2.39,   // after Bxb4
		-2.74,   // after e4
		-3.98,   // after Nxe4
		-4.31,   // after f4
		-7.23,   // after Qh4+
		-5.35,   // after Ke2
		-7.99,   // after Qf2+
		-5.73,   // after Kd3
		-8.52,   // after Qd4+
		-4.85,   // after Kc2
		-8.26,   // after Qxa1
		-10.05,  // after Kb3
		-100.0,  // after Qa2+ (mate found)
		-100.0,  // after Kxb4
		-100.0,  // after a6
		-100.0,  // after Ka5
		-100.0,  // after Nc6# (checkmate — terminal)
	}

	moves := []struct {
		uci  string
		san  string
		side string
	}{
		{"a2a4", "a4", "white"},
		{"g8f6", "Nf6", "black"},
		{"b2b4", "b4", "white"},
		{"e7e5", "e5", "black"},
		{"c2c4", "c4", "white"},
		{"f8b4", "Bxb4", "black"},
		{"e2e4", "e4", "white"},
		{"f6e4", "Nxe4", "black"},
		{"f2f4", "f4", "white"},
		{"d8h4", "Qh4+", "black"},
		{"e1e2", "Ke2", "white"},
		{"h4f2", "Qf2+", "black"},
		{"e2d3", "Kd3", "white"},
		{"f2d4", "Qd4+", "black"},
		{"d3c2", "Kc2", "white"},
		{"d4a1", "Qxa1", "black"},
		{"c2b3", "Kb3", "white"},
		{"a1a2", "Qa2+", "black"},
		{"b3b4", "Kxb4", "white"},
		{"a7a6", "a6", "black"},
		{"b4a5", "Ka5", "white"},
		{"b8c6", "Nc6#", "black"},
	}

	playerColor := "white"

	for i, m := range moves {
		evalBefore := positionEvals[i]
		evalAfter := positionEvals[i+1]

		// CP loss: how much worse is the played move vs best play?
		var cpLoss float64
		if m.side == "white" {
			cpLoss = evalBefore - evalAfter
		} else {
			cpLoss = evalAfter - evalBefore
		}
		if cpLoss < 0 {
			cpLoss = 0
		}

		quality := CategorizeMoveQuality(cpLoss)

		t.Logf("move %2d %-6s %-7s evalBefore=%.2f evalAfter=%.2f cpLoss=%.2f quality=%s",
			i+1, m.san, m.side, evalBefore, evalAfter, cpLoss, quality)

		// Black played well — all black moves should be "good".
		if m.side == "black" {
			if quality != "good" {
				t.Errorf("move %d %s (black): got quality %q, want \"good\" (cpLoss=%.2f)",
					i+1, m.san, quality, cpLoss)
			}
		}

		// White's clear mistakes:
		if m.side == "white" && m.san == "Kb3" {
			if quality == "good" {
				t.Errorf("move %d Kb3 (white): got quality %q, want mistake/blunder", i+1, quality)
			}
		}

		// a4 was a bad opening — should be at least inaccuracy.
		if m.side == "white" && m.san == "a4" {
			if quality == "good" {
				t.Errorf("move %d a4 (white): got quality %q, want at least inaccuracy", i+1, quality)
			}
		}
	}

	// Verify CPL and position quality for the player (white).
	var totalCPL float64
	var totalEvalLoss float64
	var playerMoves int
	for i, m := range moves {
		if m.side != playerColor {
			continue
		}
		playerMoves++
		cpLoss := positionEvals[i] - positionEvals[i+1] // white's perspective
		if cpLoss < 0 {
			cpLoss = 0
		}
		totalCPL += cpLoss * 100

		// Position quality: how bad is the position after white's move?
		clampedEval := positionEvals[i+1]
		if clampedEval > 10 {
			clampedEval = 10
		} else if clampedEval < -10 {
			clampedEval = -10
		}
		totalEvalLoss += -clampedEval // negative eval = bad for white
	}
	avgCPL := totalCPL / float64(playerMoves)
	avgEvalLoss := totalEvalLoss / float64(playerMoves)
	if avgEvalLoss < 0 {
		avgEvalLoss = 0
	}
	estRating := EstimateRating(avgCPL, avgEvalLoss)

	t.Logf("white avgCPL=%.1f avgEvalLoss=%.2f estimatedRating=%d", avgCPL, avgEvalLoss, estRating)

	// White played terribly — rating should be very low (near minimum).
	if estRating > 800 {
		t.Errorf("estimated rating %d is too high for this terrible play (avgCPL=%.1f, avgEvalLoss=%.2f)", estRating, avgCPL, avgEvalLoss)
	}
}
