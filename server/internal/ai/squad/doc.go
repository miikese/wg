// Package squad groups agents into small teams with shared information.
//
// Planned files (per docs/ai-design.md §8): groups of 2-5, role assignment
// (suppressor, flanker, advancer), a cap of at most 3 agents attacking one
// target, shared target memory with delay, and callout events published to
// clients as informational text only.
package squad
