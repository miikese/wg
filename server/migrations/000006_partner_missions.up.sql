CREATE TABLE mission_teams (
 id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
 definition JSONB NOT NULL CHECK (jsonb_typeof(definition) = 'object'),
 teamwork_bonus BOOLEAN NOT NULL DEFAULT false,
 settled BOOLEAN NOT NULL DEFAULT false
);
ALTER TABLE mission_runs ADD COLUMN team_id UUID REFERENCES mission_teams(id) ON DELETE CASCADE;
CREATE INDEX mission_runs_team ON mission_runs(team_id) WHERE team_id IS NOT NULL;
