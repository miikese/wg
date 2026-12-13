package world

import (
	"context"
	"testing"
	"time"

	"github.com/project-mission/project-mission/server/internal/combat"
	"github.com/project-mission/project-mission/server/internal/protocol"
)

func matchCommand(t *testing.T, w *World, sub *Subscription, intent combat.Intent, at time.Time) error {
	t.Helper()
	return w.apply(command{ctx: context.Background(), kind: "combat", sub: sub, combat: intent}, at).err
}

func findMatch(messages []protocol.ServerMessage) *protocol.MatchState {
	var state *protocol.MatchState
	for _, m := range messages {
		if m.Match != nil {
			state = m.Match
		}
	}
	return state
}

func findKill(messages []protocol.ServerMessage) *protocol.MatchKill {
	for _, m := range messages {
		if m.Killfeed != nil {
			return m.Killfeed
		}
	}
	return nil
}

func TestMatchJoinCarriesStateAndTeamsBalanceOnDeploy(t *testing.T) {
	w, now := testWorld(t)
	joined := w.apply(command{ctx: context.Background(), kind: "join", zone: "hub", character: Character{ID: "m-one", Name: "m-one"}}, now)
	if joined.err != nil {
		t.Fatal(joined.err)
	}
	a := joined.sub
	snapshot := <-a.messages
	<-a.messages // world time
	if snapshot.Match == nil || snapshot.Match.Mode != "tdm" || snapshot.Match.Phase != matchWaiting || snapshot.Match.ScoreLimit != 30 {
		t.Fatalf("snapshot must carry match state: %+v", snapshot.Match)
	}
	b := joinTest(t, w, "m-two", now)
	c := joinTest(t, w, "m-three", now)
	z := w.zones[a.zone]
	if z.match == nil || z.match.phase != matchWaiting {
		t.Fatalf("join must open waiting match state: %+v", z.match)
	}
	for _, sub := range []*Subscription{a, b, c} {
		if err := matchCommand(t, w, sub, combat.Intent{Action: "deploy"}, now); err != nil {
			t.Fatal(err)
		}
		drain(sub)
	}
	teams := map[string]int{}
	for _, id := range []string{a.character, b.character, c.character} {
		team := z.teamOf(id)
		if team != matchAlpha && team != matchBravo {
			t.Fatalf("team for %s: %q", id, team)
		}
		teams[team]++
	}
	if teams[matchAlpha] != 2 || teams[matchBravo] != 1 {
		t.Fatalf("unbalanced teams: %v", teams)
	}
	if z.match.phase != matchCountdown {
		t.Fatalf("three deployed players must start countdown: %q", z.match.phase)
	}
	w.step(now.Add(100 * time.Millisecond))
	if z.match.phase != matchCountdown {
		t.Fatalf("countdown must last configured seconds: %q", z.match.phase)
	}
	w.step(now.Add(6 * time.Second))
	if z.match.phase != matchLive {
		t.Fatalf("countdown must advance to live: %q", z.match.phase)
	}
	for _, sub := range []*Subscription{a, b, c} {
		drain(sub)
	}
}

func TestMatchFriendlyFireIsSuppressedBetweenTeammates(t *testing.T) {
	w, now := testWorld(t)
	a := joinTest(t, w, "ff-shooter", now)
	b := joinTest(t, w, "ff-mate", now)
	z := w.zones[a.zone]
	for _, sub := range []*Subscription{a, b} {
		if err := matchCommand(t, w, sub, combat.Intent{Action: "deploy"}, now); err != nil {
			t.Fatal(err)
		}
		drain(sub)
	}
	z.match.players[b.character].team = z.match.players[a.character].team
	pa, pb := z.players[a.character], z.players[b.character]
	pa.entity.Position = protocol.Vector{X: 30, Z: -24}
	pb.entity.Position = protocol.Vector{X: 30, Z: -28}
	pb.entity.Health.ProtectedUntil = 0
	if err := matchCommand(t, w, a, combat.Intent{Action: "fire"}, now); err != nil {
		t.Fatal(err)
	}
	if pb.entity.Health.HP != 100 || pb.entity.Health.Dead {
		t.Fatalf("friendly fire dealt damage: %+v", pb.entity.Health)
	}
	if findKill(drain(a)) != nil {
		t.Fatal("friendly fire produced a killfeed entry")
	}
	// An assigned opponent still takes authoritative damage.
	z.match.players[b.character].team = matchBravo
	if z.teamOf(a.character) == z.teamOf(b.character) {
		t.Fatal("test setup requires opposing teams")
	}
	if err := matchCommand(t, w, a, combat.Intent{Action: "fire"}, now.Add(time.Second)); err != nil {
		t.Fatal(err)
	}
	if pb.entity.Health.HP != 75 {
		t.Fatalf("opponent body damage missing: %+v", pb.entity.Health)
	}
}

