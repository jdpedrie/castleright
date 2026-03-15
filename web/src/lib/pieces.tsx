import type { PieceRenderObject } from "react-chessboard";

export const PIECE_BASE =
  "https://images.chesscomfiles.com/chess-themes/pieces/neo/150";

export const PIECE_MAP: Record<string, string> = {
  wK: "wk",
  wQ: "wq",
  wR: "wr",
  wB: "wb",
  wN: "wn",
  wP: "wp",
  bK: "bk",
  bQ: "bq",
  bR: "br",
  bB: "bb",
  bN: "bn",
  bP: "bp",
};

export const chessPieces: PieceRenderObject = Object.fromEntries(
  Object.entries(PIECE_MAP).map(([key, file]) => [
    key,
    () => (
      <img
        src={`${PIECE_BASE}/${file}.png`}
        alt={key}
        style={{ width: "100%", height: "100%" }}
      />
    ),
  ]),
);
