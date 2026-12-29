// Package protocol defines the versioned realtime wire contract.
package protocol

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"math"

	"github.com/project-mission/project-mission/server/internal/combat"
	"github.com/project-mission/project-mission/server/internal/locomotion"
	"github.com/project-mission/project-mission/server/internal/social"
	"github.com/project-mission/project-mission/server/internal/strictjson"
)

// Version identifies the additive version-one HTTP and WebSocket contract.
const Version = 1

// Vector represents a horizontal direction or server-owned position.
type Vector struct {
	X float64 `json:"x"`
	Z float64 `json:"z"`
}

// ValidDirection rejects non-finite and out-of-range components.
func (v Vector) ValidDirection() bool {
	return !math.IsNaN(v.X) && !math.IsNaN(v.Z) && !math.IsInf(v.X, 0) && !math.IsInf(v.Z, 0) && math.Abs(v.X) <= 1 && math.Abs(v.Z) <= 1
}

// AimAngles carries bounded camera intent, never an origin or hit declaration.
type AimAngles struct {
	Yaw   float64 `json:"yaw"`
	Pitch float64 `json:"pitch"`
}

// Valid bounds finite camera angle intent.
func (a AimAngles) Valid() bool {
	return !math.IsNaN(a.Yaw) && !math.IsInf(a.Yaw, 0) && !math.IsNaN(a.Pitch) && !math.IsInf(a.Pitch, 0) && math.Abs(a.Yaw) <= math.Pi*2 && math.Abs(a.Pitch) <= math.Pi/2
}

// ClientMessage accepts player intent, never positions or hit results.
type ClientMessage struct {
	View        *AimAngles         `json:"view,omitempty"`
	Movement    *locomotion.Intent `json:"movement,omitempty"`
	Gunsmith    json.RawMessage    `json:"gunsmith,omitempty"`
	Combat      *combat.Intent     `json:"combat,omitempty"`
	Jump        *bool              `json:"jump,omitempty"`
	Social      json.RawMessage    `json:"social,omitempty"`
	RunID       string             `json:"run_id,omitempty"`
	PlayerCount *int               `json:"player_count,omitempty"`
	MissionID   string             `json:"mission_id,omitempty"`
	StepID      string             `json:"step_id,omitempty"`
	HomeID      string             `json:"home_id,omitempty"`
	TargetID    string             `json:"target_id,omitempty"`
	Version     int                `json:"version"`
	Type        string             `json:"type"`
	ZoneID      string             `json:"zone_id,omitempty"`
	Move        *Vector            `json:"move,omitempty"`
	Seq         *uint64            `json:"seq,omitempty"`
	ItemID      string             `json:"item_id,omitempty"`
	Slot        string             `json:"slot,omitempty"`
	OutfitID    string             `json:"outfit_id,omitempty"`
	PresetID    *int               `json:"preset_id,omitempty"`
	Name        string             `json:"name,omitempty"`
}

