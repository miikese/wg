ALTER TABLE mission_teams ADD COLUMN player_count INTEGER CHECK (player_count BETWEEN 8 AND 20);
ALTER TABLE mission_teams ADD COLUMN contributions JSONB CHECK (jsonb_typeof(contributions) = 'object');
