import { useEffect, useState, useCallback, useMemo } from "react";
import { useParams } from "react-router-dom";
import Markdown, { type Components } from "react-markdown";
import { Chessboard } from "react-chessboard";
import Nav from "../components/Nav";
import EvalBar from "../components/EvalBar";
import { getAnalysis, getGame, type GameAnalysis, type GameMoveRecord } from "../lib/api";
import { chessPieces } from "../lib/pieces";

/** Parse a move: link href like "move:15:white" */
function parseMoveLink(href: string): { moveNum: number; side: string } | null {
  const match = href.match(/^move:(\d+):(white|black)$/);
  if (!match) return null;
  return { moveNum: parseInt(match[1], 10), side: match[2] };
}

/** Find the move record and the one before it for before/after display */
function findMoveContext(
  moves: GameMoveRecord[],
  moveNum: number,
  side: string,
): { before: GameMoveRecord | null; move: GameMoveRecord } | null {
  const idx = moves.findIndex((m) => m.move_num === moveNum && m.side === side);
  if (idx < 0) return null;
  return {
    before: idx > 0 ? moves[idx - 1] : null,
    move: moves[idx],
  };
}

const START_FEN = "rnbqkbnr/pppppppp/8/8/8/8/PPPPPPPP/RNBQKBNR w KQkq - 0 1";

interface MovePopoverState {
  moveNum: number;
  side: string;
  beforeFen: string;
  afterFen: string;
  san: string;
  eval_: number;
  rect: DOMRect;
}

