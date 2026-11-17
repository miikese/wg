package world

import (
	"fmt"
	"time"

	"github.com/project-mission/project-mission/server/internal/protocol"
)

// Clock derives world time from a fixed operator-configured UTC epoch.
type Clock struct {
	epoch  time.Time
	length time.Duration
	phases ClockConfig
}

// NewClock creates a clock that remains consistent across zones and restarts.
func NewClock(epoch time.Time, length time.Duration, phases ClockConfig) (*Clock, error) {
	if length < 20*time.Second || length%time.Millisecond != 0 || epoch.IsZero() || !(0 < phases.Dawn && phases.Dawn < phases.Day && phases.Day < phases.Dusk && phases.Dusk < phases.Night && phases.Night < 1) {
		return nil, fmt.Errorf("invalid world clock")
	}
	return &Clock{epoch: epoch, length: length, phases: phases}, nil
}

// At calculates the same world time for all observers at a given instant.
func (c *Clock) At(now time.Time) protocol.WorldTime {
	elapsed := now.Sub(c.epoch)
	day := int64(elapsed / c.length)
	remainder := elapsed % c.length
	if remainder < 0 {
		day--
		remainder += c.length
	}
	fraction := float64(remainder) / float64(c.length)
	phase := "night"
	switch {
	case fraction >= c.phases.Dusk && fraction < c.phases.Night:
		phase = "dusk"
	case fraction >= c.phases.Day && fraction < c.phases.Dusk:
		phase = "day"
	case fraction >= c.phases.Dawn && fraction < c.phases.Day:
		phase = "dawn"
	}
	return protocol.WorldTime{Day: day, Fraction: fraction, Hour: fraction * 24, Phase: phase, ServerUnixMS: now.UnixMilli(), DayLengthMS: c.length.Milliseconds()}
}

// Events returns transitions crossed since the previous tick, in chronological order.
// After a long suspension, only the current and preceding day are replayed.
func (c *Clock) Events(from, to time.Time) []string {
	if !to.After(from) {
		return nil
	}
	first, last := c.At(from).Day, c.At(to).Day
	if last-first > 1 {
		first = last - 1
	}
	var events []string
	for day := first; day <= last; day++ {
		for _, p := range []struct {
			name     string
			fraction float64
		}{{"dawn", c.phases.Dawn}, {"day", c.phases.Day}, {"dusk", c.phases.Dusk}, {"night", c.phases.Night}} {
			boundary := c.epoch.Add(time.Duration(day)*c.length + time.Duration(p.fraction*float64(c.length)))
			if boundary.After(from) && !boundary.After(to) {
				events = append(events, p.name)
			}
		}
	}
	return events
}
