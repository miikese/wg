package auth

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"net/mail"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/project-mission/project-mission/server/internal/skills"
)

// Player is the public account identity; credential hashes are never returned.
type Player struct {
	ID    string `json:"id"`
	Email string `json:"email"`
}

// Character exposes only server-owned progression and the chosen name.
type Character struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	Level int    `json:"level"`
	XP    int64  `json:"xp"`
	Coins int64  `json:"coins"`
}

// Service owns the persistent account operations.
type Service struct {
	db        *pgxpool.Pool
	passwords *Passwords
	tokens    *Tokens
	tree      *skills.Tree
	dummyHash string
}

// NewService composes account storage and password/token helpers. tree is the
// validated skill catalog shared with the missions settlement path.
func NewService(ctx context.Context, db *pgxpool.Pool, passwords *Passwords, tokens *Tokens, tree *skills.Tree) (*Service, error) {
	dummy, err := passwords.Hash(ctx, "dummy account password")
	if err != nil {
		return nil, err
	}
	return &Service{db: db, passwords: passwords, tokens: tokens, tree: tree, dummyHash: dummy}, nil
}

func normalizeEmail(email string) (string, error) {
	email = strings.ToLower(strings.TrimSpace(email))
	if len(email) < 3 || len(email) > 254 {
		return "", ErrInvalid
	}
	for _, c := range email {
		if c <= 32 || c >= 127 {
			return "", ErrInvalid
		}
	}
	parsed, err := mail.ParseAddress(email)
	if err != nil || parsed.Address != email || !strings.Contains(email, "@") {
		return "", ErrInvalid
	}
	return email, nil
}

func validName(name string) bool {
	if len(name) < 3 || len(name) > 24 {
		return false
	}
	for _, c := range name {
		if !((c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9') || c == '_' || c == '-') {
			return false
		}
	}
	return true
}

func databaseError(err error) error {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23505" {
		return ErrConflict
	}
	return err
}

// Register creates an account after validating and hashing its credentials.
func (s *Service) Register(ctx context.Context, email, password string) (Player, error) {
	normalized, err := normalizeEmail(email)
	if err != nil {
		return Player{}, err
	}
	hash, err := s.passwords.Hash(ctx, password)
	if err != nil {
		return Player{}, err
	}
	var player Player
	err = s.db.QueryRow(ctx, "INSERT INTO players(email,password_hash) VALUES ($1,$2) RETURNING id::text,email", normalized, hash).Scan(&player.ID, &player.Email)
	return player, databaseError(err)
}

// Login verifies credentials and creates an independent refresh-token family.
func (s *Service) Login(ctx context.Context, email, password string) (TokenPair, error) {
	normalized, err := normalizeEmail(email)
	if err != nil || len(password) < 12 || len(password) > 128 {
		return TokenPair{}, ErrInvalid
	}
	var player, hash string
	lookupErr := s.db.QueryRow(ctx, "SELECT id::text,password_hash FROM players WHERE email=$1", normalized).Scan(&player, &hash)
	if lookupErr != nil && !errors.Is(lookupErr, pgx.ErrNoRows) {
		return TokenPair{}, lookupErr
	}
	if errors.Is(lookupErr, pgx.ErrNoRows) {
		hash = s.dummyHash
	}
	ok, err := s.passwords.Verify(ctx, password, hash)
	if err != nil {
		return TokenPair{}, err
	}
	if !ok || lookupErr != nil {
		return TokenPair{}, ErrUnauthorized
	}
	family, err := randomID()
	if err != nil {
		return TokenPair{}, err
	}
	pair, claims, err := s.tokens.pair(player, family)
	if err != nil {
		return TokenPair{}, err
	}
	digest := sha256.Sum256([]byte(pair.RefreshToken))
	_, err = s.db.Exec(ctx, "INSERT INTO refresh_tokens(id,player_id,family_id,token_hash,expires_at) VALUES ($1,$2,$3,$4,$5)", claims.ID, player, family, digest[:], claims.ExpiresAt.Time)
	return pair, err
}

// Refresh atomically rotates a refresh token; replay revokes the complete family.
func (s *Service) Refresh(ctx context.Context, raw string) (TokenPair, error) {
	return s.session(ctx, raw, false)
}

// Logout revokes one session family; already revoked tokens are idempotent.
func (s *Service) Logout(ctx context.Context, raw string) error {
	_, err := s.session(ctx, raw, true)
	return err
}

