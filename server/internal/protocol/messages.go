// Package protocol defines the versioned realtime wire contract.
package protocol

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"math"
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

// ClientMessage accepts only inputs; identity and positions are never supplied.
type ClientMessage struct {
	Version int     `json:"version"`
	Type    string  `json:"type"`
	ZoneID  string  `json:"zone_id,omitempty"`
	Move    *Vector `json:"move,omitempty"`
	Seq     *uint64 `json:"seq,omitempty"`
}

// DecodeClient strictly validates the fields allowed for each message.
func DecodeClient(data []byte) (ClientMessage, error) {
	var m ClientMessage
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
	case "join_zone":
		expected = 3
		if m.ZoneID == "" || len(m.ZoneID) > 64 {
			return m, errors.New("invalid zone")
		}
	case "input":
		expected = 4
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
	case "leave":
		expected = 2
	default:
		return m, errors.New("unknown message")
	}
	if len(fields) != expected {
		return m, errors.New("unexpected fields")
	}
	return m, nil
}

// Entity contains only server-derived identity and position.
type Entity struct {
	encoding *entityEncoding
	ID       string `json:"id"`
	Name     string `json:"name"`
	Position Vector `json:"position"`
}

// entityEncoding is immutable so queued frames can safely share it across writers.
type entityEncoding struct {
	ID       string
	Name     string
	Position Vector
	data     []byte
}

func (e Entity) encodingMatches() bool {
	return e.encoding != nil && e.encoding.ID == e.ID && e.encoding.Name == e.Name && e.encoding.Position == e.Position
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
	e.encoding = &entityEncoding{ID: e.ID, Name: e.Name, Position: e.Position, data: raw}
	return e
}

func (e Entity) marshalFields() ([]byte, error) {
	type fields Entity
	return json.Marshal(fields(e))
}

// MarshalJSON reuses immutable entity JSON while preserving correctness after state changes.
func (e Entity) MarshalJSON() ([]byte, error) {
	if e.encodingMatches() {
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

// ServerMessage carries initial snapshots, tick deltas, clock updates, and errors.
type ServerMessage struct {
	Version    int        `json:"version"`
	Type       string     `json:"type"`
	ZoneID     string     `json:"zone_id,omitempty"`
	SnapshotHz int        `json:"snapshot_hz,omitempty"`
	SelfID     string     `json:"self_id,omitempty"`
	Tick       uint64     `json:"tick"`
	LastSeq    uint64     `json:"last_seq"`
	Entities   []Entity   `json:"entities,omitempty"`
	Added      []Entity   `json:"added,omitempty"`
	Updated    []Entity   `json:"updated,omitempty"`
	Removed    []string   `json:"removed,omitempty"`
	Time       *WorldTime `json:"time,omitempty"`
	Event      string     `json:"event,omitempty"`
	Error      *Error     `json:"error,omitempty"`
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
