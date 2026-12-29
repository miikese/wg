// Package host wires the pure ai sub-packages (brain, perception, combat,
// config) into a single fixed-rate tick that a simulation owner — a mission
// instance or a world zone — drives.
//
// The owner stays authoritative: this package only decides what an agent
// wants (where to walk, whether to fire, where to aim). The owner resolves
// collision and ballistics through its own combat path and writes true
// positions back with SetPosition, so a wall can never give an agent a free
// shot or a bad one. The engine adds no goroutines and trusts nothing from
// clients.
package host

import (
	"fmt"
	"math"
	"time"

	"github.com/project-mission/project-mission/server/internal/ai/brain"
	"github.com/project-mission/project-mission/server/internal/ai/combat"
	"github.com/project-mission/project-mission/server/internal/ai/config"
	"github.com/project-mission/project-mission/server/internal/ai/perception"
	"github.com/project-mission/project-mission/server/internal/ai/squad"
)

// Point is a horizontal world-space position used for patrol routes.
type Point struct {
	X, Z float64
}

// Agent is one live, server-owned actor. Exported fields marked "owner-write"
// are set by the simulation owner after each Step; the rest are owned here.
type Agent struct {
	ID          string
	Name        string
	Kind        string // "guard" engages hostiles, "civilian" flees them.
	X, Z        float64
	Yaw         float64
	Health, Max int

	Brain   *brain.Brain
	Fire    combat.FireState
	Profile config.Profile
	Weapon  *combat.Weapon // guard weapon stats; nil for unarmed civilians
	Engage  float64        // stand-and-fire range in metres
	Route   []Point        // content-authored patrol waypoints

	// Per-tick intent, consumed by the owner after Step returns.
	Moving           bool
	MoveX, MoveZ     float64 // unit horizontal direction when Moving
	Speed            float64 // desired metres/second the owner applies
	Firing           bool
	AimYaw, AimPitch float64
	State            string // latest FSM state name, for replication

	// Internal decision state; do not touch from the owner.
	Target         string
	Shots          uint64 // cartridge count, deterministic seed for spread
	hasKnown       bool
	knownX, knownZ float64
	knownAt        time.Time
	reactionID     string
	reactionAt     time.Time
	routeIdx       int
	memories       perception.Memories

	// Escalation state. UnderFireUntil arms while a hostile shot recently passed
	// through this agent (the owner sets it when a shot impacts or nears the
	// agent); the FSM uses it to seek cover. AlertUntil arms when the agent
	// raises the alarm (a squadmate sighting or an in-zone trigger); while set,
	// the owner's spawner may summon reinforcements at the entry points.
	UnderFireUntil time.Time
	AlertUntil     time.Time
	Alarmed        bool   // raised (or received) an alarm this escalation
	Cover          *Point // chosen cover point; nil while not seeking cover
	coverSource    Point  // the threat position the cover point shields from
}

// SetPosition lets the owner write the collision-clamped position back so the
// next tick decides from true geometry, never a pre-collision estimate.
func (a *Agent) SetPosition(x, z float64) { a.X, a.Z = x, z }

// StartRecall asks the agent to investigate a recent observations position.
func (a *Agent) StartRecall(x, z float64, now time.Time) {
	a.hasKnown = true
	a.knownX, a.knownZ, a.knownAt = x, z, now
}

// MarkUnderFire arms the suppression window: while it lasts, the agent's FSM
// will prefer cover over open attack. The shot origin (sx, sz) is remembered as
// a known threat, mirroring how a soldier locates incoming fire even without a
// clear sightline. now is the wall clock of the shot.
func (a *Agent) MarkUnderFire(now time.Time, duration time.Duration, sx, sz float64) {
	if a.UnderFireUntil.Before(now.Add(duration)) {
		a.UnderFireUntil = now.Add(duration)
	}
	a.hasKnown = true
	a.knownX, a.knownZ, a.knownAt = sx, sz, now
}

// RaiseAlarm arms the escalation window and marks this agent as the alarm
// source. The owner filters these agents to summon reinforcements once.
func (a *Agent) RaiseAlarm(now time.Time, duration time.Duration) {
	a.AlertUntil = now.Add(duration)
	a.Alarmed = true
}