func (s *Service) session(ctx context.Context, raw string, logout bool) (TokenPair, error) {
	claims, err := s.tokens.Parse(raw, "refresh")
	if err != nil {
		return TokenPair{}, err
	}
	tx, err := s.db.Begin(ctx)
	if err != nil {
		return TokenPair{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	// Lock the account before its tokens. Refresh/replay/logout serialize even when
	// they present different generations from the same family.
	var player string
	err = tx.QueryRow(ctx, "SELECT id::text FROM players WHERE id=$1 FOR UPDATE", claims.Subject).Scan(&player)
	if errors.Is(err, pgx.ErrNoRows) {
		return TokenPair{}, ErrUnauthorized
	}
	if err != nil {
		return TokenPair{}, err
	}
	digest := sha256.Sum256([]byte(raw))
	var revoked *time.Time
	var expires time.Time
	err = tx.QueryRow(ctx, "SELECT revoked_at,expires_at FROM refresh_tokens WHERE id=$1 AND player_id=$2 AND family_id=$3 AND token_hash=$4 FOR UPDATE", claims.ID, player, claims.Family, digest[:]).Scan(&revoked, &expires)
	if errors.Is(err, pgx.ErrNoRows) {
		return TokenPair{}, ErrUnauthorized
	}
	if err != nil {
		return TokenPair{}, err
	}
	if logout || revoked != nil {
		if _, err = tx.Exec(ctx, "UPDATE refresh_tokens SET revoked_at=COALESCE(revoked_at,now()) WHERE player_id=$1 AND family_id=$2", player, claims.Family); err != nil {
			return TokenPair{}, err
		}
		if err = tx.Commit(ctx); err != nil {
			return TokenPair{}, err
		}
		if !logout {
			return TokenPair{}, ErrUnauthorized
		}
		return TokenPair{}, nil
	}
	if !expires.After(time.Now()) {
		return TokenPair{}, ErrUnauthorized
	}
	pair, next, err := s.tokens.pair(player, claims.Family)
	if err != nil {
		return TokenPair{}, err
	}
	nextDigest := sha256.Sum256([]byte(pair.RefreshToken))
	if _, err = tx.Exec(ctx, "UPDATE refresh_tokens SET revoked_at=now() WHERE id=$1", claims.ID); err != nil {
		return TokenPair{}, err
	}
	if _, err = tx.Exec(ctx, "INSERT INTO refresh_tokens(id,player_id,family_id,token_hash,expires_at) VALUES ($1,$2,$3,$4,$5)", next.ID, player, claims.Family, nextDigest[:], next.ExpiresAt.Time); err != nil {
		return TokenPair{}, err
	}
	if err = tx.Commit(ctx); err != nil {
		return TokenPair{}, err
	}
	return pair, nil
}

// CreateCharacter uses the authenticated player and database progression defaults.
func (s *Service) CreateCharacter(ctx context.Context, player, name string) (Character, error) {
	if !validName(name) {
		return Character{}, ErrInvalid
	}
	var character Character
	err := s.db.QueryRow(ctx, "INSERT INTO characters(player_id,name) VALUES ($1,$2) RETURNING id::text,name,level,xp,coins", player, name).Scan(&character.ID, &character.Name, &character.Level, &character.XP, &character.Coins)
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23503" {
		return Character{}, ErrUnauthorized
	}
	return character, databaseError(err)
}

// Characters lists only the authenticated player's character.
func (s *Service) Characters(ctx context.Context, player string) ([]Character, error) {
	characters := make([]Character, 0, 1)
	rows, err := s.db.Query(ctx, "SELECT id::text,name,level,xp,coins FROM characters WHERE player_id=$1", player)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var c Character
		if err := rows.Scan(&c.ID, &c.Name, &c.Level, &c.XP, &c.Coins); err != nil {
			return nil, err
		}
		characters = append(characters, c)
	}
	return characters, rows.Err()
}

// SkillTree returns the immutable skill catalog for the account layer.
func (s *Service) SkillTree() *skills.Tree { return s.tree }

// SkillView is the read-only progression a character exposes to clients.
type SkillView struct {
	Level  int            `json:"level"`
	XP     int64          `json:"xp"`
	Points int            `json:"points"`
	Ranks  map[string]int `json:"ranks"`
	NextXP int64          `json:"next_xp,omitempty"`
	Spent  int            `json:"spent"`
}