func TestMatchKillScoresKillfeedAndScoreLimitCompletion(t *testing.T) {
	w, now := testWorld(t)
	a := joinTest(t, w, "tdm-killer", now)
	b := joinTest(t, w, "tdm-victim", now)
	z := w.zones[a.zone]
	z.cfg.Match.ScoreLimit = 1
	for _, sub := range []*Subscription{a, b} {
		if err := matchCommand(t, w, sub, combat.Intent{Action: "deploy"}, now); err != nil {
			t.Fatal(err)
		}
		drain(sub)
	}
	w.step(now.Add(6 * time.Second))
	if z.match.phase != matchLive {
		t.Fatalf("live phase required: %q", z.match.phase)
	}
	drain(a)
	drain(b)
	pa, pb := z.players[a.character], z.players[b.character]
	pa.entity.Position = protocol.Vector{X: 30, Z: -24}
	pb.entity.Position = protocol.Vector{X: 30, Z: -28}
	pb.entity.Health.ProtectedUntil = 0
	pb.entity.Health.HP = 25
	if err := matchCommand(t, w, a, combat.Intent{Action: "fire"}, now.Add(7*time.Second)); err != nil {
		t.Fatal(err)
	}
	kill := findKill(drain(a))
	if kill == nil || kill.Killer != a.character || kill.Victim != b.character || kill.Seq == 0 {
		t.Fatalf("killfeed entry: %+v", kill)
	}
	killerTeam := z.teamOf(a.character)
	if z.match.scores[killerTeam] != 1 || z.match.players[a.character].kills != 1 || z.match.players[b.character].deaths != 1 {
		t.Fatalf("score rows: scores=%v players=%+v", z.match.scores, z.match.players)
	}
	if kill.Scores[killerTeam] != 1 {
		t.Fatalf("killfeed scores: %+v", kill.Scores)
	}
	if z.match.phase != matchComplete || z.match.winner != killerTeam {
		t.Fatalf("score limit must end the match: phase=%q winner=%q", z.match.phase, z.match.winner)
	}
	state := findMatch(drain(b))
	if state == nil || state.Phase != matchComplete || state.Winner != killerTeam {
		t.Fatalf("completion broadcast: %+v", state)
	}
	// Respawn after completion cannot keep scoring.
	w.advanceLife(z, pb, now.Add(11*time.Second))
	pb = z.players[b.character]
	pb.entity.Position = protocol.Vector{X: 30, Z: -28}
	pb.entity.Health.ProtectedUntil = 0
	pb.entity.Health.HP = 25
	drain(a)
	if err := matchCommand(t, w, a, combat.Intent{Action: "fire"}, now.Add(11*time.Second)); err != nil {
		t.Fatal(err)
	}
	if findKill(drain(a)) != nil || z.match.scores[killerTeam] != 1 {
		t.Fatalf("completed match must freeze scores: scores=%v", z.match.scores)
	}
	// Restart: complete → waiting → countdown with fresh scores.
	w.step(now.Add(13 * time.Second))
	if z.match.phase != matchWaiting {
		t.Fatalf("restart must return to waiting: %q", z.match.phase)
	}
	w.step(now.Add(14 * time.Second))
	if z.match.phase != matchCountdown {
		t.Fatalf("deployed players must restart countdown: %q", z.match.phase)
	}
	if z.match.scores[matchAlpha] != 0 || z.match.scores[matchBravo] != 0 || z.match.players[a.character].kills != 0 {
		t.Fatalf("restart must clear scores: %+v", z.match)
	}
	if z.match.feedSeq == 0 {
		t.Fatal("kill sequence must stay monotonic across restarts")
	}
}

