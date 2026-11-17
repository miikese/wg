package world

import (
	"context"
	"sort"
	"time"

	"github.com/project-mission/project-mission/server/internal/protocol"
)

// View is a read-only copy of all zones, built by the simulation owner.
type View struct {
	Version     int                `json:"version"`
	Tick        uint64             `json:"tick"`
	Time        protocol.WorldTime `json:"time"`
	PlayerCount int                `json:"player_count"`
	Zones       []ZoneView         `json:"zones"`
}

// ZoneView includes every member regardless of gameplay interest filtering.
type ZoneView struct {
	ID         string            `json:"id"`
	Bounds     Bounds            `json:"bounds"`
	SnapshotHz int               `json:"snapshot_hz"`
	Entities   []protocol.Entity `json:"entities"`
}

// Inspect requests a copy without subscribing, joining, or changing gameplay state.
func (w *World) Inspect(ctx context.Context) (*View, error) {
	r := w.request(command{ctx: ctx, kind: "view"})
	return r.view, r.err
}

// view runs only inside the simulation goroutine.
func (w *World) view(now time.Time) *View {
	v := &View{Version: protocol.Version, Tick: w.tick, Time: w.clock.At(now), PlayerCount: len(w.active), Zones: make([]ZoneView, 0, len(w.zones))}
	for _, z := range w.zones {
		zone := ZoneView{ID: z.cfg.ID, Bounds: z.cfg.Bounds, SnapshotHz: z.cfg.SnapshotHz, Entities: make([]protocol.Entity, 0, len(z.players))}
		for _, p := range z.players {
			zone.Entities = append(zone.Entities, p.entity)
		}
		sort.Slice(zone.Entities, func(i, j int) bool { return zone.Entities[i].ID < zone.Entities[j].ID })
		v.Zones = append(v.Zones, zone)
	}
	sort.Slice(v.Zones, func(i, j int) bool { return v.Zones[i].ID < v.Zones[j].ID })
	return v
}
