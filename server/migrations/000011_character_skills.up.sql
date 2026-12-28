-- Character skill progression. One row per character holds the purchased
-- skill ranks as a JSONB map (skill id -> rank). Level and XP stay on
-- characters (source of truth for the curve); this table only stores the
-- ranks each character owns plus their natural per-character row identity.
CREATE TABLE character_skills (
    character_id UUID PRIMARY KEY REFERENCES characters(id) ON DELETE CASCADE,
    ranks JSONB NOT NULL DEFAULT '{}'::jsonb,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
