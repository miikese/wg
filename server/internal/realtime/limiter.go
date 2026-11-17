package realtime

import "time"

// frameLimiter permits bounded transport bursts while limiting sustained traffic.
// A delayed reader can receive several seconds of legitimate 20 Hz inputs at once.
type frameLimiter struct {
	tokens float64
	last   time.Time
}

func newFrameLimiter(now time.Time) frameLimiter {
	return frameLimiter{tokens: 120, last: now}
}

func (l *frameLimiter) allow(now time.Time) bool {
	if now.After(l.last) {
		l.tokens = min(120, l.tokens+now.Sub(l.last).Seconds()*60)
		l.last = now
	}
	if l.tokens < 1 {
		return false
	}
	l.tokens--
	return true
}
