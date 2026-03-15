import { useState, useRef, useEffect } from "react";
import Markdown from "react-markdown";

interface Message {
  role: "player" | "coach";
  content: string;
}

interface Props {
  messages: Message[];
  onSend: (message: string) => void;
  disabled?: boolean;
  placeholder?: string;
}

export default function ChatPanel({
  messages,
  onSend,
  disabled,
  placeholder = "Ask your coach...",
}: Props) {
  const [input, setInput] = useState("");
  const bottomRef = useRef<HTMLDivElement>(null);

  useEffect(() => {
    bottomRef.current?.scrollIntoView({ behavior: "smooth" });
  }, [messages]);

  const handleSubmit = (e: React.FormEvent) => {
    e.preventDefault();
    if (!input.trim() || disabled) return;
    onSend(input.trim());
    setInput("");
  };

  return (
    <div className="card">
      <div className="chat-messages">
        {messages.map((msg, i) => (
          <div key={i} className={`chat-msg ${msg.role}`}>
            <div className="md-content"><Markdown>{msg.content}</Markdown></div>
          </div>
        ))}
        <div ref={bottomRef} />
      </div>
      <form className="chat-input" onSubmit={handleSubmit}>
        <input
          value={input}
          onChange={(e) => setInput(e.target.value)}
          placeholder={placeholder}
          disabled={disabled}
        />
        <button className="btn btn-primary" type="submit" disabled={disabled || !input.trim()}>
          Send
        </button>
      </form>
    </div>
  );
}