// Host carries the narrow service surfaces the owner supplies, so this package
// stays free of world/combat imports.
type Host struct {
	// LOS reports whether the horizontal segment is unobstructed by geometry.
	LOS func(ax, az, bx, bz float64) bool
	// Occupied reports whether the point is inside blocking geometry (agent
	// clearance). When nil, agents move in straight lines.
	Occupied func(x, z float64) bool
	// OnFire is called when an agent's shot passes cadence and magazine checks.
	// The owner resolves ballistics through its authoritative combat path using
	// the agent's position, AimYaw and AimPitch. The cartridge is consumed
	// inside Step so the next decision sees the new magazine.
	OnFire func(a *Agent)
}

// DefaultProfile returns the built-in difficulty profile with the given id,
// falling back to normal when unknown so legacy content stays playable.
func DefaultProfile(id string) config.Profile {
	if id == "" {
		id = "normal"
	}
	for _, p := range config.Defaults {
		if p.ID == id {
			return p
		}
	}
	for _, p := range config.Defaults {
		if p.ID == "normal" {
			return p
		}
	}
	return config.Defaults[0]
}

// System advances a population on one fixed tick.
type System struct {
	agents  map[string]*Agent
	host    Host
	now     time.Time
	groups  map[string]*squad.Group
	groupOf map[string]*squad.Group // agent id -> its group (nil when solo)
}

// NewSystem builds an engine calling the provided narrow services.
func NewSystem(host Host) *System {
	return &System{agents: make(map[string]*Agent), host: host, groups: make(map[string]*squad.Group), groupOf: make(map[string]*squad.Group)}
}

// AddGroup registers a validated squad and maps its members to it. A member
// already in a group is rejected so one agent never coordinates two squads.
func (s *System) AddGroup(g *squad.Group) error {
	if _, exists := s.groups[g.ID]; exists {
		return fmt.Errorf("squad %q already registered", g.ID)
	}
	for _, m := range g.Members {
		if s.groupOf[m.AgentID] != nil {
			return fmt.Errorf("agent %q already in a squad", m.AgentID)
		}
	}
	s.groups[g.ID] = g
	for _, m := range g.Members {
		s.groupOf[m.AgentID] = g
	}
	return nil
}

// RemoveGroup drops a squad and unassigns its members.
func (s *System) RemoveGroup(id string) {
	g := s.groups[id]
	if g == nil {
		return
	}
	for _, m := range g.Members {
		delete(s.groupOf, m.AgentID)
	}
	delete(s.groups, id)
}

// GroupOf returns the squad an agent belongs to, or nil.
func (s *System) GroupOf(agentID string) *squad.Group { return s.groupOf[agentID] }

// ShareTarget relays a member's sighting to its squad so members who cannot
// see the target can still act on shared knowledge.
func (s *System) ShareTarget(agentID, targetID string, x, z float64, at time.Time) {
	if g := s.groupOf[agentID]; g != nil {
		g.Recall(agentID, targetID, x, z, at)
	}
}

// Add registers a live agent; Profile and Weapon must be set before the first
// Step. A guard's magazine is primed from its weapon here.
func (s *System) Add(a *Agent) {
	if a.Brain == nil {
		a.Brain = brain.New()
	}
	if a.memories == nil {
		a.memories = perception.Memories{}
	}
	if a.Weapon != nil {
		a.Fire.Init(a.Weapon)
	}
	s.agents[a.ID] = a
}

// Remove drops an agent by id and returns it, or nil.
func (s *System) Remove(id string) *Agent {
	a, ok := s.agents[id]
	if !ok {
		return nil
	}
	delete(s.agents, id)
	return a
}

// Agent returns a live agent by id, or nil.
func (s *System) Agent(id string) *Agent { return s.agents[id] }

// Agents returns the live population in no particular order.
func (s *System) Agents() []*Agent {
	all := make([]*Agent, 0, len(s.agents))
	for _, a := range s.agents {
		all = append(all, a)
	}
	return all
}

