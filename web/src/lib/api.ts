const API_BASE = import.meta.env.VITE_API_URL || "http://localhost:8080";

async function request<T>(path: string, options?: RequestInit): Promise<T> {
  const res = await fetch(`${API_BASE}${path}`, {
    headers: { "Content-Type": "application/json" },
    ...options,
  });
  if (!res.ok) {
    const body = await res.json().catch(() => ({ error: res.statusText }));
    throw new Error(body.error || res.statusText);
  }
  return res.json();
}

// --- Types ---

export interface MoveResponse {
  player_move_san: string;
  opponent_move_uci: string;
  opponent_move_san: string;
  public_commentary: string;
  private_commentary: string;
  eval: number;
  fen: string;
  game_over: boolean;
  result?: string;
}

export interface GameMoveRecord {
  seq: number;
  move_num: number;
  side: string;
  uci: string;
  san: string;
  fen: string;
  eval: number;
  public_commentary?: string;
}

export interface GameChatMessage {
  seq: number;
  role: string;
  content: string;
}

export interface GameSummary {
  id: string;
  player_id: string;
  player_color: string;
  status: string;
  result?: string;
  title?: string;
  focus_area?: string;
  moves?: GameMoveRecord[];
  chat_messages?: GameChatMessage[];
  analysis_available?: boolean;
  created_at: string;
}

export interface GameState {
  game_id: string;
  player_id: string;
  player_color: string;
  session_id: string;
  focus_area: string;
  moves: string[];
  status: string;
  result?: string;
  menu_text?: string;
  thinking_step?: string;
}

export interface PlayerStats {
  win_rate: number;
  draw_rate: number;
  avg_accuracy: number;
  avg_centipawn_loss: number;
  blunder_rate: number;
  missed_tactics_rate: number;
  opening_accuracy: number;
  middlegame_accuracy: number;
  endgame_accuracy: number;
}

export interface PlayerProfile {
  id: string;
  display_name?: string;
  estimated_rating: number;
  games_played: number;
  stats: PlayerStats;
  instructions?: string;
}

export interface GameAnalysis {
  id: string;
  game_id: string;
  accuracy: number;
  centipawn_loss: number;
  estimated_rating: number;
  summary: string;
  key_moments: KeyMoment[];
}

export interface KeyMoment {
  move_num: number;
  side: string;
  fen: string;
  played: string;
  best: string;
  eval_before: number;
  eval_after: number;
  category: string;
  explanation?: string;
}

// --- API calls ---

export interface MenuOption {
  label: string;
  description: string;
}

export interface MenuResponse {
  session_id: string;
  menu_text: string;
  menu_options?: MenuOption[];
  player_color: string;
}

export async function generateMenu(playerColor: string, playerID = "default") {
  return request<MenuResponse>("/api/coaching/menu", {
    method: "POST",
    body: JSON.stringify({ player_id: playerID, player_color: playerColor }),
  });
}

export async function createGame(sessionID: string, focusArea: string, playerColor: string, playerID = "default") {
  return request<{ game_id: string; player_color: string }>("/api/games", {
    method: "POST",
    body: JSON.stringify({ player_id: playerID, player_color: playerColor, session_id: sessionID, focus_area: focusArea }),
  });
}

export async function submitMove(gameID: string, moveUCI: string) {
  return request<MoveResponse>(`/api/games/${gameID}/moves`, {
    method: "POST",
    body: JSON.stringify({ move_uci: moveUCI }),
  });
}

export async function sendChat(gameID: string, message: string) {
  return request<{ reply: string }>(`/api/games/${gameID}/chat`, {
    method: "POST",
    body: JSON.stringify({ message }),
  });
}

export async function getGame(gameID: string) {
  return request<GameSummary>(`/api/games/${gameID}`);
}

export async function listGames(playerID = "default") {
  return request<GameSummary[]>(`/api/games?player_id=${playerID}`);
}

export async function getProfile(playerID = "default") {
  return request<PlayerProfile>(`/api/profile?player_id=${playerID}`);
}

export async function updateInstructions(instructions: string, playerID = "default") {
  return request<{ status: string }>("/api/profile/instructions", {
    method: "PUT",
    body: JSON.stringify({ player_id: playerID, instructions }),
  });
}

export async function updateDisplayName(displayName: string, playerID = "default") {
  return request<{ status: string }>("/api/profile/display-name", {
    method: "PUT",
    body: JSON.stringify({ player_id: playerID, display_name: displayName }),
  });
}

export async function resignGame(gameID: string) {
  return request<{ result: string }>(`/api/games/${gameID}/resign`, {
    method: "POST",
  });
}

export async function getAnalysis(gameID: string) {
  return request<GameAnalysis>(`/api/games/${gameID}/analysis`);
}

export async function coachChat(message: string, playerID = "default") {
  return request<{ reply: string }>("/api/coach/chat", {
    method: "POST",
    body: JSON.stringify({ player_id: playerID, message }),
  });
}

// --- WebSocket ---

export function connectGameStream(
  gameID: string,
  onMessage: (msg: { type: string; data: unknown }) => void,
): WebSocket {
  const wsBase = API_BASE.replace(/^http/, "ws");
  const ws = new WebSocket(`${wsBase}/api/games/${gameID}/stream`);
  ws.onmessage = (e) => {
    try {
      onMessage(JSON.parse(e.data));
    } catch {
      // ignore parse errors
    }
  };
  ws.onerror = () => {
    // Suppress — cleanup-triggered errors are expected.
  };
  return ws;
}
