import { useEffect, useState, useRef } from "react";
import { useNavigate, Link } from "react-router-dom";
import Nav from "../components/Nav";
import {
  generateMenu, listGames, getProfile,
  updateInstructions, updateDisplayName,
  type GameSummary, type PlayerProfile,
} from "../lib/api";

function gameStatus(g: GameSummary): { label: string; className: string } {
  if (g.status !== "finished") return { label: g.status, className: g.status };
  if (!g.result) return { label: "finished", className: "finished" };
  const r = g.result.toLowerCase();

  let reason = "";
  const parenMatch = r.match(/\(([^)]+)\)/);
  if (parenMatch) {
    reason = parenMatch[1];
  } else if (r.includes(" by ")) {
    reason = r.split(" by ").pop() || "";
  }
  reason = reason
    .replace(/insufficientmaterial/i, "insufficient material")
    .replace(/fivefoldrepetition/i, "fivefold repetition")
    .replace(/seventyfivemoverule/i, "75-move rule")
    .replace(/threefoldrepetition/i, "threefold repetition")
    .replace(/fiftymoverule/i, "50-move rule");

  if (r.includes("draw") || r === "stalemate") {
    return { label: reason ? `draw — ${reason}` : "draw", className: "draw" };
  }
  const playerWon =
    (g.player_color === "white" && r.includes("white wins")) ||
    (g.player_color === "black" && r.includes("black wins"));
  if (playerWon) {
    return { label: reason ? `won — ${reason}` : "won", className: "won" };
  }
  return { label: reason ? `lost — ${reason}` : "lost", className: "lost" };
}

function pct(v: number): string {
  return v > 0 ? `${(v * 100).toFixed(0)}%` : "—";
}

function pct100(v: number): string {
  return v > 0 ? `${v.toFixed(0)}%` : "—";
}

function StatCard({ value, label }: { value: string; label: string }) {
  return (
    <div className="card stat-card">
      <div className="value">{value}</div>
      <div className="label">{label}</div>
    </div>
  );
}