// DecodeClient strictly validates the fields allowed for each message.
func DecodeClient(data []byte) (ClientMessage, error) {
	var m ClientMessage
	if err := strictjson.Validate(data); err != nil {
		return m, err
	}
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&m); err != nil {
		return m, err
	}
	if err := decoder.Decode(new(any)); !errors.Is(err, io.EOF) {
		return m, errors.New("trailing JSON")
	}
	if m.Version != Version {
		return m, errors.New("unsupported version")
	}
	// Inspect field presence as well as values: null/empty extra fields are invalid.
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(data, &fields); err != nil {
		return m, err
	}
	expected := 0
	switch m.Type {
	case "gunsmith":
		expected = 3
		if _, err := combat.DecodeGunsmith(m.Gunsmith); err != nil {
			return m, err
		}
	case "combat":
		expected = 3
		if m.Combat == nil || !m.Combat.Valid() || m.Combat.Action == "configure" {
			return m, errors.New("invalid combat intent")
		}
		var actionFields map[string]json.RawMessage
		if err := json.Unmarshal(fields["combat"], &actionFields); err != nil {
			return m, err
		}
		for key, value := range actionFields {
			if bytes.Equal(value, []byte("null")) {
				return m, errors.New("null combat field")
			}
			if key != "action" && !(m.Combat.Action == "fire" && (key == "yaw" || key == "pitch")) && !(m.Combat.Action == "switch" && key == "weapon") && !(m.Combat.Action == "mode" && key == "fire_mode") {
				return m, errors.New("unexpected combat field")
			}
		}
	case "social":
		expected = 3
		if _, err := social.DecodeCommand(m.Social); err != nil {
			return m, err
		}
	case "join_zone":
		expected = 3
		if m.ZoneID == "" || len(m.ZoneID) > 64 {
			return m, errors.New("invalid zone")
		}
	case "input":
		expected = 4
		if raw, ok := fields["view"]; ok {
			expected++
			var keys map[string]json.RawMessage
			if json.Unmarshal(raw, &keys) != nil || len(keys) != 2 || keys["yaw"] == nil || keys["pitch"] == nil || m.View == nil || !m.View.Valid() {
				return m, errors.New("invalid view intent")
			}
		}
		if _, ok := fields["jump"]; ok {
			expected++
			if m.Jump == nil {
				return m, errors.New("invalid jump")
			}
		}
		if raw, ok := fields["movement"]; ok {
			expected++
			if m.Movement == nil || !m.Movement.Valid() {
				return m, errors.New("invalid movement intent")
			}
			var values map[string]json.RawMessage
			if err := json.Unmarshal(raw, &values); err != nil {
				return m, err
			}
			if values["stance"] == nil {
				return m, errors.New("missing movement stance")
			}
			for _, value := range values {
				if bytes.Equal(value, []byte("null")) {
					return m, errors.New("null movement field")
				}
			}
			if dodge, exists := values["dodge"]; exists {
				var axes map[string]json.RawMessage
				if err := json.Unmarshal(dodge, &axes); err != nil {
					return m, err
				}
				if len(axes) != 2 || axes["x"] == nil || axes["z"] == nil || bytes.Equal(axes["x"], []byte("null")) || bytes.Equal(axes["z"], []byte("null")) {
					return m, errors.New("invalid dodge direction")
				}
			}
		}
		if m.Move == nil || m.Seq == nil || *m.Seq == 0 || !m.Move.ValidDirection() {
			return m, errors.New("invalid input")
		}
		var components map[string]json.RawMessage
		if err := json.Unmarshal(fields["move"], &components); err != nil {
			return m, err
		}
		if len(components) != 2 || components["x"] == nil || components["z"] == nil || bytes.Equal(components["x"], []byte("null")) || bytes.Equal(components["z"], []byte("null")) {
			return m, errors.New("missing move components")
		}
	case "mission_group_create":
		expected = 4
		if m.MissionID == "" || len(m.MissionID) > 64 || m.PlayerCount == nil || *m.PlayerCount < 8 || *m.PlayerCount > 20 {
			return m, errors.New("invalid group roster")
		}
	case "mission_group_join":
		expected = 3
		if m.RunID == "" || len(m.RunID) > 64 {
			return m, errors.New("invalid group lobby")
		}
	case "mission_start", "mission_queue":
		expected = 3
		if m.MissionID == "" || len(m.MissionID) > 64 {
			return m, errors.New("invalid mission")
		}
	case "mission_invite":
		expected = 4
		if m.MissionID == "" || len(m.MissionID) > 64 || m.TargetID == "" || len(m.TargetID) > 64 {
			return m, errors.New("invalid invitation")
		}
	case "mission_accept":
		expected = 3
		if m.TargetID == "" || len(m.TargetID) > 64 {
			return m, errors.New("invalid inviter")
		}
	case "mission_interact":
		expected = 3
		if m.StepID == "" || len(m.StepID) > 64 {
			return m, errors.New("invalid objective")
		}
	case "mission_ready", "mission_leave", "mission_revive", "mission_ping":
		expected = 2
	case "enter_house":
		expected = 3
		if m.HomeID == "" || len(m.HomeID) > 64 {
			return m, errors.New("invalid home")
		}
	case "invite_house", "kick_house":
		expected = 3
		if m.TargetID == "" || len(m.TargetID) > 64 {
			return m, errors.New("invalid target")
		}
	case "traverse", "furniture_interact":
		expected = 3
		if m.TargetID == "" || len(m.TargetID) > 128 {
			return m, errors.New("invalid furniture target")
		}
	case "furniture_stand":
		expected = 2
	case "exit_house":
		expected = 2
	case "leave":
		expected = 2
	case "list_inventory":
		expected = 2
	case "equip":
		expected = 3
		if m.ItemID == "" || len(m.ItemID) > 128 {
			return m, errors.New("invalid item")
		}
	case "unequip":
		expected = 3
		if m.Slot == "" || len(m.Slot) > 32 {
			return m, errors.New("invalid slot")
		}
	case "save_preset":
		expected = 4
		if m.PresetID == nil || *m.PresetID < 1 || *m.PresetID > 5 || m.Name == "" || len(m.Name) > 128 {
			return m, errors.New("invalid preset")
		}
	case "load_preset":
		expected = 3
		if m.PresetID == nil || *m.PresetID < 1 || *m.PresetID > 5 {
			return m, errors.New("invalid preset")
		}
	case "apply_outfit_set":
		expected = 3
		if m.OutfitID == "" || len(m.OutfitID) > 64 {
			return m, errors.New("invalid outfit set")
		}
	default:
		return m, errors.New("unknown message")
	}
	if len(fields) != expected {
		return m, errors.New("unexpected fields")
	}
	return m, nil
}