export default function Analysis() {
  const { id: gameID } = useParams<{ id: string }>();
  const [analysis, setAnalysis] = useState<GameAnalysis | null>(null);
  const [moves, setMoves] = useState<GameMoveRecord[]>([]);
  const [playerColor, setPlayerColor] = useState("white");
  const [error, setError] = useState("");
  const [popover, setPopover] = useState<MovePopoverState | null>(null);
  // Key moment board: which key moment index is expanded with a board
  const [expandedMoment, setExpandedMoment] = useState<number | null>(null);

  useEffect(() => {
    if (!gameID) return;
    Promise.all([
      getAnalysis(gameID),
      getGame(gameID),
    ])
      .then(([a, g]) => {
        setAnalysis(a);
        setMoves(g.moves ?? []);
        setPlayerColor(g.player_color);
      })
      .catch(() => setError("Analysis not available yet. It may still be processing."));
  }, [gameID]);

  const handleMoveClick = useCallback(
    (href: string, event: React.MouseEvent) => {
      const parsed = parseMoveLink(href);
      if (!parsed) return;
      const ctx = findMoveContext(moves, parsed.moveNum, parsed.side);
      if (!ctx) return;
      const rect = (event.target as HTMLElement).getBoundingClientRect();
      setPopover({
        moveNum: parsed.moveNum,
        side: parsed.side,
        beforeFen: ctx.before?.fen ?? START_FEN,
        afterFen: ctx.move.fen,
        san: ctx.move.san,
        eval_: ctx.move.eval,
        rect,
      });
    },
    [moves],
  );

  // Custom react-markdown components to intercept move: links
  const mdComponents: Components = useMemo(
    () => ({
      a: ({ href, children }) => {
        if (href && href.startsWith("move:")) {
          return (
            <a
              href="#"
              className="move-link"
              onClick={(e) => {
                e.preventDefault();
                handleMoveClick(href, e);
              }}
            >
              {children}
            </a>
          );
        }
        return <a href={href}>{children}</a>;
      },
    }),
    [handleMoveClick],
  );

  return (
    <>
      <Nav />
      <div className="page" style={{ maxWidth: 800 }}>
        <h1>Post-Game Analysis</h1>

        {error && (
          <div className="card" style={{ marginBottom: "1rem" }}>
            <p style={{ color: "var(--text-muted)" }}>{error}</p>
          </div>
        )}

        {analysis && (
          <>
            <div className="analysis-section">
              <div className="stat-grid">
                <div className="card stat-card">
                  <div className="value">{analysis.accuracy.toFixed(1)}%</div>
                  <div className="label">Accuracy</div>
                </div>
                <div className="card stat-card">
                  <div className="value">{analysis.centipawn_loss.toFixed(0)}</div>
                  <div className="label">Avg Centipawn Loss</div>
                </div>
                <div className="card stat-card">
                  <div className="value">{analysis.estimated_rating}</div>
                  <div className="label">Estimated Rating</div>
                </div>
              </div>
            </div>

            <div className="analysis-section">
              <h2>Summary</h2>
              <div className="card md-content">
                <Markdown components={mdComponents}>{analysis.summary}</Markdown>
              </div>
            </div>

            {analysis.key_moments && analysis.key_moments.length > 0 && (
              <div className="analysis-section">
                <h2>Key Moments</h2>
                {analysis.key_moments.map((km, i) => {
                  const isExpanded = expandedMoment === i;
                  const ctx = findMoveContext(moves, km.move_num, km.side);
                  return (
                    <div key={i} className="card key-moment">
                      <div
                        className="key-moment-header key-moment-header-clickable"
                        onClick={() => setExpandedMoment(isExpanded ? null : i)}
                      >
                        <strong style={{ color: "var(--text-strong)" }}>
                          Move {km.move_num} ({km.side})
                        </strong>
                        <span className={`key-moment-category ${km.category}`}>
                          {km.category}
                        </span>
                      </div>
                      <p className="key-moment-detail">
                        Played: {km.played} | Best: {km.best} | Eval: {km.eval_before.toFixed(1)} →{" "}
                        {km.eval_after.toFixed(1)}
                      </p>

                      {isExpanded && ctx && (
                        <div className="key-moment-board">
                          <div className="key-moment-board-pair">
                            <div className="key-moment-board-panel">
                              <div className="key-moment-board-label">Before</div>
                              <div className="key-moment-board-container">
                                <EvalBar eval_={km.eval_before} height={200} flipped={playerColor === "black"} />
                                <Chessboard
                                  options={{
                                    position: ctx.before?.fen ?? START_FEN,
                                    boardWidth: 200,
                                    boardOrientation: playerColor === "white" ? "white" : "black",
                                    arePiecesDraggable: false,
                                    customPieces: chessPieces(200 / 8),
                                    customDarkSquareStyle: { backgroundColor: "#b58863" },
                                    customLightSquareStyle: { backgroundColor: "#f0d9b5" },
                                  }}
                                />
                              </div>
                            </div>
                            <div className="key-moment-board-panel">
                              <div className="key-moment-board-label">
                                After {km.played}
                              </div>
                              <div className="key-moment-board-container">
                                <EvalBar eval_={km.eval_after} height={200} flipped={playerColor === "black"} />
                                <Chessboard
                                  options={{
                                    position: km.fen,
                                    boardWidth: 200,
                                    boardOrientation: playerColor === "white" ? "white" : "black",
                                    arePiecesDraggable: false,
                                    customPieces: chessPieces(200 / 8),
                                    customDarkSquareStyle: { backgroundColor: "#b58863" },
                                    customLightSquareStyle: { backgroundColor: "#f0d9b5" },
                                  }}
                                />
                              </div>
                            </div>
                          </div>
                        </div>
                      )}

                      {km.explanation && (
                        <div className="md-content" style={{ marginTop: "0.25rem", fontSize: "0.85rem" }}>
                          <Markdown components={mdComponents}>{km.explanation}</Markdown>
                        </div>
                      )}
                    </div>
                  );
                })}
              </div>
            )}
          </>
        )}

        {!analysis && !error && <div className="loading">Loading analysis...</div>}
      </div>

      {/* Move popover — shown when clicking a move link in the summary */}
      {popover && (
        <div className="move-popover-overlay" onClick={() => setPopover(null)}>
          <div
            className="move-popover"
            onClick={(e) => e.stopPropagation()}
            style={{
              top: Math.min(popover.rect.bottom + 8, window.innerHeight - 340),
              left: Math.min(popover.rect.left, window.innerWidth - 480),
            }}
          >
            <div className="move-popover-header">
              <span>
                Move {popover.moveNum} ({popover.side}): {popover.san}
              </span>
              <button className="move-popover-close" onClick={() => setPopover(null)}>
                &times;
              </button>
            </div>
            <div className="key-moment-board-pair">
              <div className="key-moment-board-panel">
                <div className="key-moment-board-label">Before</div>
                <div className="key-moment-board-container">
                  <Chessboard
                    options={{
                      position: popover.beforeFen,
                      boardWidth: 200,
                      boardOrientation: playerColor === "white" ? "white" : "black",
                      arePiecesDraggable: false,
                      customPieces: chessPieces(200 / 8),
                      customDarkSquareStyle: { backgroundColor: "#b58863" },
                      customLightSquareStyle: { backgroundColor: "#f0d9b5" },
                    }}
                  />
                </div>
              </div>
              <div className="key-moment-board-panel">
                <div className="key-moment-board-label">After {popover.san}</div>
                <div className="key-moment-board-container">
                  <Chessboard
                    options={{
                      position: popover.afterFen,
                      boardWidth: 200,
                      boardOrientation: playerColor === "white" ? "white" : "black",
                      arePiecesDraggable: false,
                      customPieces: chessPieces(200 / 8),
                      customDarkSquareStyle: { backgroundColor: "#b58863" },
                      customLightSquareStyle: { backgroundColor: "#f0d9b5" },
                    }}
                  />
                </div>
              </div>
            </div>
            <div className="move-popover-eval">
              Eval: {popover.eval_ > 0 ? "+" : ""}{popover.eval_.toFixed(1)}
            </div>
          </div>
        </div>
      )}
    </>
  );
}
