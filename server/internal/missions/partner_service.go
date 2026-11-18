package missions

import (
	"context"
	"encoding/json"
	"errors"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

func (s *Service) createTeam(ctx context.Context, player, character string, d Definition) (string, string, error) {
	return s.createTeamSize(ctx, player, character, d, nil)
}
func (s *Service) createTeamSize(ctx context.Context, player, character string, d Definition, count *int) (string, string, error) {
	tx, err := s.db.Begin(ctx)
	if err != nil {
		return "", "", err
	}
	defer func() { _ = tx.Rollback(context.WithoutCancel(ctx)) }()
	raw, err := json.Marshal(d)
	if err != nil {
		return "", "", err
	}
	var team string
	if err = tx.QueryRow(ctx, "INSERT INTO mission_teams(definition,player_count) VALUES ($1,$2) RETURNING id::text", raw, count).Scan(&team); err != nil {
		return "", "", err
	}
	run, err := insertTeamRun(ctx, tx, team, player, character, d)
	if err != nil {
		return "", "", err
	}
	if err = tx.Commit(ctx); err != nil {
		return "", "", err
	}
	return team, run, nil
}
func insertTeamRun(ctx context.Context, tx pgx.Tx, team, player, character string, d Definition) (string, error) {
	raw, err := json.Marshal(d)
	if err != nil {
		return "", err
	}
	var run string
	err = tx.QueryRow(ctx, `INSERT INTO mission_runs(team_id,mission_id,player_id,character_id,definition)
 SELECT $1,$2,$3,id,$5 FROM characters WHERE id=$4 AND player_id=$3 AND level >= $6 RETURNING id::text`, team, d.ID, player, character, raw, d.MinLevel).Scan(&run)
	var pgerr *pgconn.PgError
	if errors.As(err, &pgerr) && pgerr.Code == "23505" {
		return "", ErrActive
	}
	if errors.Is(err, pgx.ErrNoRows) {
		return "", ErrUnavailable
	}
	return run, err
}
func (s *Service) joinTeam(ctx context.Context, team, player, character string, d Definition) (string, error) {
	tx, err := s.db.Begin(ctx)
	if err != nil {
		return "", err
	}
	defer func() { _ = tx.Rollback(context.WithoutCancel(ctx)) }()
	var settled bool
	if err = tx.QueryRow(ctx, "SELECT settled FROM mission_teams WHERE id=$1 FOR UPDATE", team).Scan(&settled); err != nil {
		return "", err
	}
	var count int
	if err = tx.QueryRow(ctx, "SELECT count(*) FROM mission_runs WHERE team_id=$1 AND state='lobby'", team).Scan(&count); err != nil {
		return "", err
	}
	if settled || count != 1 {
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
func (s *Service) transitionTeam(ctx context.Context, team, from, to string) error {
	tag, err := s.db.Exec(ctx, "UPDATE mission_runs SET state=$3 WHERE team_id=$1 AND state=$2", team, from, to)
	if err == nil && tag.RowsAffected() == 0 {
		return ErrState
	}
	return err
}
func (s *Service) failTeam(ctx context.Context, team, reason string) error {
	_, err := s.db.Exec(ctx, "UPDATE mission_runs SET state='fail',failure=$2,finished_at=now() WHERE team_id=$1 AND state IN ('lobby','briefing','running')", team, reason)
	return err
}
func (s *Service) settleTeam(ctx context.Context, team string, bonus bool) (map[string]Rewards, error) {
	tx, err := s.db.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback(context.WithoutCancel(ctx)) }()
	var settled, earned bool
	if err = tx.QueryRow(ctx, "SELECT settled,teamwork_bonus FROM mission_teams WHERE id=$1 FOR UPDATE", team).Scan(&settled, &earned); err != nil {
		return nil, err
	}
	if !settled {
		earned = bonus
	}
	rows, err := tx.Query(ctx, "SELECT id::text FROM mission_runs WHERE team_id=$1 ORDER BY player_id", team)
	if err != nil {
		return nil, err
	}
	ids, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return nil, err
	}
	if len(ids) < 1 || len(ids) > 2 {
		return nil, ErrState
	}
	rewards := make(map[string]Rewards, len(ids))
	for _, id := range ids {
		r, err := s.settleTx(ctx, tx, id, earned)
		if err != nil {
			return nil, err
		}
		rewards[id] = r
	}
	if _, err = tx.Exec(ctx, "UPDATE mission_teams SET settled=true,teamwork_bonus=$2 WHERE id=$1", team, earned); err != nil {
		return nil, err
	}
	if err = tx.Commit(ctx); err != nil {
		return nil, err
	}
	return rewards, nil
}
