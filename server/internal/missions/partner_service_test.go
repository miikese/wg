package missions

import (
	"context"
	"encoding/json"
	"errors"
	"sync"
	"testing"
)

func nightDelivery(t *testing.T) Definition {
	t.Helper()
	ds, err := Load("../../../content/missions")
	if err != nil {
		t.Fatal(err)
	}
	for _, d := range ds {
		if d.ID == "night_delivery" {
			return d
		}
	}
	t.Fatal("missing night delivery")
	return Definition{}
}
func secondRunner(t *testing.T, s *Service) (string, string) {
	t.Helper()
	var p, c string
	if err := s.db.QueryRow(context.Background(), "INSERT INTO players(email,password_hash) VALUES ('partner@example.com','hash') RETURNING id::text").Scan(&p); err != nil {
		t.Fatal(err)
	}
	if err := s.db.QueryRow(context.Background(), "INSERT INTO characters(player_id,name) VALUES ($1,'Partner') RETURNING id::text", p).Scan(&c); err != nil {
		t.Fatal(err)
	}
	return p, c
}
func TestPartnerContent(t *testing.T) {
	d := nightDelivery(t)
	for name, mutate := range map[string]func(*Definition){
		"wait":    func(d *Definition) { d.Partner.MatchWaitMS = 0 },
		"radius":  func(d *Definition) { d.Partner.ReviveRadius = -1 },
		"bonus":   func(d *Definition) { d.Partner.BonusXP = -1 },
		"roles":   func(d *Definition) { d.Roles = d.Roles[:1] },
		"support": func(d *Definition) { d.Steps[1].SupportStep = "handoff" },
		"both":    func(d *Definition) { d.Steps[0].Both = true },
		"solo":    func(d *Definition) { d.Type = "solo"; d.MinPlayers = 1; d.MaxPlayers = 1 },
	} {
		t.Run(name, func(t *testing.T) {
			raw, _ := json.Marshal(d)
			var bad Definition
			if err := json.Unmarshal(raw, &bad); err != nil {
				t.Fatal(err)
			}
			mutate(&bad)
			if bad.Validate() == nil {
				t.Fatal("invalid rules accepted")
			}
		})
	}
}
func TestPartnerRewardsAtomicAndExactlyOnce(t *testing.T) {
	ctx, s, p, c := missionDB(t)
	p2, c2 := secondRunner(t, s)
	d := nightDelivery(t)
	team, run, err := s.createTeam(ctx, p, c, d)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.joinTeam(ctx, team, p, c, d); !errors.Is(err, ErrActive) {
		t.Fatal("duplicate member", err)
	}
	run2, err := s.joinTeam(ctx, team, p2, c2, d)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.transitionTeam(ctx, team, "lobby", "running"); err != nil {
		t.Fatal(err)
	}
	// Always corrupt the participant settled last, so the first grant must roll back.
	badRun := run2
	if p > p2 {
		badRun = run
	}
	if _, err := s.db.Exec(ctx, `UPDATE mission_runs SET definition=jsonb_set(definition,'{rewards,item_drops}','["canvas_cap"]') WHERE id=$1`, badRun); err != nil {
		t.Fatal(err)
	}
	if _, err := s.settleTeam(ctx, team, true); !errors.Is(err, ErrUnavailable) {
		t.Fatal("invalid drop", err)
	}
	assertRewards(ctx, t, s, p, c, 0, 0, 0)
	assertRewards(ctx, t, s, p2, c2, 0, 0, 0)
	var drops int
	if err := s.db.QueryRow(ctx, "SELECT count(*) FROM inventory WHERE player_id IN ($1,$2)", p, p2).Scan(&drops); err != nil || drops != 0 {
		t.Fatal("partial team inventory grant", drops, err)
	}
	var running int
	if err := s.db.QueryRow(ctx, "SELECT count(*) FROM mission_runs WHERE team_id=$1 AND state='running'", team).Scan(&running); err != nil || running != 2 {
		t.Fatal("partial team success", running, err)
	}
	raw, _ := json.Marshal(d)
	if _, err := s.db.Exec(ctx, "UPDATE mission_runs SET definition=$2 WHERE id=$1", badRun, raw); err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	errs := make(chan error, 12)
	for n := 0; n < 12; n++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			r, e := s.settleTeam(ctx, team, true)
			if e == nil && (r[run].XP != 250 || r[run2].Coins != 70) {
				e = errors.New("incorrect team receipt")
			}
			errs <- e
		}()
	}
	wg.Wait()
	close(errs)
	for e := range errs {
		if e != nil {
			t.Fatal(e)
		}
	}
	assertRewards(ctx, t, s, p, c, 250, 70, 1)
	assertRewards(ctx, t, s, p2, c2, 250, 70, 1)
	if err := s.recover(ctx); err != nil {
		t.Fatal(err)
	}
	r, err := s.settleTeam(ctx, team, false)
	if err != nil || r[run].XP != 250 {
		t.Fatal("bonus changed on retry", r, err)
	}
}
