package missions

import (
	"github.com/project-mission/project-mission/server/internal/locomotion"
	"github.com/project-mission/project-mission/server/internal/protocol"
)

// Mission zones currently declare only bounds; all instance kinds use this one
// fixed-step integration path. Collision content must precede vertical traversal.
func advanceMovement(z Zone, p protocol.Vector, state locomotion.State, move protocol.Vector, intent *locomotion.Intent, flight locomotion.Flight, lease bool) (protocol.Vector, locomotion.State) {
	state = z.Movement.Advance(state, locomotion.Vector{X: move.X, Z: move.Z}, intent, z.Speed, tickInterval.Seconds(), flight.Height == 0, lease)
	next := protocol.Vector{X: max(z.Bounds.Min.X, min(z.Bounds.Max.X, p.X+state.Velocity.X*tickInterval.Seconds())), Z: max(z.Bounds.Min.Z, min(z.Bounds.Max.Z, p.Z+state.Velocity.Z*tickInterval.Seconds()))}
	state.Velocity = locomotion.Vector{X: (next.X - p.X) / tickInterval.Seconds(), Z: (next.Z - p.Z) / tickInterval.Seconds()}
	return next, state
}
