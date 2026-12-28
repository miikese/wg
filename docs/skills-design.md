# Skills & Progression — design

Server-authoritative, content-driven player progression. Every value a player
perceives as "my skill" is a bounded, validated multiplier or additive derived
from content and persisted server-side. No client ever asserts XP, levels, or
skill ownership.

## 1. XP, levels, points

- **XP** is granted only by server-validated actions (mission settlement, score
  in group ops, arena eliminations). The grant point is the authoritative
  settlement transaction (`server/internal/missions/service.go`), never the
  client.
- **Level** is derived from cumulative XP by a fixed curve (see
  `server/internal/skills/skills.go` `LevelFromXP`). Level 1 at 0 XP; each
  further level costs 120 × level more than the last.
- **Skill points**: one per level, spent to purchase individual skill ranks.
  Unspent points carry forward.

## 2. Skill tree (content/skills.json)

Three categories, each skill has `max_level`, an `unlock_level` (player level
required to buy the first rank), an `effect` (which stat it touches) and a
`per_level` value.

| Skill | Category | Effect | Per level | Max |
| --- | --- | --- | --- | --- |
| Steady Hands | combat | aim spread × (1 − .03·rank) | −3% | 5 |
| Quick Hands | combat | switch/reload × (1 − .04·rank) | −4% | 5 |
| Margin of Life | combat | +6 max HP per rank | +6 | 5 |
| Spring Step | mobility | movement speed × (1 + .02·rank) | +2% | 5 |
| Stamina Reserve | mobility | +10 max stamina per rank | +10 | 5 |
| Silent Step | mobility | noise radius × (1 − .10·rank) | −10% | 3 |
| Lucky Pickup | utility | mission coins × (1 + .05·rank) | +5% | 5 |
| Hasty Recovery | utility | health regen × (1 + .15·rank) | +15% | 3 |
| Ghost Running | utility | heat decay × (1 − .10·rank) | −10% | 3 |

Penalty effects (spread, switch/reload, noise, heat decay) are clamped so a
rank can never drive a stat to zero: floor 0.35×. Additive effects (HP,
stamina) are unclamped but bounded by max rank.

## 3. Enforcement

- Effects are looked up by `tree.EffectValue(effect, progression)` and applied
  in the authoritative sim (combat spread, locomotion speeds, mission drops).
- Skills are **not** equipment: there is no slot, no toggling mid-activity, no
  client state. Progression is one immutable record per account, updated
  transactionally with reward settlement.
- Purchasing a rank consumes a skill point and is validated against `max_level`
  and `unlock_level`; `CanRank`/`RankUp` enforce all bounds and are unit-tested.

## 4. Roadmap

- [x] Content catalog (content/skills.json) + strict loader
- [x] `server/internal/skills`: XP curve, level, points, CanRank/RankUp, EffectValue
- [x] Persist Progression per account (PostgreSQL migration + account store)
- [x] Grant XP at settlement (missions service + level recompute)
- [ ] Apply effects in combat/movement dispatch
- [ ] Client skills panel (read-only view of owned ranks)
