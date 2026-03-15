CREATE TABLE games (
    id TEXT PRIMARY KEY,
    player_id TEXT NOT NULL DEFAULT 'default',
    player_color TEXT NOT NULL DEFAULT 'white',
    status TEXT NOT NULL DEFAULT 'pending',
    result TEXT,
    focus_area TEXT,
    title TEXT,
    session_id TEXT,
    pgn TEXT,
    created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    finished_at DATETIME
);

CREATE TABLE moves (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    game_id TEXT NOT NULL REFERENCES games(id),
    seq INTEGER NOT NULL,
    move_num INTEGER NOT NULL,
    side TEXT NOT NULL,
    uci TEXT NOT NULL,
    san TEXT NOT NULL,
    fen TEXT NOT NULL,
    eval REAL,
    best_move TEXT,
    reasoning TEXT,
    public_commentary TEXT,
    private_commentary TEXT,
    created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE INDEX idx_moves_game_id ON moves(game_id);

CREATE TABLE player_profiles (
    id TEXT PRIMARY KEY DEFAULT 'default',
    display_name TEXT,
    estimated_rating INTEGER DEFAULT 1000,
    games_played INTEGER DEFAULT 0,
    stats_json TEXT DEFAULT '{}',
    patterns_json TEXT DEFAULT '[]',
    priorities_json TEXT DEFAULT '[]',
    rating_history_json TEXT DEFAULT '[]',
    instructions TEXT DEFAULT '',
    created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE TABLE game_analyses (
    id TEXT PRIMARY KEY,
    game_id TEXT NOT NULL REFERENCES games(id),
    accuracy REAL,
    centipawn_loss REAL,
    estimated_rating INTEGER,
    analysis_json TEXT NOT NULL,
    created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE INDEX idx_game_analyses_game_id ON game_analyses(game_id);

CREATE TABLE chat_messages (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    game_id TEXT NOT NULL REFERENCES games(id),
    seq INTEGER NOT NULL,
    role TEXT NOT NULL,
    content TEXT NOT NULL,
    created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE INDEX idx_chat_messages_game_id ON chat_messages(game_id);