// Step advances every agent one fixed dt. hostiles are server-derived
// perception targets (the player entity), noises are server-authored gunshots.
// Dead hostiles must be filtered by the caller before Step.
func (s *System) Step(now time.Time, dt float64, hostiles []perception.Target, noises []perception.Noise) {
	s.now = now
	for _, a := range s.Agents() {
		if a.Health <= 0 {
			a.State, a.Moving, a.Firing = "dead", false, false
			a.MoveX, a.MoveZ = 0, 0
			continue
		}
		a.Fire.Refresh(now, a.Weapon)
		a.Moving, a.Firing = false, false
		a.MoveX, a.MoveZ = 0, 0

		vis, visD := s.sense(a, hostiles, now)
		gunfire := s.heardGunfire(a, noises)

		in := brain.Input{
			Gunfire:    gunfire,
			HasRoute:   len(a.Route) > 0,
			Aggressive: a.Kind == "guard",
			HealthFrac: float64(a.Health) / float64(a.Max),
			LastKnown:  a.hasKnown && now.Sub(a.knownAt) <= a.Profile.Memory,
			UnderFire:  !a.UnderFireUntil.IsZero() && now.Before(a.UnderFireUntil),
			Alarm:      !a.AlertUntil.IsZero() && now.Before(a.AlertUntil),
		}
		if vis != nil {
			in.HostileRange = visD
		}
		state := a.Brain.Step(now, in)
		a.State = state.String()

		switch state {
		case brain.Dead:
			continue
		case brain.Idle:
			// Resting: stand still and keep the current facing.
		case brain.Flee:
			if vis != nil {
				s.steer(a, a.X-vis.X, a.Z-vis.Z, a.Profile.Speed*1.2)
			}
		case brain.TakeCover:
			s.takeCover(a, vis, visD, now, dt)
		case brain.Attack:
			if vis == nil {
				if a.hasKnown {
					s.steer(a, a.knownX-a.X, a.knownZ-a.Z, a.Profile.Speed*1.1)
				}
				break
			}
			a.aimAt(vis.X, vis.Z)
			if visD > a.Engage {
				s.steer(a, vis.X-a.X, vis.Z-a.Z, a.Profile.Speed*1.25)
			} else {
				a.Moving = false
			}
			if visD <= a.weaponRange() {
				s.decideFire(a, now, visD, vis)
			}
		case brain.Chase:
			x, z := a.knownX, a.knownZ
			if vis != nil {
				x, z = vis.X, vis.Z
			}
			s.steer(a, x-a.X, z-a.Z, a.Profile.Speed*1.3)
			if vis != nil {
				a.aimAt(x, z)
			}
		case brain.Investigate:
			if !a.hasKnown {
				break
			}
			s.steer(a, a.knownX-a.X, a.knownZ-a.Z, a.Profile.Speed)
			if math.Hypot(a.knownX-a.X, a.knownZ-a.Z) <= a.Profile.Speed*dt+.05 {
				a.hasKnown = false
			}
		case brain.Patrol:
			if len(a.Route) == 0 {
				break
			}
			wp := a.Route[a.routeIdx]
			s.steer(a, wp.X-a.X, wp.Z-a.Z, a.Profile.Speed*.7)
			if math.Hypot(wp.X-a.X, wp.Z-a.Z) <= .5 {
				a.routeIdx = (a.routeIdx + 1) % len(a.Route)
			}
		}

		// Integrate the intent into a new position. The owner may override by
		// writing SetPosition after Step; without one, the engine applies
		// straight-line movement with an optional obstacle callback clamping
		// agent motion out of geometry.
		if a.Moving {
			dx, dz := a.MoveX, a.MoveZ
			step := a.Speed * dt
			nx, nz := a.X+dx*step, a.Z+dz*step
			if s.host.Occupied == nil || !s.host.Occupied(nx, nz) {
				a.X, a.Z = nx, nz
			}
		}
	}
}

