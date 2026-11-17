package bot

import (
	"testing"
	"time"

	"github.com/project-mission/project-mission/server/internal/protocol"
)

func TestClockObservationsDetectCrossClientDisagreement(t *testing.T) {
	o := &observations{report: Report{Events: make(map[string]int)}}
	first := protocol.WorldTime{Day: 1, Fraction: 0.5, Hour: 12, Phase: "day", ServerUnixMS: 25000, DayLengthMS: 20000}
	if err := o.clock(protocol.ServerMessage{Type: "world_time", Time: &first}); err != nil {
		t.Fatal(err)
	}
	second := first
	second.Fraction += 0.00005
	second.Hour = second.Fraction * 24
	second.ServerUnixMS++
	if err := o.clock(protocol.ServerMessage{Type: "world_time", Time: &second}); err != nil {
		t.Fatal(err)
	}
	second.ServerUnixMS += 50
	if err := o.clock(protocol.ServerMessage{Type: "world_time", Time: &second}); err == nil {
		t.Fatal("different client clock accepted")
	}
	if err := o.clock(protocol.ServerMessage{Type: "world_time"}); err == nil {
		t.Fatal("missing clock accepted")
	}
	first.Hour = 0
	if err := o.clock(protocol.ServerMessage{Type: "world_time", Time: &first}); err == nil {
		t.Fatal("inconsistent hour accepted")
	}
}

func TestLoadCriteriaTreatCadenceAsWarning(t *testing.T) {
	for _, tc := range []struct {
		name                   string
		change                 func(*Report)
		wantError, wantWarning bool
	}{
		{"healthy", func(*Report) {}, false, false},
		{"slow cadence", func(r *Report) { r.MinDeltasPerBot = 180 }, false, true},
		{"75 percent boundary", func(r *Report) { r.MinDeltasPerBot = 225 }, false, false},
		{"disconnect", func(r *Report) { r.DisconnectedBots = 1 }, true, false},
		{"unacknowledged bot", func(r *Report) { r.AcknowledgedBots-- }, true, false},
		{"clock disagreement", func(r *Report) { r.MaxClockSkewMS = 2.01 }, true, false},
		{"missing periodic time", func(r *Report) { r.ClockSamples = 100 }, true, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := Report{Bots: 100, SnapshotHz: 5, MinDeltasPerBot: 300, AcknowledgedBots: 100, ClockSamples: 1200, MaxClockSkewMS: 1}
			tc.change(&r)
			if err := r.assess(time.Minute); (err != nil) != tc.wantError {
				t.Fatalf("assessment error: %v", err)
			}
			if (len(r.Warnings) > 0) != tc.wantWarning {
				t.Fatalf("warnings: %v", r.Warnings)
			}
			if tc.name == "slow cadence" && r.MinCadencePercent != 60 {
				t.Fatalf("cadence metric: %v", r.MinCadencePercent)
			}
		})
	}
}
