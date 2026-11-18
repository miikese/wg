package social

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/redis/go-redis/v9"
)

// Domain errors have stable transport codes and never expose SQL details.
var (
	ErrInvalid  = errors.New("invalid social input")
	ErrDenied   = errors.New("social action denied")
	ErrNotFound = errors.New("social target or invitation not found")
	ErrConflict = errors.New("already a member or name in use")
	ErrFull     = errors.New("group capacity reached")
	ErrFunds    = errors.New("insufficient coins or balance limit")
	ErrRate     = errors.New("social rate limited")
	ErrFiltered = errors.New("chat rejected by moderation filter")
)

// Service uses PostgreSQL for relationships and Redis for presence/chat.
type Service struct {
	db     *pgxpool.Pool
	redis  *redis.Client
	policy Policy
	filter Filter
}

// NewService requires a policy returned by LoadPolicy; filter nil uses its vocabulary.
func NewService(db *pgxpool.Pool, client *redis.Client, policy Policy, filter Filter) *Service {
	if filter == nil {
		filter = WordFilter(policy.BlockedWords)
	}
	return &Service{db: db, redis: client, policy: policy, filter: filter}
}

// Member exposes a public character and social ID, never credentials.
type Member struct {
	PlayerID    string `json:"player_id"`
	CharacterID string `json:"character_id"`
	Name        string `json:"name"`
	Rank        string `json:"rank,omitempty"`
	Online      bool   `json:"online"`
}

// Relation is an accepted friend or directed pending request.
type Relation struct {
	Member
	Status string `json:"status"`
}

// Preference is private to its owner.
type Preference struct {
	TargetID string `json:"target_id"`
	Blocked  bool   `json:"blocked"`
	Muted    bool   `json:"muted"`
}

// Invite is visible only to its recipient.
type Invite struct {
	GroupID   string    `json:"group_id"`
	Inviter   string    `json:"inviter"`
	ExpiresAt time.Time `json:"expires_at"`
}

// Group is the requesting player's party or family.
type Group struct {
	ID         string   `json:"id"`
	Name       string   `json:"name,omitempty"`
	Leader     string   `json:"leader_id"`
	Members    []Member `json:"members"`
	VaultCoins int64    `json:"vault_coins"`
	BaseKey    string   `json:"base_key,omitempty"`
}

// Standing ranks families by the server-owned sum of current members' XP.
type Standing struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	XP      int64  `json:"xp"`
	Members int    `json:"members"`
}

// State is an owner-only social snapshot after a command.
type State struct {
	PresenceAvailable bool         `json:"presence_available"`
	SelfID            string       `json:"self_id"`
	Friends           []Relation   `json:"friends"`
	Preferences       []Preference `json:"preferences"`
	Party             *Group       `json:"party,omitempty"`
	Family            *Group       `json:"family,omitempty"`
	PartyInvites      []Invite     `json:"party_invites"`
	FamilyInvites     []Invite     `json:"family_invites"`
	Leaderboard       []Standing   `json:"leaderboard,omitempty"`
}

// Execute commits a social intent. Chat has a separate audience-aware entry point.
func (s *Service) Execute(ctx context.Context, actor string, c Command) (State, error) {
	actor, c = strings.ToLower(actor), c.normalized()
	var state State
	if !validID(actor) || c.Validate() != nil || c.Action == "chat" {
		return state, ErrInvalid
	}
	if c.TargetID == actor {
		return state, ErrInvalid
	}
	tx, err := s.db.Begin(ctx)
	if err != nil {
		return state, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	// One short graph transaction avoids cross-group invitation/block deadlocks.
	if _, err = tx.Exec(ctx, `SELECT pg_advisory_xact_lock(8008)`); err != nil {
		return state, err
	}
	var exists bool
	if err = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM characters WHERE player_id=$1)`, actor).Scan(&exists); err != nil {
		return state, err
	}
	if !exists {
		return state, ErrNotFound
	}
	if c.TargetID != "" {
		if err = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM characters WHERE player_id=$1)`, c.TargetID).Scan(&exists); err != nil {
			return state, err
		}
		if !exists {
			return state, ErrNotFound
		}
	}
	switch c.Action {
	case "list", "family_leaderboard":
	case "friend_request", "friend_accept", "friend_remove", "block", "unblock", "mute", "unmute", "report":
		err = s.relationship(ctx, tx, actor, c)
	default:
		err = s.groupCommand(ctx, tx, actor, c)
	}
	if err != nil {
		return state, domainError(err)
	}
	state, err = s.snapshot(ctx, tx, actor, c.Action == "family_leaderboard")
	if err != nil {
		return state, err
	}
	if err = tx.Commit(ctx); err != nil {
		return State{}, err
	}
	// Online flags are advisory; a Redis failure must not turn a committed vault intent into a retry.
	s.populatePresence(ctx, &state)
	return state, nil
}

