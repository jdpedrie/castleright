import { useState, useEffect, useCallback, useRef, useMemo } from "react";
import { useParams, useNavigate, useLocation } from "react-router-dom";
import { Chessboard, type PieceDropHandlerArgs } from "react-chessboard";
import { Chess, type Square } from "chess.js";
import Nav from "../components/Nav";
import EvalBar from "../components/EvalBar";
import GameTimeline, { type TimelineEntry } from "../components/GameTimeline";
import { createGame, submitMove, sendChat, getGame, resignGame, connectGameStream, type MenuOption } from "../lib/api";
import CapturedPieces from "../components/CapturedPieces";
import { chessPieces } from "../lib/pieces";

type Phase = "loading" | "focus" | "playing" | "finished";

const NAV_HEIGHT = 45;
const CAPTURED_COL_WIDTH = 28;
const EVAL_BAR_WIDTH = 28;
const MOBILE_BREAKPOINT = 800;

function useBoardSize() {
  const [size, setSize] = useState(400);

  useEffect(() => {
    const compute = () => {
      const isMobile = window.innerWidth <= MOBILE_BREAKPOINT;
      const pagePad = isMobile ? 16 : 32; // 0.5rem vs 1rem each side
      const flanking = CAPTURED_COL_WIDTH * 2 + EVAL_BAR_WIDTH + 16; // two captured cols + eval bar + gaps
      const maxH = window.innerHeight - NAV_HEIGHT - pagePad;
      const maxW = isMobile
        ? window.innerWidth - pagePad - flanking
        : window.innerWidth - 350 /* side panel */ - pagePad - flanking - 16 /* grid gap */;
      setSize(Math.max(200, Math.floor(Math.min(maxH, maxW))));
    };
    compute();
    window.addEventListener("resize", compute);
    return () => window.removeEventListener("resize", compute);
  }, []);

  return size;
}

function diagnoseMoveFailure(
  chess: Chess,
  from: string,
  to: string,
  pieceType: string,
): string {
  const isKing = pieceType === "wK" || pieceType === "bK";
  if (!isKing) return "Illegal move.";

  // Detect castling attempt: king moves two squares horizontally
  const isCastleAttempt =
    (from === "e1" && (to === "g1" || to === "c1")) ||
    (from === "e8" && (to === "g8" || to === "c8"));
  if (!isCastleAttempt) return "Illegal move.";

  const side = from[1] === "1" ? "w" : "b";
  const kingside = to[0] === "g";
  const fen = chess.fen();
  const castlingField = fen.split(" ")[2] || "-";

  // Check castling rights in FEN
  const neededRight = side === "w" ? (kingside ? "K" : "Q") : (kingside ? "k" : "q");
  if (!castlingField.includes(neededRight)) {
    const who = kingside ? "kingside" : "queenside";
    return `Can't castle ${who} — the king or rook has already moved.`;
  }

  // Check if king is currently in check
  if (chess.inCheck()) {
    return "Can't castle while in check.";
  }

  // Check if squares between king and destination are occupied
  const rank = from[1];
  const betweenSquares = kingside
    ? [`f${rank}`, `g${rank}`]
    : [`b${rank}`, `c${rank}`, `d${rank}`];
  for (const sq of betweenSquares) {
    if (chess.get(sq as Square)) {
      return `Can't castle — there's a piece on ${sq}.`;
    }
  }

  // Check if king passes through or lands on attacked square
  const enemyColor = side === "w" ? "b" : "w";
  const transitSquares = kingside
    ? [`f${rank}`, `g${rank}`]
    : [`c${rank}`, `d${rank}`];
  for (const sq of transitSquares) {
    if (chess.isAttacked(sq as Square, enemyColor as "w" | "b")) {
      return `Can't castle — ${sq} is attacked.`;
    }
  }

  return "Can't castle.";
}