// sense finds the nearest visible hostile, records a fresh memory, and returns
// it with its distance.
func (s *System) sense(a *Agent, hostiles []perception.Target, now time.Time) (*perception.Target, float64) {
	los := s.host.LOS
	if los == nil {
		los = func(float64, float64, float64, float64) bool { return true }
	}
	var vis *perception.Target
	var visD float64
	for i := range hostiles {
		h := hostiles[i]
		if !perception.Visible(a.X, a.Z, a.Yaw, a.Profile.VisionCone/2, a.Profile.VisionRange, h, los) {
			continue
		}
		d := distance(a.X, a.Z, h.X, h.Z)
		if vis == nil || d < visD {
			vis, visD = &hostiles[i], d
		}
	}
	if vis != nil {
		if vis.ID != a.Target && a.Target != "" {
			if g := s.groupOf[a.ID]; g != nil {
				g.Release(a.ID, a.Target)
			}
		}
		a.memories.Remember(now, *vis)
		a.Target = vis.ID
		a.hasKnown = true
		a.knownX, a.knownZ, a.knownAt = vis.X, vis.Z, now
		s.ShareTarget(a.ID, vis.ID, vis.X, vis.Z, now)
	} else {
		if a.Target != "" {
			if g := s.groupOf[a.ID]; g != nil {
				g.Release(a.ID, a.Target)
			}
			a.Target = ""
		}
		// Blind but in a squad: act on a squadmate's relayed sighting within the
		// profile memory window (the §8 short-delay relay). This makes the whole
		// group converge on one perceived player instead of every member re-seeing
		// it independently.
		if g := s.groupOf[a.ID]; g != nil {
			if tid, tx, tz, tat := g.Target(); tid != "" && now.Sub(tat) <= a.Profile.Memory {
				a.memories.Remember(now, perception.Target{ID: tid, X: tx, Z: tz})
				a.Target = tid
				a.hasKnown = true
				a.knownX, a.knownZ, a.knownAt = tx, tz, tat
			}
		}
	}
	a.memories.Forget(now, a.Profile.Memory)
	return vis, visD
}

// heardGunfire reports whether any current gunshot is within the profile's
// hearing range of the agent (bounded by the noise's own radius). Noises the
// owner passes are already server-authored for this tick; future noises are
// skipped so a stale event cannot be heard.
func (s *System) heardGunfire(a *Agent, noises []perception.Noise) bool {
	for _, n := range noises {
		if n.At.After(s.now) {
			continue
		}
		if distance(a.X, a.Z, n.X, n.Z) <= min(a.Profile.Hearing, n.Radius) {
			return true
		}
	}
	return false
}

func (a *Agent) weaponRange() float64 {
	if a.Weapon == nil {
		return 0
	}
	return a.Weapon.Range
}

// aimAt points the agent at an absolute world position. Eye height is 1.5 m
// above ground; the chest hit box sits at ~1.0 m, matching the authoritative
// combat model used for player shots.
func (a *Agent) aimAt(x, z float64) {
	dx, dz := x-a.X, z-a.Z
	d := math.Hypot(dx, dz)
	if d < 1e-9 {
		return
	}
	a.Yaw = math.Atan2(-dx, -dz)
	a.AimYaw = a.Yaw
	a.AimPitch = math.Atan2(-.5, d)
}

// decideFire applies the profile reaction delay once per new target, then the
// weapon's cadence/magazine discipline and accuracy. A legal shot notifies the
// owner and consumes one cartridge so the next tick reflects the new mag.
func (s *System) decideFire(a *Agent, now time.Time, visD float64, vis *perception.Target) {
	if a.reactionID != vis.ID {
		a.reactionID = vis.ID
		a.reactionAt = now
	}
	if now.Sub(a.reactionAt) < a.Profile.Reaction {
		return
	}
	w := a.Weapon
	if w == nil {
		return
	}
	// Squad fire discipline: at most three members engage one target. A member
	// inside the cap claims the target for this shot; a full squad holds fire so
	// the target never takes fire from every gun at once.
	if g := s.groupOf[a.ID]; g != nil && vis != nil && !g.ClaimAttack(a.ID, vis.ID, now) {
		a.Firing = false
		return
	}
	if a.Fire.NeedsReload(w) {
		a.Fire.StartReload(now, w)
		a.Firing = false
		return
	}
	if !a.Fire.CanShoot(now, w) {
		return
	}
	spread := combat.Spread(a.Profile.Accuracy, visD, vis.Moving)
	if spread > 0 {
		seed := float64(a.Shots) * 2.399963229728653
		a.AimYaw += math.Sin(seed) * spread
		a.AimPitch += math.Cos(seed*1.7) * spread
	}
	a.Fire.Track(now, w)
	a.Shots++
	a.Firing = true
	if s.host.OnFire != nil {
		s.host.OnFire(a)
	}
}

// steer points the walk intent at a horizontal displacement and flags the
// agent as moving.
func (s *System) steer(a *Agent, dx, dz, speed float64) {
	d := math.Hypot(dx, dz)
	if d < 1e-9 {
		a.Moving = false
		return
	}
	a.Moving = true
	a.MoveX, a.MoveZ = dx/d, dz/d
	a.Speed = speed
	a.Yaw = math.Atan2(-dx, -dz)
}