// Appearance contains content asset keys for the equipped slots. Empty fields are unequipped.
type Appearance struct {
	Head      string `json:"head,omitempty"`
	Top       string `json:"top,omitempty"`
	Bottom    string `json:"bottom,omitempty"`
	Shoes     string `json:"shoes,omitempty"`
	Accessory string `json:"accessory,omitempty"`
	Vest      string `json:"vest,omitempty"`
	FullSkin  string `json:"full_skin,omitempty"`
}

// Pose identifies a server-owned sitting state. A nil pose means standing.
type Pose struct {
	Kind     string `json:"kind"`
	TargetID string `json:"target_id"`
}

// WeaponHandling publishes accepted weapon action timing to nearby observers.
type WeaponHandling struct {
	Aim         bool  `json:"aim"`
	FireUntil   int64 `json:"fire_until,omitempty"`
	ReloadUntil int64 `json:"reload_until,omitempty"`
}

// Entity contains server-derived identity, ground position, flight, facing, pose, and appearance.
type Entity struct {
	Handling          WeaponHandling    `json:"handling"`
	Health            combat.Health     `json:"health"`
	Kind              string            `json:"kind,omitempty"`
	Aim               AimAngles         `json:"aim"`
	Movement          locomotion.State  `json:"movement"`
	Flight            locomotion.Flight `json:"flight"`
	AIState           string            `json:"ai_state,omitempty"`
	AnimHint          string            `json:"anim_hint,omitempty"`
	encoding          *entityEncoding
	ID                string          `json:"id"`
	Name              string          `json:"name"`
	Position          Vector          `json:"position"`
	Yaw               float64         `json:"yaw"`
	Pose              *Pose           `json:"pose"`
	AppearanceVersion uint64          `json:"appearance_version,omitempty"`
	Appearance        *Appearance     `json:"appearance,omitempty"`
	Equipment         *combat.Loadout `json:"equipment,omitempty"`
}

// entityEncoding is immutable so queued frames can safely share it across writers.
type entityEncoding struct {
	Handling          WeaponHandling
	Health            combat.Health
	Kind              string
	Aim               AimAngles
	Equipment         *combat.Loadout
	Movement          locomotion.State
	Flight            locomotion.Flight
	AIState           string
	AnimHint          string
	ID                string
	Name              string
	Position          Vector
	Yaw               float64
	Pose              *Pose
	AppearanceVersion uint64
	Appearance        *Appearance
	data              []byte
	withoutAppearance []byte
}

func (e Entity) encodingMatches() bool {
	return e.encoding != nil && e.encoding.ID == e.ID && e.encoding.Name == e.Name && e.encoding.Position == e.Position && e.encoding.Flight == e.Flight && e.encoding.Movement == e.Movement && e.encoding.Yaw == e.Yaw && e.encoding.Aim == e.Aim && e.encoding.Health == e.Health && e.encoding.Handling == e.Handling && e.encoding.Kind == e.Kind && e.encoding.AIState == e.AIState && e.encoding.AnimHint == e.AnimHint && SameEquipment(e.encoding.Equipment, e.Equipment) && samePose(e.encoding.Pose, e.Pose) && e.encoding.AppearanceVersion == e.AppearanceVersion && (e.Appearance == nil || e.encoding.Appearance != nil && *e.encoding.Appearance == *e.Appearance)
}