func TestMatchTimeLimitEndsOnLeaderOrDraw(t *testing.T) {
	w, now := testWorld(t)
	a := joinTest(t, w, "tl-one", now)
	b := joinTest(t, w, "tl-two", now)
	z := w.zones[a.zone]
	for _, sub := range []*Subscription{a, b} {
		if err := matchCommand(t, w, sub, combat.Intent{Action: "deploy"}, now); err != nil {
			t.Fatal(err)
		}
		drain(sub)
	}
	w.step(now.Add(6 * time.Second))
	if z.match.phase != matchLive {
		t.Fatalf("live phase required: %q", z.match.phase)
	}
	z.match.scores[z.teamOf(a.character)] = 4
	z.match.endsAt = now.Add(-time.Second)
	w.step(now.Add(7 * time.Second))
	if z.match.phase != matchComplete || z.match.winner != z.teamOf(a.character) {
		t.Fatalf("time limit completion: phase=%q winner=%q", z.match.phase, z.match.winner)
	}
	// A tied scoreboard completes as a draw.
	z.match.scores[z.teamOf(a.character)] = 0
	z.match.phase = matchLive
	z.match.endsAt = now.Add(-time.Second)
	w.step(now.Add(8 * time.Second))
	if z.match.phase != matchComplete || z.match.winner != "draw" {
		t.Fatalf("draw completion: phase=%q winner=%q", z.match.phase, z.match.winner)
	}
}

func TestMatchSoloDeployStaysWaitingAndLeaveKeepsScoreboardRow(t *testing.T) {
	w, now := testWorld(t)
	a := joinTest(t, w, "solo-op", now)
	b := joinTest(t, w, "late-op", now)
	z := w.zones[a.zone]
	if err := matchCommand(t, w, a, combat.Intent{Action: "deploy"}, now); err != nil {
		t.Fatal(err)
	}
	drain(a)
	if z.match.phase != matchWaiting {
		t.Fatalf("below min_players must stay waiting: %q", z.match.phase)
	}
	w.step(now.Add(time.Second))
	if z.match.phase != matchWaiting {
		t.Fatalf("solo step must not start countdown: %q", z.match.phase)
	}
	if err := matchCommand(t, w, a, combat.Intent{Action: "leave"}, now.Add(2*time.Second)); err != nil {
		t.Fatal(err)
	}
	if row := z.match.players[a.character]; row == nil || row.deployed {
		t.Fatalf("leave must keep an undeployed row: %+v", row)
	}
	drain(a)
	// A second player joining later pairs with nobody; the leaver's row persists.
	if err := matchCommand(t, w, b, combat.Intent{Action: "deploy"}, now.Add(3*time.Second)); err != nil {
		t.Fatal(err)
	}
	row := z.match.players[a.character]
	if row == nil || row.deployed {
		t.Fatalf("departed row must persist: %+v", row)
	}
	if z.match.phase != matchWaiting {
		t.Fatalf("one deployed player must stay waiting: %q", z.match.phase)
	}
	state := findMatch(drain(b))
	if state == nil || len(state.Players) != 2 {
		t.Fatalf("scoreboard keeps both rows: %+v", state)
	}
}

func TestMatchTeamSpawnsAndDisconnectDeparture(t *testing.T) {
	w, now := testWorld(t)
	a := joinTest(t, w, "spawn-alpha", now)
	b := joinTest(t, w, "spawn-bravo", now)
	z := w.zones[a.zone]
	if err := matchCommand(t, w, a, combat.Intent{Action: "deploy"}, now); err != nil {
		t.Fatal(err)
	}
	pa := z.players[a.character]
	if pa.entity.Position.Z > -30 {
		t.Fatalf("alpha team must spawn south: %+v", pa.entity.Position)
	}
	if err := matchCommand(t, w, b, combat.Intent{Action: "deploy"}, now); err != nil {
		t.Fatal(err)
	}
	pb := z.players[b.character]
	if pb.entity.Position.Z < -30 {
		t.Fatalf("bravo team must spawn north: %+v", pb.entity.Position)
	}
	drain(a)
	drain(b)
	w.removeAt(b, now.Add(time.Second))
	if row := z.match.players[b.character]; row == nil || row.deployed {
		t.Fatalf("disconnect must undeploy but keep the row: %+v", row)
	}
	found := false
	for _, m := range drain(a) {
		if m.Match != nil && m.Match.Phase != "" {
			found = true
		}
	}
	if !found {
		t.Fatal("remaining players must receive a scoreboard refresh")
	}
}
