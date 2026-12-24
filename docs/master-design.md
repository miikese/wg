# Project Mission — Master Game Design Document

> Single source of truth for the game's creative vision, systems, and narrative.
> Keep in sync with `docs/art-bible.md` (visual language) and `docs/ai-design.md`
> (combat AI). All systems named here are implemented in the Go server and
> read content from `/content` — never hardcode stats or story text in code.

## 1. Identity

**Genre** — open-world, mission-based multiplayer third/first-person action with
a strong single-player-shaped story layer, plus squad co-op and competitive
arena modes.

**Pillars** (what every feature must serve, ranked):
1. **You are the asset.** The city hears you. Movement is traversal-priority:
   parkour, mantles, climbing and safehouse escapes feel as good as gunplay.
2. **Authority is the point.** A small crew of runners vs. an organized city. One
   wrong drop means law, gangs and corporations converge. Tension scales with
   heat, not raw bullet sponge.
3. **Hands on the wheel.** Every stat that matters — weapon, vehicle, wardrobe,
   home — is bought, tuned and equipped by the player. The server enforces it;
   the player owns it.
4. **A city that listens.** Persistent day/night, weather, radio, weather-driven
   NPC schedules, and AI that plays fair but thinks.

## 2. Setting & tone

A fictional coastal city — **Meridian Bay** — a warm, semitropical metropolis
(modeled on a fictional fusion of Miami/Los Cabos/Seoul waterfront). Day is
vibrant tourist walkways, night is neon-lit underworld commerce. The tone is
heist-flick glamour with grounded stakes: **modern thriller, not fantasy** — no
superpowers, no zombies, no science fiction beyond a lightly-futuristic AR
polymer aesthetic consistent with the existing operator design.

## 3. Story

### 3.1 Premise

Twenty years after the collapse of the city's old transit unions, Meridian Bay is
run by three powers: the **Meridian Public Trust** (city government + police + a
private security firm called **Veridian**), the **Uptown Families** (three
organized crime families who own the waterfront), and the **Harbor Syndicate**
(a faceless smuggling collective that works all of them). The player is a
just-released-inB trial runner — a courier franchisee — hired by **Masie**, a
retired fixer who runs a dive **tattoo parlor / dispatch office** on the north
docks.

### 3.2 Core conflict

Veridian corporate security is quietly building a private network that replaces
the city's public infrastructure — de facto control of transport, power, and
cameras — via a project called **WATERSHED**. Masie once helped build WATERSHED
as a fixer; she now pulls the player into a string of "simple" jobs that keep
digging into what it actually is. The player's choices (which family to help,
whether to torch a yacht, whether to hand evidence to the Trust or to the
Syndicate) shape which ending they get across the three-act arc.

### 3.3 Character

- **Player (The Runner)** — silent protagonist; personality expressed by choice
  of crew jobs and wardrobe.
- **Masie Vex** — dispatcher, ex-fixer, motherly-confident, chain-smoking over a
  tattoo parlor. The player's moral compass and briefcase-finder.
- **Dassel (Kestrel)** — Veridian security analyst who defects. Cold, precise,
  leaks WATERSHED plans only if the player proves trustworthy.
- **The Families** — three boss packages (Lambik, Beshoy, Odessa) each offering
  loyalty missions in week 2+.

### 3.4 Three-act structure (implementation roadmap)

| Act | Name | Core beats | Gameplay anchors |
| --- | --- | --- | --- |
| I | **Fresh Ink** | Masie's first jobs; learn traversal, driving, gunplay; meet Dassel | Tutorial missions converge on real heat from a Vyrdian guard, low police |
| II | **WATERSHED** | Build a crew; each family arc gives a fragment; infer the network's true purpose | Partner + group ops, growing wanted level, hostile families |
| III | **High Tide** | A heist that could end WATERSHED or finish it | Score-generated ending variants, high-poly finale, credits |

Each act maps to a content package: `content/missions/act_i/*.json` (see §6).

## 4. World design

### 4.1 Districts (authoritative layout)

