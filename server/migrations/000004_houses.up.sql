CREATE TABLE houses (
    player_id UUID PRIMARY KEY REFERENCES players(id) ON DELETE CASCADE,
    layout_id TEXT NOT NULL CHECK (char_length(layout_id) BETWEEN 1 AND 64),
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
