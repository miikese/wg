package missions

import (
	"context"
	"encoding/json"
	"errors"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/project-mission/project-mission/server/internal/skills"
)

// Mission errors describe authenticated admission and objective failures.
var (
	ErrUnavailable = errors.New("mission unavailable")
	ErrActive      = errors.New("mission already active")
	ErrNotFound    = errors.New("mission not found")
	ErrState       = errors.New("invalid mission state")
	ErrObjective   = errors.New("objective is locked or out of range")
	ErrSequence    = errors.New("invalid mission input sequence")
)

// Service persists runs and atomic reward receipts. It exposes no client grant hook.
type Service struct{ db *pgxpool.Pool }

// NewService binds durable mission storage to the shared database.
func NewService(db *pgxpool.Pool) *Service { return &Service{db: db} }

func (s *Service) level(ctx context.Context, player, character string) (int, error) {
	var level int
	err := s.db.QueryRow(ctx, "SELECT level FROM characters WHERE id=$1 AND player_id=$2", character, player).Scan(&level)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, ErrNotFound
	}
	return level, err
}

// ValidateDrops verifies that every content drop exists and is unlocked by missions.
func (s *Service) ValidateDrops(ctx context.Context, definitions []Definition) error {
	for _, d := range definitions {
		for _, item := range d.Rewards.ItemDrops {
			var valid bool
			if err := s.db.QueryRow(ctx, "SELECT EXISTS(SELECT 1 FROM items WHERE id=$1 AND unlock_source='mission')", item).Scan(&valid); err != nil {
				return err
			}
			if !valid {
				return errors.New("mission drop is missing or has a foreign unlock source")
			}
		}
	}
	return nil
}

func (s *Service) create(ctx context.Context, player, character string, d Definition) (string, error) {
	raw, err := json.Marshal(d)
	if err != nil {
		return "", err
	}
	var id string
	err = s.db.QueryRow(ctx, `INSERT INTO mission_runs(mission_id,player_id,character_id,definition)
 SELECT $1,$2,c.id,$4 FROM characters c WHERE c.id=$3 AND c.player_id=$2 AND c.level >= $5 RETURNING id::text`, d.ID, player, character, raw, d.MinLevel).Scan(&id)
	var pgerr *pgconn.PgError
	if errors.As(err, &pgerr) && pgerr.Code == "23505" {
		return "", ErrActive
	}
	if errors.Is(err, pgx.ErrNoRows) {
		return "", ErrUnavailable
	}
	return id, err
}

func (s *Service) transition(ctx context.Context, id, from, to string) error {
	tag, err := s.db.Exec(ctx, "UPDATE mission_runs SET state=$3 WHERE id=$1 AND state=$2", id, from, to)
	if err == nil && tag.RowsAffected() != 1 {
		return ErrState
	}
	return err
}

func (s *Service) fail(ctx context.Context, id, reason string) error {
	_, err := s.db.Exec(ctx, "UPDATE mission_runs SET state='fail',failure=$2,finished_at=now() WHERE id=$1 AND state IN ('lobby','briefing','running')", id, reason)
	return err
}

// recover cancels only unfinished runs; committed success and receipts survive restart.
func (s *Service) recover(ctx context.Context) error {
	_, err := s.db.Exec(ctx, "UPDATE mission_runs SET state='fail',failure='server_restart',finished_at=now() WHERE state IN ('lobby','briefing','running')")
	return err
}

// settle reads frozen server content and commits receipt, stats, inventory, and success together.
// Retries (including an ambiguous commit response) cannot double-grant a run.
func (s *Service) settle(ctx context.Context, id string) (Rewards, error) {
	tx, err := s.db.Begin(ctx)
	if err != nil {
		return Rewards{}, err
	}
	defer func() { _ = tx.Rollback(context.WithoutCancel(ctx)) }()
	r, err := s.settleTx(ctx, tx, id, false)
	if err != nil {
		return Rewards{}, err
	}
	if err = tx.Commit(ctx); err != nil {
		return Rewards{}, err
	}
	return r, nil
}

// settleSolo settles a solo run and, when the run's content declares bonus
// rules, adds the additive clean-run grants whose conditions actually held.
// The conditions are server-owned instance flags (damage taken, alarm armed,
// guards defeated), never client-claimed. The bonus rides the same
// transactional receipt as base rewards, so a retry cannot double-grant.
func (s *Service) settleSolo(ctx context.Context, id string, damaged, armed, killed bool) (Rewards, error) {
	tx, err := s.db.Begin(ctx)
	if err != nil {
		return Rewards{}, err
	}
	defer func() { _ = tx.Rollback(context.WithoutCancel(ctx)) }()
	var d Definition
	err = tx.QueryRow(ctx, "SELECT definition FROM mission_runs WHERE id=$1", id).Scan(&d)
	if err != nil {
		return Rewards{}, err
	}
	// Compute the additive clean-run grants from the server-owned instance
	// conditions, then settle base + bonus atomically in one transaction.
	var bonusXP, bonusCoins int64
	if d.Bonuses != nil {
		if !armed && d.Bonuses.NoAlarm.XP+d.Bonuses.NoAlarm.Coins > 0 {
			bonusXP += d.Bonuses.NoAlarm.XP
			bonusCoins += d.Bonuses.NoAlarm.Coins
		}
		if !damaged && d.Bonuses.NoDamage.XP+d.Bonuses.NoDamage.Coins > 0 {
			bonusXP += d.Bonuses.NoDamage.XP
			bonusCoins += d.Bonuses.NoDamage.Coins
		}
		if !killed && d.Bonuses.NoKill.XP+d.Bonuses.NoKill.Coins > 0 {
			bonusXP += d.Bonuses.NoKill.XP
			bonusCoins += d.Bonuses.NoKill.Coins
		}
	}
	r, err := s.settleScoredTx(ctx, tx, id, false, 0, bonusXP, bonusCoins)
	if err != nil {
		return Rewards{}, err
	}
	if err = tx.Commit(ctx); err != nil {
		return Rewards{}, err
	}
	return r, nil
}