export default function Game() {
  const { id: gameID } = useParams<{ id: string }>();
  const navigate = useNavigate();
  const location = useLocation();
  const boardSize = useBoardSize();

  const isNewGame = gameID === "new";
  const [phase, setPhase] = useState<Phase>(isNewGame ? "focus" : "loading");
  const [menuText, setMenuText] = useState("");
  const [menuOptions, setMenuOptions] = useState<MenuOption[]>([]);
  const [sessionId, setSessionId] = useState("");
  const [playerColor, setPlayerColor] = useState<"white" | "black">("white");
  const [chess] = useState(new Chess());
  const [fen, setFen] = useState(chess.fen());
  const [eval_, setEval] = useState(0);
  const [timeline, setTimeline] = useState<TimelineEntry[]>([]);
  const [thinking, setThinking] = useState(false);
  const [result, setResult] = useState("");
  const [moveError, setMoveError] = useState("");
  const [selectedSquare, setSelectedSquare] = useState<string | null>(null);
  const [legalMoves, setLegalMoves] = useState<string[]>([]);
  const [thinkingStep, setThinkingStep] = useState("");
  const [drawerOpen, setDrawerOpen] = useState(false);
  const [lastSeenCount, setLastSeenCount] = useState(0);
  const timelineCountRef = useRef(0);

  // Restore board state, timeline, and eval from a game object.
  const restoreGameState = useCallback((g: ReturnType<typeof getGame> extends Promise<infer T> ? T : never) => {
    chess.reset();
    const restored: TimelineEntry[] = [];
    let lastEval = 0;

    // Replay moves through chess.js.
    if (g.moves && g.moves.length > 0) {
      for (const m of g.moves) {
        const moveResult = chess.move(m.san);
        if (moveResult) {
          restored.push({
            type: "move",
            moveNum: m.move_num,
            side: m.side as "white" | "black",
            san: moveResult.san,
          });
        }
        if (m.public_commentary) {
          restored.push({ type: "commentary", text: m.public_commentary });
        }
        lastEval = m.eval;
      }
    }

    // Append chat messages (intro, in-game chat, etc).
    if (g.chat_messages && g.chat_messages.length > 0) {
      for (const cm of g.chat_messages) {
        restored.push({
          type: "chat",
          role: cm.role as "player" | "coach",
          content: cm.content,
        });
      }
    }

    setTimeline(restored);
    setFen(chess.fen());
    setEval(lastEval);
  }, [chess]);

  useEffect(() => {
    if (!gameID) return;

    // New game: menu data comes from navigation state, no game exists yet.
    if (isNewGame) {
      const navState = location.state as {
        sessionId?: string;
        menuText?: string;
        menuOptions?: MenuOption[];
        playerColor?: string;
      } | null;
      if (navState?.playerColor) setPlayerColor(navState.playerColor as "white" | "black");
      if (navState?.sessionId) setSessionId(navState.sessionId);
      setMenuText(navState?.menuText || "What would you like to focus on today?");
      if (navState?.menuOptions?.length) setMenuOptions(navState.menuOptions);
      setPhase("focus");
      return;
    }

    // Existing game: load from API.
    getGame(gameID)
      .then((g) => {
        setPlayerColor(g.player_color as "white" | "black");
        restoreGameState(g);

        if (g.status === "active") {
          setPhase("playing");
        } else if (g.status === "finished") {
          setPhase("finished");
          setResult(g.result || "");
        } else {
          setPhase("playing"); // shouldn't happen — games start active now
        }
      })
      .catch(console.error);
  }, [gameID, restoreGameState, isNewGame]);

  // Connect WebSocket for real-time thinking step updates.
  useEffect(() => {
    if (!gameID || isNewGame) return;
    const ws = connectGameStream(gameID, (msg) => {
      if (msg.type === "thinking_step") {
        const data = msg.data as { step: string };
        setThinkingStep(data.step || "");
      }
    });
    return () => ws.close();
  }, [gameID, isNewGame]);

  const handleFocus = async (area: string) => {
    setThinking(true);
    try {
      // Create the game now that focus is chosen.
      const { game_id } = await createGame(sessionId, area, playerColor);

      // Poll until the game becomes active, then navigate to the real game URL.
      for (let i = 0; i < 120; i++) {
        const g = await getGame(game_id);
        if (g.status === "active") {
          navigate(`/game/${game_id}`, { replace: true });
          return;
        }
        await new Promise((r) => setTimeout(r, 500));
      }
    } catch (err) {
      console.error(err);
    } finally {
      setThinking(false);
    }
  };

  // Core move execution — shared by drag-and-drop and click-to-move
  const executeMove = useCallback(
    (from: string, to: string, pieceType: string): boolean => {
      if (phase !== "playing" || thinking || !gameID) return false;

      // Allow castling by dragging/clicking king onto rook
      let effectiveTarget = to;
      if ((pieceType === "wK" || pieceType === "bK") && from[0] === "e") {
        const rank = from[1];
        if (to === `h${rank}`) effectiveTarget = `g${rank}`;
        if (to === `a${rank}`) effectiveTarget = `c${rank}`;
      }

      const isPromotion =
        (pieceType === "wP" && effectiveTarget[1] === "8") ||
        (pieceType === "bP" && effectiveTarget[1] === "1");
      const uci = from + effectiveTarget + (isPromotion ? "q" : "");

      const moveResult = chess.move({
        from: from,
        to: effectiveTarget,
        promotion: isPromotion ? "q" : undefined,
      });
      if (!moveResult) {
        const reason = diagnoseMoveFailure(chess, from, effectiveTarget, pieceType);
        if (reason) {
          setMoveError(reason);
          setTimeout(() => setMoveError(""), 4000);
        }
        return false;
      }
      setMoveError("");
      setSelectedSquare(null);
      setLegalMoves([]);

      const moveNum = Math.ceil(chess.history().length / 2);
      setFen(chess.fen());
      setTimeline((prev) => [
        ...prev,
        { type: "move", moveNum, side: playerColor, san: moveResult.san },
      ]);
      setThinking(true);

      submitMove(gameID, uci)
        .then((resp) => {
          const newEntries: TimelineEntry[] = [];

          if (resp.opponent_move_san) {
            const opMove = chess.move(resp.opponent_move_san);
            if (opMove) {
              const opMoveNum = Math.ceil(chess.history().length / 2);
              const opSide = playerColor === "white" ? "black" : "white";
              newEntries.push({
                type: "move",
                moveNum: opMoveNum,
                side: opSide,
                san: opMove.san,
              });
            }
            setFen(chess.fen());
          }

          if (resp.public_commentary) {
            newEntries.push({ type: "commentary", text: resp.public_commentary });
          }

          if (newEntries.length > 0) {
            setTimeline((prev) => [...prev, ...newEntries]);
          }

          setEval(resp.eval);

          if (resp.game_over) {
            setPhase("finished");
            setResult(resp.result || "Game over");
          }
        })
        .catch((err) => {
          chess.undo();
          setFen(chess.fen());
          setTimeline((prev) => prev.slice(0, -1));
          console.error(err);
        })
        .finally(() => {
          setThinking(false);
          setThinkingStep("");
        });

      return true;
    },
    [chess, phase, thinking, gameID, playerColor],
  );

  const handleMove = useCallback(
    ({ piece, sourceSquare, targetSquare }: PieceDropHandlerArgs): boolean => {
      setSelectedSquare(null);
      setLegalMoves([]);
      if (!targetSquare || sourceSquare === targetSquare) return false;
      return executeMove(sourceSquare, targetSquare, piece.pieceType);
    },
    [executeMove],
  );

  const handleSquareClick = useCallback(
    ({ square }: { piece?: { pieceType: string; color: string }; square: string }) => {
      if (phase !== "playing" || thinking) return;

      // If a piece is selected and this square is a legal move, execute it
      if (selectedSquare && legalMoves.includes(square)) {
        const p = chess.get(selectedSquare as Square);
        const pt = p ? (p.color + p.type.toUpperCase()) : "";
        executeMove(selectedSquare, square, pt);
        return;
      }

      // Check if clicked square has a piece of the player's color
      const piece = chess.get(square as Square);
      const myColor = playerColor === "white" ? "w" : "b";
      if (piece && piece.color === myColor) {
        // Select this piece and compute legal moves
        setSelectedSquare(square);
        const moves = chess.moves({ square: square as Square, verbose: true });
        setLegalMoves(moves.map((m) => m.to));
      } else {
        // Clicked empty square or opponent piece — deselect
        setSelectedSquare(null);
        setLegalMoves([]);
      }
    },
    [chess, phase, thinking, selectedSquare, legalMoves, playerColor, executeMove],
  );

  // Build square styles for selected piece and legal move dots
  const squareStyles = useMemo(() => {
    const styles: Record<string, React.CSSProperties> = {};
    if (selectedSquare) {
      styles[selectedSquare] = { backgroundColor: "rgba(255, 255, 100, 0.4)" };
      for (const sq of legalMoves) {
        const targetPiece = chess.get(sq as Square);
        if (targetPiece) {
          // Capture: ring around the square
          styles[sq] = {
            background: "radial-gradient(transparent 51%, rgba(0,0,0,0.3) 51%)",
          };
        } else {
          // Empty square: dot in center
          styles[sq] = {
            background: "radial-gradient(circle, rgba(0,0,0,0.3) 25%, transparent 25%)",
          };
        }
      }
    }
    return styles;
  }, [selectedSquare, legalMoves, chess]);

  const handleChat = async (message: string) => {
    if (!gameID) return;
    setTimeline((prev) => [
      ...prev,
      { type: "chat", role: "player", content: message },
    ]);
    setThinking(true);
    try {
      const { reply } = await sendChat(gameID, message);
      setTimeline((prev) => [
        ...prev,
        { type: "chat", role: "coach", content: reply },
      ]);
    } catch (err) {
      console.error(err);
      setTimeline((prev) => [
        ...prev,
        { type: "chat", role: "coach", content: "Sorry, I couldn't respond right now." },
      ]);
    } finally {
      setThinking(false);
    }
  };

  const handleResign = async () => {
    if (!gameID || phase !== "playing") return;
    if (!window.confirm("Are you sure you want to resign?")) return;
    try {
      const { result: r } = await resignGame(gameID);
      setPhase("finished");
      setResult(r);
    } catch (err) {
      console.error(err);
    }
  };

  // Track timeline length for unread badge
  timelineCountRef.current = timeline.length;
  const unreadCount = timeline.length - lastSeenCount;

  const openDrawer = () => {
    setDrawerOpen(true);
    setLastSeenCount(timelineCountRef.current);
  };
  const closeDrawer = () => {
    setDrawerOpen(false);
    setLastSeenCount(timelineCountRef.current);
  };

  if (phase === "loading") {
    return (
      <>
        <Nav />
        <div className="page loading">Loading game...</div>
      </>
    );
  }

  if (phase === "focus") {
    const defaultOptions: MenuOption[] = [
      { label: "Piece Safety", description: "Practice keeping your pieces protected" },
      { label: "Tactics", description: "Spot forks, pins, and skewers" },
      { label: "Opening Development", description: "Get your pieces into the game efficiently" },
      { label: "Endgame", description: "Convert advantages in the endgame" },
    ];
    const options = menuOptions.length > 0 ? menuOptions : defaultOptions;

    return (
      <>
        <Nav />
        <div className="page">
          <div className="focus-container">
            <h1>Choose Your Focus</h1>
            <div className="card" style={{ marginBottom: "1.25rem" }}>
              <p className="focus-menu-text">{menuText}</p>
            </div>
            <div className="focus-options">
              {options.map((opt) => (
                <button
                  key={opt.label}
                  className="focus-btn"
                  onClick={() => handleFocus(opt.label)}
                  disabled={thinking}
                >
                  <strong>{opt.label}</strong>
                  {opt.description && <span className="focus-btn-desc">{opt.description}</span>}
                </button>
              ))}
            </div>
            <form
              className="focus-custom"
              onSubmit={(e) => {
                e.preventDefault();
                const input = (e.target as HTMLFormElement).elements.namedItem("custom") as HTMLInputElement;
                if (input.value.trim()) handleFocus(input.value.trim());
              }}
            >
              <input
                name="custom"
                className="focus-custom-input"
                placeholder="Or type your own focus..."
                disabled={thinking}
              />
              <button type="submit" className="btn btn-primary" disabled={thinking}>Go</button>
            </form>
            {thinking && <p className="loading">Setting up your game...</p>}
          </div>
        </div>
      </>
    );
  }

  return (
    <>
      <Nav onMenuClick={openDrawer} menuBadge={unreadCount} onResign={phase === "playing" ? handleResign : undefined} />
      <div className="game-page">
        {phase === "finished" && (
          <div className="card game-over-banner">
            <h2>Game Over</h2>
            <p style={{ color: "var(--text)", marginTop: "0.25rem" }}>{result}</p>
            <button
              className="btn btn-primary"
              style={{ marginTop: "0.5rem" }}
              onClick={() => navigate(`/game/${gameID}/analysis`)}
            >
              View Analysis
            </button>
          </div>
        )}

        <div className="game-layout">
          <div className="board-section">
            {moveError && (
              <div className="move-error-toast">{moveError}</div>
            )}
            <div className="board-with-eval">
              <CapturedPieces fen={fen} color={playerColor === "white" ? "black" : "white"} height={boardSize} />
              <EvalBar eval_={eval_} height={boardSize} />
              <div className={thinking ? "board-wrapper thinking" : "board-wrapper"} style={{ width: boardSize, height: boardSize }}>
                <Chessboard
                  options={{
                    position: fen,
                    onPieceDrop: handleMove,
                    onSquareClick: handleSquareClick,
                    boardOrientation: playerColor,
                    allowDragging: phase === "playing" && !thinking,
                    pieces: chessPieces,
                    squareStyles: squareStyles,
                    darkSquareStyle: { backgroundColor: "#8B7355" },
                    lightSquareStyle: { backgroundColor: "#D4C4A8" },
                    boardStyle: {
                      borderRadius: "6px",
                    },
                    dropSquareStyle: { boxShadow: "inset 0 0 1px 6px rgba(217,119,6,0.5)" },
                    showNotation: true,
                    darkSquareNotationStyle: { color: "#a89880", fontSize: "11px" },
                    lightSquareNotationStyle: { color: "#8B7355", fontSize: "11px" },
                    animationDurationInMs: 200,
                  }}
                />
              </div>
              <CapturedPieces fen={fen} color={playerColor} height={boardSize} />
            </div>
          </div>

          <div className="side-panel desktop-only">
            <GameTimeline
              entries={timeline}
              onSendChat={handleChat}
              chatDisabled={thinking || phase === "finished"}
              thinking={thinking}
              thinkingStep={thinkingStep}
            />
          </div>
        </div>

        {/* Mobile drawer */}
        {drawerOpen && (
          <div className="drawer-overlay" onClick={closeDrawer}>
            <div className="drawer-panel" onClick={(e) => e.stopPropagation()}>
              <button className="drawer-close" onClick={closeDrawer}>✕</button>
              <GameTimeline
                entries={timeline}
                onSendChat={handleChat}
                chatDisabled={thinking || phase === "finished"}
                thinking={thinking}
              />
            </div>
          </div>
        )}
      </div>
    </>
  );
}
