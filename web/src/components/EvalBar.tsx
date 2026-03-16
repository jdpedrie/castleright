interface Props {
  eval_: number; // in pawns, positive = white advantage
  height?: number;
  flipped?: boolean; // true when player is black — flips bar so player's side is at bottom
}

export default function EvalBar({ eval_, height = 400, flipped = false }: Props) {
  // Clamp eval to [-10, 10] for display, map to 0-100%.
  const clamped = Math.max(-10, Math.min(10, eval_));
  // pct = percentage of white fill from the bottom (white's side).
  const whitePct = ((clamped + 10) / 20) * 100;
  // When flipped (playing black), invert so black's side is at the bottom.
  const pct = flipped ? 100 - whitePct : whitePct;
  // Label color: dark text on light fill, light text on dark fill.
  const labelColor = pct > 50 ? "#1c1a17" : "#e7e5e4";

  return (
    <div className="eval-bar-container" style={{ height }}>
      <div className="eval-bar-white" style={{ height: `${pct}%` }} />
      <div
        className="eval-bar-label"
        style={{ color: labelColor }}
      >
        {eval_ > 0 ? "+" : ""}
        {eval_.toFixed(1)}
      </div>
    </div>
  );
}
