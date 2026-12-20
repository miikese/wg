// Package perception answers what an agent can currently sense.
//
// Planned files (per docs/ai-design.md §5): vision cone and line-of-sight
// raycasts against host collision geometry (never client-supplied data),
// hearing events for gunshots/explosions/sprinting with wall attenuation,
// last-known-position memory (8-12 s by profile), and the per-difficulty
// reaction delay before firing at a new target.
package perception
