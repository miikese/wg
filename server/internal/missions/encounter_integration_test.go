package missions

import (
	"errors"
	"io"
	"log/slog"
	"math"
	"testing"
	"time"

	"github.com/project-mission/project-mission/server/internal/combat"
	"github.com/project-mission/project-mission/server/internal/locomotion"
	"github.com/project-mission/project-mission/server/internal/protocol"
)

func TestCombatEncounterSettlesRewardsOnlyAfterServerDeathsAndExtraction(t *testing.T) {
	ctx, service, player, character := missionDB(t)
	d := patrol(t)
	d.BriefingMS = 100
	manager, err := NewManager(ctx, service, fixedClock{"day"}, slog.New(slog.NewTextHandler(io.Discard, nil)), []Definition{d}, 4)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(manager.Close)
	h, err := manager.Start(ctx, player, character, d.ID)
	if err != nil {
		t.Fatal(err)
	}
	if err = h.Ready(ctx); err != nil {
		t.Fatal(err)
	}
	state := State{}
	poll := func() {
		for {
			select {
			case frame, open := <-h.Messages():
				if !open {
					return
				}
				state = frame
			default:
				return
			}
		}
	}
	var seq uint64
	deadline := time.Now().Add(20 * time.Second)
	nextFire := time.Time{}
	for time.Now().Before(deadline) {
		poll()
		if state.Lifecycle == "success" {
			break
		}
		if state.Lifecycle == "fail" {
			t.Fatal("combat mission failed", state.Failure)
		}
		if state.Lifecycle != "running" {
			time.Sleep(20 * time.Millisecond)
			continue
		}
		move := protocol.Vector{}
		var alive *protocol.Entity
		for n := range state.Enemies {
			if !state.Enemies[n].Health.Dead {
				alive = &state.Enemies[n]
				break
			}
		}
		if alive != nil {
			if state.Position.Z > 1 {
				move.Z = -1
			} else if time.Now().After(nextFire) {
				dx, dz := alive.Position.X-state.Position.X, alive.Position.Z-state.Position.Z
				if err = h.Combat(ctx, combat.Intent{Action: "fire", Yaw: math.Atan2(-dx, -dz), Pitch: math.Atan2(-.30, math.Hypot(dx, dz))}); err != nil {
					t.Fatal(err)
				}
				nextFire = time.Now().Add(160 * time.Millisecond)
			}
		} else if state.Position.Z < 11 {
			move.Z = 1
		}
		seq++
		if err = h.InputMovement(ctx, move, seq, false, &locomotion.Intent{Stance: "run"}); err != nil {
			poll()
			if !errors.Is(err, ErrState) {
				t.Fatal(err)
			}
		}
		time.Sleep(50 * time.Millisecond)
	}
	poll()
	if state.Lifecycle != "success" || state.Rewards == nil || state.Rewards.XP != 80 || state.Rewards.Coins != 45 {
		t.Fatalf("combat mission did not settle: %s %+v", state.Lifecycle, state.Rewards)
	}
	again, err := service.settle(ctx, state.RunID)
	if err != nil || again.XP != 80 || again.Coins != 45 {
		t.Fatal("reward replay changed receipt", again, err)
	}
}