func distance(ax, az, bx, bz float64) float64 { return math.Hypot(ax-bx, az-bz) }

// takeCover runs the FSM's cover behaviour. The agent selects a nearby point
// whose line to the threat is blocked by geometry, walks there, and then peek
// fires from inside cover. At critical health it backs away from the threat.
// The owner supplies Occupied/LOS so a cover point can never be inside a wall
// or leave the agent with an unblocked sightline to the shooter.
func (s *System) takeCover(a *Agent, vis *perception.Target, visD float64, now time.Time, _ float64) {
	// Threat position: prefer the visible hostile, else the last known spot.
	var threat perception.Target
	switch {
	case vis != nil:
		threat = *vis
	case a.hasKnown:
		threat = perception.Target{ID: a.Target, X: a.knownX, Z: a.knownZ}
	default:
		return
	}
	// (Re)select cover against this threat when we have none or the source moved.
	if a.Cover == nil || !samePoint(a.coverSource, threat.X, threat.Z) {
		if pt, ok := s.findCover(a, threat.X, threat.Z); ok {
			a.Cover, a.coverSource = &pt, Point{X: threat.X, Z: threat.Z}
		} else {
			// No cover reachable: fall back to a straight retreat and keep aiming.
			s.steer(a, a.X-threat.X, a.Z-threat.Z, a.Profile.Speed)
		}
	}
	if a.Cover == nil {
		return
	}
	// At cover: hold position, face and peek-fire at the threat. We only
	// squeeze the trigger with a live sightline: a hidden guard reloads,
	// peers, and waits rather than firing blind through the wall.
	switch {
	case a.Health <= int(float64(a.Max)*.35):
		// In extremis, back away from the cover along the threat->cover line.
		c := *a.Cover
		away := s.retreat(c, threat.X, threat.Z)
		s.steer(a, away.X, away.Z, a.Profile.Speed*.9)
	case distance(a.X, a.Z, a.Cover.X, a.Cover.Z) > .5:
		// Walk to cover first; face it while moving.
		c := *a.Cover
		s.steer(a, c.X-a.X, c.Z-a.Z, a.Profile.Speed*1.4)
	default:
		a.Moving = false
		a.aimAt(threat.X, threat.Z)
		if vis != nil && visD <= a.weaponRange() {
			s.decideFire(a, now, visD, vis)
		}
	}
}

// retreat returns a point half a metre behind cover along the line from the
// threat, so a wounded agent tucks deeper behind the obstacle instead of
// crouching into the open.
func (s *System) retreat(cover Point, tx, tz float64) Point {
	dx, dz := cover.X-tx, cover.Z-tz
	d := math.Hypot(dx, dz)
	if d < 1e-9 {
		return cover
	}
	return Point{X: cover.X + dx/d*.5, Z: cover.Z + dz/d*.5}
}

// findCover scans a small ring of candidate points around the agent and returns
// the nearest one that is walkable and hides the agent from the threat: the
// threat-to-candidate segment must be blocked by geometry (LOS reports false),
// so the candidate is on the far side of an obstacle from the shooter. The
// owner supplies Occupied so cover cannot sit inside geometry.
func (s *System) findCover(a *Agent, tx, tz float64) (Point, bool) {
	los := s.host.LOS
	if los == nil {
		los = func(float64, float64, float64, float64) bool { return true }
	}
	occupied := s.host.Occupied
	if occupied == nil {
		occupied = func(float64, float64) bool { return false }
	}
	// A small set of candidate offsets: denser near the agent, wider behind it.
	for radius := 1.0; radius <= 8.0; radius += 1.0 {
		for step := 0; step < 16; step++ {
			ang := float64(step) / 16 * 2 * math.Pi
			x, z := a.X+math.Cos(ang)*radius, a.Z+math.Sin(ang)*radius
			if occupied(x, z) {
				continue
			}
			// Cover means the segment threat->candidate is obstructed (LOS false):
			// the candidate is hidden behind geometry from the shooter. An unblocked
			// line (LOS true) means the point is exposed, so skip it.
			if los(tx, tz, x, z) {
				continue
			}
			return Point{X: x, Z: z}, true
		}
	}
	return Point{}, false
}

func samePoint(src Point, x, z float64) bool {
	return math.Abs(src.X-x) < .05 && math.Abs(src.Z-z) < .05
}