func (s *Service) settleTx(ctx context.Context, tx pgx.Tx, id string, bonus bool) (Rewards, error) {
	return s.settleScoredTx(ctx, tx, id, bonus, 0, 0, 0)
}

// settleScoredTx settles one run inside the caller's transaction. bonus gates
// partner teamwork grants; score adds group contribution rewards; bonusXP and
// bonusCoins are additive clean-run grants (solo bonuses) folded into the same
// character update and receipt so retries can never double-grant.
func (s *Service) settleScoredTx(ctx context.Context, tx pgx.Tx, id string, bonus bool, score, bonusXP, bonusCoins int64) (Rewards, error) {
	var player, character, state string
	var d Definition
	err := tx.QueryRow(ctx, "SELECT player_id::text,character_id::text,state,definition FROM mission_runs WHERE id=$1 FOR UPDATE", id).Scan(&player, &character, &state, &d)
	if err != nil {
		return Rewards{}, err
	}
	if state == "success" {
		var r Rewards
		err = tx.QueryRow(ctx, "SELECT rewards FROM mission_reward_receipts WHERE run_id=$1", id).Scan(&r)
		return r, err
	}
	if state != "running" {
		return Rewards{}, ErrState
	}
	if err := d.Validate(); err != nil {
		return Rewards{}, err
	}
	if bonus && d.Partner != nil {
		d.Rewards.XP += d.Partner.BonusXP
		d.Rewards.Coins += d.Partner.BonusCoins
	}
	if d.Group != nil {
		points := min(score, d.Group.ScoreCap)
		d.Rewards.XP += points * d.Group.XPPerScore
		d.Rewards.Coins += points * d.Group.CoinsPerScore
	}
	// Additive clean-run grants (solo bonuses) live in the same atomic update
	// and receipt, so they survive retries and never double-apply.
	d.Rewards.XP += bonusXP
	d.Rewards.Coins += bonusCoins
	// Serialize inventory updates with wardrobe transactions on the same player lock.
	if _, err = tx.Exec(ctx, "SELECT id FROM players WHERE id=$1 FOR UPDATE", player); err != nil {
		return Rewards{}, err
	}
	for _, item := range d.Rewards.ItemDrops {
		var valid bool
		if err = tx.QueryRow(ctx, "SELECT EXISTS(SELECT 1 FROM items WHERE id=$1 AND unlock_source='mission')", item).Scan(&valid); err != nil {
			return Rewards{}, err
		}
		if !valid {
			return Rewards{}, ErrUnavailable
		}
		if _, err = tx.Exec(ctx, "INSERT INTO inventory(player_id,item_id) VALUES ($1,$2) ON CONFLICT DO NOTHING", player, item); err != nil {
			return Rewards{}, err
		}
	}
	// Recompute the character level from the authoritative XP curve. The player
	// row is locked above, so settlement and rank-ups serialize per account.
	var after int64
	err = tx.QueryRow(ctx, "UPDATE characters SET xp=xp+$3,coins=coins+$4 WHERE id=$1 AND player_id=$2 RETURNING xp", character, player, d.Rewards.XP, d.Rewards.Coins).Scan(&after)
	if errors.Is(err, pgx.ErrNoRows) {
		return Rewards{}, ErrNotFound
	}
	if err != nil {
		return Rewards{}, err
	}
	if _, err := tx.Exec(ctx, "UPDATE characters SET level=$2 WHERE id=$1", character, skills.LevelFromXP(after)); err != nil {
		return Rewards{}, err
	}
	raw, err := json.Marshal(d.Rewards)
	if err != nil {
		return Rewards{}, err
	}
	if _, err = tx.Exec(ctx, "INSERT INTO mission_reward_receipts(run_id,player_id,rewards) VALUES ($1,$2,$3)", id, player, raw); err != nil {
		return Rewards{}, err
	}
	if _, err = tx.Exec(ctx, "UPDATE mission_runs SET state='success',finished_at=now() WHERE id=$1", id); err != nil {
		return Rewards{}, err
	}
	return d.Rewards, nil
}
