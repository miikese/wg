// Package combat implements server-side AI fighting behaviour.
//
// Planned files (per docs/ai-design.md §7): cover-point selection near a
// target, peek/burst cycles, reload behind cover, low-HP retreat, and the
// accuracy model (spread by distance, movement and difficulty, capped below
// perfect aim with a clamped turn rate). Weapon stats come from the same
// content definitions players use; damage flows through the authoritative
// combat path.
package combat
