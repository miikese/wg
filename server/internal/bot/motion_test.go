package bot

import (
	"testing"
	"time"

	"github.com/project-mission/project-mission/server/internal/protocol"
)

func TestBlockedBotChangesDirectionAfterTwoSeconds(t *testing.T) {
	m := motionFeedback{}
	now := time.Unix(100, 0)
	direction := protocol.Vector{X: 1}
	if m.blocked(now, direction) {
		t.Fatal("no position feedback")
	}
	m.sample(&protocol.Vector{})
	if m.blocked(now, direction) || m.blocked(now.Add(1999*time.Millisecond), direction) {
		t.Fatal("changed too early")
	}
	if !m.blocked(now.Add(2*time.Second), direction) {
		t.Fatal("blocked bot did not request a new direction")
	}
	if m.blocked(now.Add(2100*time.Millisecond), direction) {
		t.Fatal("recovery repeated too soon")
	}
	m.sample(&protocol.Vector{X: .2})
	if m.blocked(now.Add(3900*time.Millisecond), direction) {
		t.Fatal("moving bot considered blocked")
	}
	if m.blocked(now.Add(4*time.Second), protocol.Vector{}) {
		t.Fatal("idle bot considered blocked")
	}
}