// SameEquipment compares immutable public catalog selections for snapshots and caches.
func SameEquipment(a, b *combat.Loadout) bool { return a == b || a != nil && b != nil && *a == *b }

func samePose(a, b *Pose) bool {
	return a == b || a != nil && b != nil && *a == *b
}

// WithCachedJSON encodes a changed entity once per publication tick.
func (e Entity) WithCachedJSON() Entity {
	if e.encodingMatches() {
		return e
	}
	raw, err := e.marshalFields()
	if err != nil {
		return e
	} // MarshalJSON still reports invalid numeric values to the transport.
	bare := e
	bare.Appearance = nil
	withoutAppearance, err := bare.marshalFields()
	if err != nil {
		return e
	}
	var appearance *Appearance
	if e.Appearance != nil {
		value := *e.Appearance
		appearance = &value
	}
	var pose *Pose
	if e.Pose != nil {
		value := *e.Pose
		pose = &value
	}
	var equipment *combat.Loadout
	if e.Equipment != nil {
		value := *e.Equipment
		equipment = &value
	}
	e.encoding = &entityEncoding{Handling: e.Handling, Health: e.Health, Kind: e.Kind, Aim: e.Aim, Equipment: equipment, Movement: e.Movement, Flight: e.Flight, AIState: e.AIState, AnimHint: e.AnimHint, ID: e.ID, Name: e.Name, Position: e.Position, Yaw: e.Yaw, Pose: pose, AppearanceVersion: e.AppearanceVersion, Appearance: appearance, data: raw, withoutAppearance: withoutAppearance}
	return e
}

// WithoutAppearance shares cached movement JSON while retaining the public version.
func (e Entity) WithoutAppearance() Entity { e.Appearance = nil; return e }

func (e Entity) marshalFields() ([]byte, error) {
	type fields Entity
	return json.Marshal(fields(e))
}

// MarshalJSON reuses immutable entity JSON while preserving correctness after state changes.
func (e Entity) MarshalJSON() ([]byte, error) {
	if e.encodingMatches() {
		if e.Appearance == nil {
			return e.encoding.withoutAppearance, nil
		}
		return e.encoding.data, nil
	}
	return e.marshalFields()
}

// WorldTime is a common epoch-derived clock shared by every zone.
type WorldTime struct {
	Day          int64   `json:"day"`
	Fraction     float64 `json:"fraction"`
	Hour         float64 `json:"hour"`
	Phase        string  `json:"phase"`
	ServerUnixMS int64   `json:"server_unix_ms"`
	DayLengthMS  int64   `json:"day_length_ms"`
}

// Error is a machine-readable realtime failure.
type Error struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

// HouseState exposes layout and instance information without inventory or account details.
type HouseState struct {
	HomeID   string          `json:"home_id"`
	OwnerID  string          `json:"owner_id"`
	LayoutID string          `json:"layout_id"`
	Layout   json.RawMessage `json:"layout,omitempty"`
	Visitors []string        `json:"visitors,omitempty"`
}

// MatchPlayer is one participant's public scoreboard row.
type MatchPlayer struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Team     string `json:"team"`
	Kills    int    `json:"kills"`
	Deaths   int    `json:"deaths"`
	Deployed bool   `json:"deployed"`
}

// MatchState is the authoritative team-match lifecycle and scoreboard.
type MatchState struct {
	Mode            string         `json:"mode"`
	Phase           string         `json:"phase"`
	ScoreLimit      int            `json:"score_limit"`
	Scores          map[string]int `json:"scores"`
	TimeRemainingMS int64          `json:"time_remaining_ms"`
	CountdownMS     int64          `json:"countdown_ms,omitempty"`
	Winner          string         `json:"winner,omitempty"`
	Players         []MatchPlayer  `json:"players"`
}

