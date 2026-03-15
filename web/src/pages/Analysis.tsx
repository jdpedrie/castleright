import { useEffect, useState } from "react";
import { useParams } from "react-router-dom";
import Markdown from "react-markdown";
import Nav from "../components/Nav";
import { getAnalysis, type GameAnalysis } from "../lib/api";

export default function Analysis() {
  const { id: gameID } = useParams<{ id: string }>();
  const [analysis, setAnalysis] = useState<GameAnalysis | null>(null);
  const [error, setError] = useState("");

  useEffect(() => {
    if (!gameID) return;
    getAnalysis(gameID)
      .then(setAnalysis)
      .catch(() => setError("Analysis not available yet. It may still be processing."));
  }, [gameID]);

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
                <Markdown>{analysis.summary}</Markdown>
              </div>
            </div>

            {analysis.key_moments && analysis.key_moments.length > 0 && (
              <div className="analysis-section">
                <h2>Key Moments</h2>
                {analysis.key_moments.map((km, i) => (
                  <div key={i} className="card key-moment">
                    <div className="key-moment-header">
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
                    {km.explanation && (
                      <div className="md-content" style={{ marginTop: "0.25rem", fontSize: "0.85rem" }}>
                        <Markdown>{km.explanation}</Markdown>
                      </div>
                    )}
                  </div>
                ))}
              </div>
            )}
          </>
        )}

        {!analysis && !error && <div className="loading">Loading analysis...</div>}
      </div>
    </>
  );
}
