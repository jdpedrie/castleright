import { useState, useRef, useEffect } from "react";
import Markdown from "react-markdown";

export type TimelineEntry =
  | { type: "move"; moveNum: number; side: "white" | "black"; san: string; fen?: string }
  | { type: "commentary"; text: string; fen?: string }
  | { type: "chat"; role: "player" | "coach"; content: string; fen?: string };

interface Props {
  entries: TimelineEntry[];
  onSendChat: (message: string) => void;
  chatDisabled?: boolean;
  thinking?: boolean;
  thinkingStep?: string;
  onEntryClick?: (fen: string) => void;
  activeHistoryFen?: string | null;
}

type Filter = "moves" | "commentary" | "chat";

const STEP_LABELS: Record<string, string> = {
  analyzing: "Considering your move",
  selecting: "Planning my move",
  commenting: "Writing commentary",
};

export default function GameTimeline({ entries, onSendChat, chatDisabled, thinking, thinkingStep, onEntryClick, activeHistoryFen }: Props) {
  const [filters, setFilters] = useState<Set<Filter>>(
    new Set(["moves", "commentary", "chat"]),
  );
  const [input, setInput] = useState("");
  const bottomRef = useRef<HTMLDivElement>(null);

  useEffect(() => {
    bottomRef.current?.scrollIntoView({ behavior: "smooth" });
  }, [entries]);

  const toggleFilter = (f: Filter) => {
    setFilters((prev) => {
      const next = new Set(prev);
      if (next.has(f)) {
        if (next.size > 1) next.delete(f);
      } else {
        next.add(f);
      }
      return next;
    });
  };

  const handleSubmit = (e: React.FormEvent) => {
    e.preventDefault();
    if (!input.trim() || chatDisabled) return;
    onSendChat(input.trim());
    setInput("");
  };

  // Find the index of the last commentary entry for collapse logic.
  let lastCommentaryIdx = -1;
  for (let i = entries.length - 1; i >= 0; i--) {
    if (entries[i].type === "commentary") {
      lastCommentaryIdx = i;
      break;
    }
  }

  const filtered = entries
    .map((e, i) => ({ entry: e, idx: i }))
    .filter(({ entry }) => {
      if (entry.type === "move") return filters.has("moves");
      if (entry.type === "commentary") return filters.has("commentary");
      if (entry.type === "chat") return filters.has("chat");
      return true;
    });

  return (
    <div className="card timeline-card">
      <div className="timeline-header">
        <h3>Game Log</h3>
        <div className="timeline-filters">
          {(["moves", "commentary", "chat"] as Filter[]).map((f) => (
            <button
              key={f}
              className={`filter-toggle ${filters.has(f) ? "active" : ""}`}
              onClick={() => toggleFilter(f)}
            >
              {f}
            </button>
          ))}
        </div>
      </div>

      <div className="timeline-entries">
        {filtered.length === 0 && (
          <div className="timeline-empty">Make your first move to begin.</div>
        )}
        {filtered.map(({ entry, idx }) => {
          const isClickable = !!entry.fen && !!onEntryClick;
          const isActive = !!entry.fen && entry.fen === activeHistoryFen;
          const wrapClass = [
            isClickable ? "timeline-entry-clickable" : "",
            isActive ? "timeline-entry-active" : "",
          ].filter(Boolean).join(" ") || undefined;
          const handleClick = isClickable ? () => onEntryClick!(entry.fen!) : undefined;

          if (entry.type === "move") {
            return (
              <div key={idx} className={wrapClass ? `tl-move ${wrapClass}` : "tl-move"} onClick={handleClick}>
                <span className="tl-move-num">
                  {entry.side === "white" ? `${entry.moveNum}.` : `${entry.moveNum}...`}
                </span>
                <span className={`tl-move-side ${entry.side}`}>{entry.san}</span>
              </div>
            );
          }
          if (entry.type === "commentary") {
            const isLatest = idx === lastCommentaryIdx;
            return (
              <div key={idx} className={wrapClass} onClick={handleClick}>
                <CommentaryEntry text={entry.text} defaultOpen={isLatest} />
              </div>
            );
          }
          if (entry.type === "chat") {
            return (
              <div key={idx} className={wrapClass ? `tl-chat ${entry.role} ${wrapClass}` : `tl-chat ${entry.role}`} onClick={handleClick}>
                <span className="tl-chat-label">
                  {entry.role === "player" ? "You" : "Coach"}
                </span>
                <div className="md-content"><Markdown>{entry.content}</Markdown></div>
              </div>
            );
          }
          return null;
        })}
        {thinking && (
          <div className="tl-thinking">
            <span className="tl-thinking-dot" />
            <span className="tl-thinking-dot" />
            <span className="tl-thinking-dot" />
            {thinkingStep && (
              <span className="tl-thinking-label">
                {STEP_LABELS[thinkingStep] || thinkingStep}
              </span>
            )}
          </div>
        )}
        <div ref={bottomRef} />
      </div>

      <form className="chat-input" onSubmit={handleSubmit}>
        <input
          value={input}
          onChange={(e) => setInput(e.target.value)}
          placeholder="Ask your coach..."
          disabled={chatDisabled}
        />
        <button
          className="btn btn-primary"
          type="submit"
          disabled={chatDisabled || !input.trim()}
        >
          Send
        </button>
      </form>
    </div>
  );
}

function CommentaryEntry({ text, defaultOpen }: { text: string; defaultOpen: boolean }) {
  const [open, setOpen] = useState(defaultOpen);

  // Auto-expand when this becomes the latest commentary.
  useEffect(() => {
    if (defaultOpen) setOpen(true);
  }, [defaultOpen]);

  return (
    <div className={`tl-commentary ${open ? "open" : "collapsed"}`}>
      <button className="tl-commentary-toggle" onClick={() => setOpen(!open)}>
        <span className="tl-commentary-icon">{open ? "▾" : "▸"}</span>
        <span className="tl-commentary-label">Coach commentary</span>
      </button>
      {open && <div className="tl-commentary-text"><div className="md-content"><Markdown>{text}</Markdown></div></div>}
    </div>
  );
}
