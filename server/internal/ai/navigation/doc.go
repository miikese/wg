// Package navigation plans and follows paths for agents.
//
// Planned files (per docs/ai-design.md §6): walkable nav grid (derived from
// server collision first, Godot map export later), A* with request coalescing
// and path caching, string-pull smoothing, separation steering between
// agents, and stuck detection that repaths after 2 s without progress. Path
// computation runs on a bounded worker pool with a per-tick budget.
package navigation
