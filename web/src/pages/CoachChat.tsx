import { useState } from "react";
import Nav from "../components/Nav";
import ChatPanel from "../components/ChatPanel";
import { coachChat } from "../lib/api";

interface ChatMsg {
  role: "player" | "coach";
  content: string;
}

export default function CoachChat() {
  const [messages, setMessages] = useState<ChatMsg[]>([
    {
      role: "coach",
      content:
        "Hi! I'm your chess coach. Ask me anything about chess \u2014 openings, tactics, endgames, your recent games, or how to improve. What's on your mind?",
    },
  ]);
  const [loading, setLoading] = useState(false);

  const handleSend = async (message: string) => {
    setMessages((prev) => [...prev, { role: "player", content: message }]);
    setLoading(true);
    try {
      const { reply } = await coachChat(message);
      setMessages((prev) => [...prev, { role: "coach", content: reply }]);
    } catch (err) {
      console.error(err);
      setMessages((prev) => [
        ...prev,
        { role: "coach", content: "Sorry, I couldn't respond right now." },
      ]);
    } finally {
      setLoading(false);
    }
  };

  return (
    <>
      <Nav />
      <div className="page" style={{ maxWidth: 700 }}>
        <h1>Coach Chat</h1>
        <p style={{ color: "var(--text-muted)", marginBottom: "1rem" }}>
          Talk to your coach about chess concepts, review past games, or get training advice.
        </p>
        <ChatPanel
          messages={messages}
          onSend={handleSend}
          disabled={loading}
          placeholder="Ask about chess..."
        />
      </div>
    </>
  );
}
