package locomotion

import "math"

// TraversalRoute is authored by the server, never supplied by a client.
// Peak is the absolute foot height during the compact crossing pose.
type TraversalRoute struct {
	ID          string  `json:"id"`
	Kind        string  `json:"kind"`
	Start       Vector  `json:"start"`
	End         Vector  `json:"end"`
	StartHeight float64 `json:"start_height"`
	EndHeight   float64 `json:"end_height"`
	Peak        float64 `json:"peak"`
	Duration    float64 `json:"duration"`
}

// TraversalState is a copyable fixed-step action, included in owner/observer state.
type TraversalState struct {
	Returning bool    `json:"returning"`
	RouteID   string  `json:"route_id"`
	Elapsed   float64 `json:"elapsed"`
	From      Vector  `json:"from"`
}

func smooth(t float64) float64 { return max(0, min(1, t)) }

// Sample lifts outside the wall, crosses at a checked height, then lowers onto
// the landing. The path has no instantaneous position changes or client endpoint.
func (r TraversalRoute) Sample(s TraversalState) (Vector, float64) {
	t := max(0, min(1, s.Elapsed/r.Duration))
	if t < .25 {
		return s.From, r.StartHeight + (r.Peak-r.StartHeight)*smooth(t/.25)
	}
	if t > .75 {
		return r.End, r.Peak + (r.EndHeight-r.Peak)*smooth((t-.75)/.25)
	}
	x := smooth((t - .25) / .5)
	return Vector{X: s.From.X + (r.End.X-s.From.X)*x, Z: s.From.Z + (r.End.Z-s.From.Z)*x}, r.Peak
}

func (r TraversalRoute) Valid() bool {
	return len(r.ID) > 0 && len(r.ID) <= 128 && (r.Kind == "vault" || r.Kind == "mantle") && finiteVector(r.Start) && finiteVector(r.End) && math.Hypot(r.End.X-r.Start.X, r.End.Z-r.Start.Z) >= .5 && math.Hypot(r.End.X-r.Start.X, r.End.Z-r.Start.Z) <= 4 && finiteVector(Vector{X: r.Peak, Z: r.Duration}) && finiteVector(Vector{X: r.StartHeight, Z: r.EndHeight}) && r.StartHeight >= 0 && r.EndHeight >= 0 && r.Peak >= max(r.StartHeight, r.EndHeight) && r.Peak <= 2 && r.Duration >= .6 && r.Duration <= 2
}
