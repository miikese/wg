package missions

import (
	"context"
	"encoding/json"

	"github.com/jackc/pgx/v5"
)

func (s *Service) createGroup(ctx context.Context, player, character string, d Definition, count int) (string, string, error) {
	if d.Group == nil || count < d.MinPlayers || count > d.MaxPlayers {
		return "", "", ErrUnavailable
	}
	return s.createTeamSize(ctx, player, character, d, &count)
}
func (s *Service) joinGroup(ctx context.Context, team, player, character string) (string, error) {
	tx, err := s.db.Begin(ctx)
	if err != nil {
		return "", err
	}
	defer func() { _ = tx.Rollback(context.WithoutCancel(ctx)) }()
	var d Definition
	var target *int
	var settled bool
	if err = tx.QueryRow(ctx, "SELECT definition,player_count,settled FROM mission_teams WHERE id=$1 FOR UPDATE", team).Scan(&d, &target, &settled); err != nil {
		return "", err
	}
	if target == nil || d.Group == nil || settled {
		return "", ErrState
	}
	var total, lobby int
	if err = tx.QueryRow(ctx, "SELECT count(*),count(*) FILTER (WHERE state='lobby') FROM mission_runs WHERE team_id=$1", team).Scan(&total, &lobby); err != nil {
		return "", err
	}
	if total != lobby || total >= *target {
		return "", ErrState
	}
	run, err := insertTeamRun(ctx, tx, team, player, character, d)
	if err != nil {
		return "", err
	}
	if err = tx.Commit(ctx); err != nil {
		return "", err
	}
	return run, nil
}

// settleGroup freezes all server contribution scores with all player receipts in one transaction.
func (s *Service) settleGroup(ctx context.Context, team string, scores map[string]int64) (map[string]Rewards, error) {
	tx, err := s.db.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback(context.WithoutCancel(ctx)) }()
	var d Definition
	var target *int
	var settled bool
	var frozen map[string]int64
	if err = tx.QueryRow(ctx, "SELECT definition,player_count,settled,contributions FROM mission_teams WHERE id=$1 FOR UPDATE", team).Scan(&d, &target, &settled, &frozen); err != nil {
		return nil, err
	}
	if d.Group == nil || target == nil {
		return nil, ErrState
	}
	if err = d.Validate(); err != nil {
		return nil, err
	}
	rows, err := tx.Query(ctx, "SELECT id::text FROM mission_runs WHERE team_id=$1 ORDER BY player_id", team)
	if err != nil {
		return nil, err
	}
	ids, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return nil, err
	}
	if len(ids) != *target || len(ids) < d.MinPlayers || len(ids) > d.MaxPlayers {
		return nil, ErrState
	}
	if !settled {
		frozen = scores
	}
	if len(frozen) != len(ids) {
		return nil, ErrState
	}
	maxScore := int64(d.FailConditions.TimeLimitMS/50)*d.Group.HoldScorePerTick + int64(len(d.Steps))*d.Group.ActionScore
	rewards := make(map[string]Rewards, len(ids))
	for _, id := range ids {
		score, ok := frozen[id]
		if !ok || score < 0 || score > maxScore {
			return nil, ErrState
		}
		r, e := s.settleScoredTx(ctx, tx, id, false, score, 0, 0)
		if e != nil {
			return nil, e
		}
		rewards[id] = r
	}
	raw, err := json.Marshal(frozen)
	if err != nil {
		return nil, err
	}
	if _, err = tx.Exec(ctx, "UPDATE mission_teams SET settled=true,contributions=$2 WHERE id=$1", team, raw); err != nil {
		return nil, err
	}
	if err = tx.Commit(ctx); err != nil {
		return nil, err
	}
	return rewards, nil
}
