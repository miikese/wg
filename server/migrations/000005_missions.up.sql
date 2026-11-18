CREATE TABLE mission_runs (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    mission_id TEXT NOT NULL,
    player_id UUID NOT NULL REFERENCES players(id) ON DELETE CASCADE,
    character_id UUID NOT NULL REFERENCES characters(id) ON DELETE CASCADE,
    definition JSONB NOT NULL CHECK (jsonb_typeof(definition) = 'object'),
    state TEXT NOT NULL DEFAULT 'lobby' CHECK (state IN ('lobby','briefing','running','success','fail')),
    failure TEXT NOT NULL DEFAULT '',
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    finished_at TIMESTAMPTZ,
    UNIQUE (id, player_id)
);
CREATE UNIQUE INDEX mission_runs_active_player ON mission_runs(player_id) WHERE state IN ('lobby','briefing','running');
CREATE TABLE mission_reward_receipts (
    run_id UUID PRIMARY KEY,
    player_id UUID NOT NULL,
    rewards JSONB NOT NULL CHECK (jsonb_typeof(rewards) = 'object'),
    granted_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    FOREIGN KEY (run_id, player_id) REFERENCES mission_runs(id, player_id) ON DELETE CASCADE
);
