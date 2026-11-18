package missions

import (
	"errors"
	"slices"
)

// GroupRules declares squad assignment, simultaneous power holds, and contribution rewards.
type GroupRules struct {
	SquadSize            int      `json:"squad_size"`
	PowerSteps           []string `json:"power_steps"`
	HoldMS               int      `json:"hold_ms"`
	HoldMSPerExtraPlayer int      `json:"hold_ms_per_extra_player"`
	ActionScore          int64    `json:"action_score"`
	HoldScorePerTick     int64    `json:"hold_score_per_tick"`
	ScoreCap             int64    `json:"score_cap"`
	XPPerScore           int64    `json:"xp_per_score"`
	CoinsPerScore        int64    `json:"coins_per_score"`
}

func (d Definition) validateGroup() error {
	g := d.Group
	if g == nil {
		for _, s := range d.Steps {
			if s.Kind == "hold" || s.Stage != "" {
				return errors.New("group mechanic without rules")
			}
		}
		return nil
	}
	if d.Type != "group" || d.Partner != nil || g.SquadSize != 4 || !slices.Equal(d.Roles, []string{"hacker", "medic", "scout", "breacher"}) || !slices.Equal(d.TimeOfDay, []string{"night"}) || d.FailConditions.TimeLimitMS != 900000 || len(g.PowerSteps) != 4 || g.HoldMS < 100 || g.HoldMS > 60000 || g.HoldMSPerExtraPlayer < 0 || g.HoldMSPerExtraPlayer > 5000 || g.ActionScore < 1 || g.ActionScore > 1000 || g.HoldScorePerTick < 1 || g.HoldScorePerTick > 100 || g.ScoreCap < 1 || g.ScoreCap > 1000000 || g.XPPerScore < 0 || g.XPPerScore > 100 || g.CoinsPerScore < 0 || g.CoinsPerScore > 100 {
		return errors.New("invalid group rules")
	}
	powers := map[string]Step{}
	for _, id := range g.PowerSteps {
		if _, ok := powers[id]; ok {
			return errors.New("duplicate power district")
		}
		found := false
		for _, s := range d.Steps {
			if s.ID == id && s.Kind == "hold" && s.Stage == "power" && len(s.Dependencies) == 0 && slices.Equal(s.Roles, d.Roles) {
				for _, other := range powers {
					if distance(s.Position, other.Position) <= s.Radius+other.Radius {
						return errors.New("overlapping power districts")
					}
				}
				powers[id] = s
				found = true
			}
		}
		if !found {
			return errors.New("invalid power district")
		}
	}
	hasEscape, roles := false, map[string]bool{}
	for _, s := range d.Steps {
		switch s.Stage {
		case "power":
			if _, ok := powers[s.ID]; !ok {
				return errors.New("unknown power step")
			}
		case "breach":
			if s.Kind != "interact" || len(s.Roles) != 1 {
				return errors.New("invalid breach task")
			}
			roles[s.Roles[0]] = true
		case "escape":
			if s.Kind != "reach" || !slices.Equal(s.Roles, d.Roles) {
				return errors.New("invalid extraction")
			}
			hasEscape = true
		default:
			return errors.New("invalid group stage")
		}
	}
	// Every non-power step must depend transitively on every district, and extraction on every breach task.
	var depends func(Step, string) bool
	depends = func(s Step, id string) bool {
		for _, dep := range s.Dependencies {
			if dep == id {
				return true
			}
			for _, candidate := range d.Steps {
				if candidate.ID == dep && depends(candidate, id) {
					return true
				}
			}
		}
		return false
	}
	for _, s := range d.Steps {
		if s.Stage == "power" {
			continue
		}
		for id := range powers {
			if !depends(s, id) {
				return errors.New("power barrier bypass")
			}
		}
		if s.Stage == "escape" {
			for _, task := range d.Steps {
				if task.Stage == "breach" && !depends(s, task.ID) {
					return errors.New("vault barrier bypass")
				}
			}
		}
	}
	if !hasEscape || len(roles) != 4 {
		return errors.New("missing group role or extraction")
	}
	return nil
}