The world coordinate system: origin at hub plaza, +x east, +z south (matching
`content/world.json` roads). Hub is the social center; the arenas and mission
zones sit on the south side; the residential/clothing quarter on the west.
_(Full district map and point-of-interest table live in `docs/art-bible.md`
§World; this doc keeps the standard.)_

### 4.2 Day/night & schedule

- Server clock drives a 24 h cycle (`content/world.json#clock`); env-driven
  season/temperature can shift it.
- NPCs follow a data-driven schedule: shops open/close, guards shift-change at
  dawn/dusk, pedestrians denser by day, criminals more visible after dark.
- AI perception is affected by light level (see `ai-design.md` §vision).

### 4.3 Weather

- Planned: 4 preset weathers (clear/overcast/rain/storm) configurable per zone,
  always server-authoritative; rain reduces hearing radius and vision, increases
  police timer slightly, NPC shelter.

## 5. Systems

### 5.1 Skills & progression

Content-driven skill tree (`content/skills.json`) — see `docs/skills-design.md`.
Server-authoritative: XP is granted only by server-validated actions (missions,
objective completions, kills in arena), stored in PostgreSQL, applied as
bounded multipliers to content-defined stats. No client trusts any "level up".

### 5.2 Weapons & loadouts

- 13 weapons across 7 classes today (see `world.json#training.weapons`);
  roadmap adds per-class variants (SMG PDW, marksman DMR, extended shotgun).
- Attachment system verified server-side; weapon suitability per mission may be
  gated by progress.
- Skins (§5.4) applied per-slot; weapon camos planned as content items.

### 5.3 Vehicles (roadmap — V1 not yet in scope)

Two categories: personal (owned, GPS-listed, garage) and mission vehicles
(spawned per objective). Physics server-authoritative; only inputs from clients.

### 5.4 Wardrobe & skins

`content/items.json#skins` + `docs/skills-design.md` list cosmetic outfit and
skin slots (head/top/bottom/shoes/accessory/full-skin). All skins are data items;
equip is validated by `server/internal/wardrobe`. Skins never affect gameplay
stats (authoritative enforcement).

### 5.5 NPCs & AI

Driven by `server/internal/ai` (FSM, perception, navigation, combat, squads).
See `docs/ai-design.md`. Enemy archetypes (guard, civilian, drone, family
soldier) referenced from content JSON, never hardcoded.

### 5.6 Missions & rewards

Content-driven missions (`content/missions/*.json`), each with roles, steps,
objectives, fail conditions, and rewards (xp/coins/items). Steps can be
`interact`, `reach`, `eliminate`, `escort`, `timed`, `stealth` (planned);
progress is server-authoritative.

### 5.7 Economy

Coins earned from missions/arena, spent in stores (clothing, weapon, garage).
Server enforces minting through validated actions only — no client-asserted
currency. Prices and drops live in content JSON.

### 5.8 Social

Friends, parties, chat, families (crews) with shared home base. Match
creation/join, scoreboard, results (roadmap). No client-controlled team
composition; server assigns to families/parties.

## 6. Content roadmap

| Package | Contents | Status |
| --- | --- | --- |
| `content/missions/act_i` | Tutorial + low-heat solo missions, 8 beats | 1/8 authored (base missions exist) |
| `content/missions/act_ii` | Partner + group ops, family arcs | 0/6 |
| `content/missions/act_iii` | Heist + endings | 0/3 |
| `content/skills.json` | Skill tree | draft in `docs/skills-design.md` |
| `content/weapons/` | Per-class variants + camos | variants in roadmap |
| `content/items.json#skins` | Cosmetic skins | draft items in place; expand |

The full detailed design for skills, story beats, and AI-preset waves lives in
the companion docs; this file is the canonical umbrella.

## 7. Quality bar

- Every system: Go unit + integration test; protocol documented
  (`docs/protocol.md`); content JSON validated; small conventional commits.
- Performance: target ≤ 10% of one core for 30 AI agents; server authoritative
  at all times; no client-trusted state.
- Design: all tuning values in content JSON, none in code.