func domainError(err error) error {
	var dbErr *pgconn.PgError
	if errors.As(err, &dbErr) && dbErr.Code == "23505" {
		return ErrConflict
	}
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrNotFound
	}
	return err
}

func blocked(ctx context.Context, tx pgx.Tx, a, b string) (bool, error) {
	var yes bool
	err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM social_preferences WHERE blocked AND ((player_id=$1 AND target_id=$2) OR (player_id=$2 AND target_id=$1)))`, a, b).Scan(&yes)
	return yes, err
}
func (s *Service) relationship(ctx context.Context, tx pgx.Tx, a string, c Command) error {
	b := c.TargetID
	if c.Action == "friend_request" || c.Action == "friend_accept" {
		yes, err := blocked(ctx, tx, a, b)
		if err != nil {
			return err
		}
		if yes {
			return ErrDenied
		}
	}
	switch c.Action {
	case "friend_request":
		var exists bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM friendships WHERE (requester=$1 AND recipient=$2) OR (requester=$2 AND recipient=$1))`, a, b).Scan(&exists); err != nil {
			return err
		}
		if exists {
			return ErrConflict
		}
		_, err := tx.Exec(ctx, `INSERT INTO friendships(requester,recipient) VALUES($1,$2)`, a, b)
		return err
	case "friend_accept":
		r, err := tx.Exec(ctx, `UPDATE friendships SET accepted=true WHERE requester=$2 AND recipient=$1 AND NOT accepted`, a, b)
		if err == nil && r.RowsAffected() != 1 {
			return ErrNotFound
		}
		return err
	case "friend_remove":
		_, err := tx.Exec(ctx, `DELETE FROM friendships WHERE (requester=$1 AND recipient=$2) OR (requester=$2 AND recipient=$1)`, a, b)
		return err
	case "block", "unblock", "mute", "unmute":
		column := "blocked"
		value := c.Action == "block" || c.Action == "mute"
		if c.Action == "mute" || c.Action == "unmute" {
			column = "muted"
		}
		// Column is chosen exclusively from server constants.
		_, err := tx.Exec(ctx, fmt.Sprintf(`INSERT INTO social_preferences(player_id,target_id,%s) VALUES($1,$2,$3) ON CONFLICT(player_id,target_id) DO UPDATE SET %s=$3`, column, column), a, b, value)
		if err != nil || c.Action != "block" {
			return err
		}
		if _, err = tx.Exec(ctx, `DELETE FROM friendships WHERE (requester=$1 AND recipient=$2) OR (requester=$2 AND recipient=$1)`, a, b); err != nil {
			return err
		}
		if _, err = tx.Exec(ctx, `DELETE FROM party_invites WHERE (inviter=$1 AND target_id=$2) OR (inviter=$2 AND target_id=$1)`, a, b); err != nil {
			return err
		}
		_, err = tx.Exec(ctx, `DELETE FROM family_invites WHERE (inviter=$1 AND target_id=$2) OR (inviter=$2 AND target_id=$1)`, a, b)
		return err
	case "report":
		_, err := tx.Exec(ctx, `INSERT INTO player_reports(reporter,target_id,reason) VALUES($1,$2,$3)`, a, b, c.Reason)
		return err
	}
	return ErrInvalid
}

