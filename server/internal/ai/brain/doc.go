// Package brain is the agent state machine.
//
// Planned files (per docs/ai-design.md §4):
//
//	state.go     State type and the Idle/Patrol/Investigate/Chase/TakeCover/
//	             Attack/Reload/Flee/Dead enumeration
//	transitions.go  explicit from x event -> to table with grace times
//	brain.go     Step(agent, senses) Intent as a pure function, so a behavior
//	             tree could later replace the table without touching callers
//	debug.go     per-transition slog logging behind AI_DEBUG
//	brain_test.go  every transition plus grace-time behaviour
package brain
