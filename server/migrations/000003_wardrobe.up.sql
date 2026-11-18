ALTER TABLE players ADD COLUMN appearance_version BIGINT NOT NULL DEFAULT 1 CHECK (appearance_version >= 1);
CREATE TABLE items (
    id TEXT PRIMARY KEY,
    name TEXT NOT NULL,
    slot TEXT NOT NULL CHECK (slot IN ('head','top','bottom','shoes','accessory','full_skin')),
    rarity TEXT NOT NULL CHECK (rarity IN ('common','uncommon','rare','epic','legendary')),
    asset_key TEXT NOT NULL,
    unlock_source TEXT NOT NULL CHECK (unlock_source IN ('mission','shop','event')),
    starter BOOLEAN NOT NULL DEFAULT false,
    UNIQUE (id, slot)
);
CREATE TABLE inventory (
    player_id UUID NOT NULL REFERENCES players(id) ON DELETE CASCADE,
    item_id TEXT NOT NULL REFERENCES items(id),
    acquired_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (player_id, item_id)
);
CREATE TABLE equipped_outfit (
    player_id UUID NOT NULL,
    slot TEXT NOT NULL,
    item_id TEXT NOT NULL,
    PRIMARY KEY (player_id, slot),
    FOREIGN KEY (player_id, item_id) REFERENCES inventory(player_id, item_id) ON DELETE CASCADE,
    FOREIGN KEY (item_id, slot) REFERENCES items(id, slot)
);
CREATE TABLE outfit_presets (
    player_id UUID NOT NULL REFERENCES players(id) ON DELETE CASCADE,
    preset_id SMALLINT NOT NULL CHECK (preset_id BETWEEN 1 AND 5),
    name TEXT NOT NULL CHECK (char_length(name) BETWEEN 1 AND 32),
    outfit JSONB NOT NULL CHECK (jsonb_typeof(outfit) = 'object'),
    PRIMARY KEY (player_id, preset_id)
);