// CharacterSkills reads a character's XP, derives its level and points from
// the authoritative curve, and joins the persisted ranks. Zero value ranks
// mean a character who has never purchased a skill.
func (s *Service) CharacterSkills(ctx context.Context, player, character string) (SkillView, error) {
	var level int
	var xp int64
	var rawRanks []byte
	err := s.db.QueryRow(ctx, "SELECT level,xp,COALESCE(ranks,'{}'::jsonb) FROM characters c LEFT JOIN character_skills cs ON cs.character_id=c.id WHERE c.id=$1 AND c.player_id=$2", character, player).Scan(&level, &xp, &rawRanks)
	if errors.Is(err, pgx.ErrNoRows) {
		return SkillView{}, ErrNotFound
	}
	if err != nil {
		return SkillView{}, err
	}
	ranks := make(map[string]int, 9)
	if len(rawRanks) > 0 {
		if err := json.Unmarshal(rawRanks, &ranks); err != nil {
			return SkillView{}, err
		}
	}
	// Level and points derive from persisted XP; the stored level column is
	// reconciled here so stale settlement-delayed rows still read correctly.
	derived := skills.LevelFromXP(xp)
	if derived < level {
		derived = level
	}
	p := &skills.Progression{AccountID: player, XP: xp, Level: derived, Ranks: ranks, Spent: map[string]int{"total": countRanks(ranks)}}
	return SkillView{Level: derived, XP: xp, Points: p.PointsAvailable(), Ranks: ranks, NextXP: nextXP(xp), Spent: countRanks(ranks)}, nil
}

// RankUp atomically purchases one rank of skill id for the character,
// spending a skill point. The level gate is derived from persisted XP inside
// the same transaction under the character's row lock, so a client can never
// grant itself levels or points.
func (s *Service) RankUp(ctx context.Context, player, character, skillID string) (SkillView, error) {
	if skillID == "" {
		return SkillView{}, ErrInvalid
	}
	tx, err := s.db.Begin(ctx)
	if err != nil {
		return SkillView{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	var id string
	var level int
	var xp int64
	// Lock the character row so concurrent rank-ups and settlements serialize.
	err = tx.QueryRow(ctx, "SELECT id::text,level,xp FROM characters WHERE id=$1 AND player_id=$2 FOR UPDATE", character, player).Scan(&id, &level, &xp)
	if errors.Is(err, pgx.ErrNoRows) {
		return SkillView{}, ErrNotFound
	}
	if err != nil {
		return SkillView{}, err
	}
	ranks := readRanks(ctx, tx, character)
	// Derive the gate level from persisted XP, reconciled with any higher stored
	// level exactly like CharacterSkills so both paths agree on points/unlocks.
	derivedLevel := skills.LevelFromXP(xp)
	if derivedLevel < level {
		derivedLevel = level
	}
	p := &skills.Progression{AccountID: player, XP: xp, Level: derivedLevel, Ranks: ranks, Spent: map[string]int{"total": countRanks(ranks)}}
	if err := p.RankUp(skillID, s.tree); err != nil {
		return SkillView{}, fmt.Errorf("%w: %w", ErrInvalid, err)
	}
	raw, err := json.Marshal(p.Ranks)
	if err != nil {
		return SkillView{}, err
	}
	if _, err := tx.Exec(ctx, "INSERT INTO character_skills(character_id,ranks,updated_at) VALUES ($1,$2,now()) ON CONFLICT (character_id) DO UPDATE SET ranks=$2,updated_at=now()", character, raw); err != nil {
		return SkillView{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return SkillView{}, err
	}
	return SkillView{Level: p.Level, XP: p.XP, Points: p.PointsAvailable(), Ranks: p.Ranks, NextXP: nextXP(xp), Spent: countRanks(p.Ranks)}, nil
}

func countRanks(ranks map[string]int) int {
	n := 0
	for _, v := range ranks {
		n += v
	}
	return n
}

// nextXP returns the cumulative XP required to reach the level after the one
// derived from xp. Mirrors the unexported curve in the skills package.
func nextXP(xp int64) int64 {
	level := skills.LevelFromXP(xp)
	return int64(120) * int64(level) * int64(level+1) / 2
}

func readRanks(ctx context.Context, tx pgx.Tx, character string) map[string]int {
	ranks := map[string]int{}
	var raw []byte
	if err := tx.QueryRow(ctx, "SELECT COALESCE(ranks,'{}'::jsonb) FROM character_skills WHERE character_id=$1", character).Scan(&raw); err == nil && len(raw) > 0 {
		_ = json.Unmarshal(raw, &ranks)
	}
	return ranks
}

// ProgressionFor reconstructs the authoritative skill progression of a
// character for the world sim to apply (max health, aim spread effects).
func (s *Service) ProgressionFor(ctx context.Context, player, character string) (*skills.Progression, error) {
	var xp int64
	var rawRanks []byte
	err := s.db.QueryRow(ctx, "SELECT xp,COALESCE(ranks,'{}'::jsonb) FROM characters c LEFT JOIN character_skills cs ON cs.character_id=c.id WHERE c.id=$1 AND c.player_id=$2", character, player).Scan(&xp, &rawRanks)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	ranks := map[string]int{}
	if len(rawRanks) > 0 {
		if err := json.Unmarshal(rawRanks, &ranks); err != nil {
			return nil, err
		}
	}
	return &skills.Progression{AccountID: player, XP: xp, Level: skills.LevelFromXP(xp), Ranks: ranks, Spent: map[string]int{"total": countRanks(ranks)}}, nil
}