func (s *Service) snapshot(ctx context.Context, tx pgx.Tx, a string, leaderboard bool) (State, error) {
	st := State{SelfID: a, Friends: []Relation{}, Preferences: []Preference{}, PartyInvites: []Invite{}, FamilyInvites: []Invite{}}
	rows, err := tx.Query(ctx, `SELECT c.player_id::text,c.id::text,c.name,CASE WHEN f.accepted THEN 'accepted' WHEN f.requester=$1 THEN 'outgoing' ELSE 'incoming' END FROM friendships f JOIN characters c ON c.player_id=CASE WHEN f.requester=$1 THEN f.recipient ELSE f.requester END WHERE f.requester=$1 OR f.recipient=$1 ORDER BY c.name,c.player_id`, a)
	if err != nil {
		return st, err
	}
	for rows.Next() {
		var f Relation
		if err = rows.Scan(&f.PlayerID, &f.CharacterID, &f.Name, &f.Status); err != nil {
			rows.Close()
			return st, err
		}
		st.Friends = append(st.Friends, f)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return st, err
	}
	rows, err = tx.Query(ctx, `SELECT target_id::text,blocked,muted FROM social_preferences WHERE player_id=$1 AND (blocked OR muted) ORDER BY target_id`, a)
	if err != nil {
		return st, err
	}
	for rows.Next() {
		var p Preference
		if err = rows.Scan(&p.TargetID, &p.Blocked, &p.Muted); err != nil {
			rows.Close()
			return st, err
		}
		st.Preferences = append(st.Preferences, p)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return st, err
	}
	st.Party, err = s.readGroup(ctx, tx, a, false)
	if err != nil {
		return st, err
	}
	st.Family, err = s.readGroup(ctx, tx, a, true)
	if err != nil {
		return st, err
	}
	for _, family := range []bool{false, true} {
		table, id := "party_invites", "party_id"
		if family {
			table, id = "family_invites", "family_id"
		}
		rows, err = tx.Query(ctx, fmt.Sprintf(`SELECT %s::text,inviter::text,expires_at FROM %s WHERE target_id=$1 AND expires_at>now() ORDER BY expires_at`, id, table), a)
		if err != nil {
			return st, err
		}
		for rows.Next() {
			var inv Invite
			if err = rows.Scan(&inv.GroupID, &inv.Inviter, &inv.ExpiresAt); err != nil {
				rows.Close()
				return st, err
			}
			if family {
				st.FamilyInvites = append(st.FamilyInvites, inv)
			} else {
				st.PartyInvites = append(st.PartyInvites, inv)
			}
		}
		err = rows.Err()
		rows.Close()
		if err != nil {
			return st, err
		}
	}
	if leaderboard {
		st.Leaderboard = []Standing{}
		rows, err = tx.Query(ctx, `SELECT f.id::text,f.name,COALESCE(sum(c.xp),0)::bigint,count(c.id) FROM families f JOIN family_members m ON m.family_id=f.id JOIN characters c ON c.player_id=m.player_id GROUP BY f.id ORDER BY sum(c.xp) DESC,lower(f.name),f.id LIMIT 50`)
		if err != nil {
			return st, err
		}
		for rows.Next() {
			var row Standing
			if err = rows.Scan(&row.ID, &row.Name, &row.XP, &row.Members); err != nil {
				rows.Close()
				return st, err
			}
			st.Leaderboard = append(st.Leaderboard, row)
		}
		err = rows.Err()
		rows.Close()
	}
	return st, err
}

func (s *Service) readGroup(ctx context.Context, tx pgx.Tx, a string, family bool) (*Group, error) {
	var g Group
	var err error
	if family {
		err = tx.QueryRow(ctx, `SELECT f.id::text,f.boss::text,f.name,f.vault_coins,f.base_key FROM families f JOIN family_members m ON m.family_id=f.id WHERE m.player_id=$1`, a).Scan(&g.ID, &g.Leader, &g.Name, &g.VaultCoins, &g.BaseKey)
	} else {
		err = tx.QueryRow(ctx, `SELECT p.id::text,p.leader::text FROM parties p JOIN party_members m ON m.party_id=p.id WHERE m.player_id=$1`, a).Scan(&g.ID, &g.Leader)
	}
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	table, id, rank := "party_members", "party_id", "CASE WHEN c.player_id=$2::uuid THEN 'leader' ELSE 'member' END"
	if family {
		table, id, rank = "family_members", "family_id", "m.rank"
	}
	rows, err := tx.Query(ctx, fmt.Sprintf(`SELECT c.player_id::text,c.id::text,c.name,%s FROM %s m JOIN characters c ON c.player_id=m.player_id WHERE m.%s=$1 AND $2::uuid IS NOT NULL ORDER BY m.joined_at,c.player_id`, rank, table, id), g.ID, g.Leader)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	g.Members = []Member{}
	for rows.Next() {
		var m Member
		if err = rows.Scan(&m.PlayerID, &m.CharacterID, &m.Name, &m.Rank); err != nil {
			return nil, err
		}
		g.Members = append(g.Members, m)
	}
	return &g, rows.Err()
}
