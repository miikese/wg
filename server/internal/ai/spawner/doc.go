// Package spawner creates and removes agents from mission content.
//
// Planned files (per docs/ai-design.md §10): wave and trigger definitions
// from content/ai/spawns/*.json, agent types (rifleman, scout, heavy, sniper,
// boss with HP phases), patrol routes, alert triggers, and despawn rules for
// agents far from every player. It migrates the mission GuardDefinition
// content in server/internal/missions/encounter.go.
package spawner
