// Package ai hosts the server-authoritative enemy AI subsystem.
//
// Design: docs/ai-design.md. Classic game AI only (FSM, A*, line of sight);
// no machine learning or LLMs are used for combat. Clients render AI from
// snapshots and never make decisions.
//
// Layout (one-way dependencies, hosts wire them):
//
//	config       difficulty profiles and tunables from content JSON
//	perception   vision cone, line of sight, hearing, target memory
//	navigation   nav grid, A* with caching, smoothing, stuck detection
//	brain        finite state machine over perception senses -> Intent
//	combat       cover, burst fire, spread/accuracy, reload and retreat
//	squad        groups of 2-5, roles, attacker cap, callout events
//	spawner      wave/trigger JSON, agent types, despawn rules
//
// The subsystem adds no goroutines of its own beyond a bounded pathfinding
// worker pool: the host loop (a mission instance or the world zone) calls the
// system's fixed-rate tick (default 15 Hz, configurable). Agents are plain
// data; all state is server-owned and replicated through protocol.Entity.
package ai