// MatchKill is one server-counted elimination for the kill feed.
type MatchKill struct {
	Scores     map[string]int `json:"scores"`
	Seq        uint64         `json:"seq"`
	Killer     string         `json:"killer,omitempty"`
	KillerName string         `json:"killer_name,omitempty"`
	Victim     string         `json:"victim"`
	VictimName string         `json:"victim_name"`
	Team       string         `json:"team,omitempty"`
	Weapon     string         `json:"weapon,omitempty"`
	Headshot   bool           `json:"headshot,omitempty"`
}

// ServerMessage carries initial snapshots, tick deltas, clock updates, and errors.
type ServerMessage struct {
	Shot         *combat.ShotEvent    `json:"shot,omitempty"`
	Killfeed     *MatchKill           `json:"killfeed,omitempty"`
	Match        *MatchState          `json:"match,omitempty"`
	Surfaces     []combat.Destruction `json:"surfaces,omitempty"`
	Gunsmith     json.RawMessage      `json:"gunsmith,omitempty"`
	SelfMovement *locomotion.State    `json:"self_movement,omitempty"`
	Combat       *combat.State        `json:"combat,omitempty"`
	SelfFlight   *locomotion.Flight   `json:"self_flight,omitempty"`
	Social       json.RawMessage      `json:"social,omitempty"`
	Chat         json.RawMessage      `json:"chat,omitempty"`
	Mission      json.RawMessage      `json:"mission,omitempty"`
	House        *HouseState          `json:"house,omitempty"`
	TargetID     string               `json:"target_id,omitempty"`
	Version      int                  `json:"version"`
	Type         string               `json:"type"`
	ZoneID       string               `json:"zone_id,omitempty"`
	SnapshotHz   int                  `json:"snapshot_hz,omitempty"`
	SelfID       string               `json:"self_id,omitempty"`
	SelfPosition *Vector              `json:"self_position,omitempty"`
	Tick         uint64               `json:"tick"`
	LastSeq      uint64               `json:"last_seq"`
	Entities     []Entity             `json:"entities,omitempty"`
	Added        []Entity             `json:"added,omitempty"`
	Updated      []Entity             `json:"updated,omitempty"`
	Removed      []string             `json:"removed,omitempty"`
	Time         *WorldTime           `json:"time,omitempty"`
	Event        string               `json:"event,omitempty"`
	Error        *Error               `json:"error,omitempty"`
	Action       string               `json:"action,omitempty"`
	Wardrobe     json.RawMessage      `json:"wardrobe,omitempty"`
}

// MarshalJSON assembles frames from immutable entity JSON without reencoding each
// visible entity for every receiver. The header retains the struct's wire tags.
func (m ServerMessage) MarshalJSON() ([]byte, error) {
	type fields ServerMessage
	header := fields(m)
	header.Entities, header.Added, header.Updated, header.Removed = nil, nil, nil, nil
	raw, err := json.Marshal(header)
	if err != nil {
		return nil, err
	}
	capacity := len(raw) + 128 + len(m.Removed)*64
	for _, entities := range [][]Entity{m.Entities, m.Added, m.Updated} {
		for _, entity := range entities {
			if entity.encodingMatches() {
				capacity += len(entity.encoding.data) + 1
			} else {
				capacity += 256
			}
		}
	}
	buf := make([]byte, len(raw)-1, capacity)
	copy(buf, raw[:len(raw)-1])
	for _, field := range []struct {
		name     string
		entities []Entity
	}{{"entities", m.Entities}, {"added", m.Added}, {"updated", m.Updated}} {
		if len(field.entities) == 0 {
			continue
		}
		buf = append(buf, ',', '"')
		buf = append(buf, field.name...)
		buf = append(buf, '"', ':', '[')
		for i, entity := range field.entities {
			if i > 0 {
				buf = append(buf, ',')
			}
			encoded, encodeErr := entity.MarshalJSON()
			if encodeErr != nil {
				return nil, encodeErr
			}
			buf = append(buf, encoded...)
		}
		buf = append(buf, ']')
	}
	if len(m.Removed) > 0 {
		removed, removeErr := json.Marshal(m.Removed)
		if removeErr != nil {
			return nil, removeErr
		}
		buf = append(buf, `,"removed":`...)
		buf = append(buf, removed...)
	}
	return append(buf, '}'), nil
}
