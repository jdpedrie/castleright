import { useMemo } from "react";
import { Chess } from "chess.js";
import { PIECE_BASE, PIECE_MAP } from "../lib/pieces";

// Sort order: Q R B N P
const PIECE_ORDER: Record<string, number> = { q: 0, r: 1, b: 2, n: 3, p: 4 };

const STARTING_COUNTS: Record<string, number> = {
  p: 8, r: 2, n: 2, b: 2, q: 1,
};

interface Props {
  fen: string;
  color: "white" | "black"; // which side's captured pieces to show
  height?: number;
}

export default function CapturedPieces({ fen, color, height }: Props) {
  const captured = useMemo(() => {
    const chess = new Chess(fen);
    const board = chess.board();

    const onBoard: Record<string, number> = {};
    for (const row of board) {
      for (const sq of row) {
        if (!sq) continue;
        const key = sq.color + sq.type;
        onBoard[key] = (onBoard[key] || 0) + 1;
      }
    }

    const prefix = color === "white" ? "w" : "b";
    const result: string[] = [];

    for (const [piece, startCount] of Object.entries(STARTING_COUNTS)) {
      const key = prefix + piece;
      const remaining = onBoard[key] || 0;
      const capturedCount = startCount - remaining;
      const imgKey = prefix + piece.toUpperCase();
      for (let i = 0; i < capturedCount; i++) {
        result.push(imgKey);
      }
    }

    result.sort((a, b) => {
      const aType = a[1].toLowerCase();
      const bType = b[1].toLowerCase();
      return (PIECE_ORDER[aType] ?? 9) - (PIECE_ORDER[bType] ?? 9);
    });
    return result;
  }, [fen, color]);

  return (
    <div className="captured-column" style={height ? { height } : undefined}>
      {captured.map((key, i) => (
        <img
          key={i}
          className="captured-piece"
          src={`${PIECE_BASE}/${PIECE_MAP[key]}.png`}
          alt={key}
        />
      ))}
    </div>
  );
}
