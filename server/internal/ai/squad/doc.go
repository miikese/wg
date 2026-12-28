// Package squad groups agents into small teams with shared information
// (docs/ai-design.md §8): groups of 2-5, deterministic role assignment
// (suppressor, flanker, advancer), a cap of at most 3 agents attacking one
// target, shared target knowledge relayed between members, and callout events
// published to clients as informational text only.
package squad
