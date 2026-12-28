// Package squad groups agents into small teams with shared information.
//
// A Group owns 2-5 members, assigns each a deterministic role
// (advancer/flanker/suppressor), and carries the shared battlefield facts the
// members would relay to one another: a target any member has seen becomes
// squad knowledge after a small relay delay, and at most three members attack
// one target at a time. The package never touches protocol or combat internals,
// so the host can consume it and stay zoned for unit tests.
package squad

import (
	"fmt"
	"time"
)

// Role names the part one squad member plays.
type Role uint8

const (
	// RoleAdvancer pushes the front and leads the assault.
	RoleAdvancer Role = iota
	// RoleFlanker approaches from a side angle to split target attention.
	RoleFlanker
	// RoleSuppressor keeps a target's head down with covering fire.
	RoleSuppressor
)

// String returns the stable role name for replication and debugging.
func (r Role) String() string {
	switch r {
	case RoleAdvancer:
		return "advancer"
	case RoleFlanker:
		return "flanker"
	case RoleSuppressor:
		return "suppressor"
	}
	return "unknown"
}

// Member is one squad slot bound to a live agent id.
type Member struct {
	AgentID string
	Role    Role
}

// Callout is an informational event a member would shout to the squad
// (target spotted, moving to cover, engaging). Hosts publish these to clients
// as text only; they carry no mechanical effect.
type Callout struct {
	At   time.Time
	By   string
	Text string
}

// Group is a fixed 2-5 agent team. It is owned by the host tick and never
// spawns goroutines.
type Group struct {
	ID      string
	Name    string
	Members []Member
	byID    map[string]int

	target    string // shared target id ("" when none)
	targetX   float64
	targetZ   float64
	sightedAt time.Time            // when any member last saw the shared target
	seenBy    map[string]time.Time // agent -> when it first shared the target
	attackers map[string]int       // target id -> members currently attacking it
	holdings  map[string]string    // agent id -> target id it currently attacks
	callouts  []Callout
}

// New builds a validated group without leading the members to a role.
// agentIDs must contain 2-5 unique ids; roles are assigned deterministically
// so the same roster always gets the same plan.
func New(id, name string, agentIDs []string) (*Group, error) {
	if id == "" || len(id) > 64 || name == "" || len(name) > 64 {
		return nil, fmt.Errorf("squad needs a short id and name")
	}
	if len(agentIDs) < 2 || len(agentIDs) > 5 {
		return nil, fmt.Errorf("squad needs 2-5 members, got %d", len(agentIDs))
	}
	seen := map[string]bool{}
	for _, agent := range agentIDs {
		if agent == "" || len(agent) > 64 || seen[agent] {
			return nil, fmt.Errorf("squad members must be unique non-empty ids")
		}
		seen[agent] = true
	}
	g := &Group{
		ID:        id,
		Name:      name,
		Members:   make([]Member, 0, len(agentIDs)),
		byID:      make(map[string]int, len(agentIDs)),
		seenBy:    make(map[string]time.Time, len(agentIDs)),
		attackers: make(map[string]int),
		holdings:  make(map[string]string),
	}
	for i, agent := range agentIDs {
		g.Members = append(g.Members, Member{AgentID: agent})
		g.byID[agent] = i
	}
	g.AssignRoles()
	return g, nil
}

// AssignRoles deterministically fills the member roles: at most two
// suppressors are named first, then one flanker, and the remaining member(s)
// advance. This favours a balanced fire-and-move pattern for 2-5 agents.
func (g *Group) AssignRoles() {
	n := len(g.Members)
	suppressors := 2
	if n < 3 {
		suppressors = 1
	}
	flankers := 1
	if n == 2 {
		flankers = 0
	}
	roleAt := func(i int) Role {
		switch {
		case i < suppressors:
			return RoleSuppressor
		case i < suppressors+flankers:
			return RoleFlanker
		default:
			return RoleAdvancer
		}
	}
	for i := range g.Members {
		g.Members[i].Role = roleAt(i)
	}
}

// RoleOf returns a member's assigned role, defaulting the unknown to advancer.
func (g *Group) RoleOf(agentID string) Role {
	if i, ok := g.byID[agentID]; ok {
		return g.Members[i].Role
	}
	return RoleAdvancer
}

// Recall shares a sighting with the whole squad: the target becomes squad
// knowledge after relay, and the first member to see it announces a callout.
// Members outside sight range learn the position when they next read it after
// the delay passed (the host applies the delay gate, not this pure type).
func (g *Group) Recall(agentID, targetID string, x, z float64, at time.Time) {
	i, ok := g.byID[agentID]
	if !ok {
		return
	}
	first := g.target == "" || g.sightedAt.After(at)
	g.target = targetID
	g.targetX, g.targetZ = x, z
	g.sightedAt = at
	g.seenBy[agentID] = at
	// Ignore role bookkeeping the caller does not need; only announce a report.
	if first {
		g.callouts = append(g.callouts, Callout{At: at, By: g.Members[i].AgentID, Text: "contact: " + targetID})
	}
}

// Target returns the shared squad target and its last-reported position.
func (g *Group) Target() (id string, x, z float64, at time.Time) {
	return g.target, g.targetX, g.targetZ, g.sightedAt
}

// ClearTarget drops the shared target after it is lost or dead.
func (g *Group) ClearTarget(at time.Time) {
	if g.target == "" {
		return
	}
	g.callouts = append(g.callouts, Callout{At: at, By: "", Text: "target lost"})
	g.target = ""
	g.seenBy = map[string]time.Time{}
	g.attackers = map[string]int{}
	g.holdings = map[string]string{}
}

// ClaimAttack registers a member as attacking a target and reports whether the
// squad allows it: no more than three distinct members fire at one target at
// once. The call is idempotent per member, so a member firing across many ticks
// keeps its single claim: the cap counts members, never shots.
func (g *Group) ClaimAttack(agentID, targetID string, _ time.Time) bool {
	if g.holdings[agentID] == targetID {
		return true
	}
	if g.attackers[targetID] >= 3 {
		return false
	}
	if prior := g.holdings[agentID]; prior != "" {
		if g.attackers[prior] > 0 {
			g.attackers[prior]--
		}
	}
	g.holdings[agentID] = targetID
	g.attackers[targetID]++
	return true
}

// Release ends a member's claim on a target. Idempotent.
func (g *Group) Release(agentID, targetID string) {
	if g.holdings[agentID] != targetID {
		return
	}
	if g.attackers[targetID] > 0 {
		g.attackers[targetID]--
	}
	delete(g.holdings, agentID)
}

// AttackersOf returns how many members currently engage the target.
func (g *Group) AttackersOf(targetID string) int { return g.attackers[targetID] }

// Callouts drains and returns the informational events since the last call.
func (g *Group) Callouts() []Callout {
	out := g.callouts
	g.callouts = nil
	return out
}
