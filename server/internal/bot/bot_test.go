package bot

import (
	"testing"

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
