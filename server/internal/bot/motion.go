package bot

import (
	"math"
	"sync"
	"time"

	"github.com/project-mission/project-mission/server/internal/protocol"
)

// motionFeedback shares only server-observed self positions with the writer.
type motionFeedback struct {
	mu               sync.Mutex
	position, anchor protocol.Vector
	have             bool
	blockedAt        time.Time
}

func (m *motionFeedback) sample(position *protocol.Vector) {
	if position == nil {
		return
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	m.position = *position
	m.have = true
}

func (m *motionFeedback) blocked(now time.Time, direction protocol.Vector) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	if !m.have || math.Hypot(direction.X, direction.Z) < .1 {
		m.blockedAt = time.Time{}
		return false
	}
	if m.blockedAt.IsZero() {
		m.blockedAt = now
		m.anchor = m.position
		return false
	}
	if math.Hypot(m.position.X-m.anchor.X, m.position.Z-m.anchor.Z) > .12 {
		m.anchor = m.position
		m.blockedAt = now
		return false
	}
	if now.Sub(m.blockedAt) >= 2*time.Second {
		m.blockedAt = now
		m.anchor = m.position
		return true
	}
	return false
}
