package missions

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sync"
	"testing"
)

func blackout(t *testing.T) Definition {
	t.Helper()
	ds, err := Load("../../../content/missions")
	if err != nil {
		t.Fatal(err)
	}
	for _, d := range ds {
		if d.ID == "operation_blackout" {
			return d
		}
	}
	t.Fatal("missing operation")
	return Definition{}
}

func groupRunners(ctx context.Context, t *testing.T, s *Service, n int) ([]string, []string) {
	t.Helper()
	players, chars := make([]string, n), make([]string, n)
	for j := range players {
		if err := s.db.QueryRow(ctx, "INSERT INTO players(email,password_hash) VALUES ($1,'hash') RETURNING id::text", fmt.Sprintf("blackout%d@example.com", j)).Scan(&players[j]); err != nil {
			t.Fatal(err)
		}
		if err := s.db.QueryRow(ctx, "INSERT INTO characters(player_id,name) VALUES ($1,$2) RETURNING id::text", players[j], fmt.Sprintf("Blackout%d", j)).Scan(&chars[j]); err != nil {
			t.Fatal(err)
		}
	}
	return players, chars
}

func TestGroupContent(t *testing.T) {
	d := blackout(t)
	for name, mutate := range map[string]func(*Definition){
		"day":       func(d *Definition) { d.TimeOfDay = []string{"day"} },
		"timer":     func(d *Definition) { d.FailConditions.TimeLimitMS = 1000 },
		"squad":     func(d *Definition) { d.Group.SquadSize = 5 },
		"duplicate": func(d *Definition) { d.Group.PowerSteps[1] = d.Group.PowerSteps[0] },
		"overlap":   func(d *Definition) { d.Steps[1].Position = d.Steps[0].Position },
		"barrier":   func(d *Definition) { d.Steps[4].Dependencies = d.Steps[4].Dependencies[:1] },
		"escape": func(d *Definition) {
			d.Steps[len(d.Steps)-1].Dependencies = []string{"power_1", "power_2", "power_3", "power_4"}
		},
		"roles": func(d *Definition) { d.Roles[0] = "driver" },
		"score": func(d *Definition) { d.Group.ScoreCap = -1 },
		"rules": func(d *Definition) { d.Group = nil },
	} {
		t.Run(name, func(t *testing.T) {
			raw, _ := json.Marshal(d)
			var bad Definition
			if err := json.Unmarshal(raw, &bad); err != nil {
				t.Fatal(err)
			}
			mutate(&bad)
			if bad.Validate() == nil {
				t.Fatal("unsafe group content accepted")
			}
		})
	}
}

func TestGroupRewardsAtomicAndExactlyOnce(t *testing.T) {
	ctx, s, _, _ := missionDB(t)
	players, chars := groupRunners(ctx, t, s, 21)
	d := blackout(t)
	for _, n := range []int{7, 21} {
		if _, _, err := s.createGroup(ctx, players[0], chars[0], d, n); !errors.Is(err, ErrUnavailable) {
			t.Fatal("size", err)
		}
	}
	team, run, err := s.createGroup(ctx, players[0], chars[0], d, 20)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.joinGroup(ctx, team, players[0], chars[0]); !errors.Is(err, ErrActive) {
		t.Fatal("duplicate", err)
	}
	runs := []string{run}
	for j := 1; j < 20; j++ {
		r, err := s.joinGroup(ctx, team, players[j], chars[j])
		if err != nil {
			t.Fatal(err)
		}
		runs = append(runs, r)
	}
	if _, err := s.joinGroup(ctx, team, players[20], chars[20]); !errors.Is(err, ErrState) {
		t.Fatal("overflow", err)
	}
	scores := map[string]int64{}
	for j, r := range runs {
		scores[r] = int64(j * 20)
	}
	if _, err := s.settleGroup(ctx, team, scores); !errors.Is(err, ErrState) {
		t.Fatal("lobby rewarded", err)
	}
	if err := s.transitionTeam(ctx, team, "lobby", "running"); err != nil {
		t.Fatal(err)
	}
	var last string
	if err := s.db.QueryRow(ctx, "SELECT id::text FROM mission_runs WHERE team_id=$1 ORDER BY player_id DESC LIMIT 1", team).Scan(&last); err != nil {
		t.Fatal(err)
	}
	if _, err := s.db.Exec(ctx, `UPDATE mission_runs SET definition=jsonb_set(definition,'{rewards,item_drops}','["canvas_cap"]') WHERE id=$1`, last); err != nil {
		t.Fatal(err)
	}
	if _, err := s.settleGroup(ctx, team, scores); !errors.Is(err, ErrUnavailable) {
		t.Fatal("invalid drop", err)
	}
	for j := 0; j < 20; j++ {
		assertRewards(ctx, t, s, players[j], chars[j], 0, 0, 0)
	}
	var drops, running int
	if err := s.db.QueryRow(ctx, "SELECT count(*) FROM inventory").Scan(&drops); err != nil || drops != 0 {
		t.Fatal("partial inventory", drops, err)
	}
	if err := s.db.QueryRow(ctx, "SELECT count(*) FROM mission_runs WHERE team_id=$1 AND state='running'", team).Scan(&running); err != nil || running != 20 {
		t.Fatal("partial success", running, err)
	}
	raw, _ := json.Marshal(d)
	if _, err := s.db.Exec(ctx, "UPDATE mission_runs SET definition=$2 WHERE id=$1", last, raw); err != nil {
		t.Fatal(err)
	}
	delete(scores, runs[0])
	if _, err := s.settleGroup(ctx, team, scores); !errors.Is(err, ErrState) {
		t.Fatal("missing score", err)
	}
	scores[runs[0]] = 0
	var wg sync.WaitGroup
	errs := make(chan error, 8)
	for j := 0; j < 8; j++ {
		wg.Add(1)
		go func() { defer wg.Done(); _, err := s.settleGroup(ctx, team, scores); errs <- err }()
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		if err != nil {
			t.Fatal(err)
		}
	}
	for j := 0; j < 20; j++ {
		points := min(int64(j*20), d.Group.ScoreCap)
		assertRewards(ctx, t, s, players[j], chars[j], 500+points, 150+points, 1)
	}
	if err := s.recover(ctx); err != nil {
		t.Fatal(err)
	}
	changed := map[string]int64{runs[0]: 99999}
	r, err := s.settleGroup(ctx, team, changed)
	if err != nil || r[runs[0]].XP != 500 || r[runs[19]].XP != 700 {
		t.Fatal("retry changed contribution", r, err)
	}
}
