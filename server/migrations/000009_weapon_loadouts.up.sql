CREATE TABLE weapon_loadouts (
    player_id UUID NOT NULL REFERENCES players(id) ON DELETE CASCADE,
    preset_id INTEGER NOT NULL CHECK (preset_id BETWEEN 1 AND 5),
    name TEXT NOT NULL CHECK (octet_length(name) <= 40),
    loadout JSONB NOT NULL CHECK (jsonb_typeof(loadout) = 'object'),
    PRIMARY KEY (player_id, preset_id)
);
