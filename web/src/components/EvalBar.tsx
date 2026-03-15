interface Props {
  eval_: number; // in pawns, positive = white advantage
  height?: number;
}

export default function EvalBar({ eval_, height = 400 }: Props) {
  // Clamp eval to [-10, 10] for display, map to 0-100%.
  const clamped = Math.max(-10, Math.min(10, eval_));
  const pct = ((clamped + 10) / 20) * 100;

  return (
    <div className="eval-bar-container" style={{ height }}>
      <div className="eval-bar-white" style={{ height: `${pct}%` }} />
      <div
        className="eval-bar-label"
        style={{ color: pct > 50 ? "#1c1a17" : "#e7e5e4" }}
      >
        {eval_ > 0 ? "+" : ""}
        {eval_.toFixed(1)}
      </div>
    </div>
  );
}