export default function Home() {
  const navigate = useNavigate();
  const [games, setGames] = useState<GameSummary[]>([]);
  const [loadingColor, setLoadingColor] = useState<string | null>(null);
  const [profile, setProfile] = useState<PlayerProfile | null>(null);
  const [displayName, setDisplayName] = useState("");
  const [instructions, setInstructions] = useState("");
  const [instructionsSaved, setInstructionsSaved] = useState(false);
  const [nameSaved, setNameSaved] = useState(false);
  const instrTimeout = useRef<ReturnType<typeof setTimeout>>();
  const nameTimeout = useRef<ReturnType<typeof setTimeout>>();

  useEffect(() => {
    listGames().then(setGames).catch(console.error);
    getProfile().then((p) => {
      setProfile(p);
      setDisplayName(p.display_name || "");
      setInstructions(p.instructions || "");
    }).catch(console.error);
  }, []);

  const handleInstructionsChange = (value: string) => {
    setInstructions(value);
    setInstructionsSaved(false);
    if (instrTimeout.current) clearTimeout(instrTimeout.current);
    instrTimeout.current = setTimeout(() => {
      updateInstructions(value)
        .then(() => setInstructionsSaved(true))
        .catch(console.error);
    }, 800);
  };

  const handleNameChange = (value: string) => {
    setDisplayName(value);
    setNameSaved(false);
    if (nameTimeout.current) clearTimeout(nameTimeout.current);
    nameTimeout.current = setTimeout(() => {
      updateDisplayName(value)
        .then(() => setNameSaved(true))
        .catch(console.error);
    }, 800);
  };

  const handleNewGame = async (color: string) => {
    setLoadingColor(color);
    try {
      const menu = await generateMenu(color);
      navigate("/game/new", { state: {
        sessionId: menu.session_id,
        menuText: menu.menu_text,
        menuOptions: menu.menu_options,
        playerColor: menu.player_color,
      }});
    } catch (err) {
      console.error(err);
      setLoadingColor(null);
    }
  };

  const hasStats = profile && profile.games_played > 0;

  return (
    <>
      <Nav />
      <div className="page">
        {/* Profile + inline stats */}
        <div className="card" style={{ marginBottom: "1.25rem" }}>
          <div className="home-header">
            <div className="home-profile">
              <div className="field" style={{ marginBottom: 0 }}>
                <div className="field-label">
                  <label htmlFor="display-name">Display Name</label>
                  {nameSaved && <span className="field-saved">Saved</span>}
                </div>
                <input
                  id="display-name"
                  value={displayName}
                  onChange={(e) => handleNameChange(e.target.value)}
                  placeholder="Your name"
                />
              </div>
            </div>
            {profile && (
              <div className="home-stats-inline">
                <div className="home-stat">
                  <div className="home-stat-value">
                    {profile.estimated_rating > 0 ? profile.estimated_rating : "—"}
                  </div>
                  <div className="home-stat-label">Rating</div>
                </div>
                <div className="home-stat">
                  <div className="home-stat-value">{profile.games_played}</div>
                  <div className="home-stat-label">Games</div>
                </div>
              </div>
            )}
          </div>
        </div>

        {/* Stats grid */}
        {hasStats && (
          <div style={{ marginBottom: "1.5rem" }}>
            <div className="section-header">
              <span className="section-label">Your Stats</span>
            </div>
            <div className="stat-grid">
              <StatCard value={pct(profile.stats.win_rate)} label="Win Rate" />
              <StatCard value={pct(profile.stats.draw_rate)} label="Draw Rate" />
              <StatCard value={pct100(profile.stats.avg_accuracy)} label="Accuracy" />
              <StatCard value={profile.stats.avg_centipawn_loss > 0 ? profile.stats.avg_centipawn_loss.toFixed(0) : "—"} label="Avg CPL" />
              <StatCard value={profile.stats.blunder_rate > 0 ? profile.stats.blunder_rate.toFixed(1) : "—"} label="Blunders/Game" />
              <StatCard value={pct100(profile.stats.opening_accuracy)} label="Opening" />
              <StatCard value={pct100(profile.stats.middlegame_accuracy)} label="Middlegame" />
              <StatCard value={pct100(profile.stats.endgame_accuracy)} label="Endgame" />
              <StatCard value={profile.stats.missed_tactics_rate > 0 ? profile.stats.missed_tactics_rate.toFixed(1) : "—"} label="Missed Tactics" />
            </div>
          </div>
        )}

        {/* Coaching instructions */}
        <div className="card" style={{ marginBottom: "1.5rem" }}>
          <div className="field" style={{ marginBottom: 0 }}>
            <div className="field-label">
              <label htmlFor="instructions">Coaching Instructions</label>
              {instructionsSaved && <span className="field-saved">Saved</span>}
            </div>
            <textarea
              id="instructions"
              value={instructions}
              onChange={(e) => handleInstructionsChange(e.target.value)}
              placeholder="Tell the coach what you'd like to learn. E.g., 'Explain the reasons to castle and when the right and wrong time to do it is' or 'I want to learn about famous chess strategies'"
              rows={3}
            />
            <p className="field-hint">
              These instructions are included in every game's coaching context.
            </p>
          </div>
        </div>

        {/* Play buttons */}
        <div className="section-header">
          <span className="section-label">New Game</span>
        </div>
        <div className="play-buttons" style={{ marginBottom: "2rem" }}>
          <button
            className="play-btn primary"
            onClick={() => handleNewGame("white")}
            disabled={!!loadingColor}
          >
            {loadingColor === "white" ? <span className="btn-spinner" /> : null}
            Play as White
          </button>
          <button
            className="play-btn primary"
            onClick={() => handleNewGame("black")}
            disabled={!!loadingColor}
          >
            {loadingColor === "black" ? <span className="btn-spinner" /> : null}
            Play as Black
          </button>
          <button
            className="play-btn"
            onClick={() => handleNewGame("auto")}
            disabled={!!loadingColor}
          >
            {loadingColor === "auto" ? <span className="btn-spinner" /> : null}
            Coach's Choice
          </button>
        </div>

        {/* Recent games */}
        <div className="section-header">
          <span className="section-label">Recent Games</span>
        </div>
        <div className="game-list">
          {games.length === 0 && (
            <p style={{ color: "var(--text-muted)", textAlign: "center", padding: "1rem" }}>
              No games yet. Start one above!
            </p>
          )}
          {games.map((g) => {
            const finished = g.status === "finished";
            const href = finished && g.analysis_available
              ? `/game/${g.id}/analysis`
              : `/game/${g.id}`;
            return (
              <div key={g.id} className="card game-item">
                <div>
                  <Link to={href}>
                    {g.title || `${g.player_color === "white" ? "White" : "Black"} vs Coach`}
                  </Link>
                  {g.focus_area && (
                    <span style={{ color: "var(--text-muted)", marginLeft: "0.5rem", fontSize: "0.8rem" }}>
                      {g.focus_area.replace(/_/g, " ")}
                    </span>
                  )}
                </div>
                <div className="game-item-right">
                  {finished && g.analysis_available && (
                    <Link to={`/game/${g.id}/analysis`} className="analysis-badge">
                      Analysis
                    </Link>
                  )}
                  {finished && !g.analysis_available && (
                    <span className="analysis-badge pending">Analyzing...</span>
                  )}
                  <span className={`status ${gameStatus(g).className}`}>{gameStatus(g).label}</span>
                </div>
              </div>
            );
          })}
        </div>
      </div>
    </>
  );
}
