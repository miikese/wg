CREATE TABLE friendships (
    requester UUID NOT NULL REFERENCES players(id) ON DELETE CASCADE,
    recipient UUID NOT NULL REFERENCES players(id) ON DELETE CASCADE,
    accepted BOOLEAN NOT NULL DEFAULT false,
    PRIMARY KEY (requester, recipient),
    CHECK (requester <> recipient)
);
CREATE UNIQUE INDEX friendships_pair ON friendships (LEAST(requester,recipient), GREATEST(requester,recipient));
CREATE INDEX friendships_recipient ON friendships (recipient);
CREATE TABLE social_preferences (
    player_id UUID NOT NULL REFERENCES players(id) ON DELETE CASCADE,
    target_id UUID NOT NULL REFERENCES players(id) ON DELETE CASCADE,
    blocked BOOLEAN NOT NULL DEFAULT false,
    muted BOOLEAN NOT NULL DEFAULT false,
    PRIMARY KEY (player_id,target_id),
    CHECK (player_id <> target_id)
);
CREATE TABLE player_reports (
    id BIGSERIAL PRIMARY KEY,
    reporter UUID NOT NULL REFERENCES players(id) ON DELETE CASCADE,
    target_id UUID NOT NULL REFERENCES players(id) ON DELETE CASCADE,
    reason TEXT NOT NULL CHECK (char_length(reason) BETWEEN 1 AND 1000),
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    CHECK (reporter <> target_id)
);
CREATE TABLE parties (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    leader UUID NOT NULL REFERENCES players(id) ON DELETE CASCADE
);
CREATE TABLE party_members (
    player_id UUID PRIMARY KEY REFERENCES players(id) ON DELETE CASCADE,
    party_id UUID NOT NULL REFERENCES parties(id) ON DELETE CASCADE,
    joined_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX party_members_party ON party_members(party_id);
CREATE TABLE party_invites (
    party_id UUID NOT NULL REFERENCES parties(id) ON DELETE CASCADE,
    target_id UUID NOT NULL REFERENCES players(id) ON DELETE CASCADE,
    inviter UUID NOT NULL REFERENCES players(id) ON DELETE CASCADE,
    expires_at TIMESTAMPTZ NOT NULL,
    PRIMARY KEY(party_id,target_id)
);
CREATE INDEX party_invites_target ON party_invites(target_id);
CREATE TABLE families (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    name TEXT NOT NULL CHECK (char_length(name) BETWEEN 3 AND 32),
    boss UUID NOT NULL UNIQUE REFERENCES players(id) ON DELETE CASCADE,
    vault_coins BIGINT NOT NULL DEFAULT 0 CHECK (vault_coins BETWEEN 0 AND 9000000000000000),
    base_key TEXT NOT NULL
);
CREATE UNIQUE INDEX families_name ON families(lower(name));
CREATE TABLE family_members (
    player_id UUID PRIMARY KEY REFERENCES players(id) ON DELETE CASCADE,
    family_id UUID NOT NULL REFERENCES families(id) ON DELETE CASCADE,
    rank TEXT NOT NULL CHECK (rank IN ('boss','captain','member')),
    joined_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE UNIQUE INDEX family_single_boss ON family_members(family_id) WHERE rank='boss';
CREATE INDEX family_members_family ON family_members(family_id);
CREATE TABLE family_invites (
    family_id UUID NOT NULL REFERENCES families(id) ON DELETE CASCADE,
    target_id UUID NOT NULL REFERENCES players(id) ON DELETE CASCADE,
    inviter UUID NOT NULL REFERENCES players(id) ON DELETE CASCADE,
    expires_at TIMESTAMPTZ NOT NULL,
    PRIMARY KEY(family_id,target_id)
);
CREATE INDEX family_invites_target ON family_invites(target_id);
CREATE TABLE family_vault_ledger (
    id BIGSERIAL PRIMARY KEY,
    family_id UUID NOT NULL REFERENCES families(id) ON DELETE CASCADE,
    player_id UUID NOT NULL REFERENCES players(id) ON DELETE CASCADE,
    amount BIGINT NOT NULL CHECK (amount <> 0),
    request_id UUID NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE UNIQUE INDEX family_vault_request ON family_vault_ledger(player_id,request_id);
