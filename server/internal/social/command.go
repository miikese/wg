package social

import (
	"bytes"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"strings"

	"github.com/project-mission/project-mission/server/internal/strictjson"
)

// Command describes intent; the authenticated connection supplies the actor.
type Command struct {
	Action    string `json:"action"`
	TargetID  string `json:"target_id,omitempty"`
	GroupID   string `json:"group_id,omitempty"`
	Name      string `json:"name,omitempty"`
	Rank      string `json:"rank,omitempty"`
	Amount    int64  `json:"amount,omitempty"`
	Channel   string `json:"channel,omitempty"`
	Text      string `json:"text,omitempty"`
	Reason    string `json:"reason,omitempty"`
	RequestID string `json:"request_id,omitempty"`
}

// DecodeCommand enforces exact fields, including presence of null/empty extras.
func DecodeCommand(raw []byte) (Command, error) {
	var c Command
	if err := strictjson.Validate(raw); err != nil {
		return c, ErrInvalid
	}
	d := json.NewDecoder(bytes.NewReader(raw))
	d.DisallowUnknownFields()
	if err := d.Decode(&c); err != nil {
		return c, ErrInvalid
	}
	if err := d.Decode(new(any)); !errors.Is(err, io.EOF) {
		return c, ErrInvalid
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(raw, &fields); err != nil {
		return c, ErrInvalid
	}
	required := []string{"action"}
	switch c.Action {
	case "list", "party_create", "party_leave", "family_leave", "family_disband", "family_leaderboard":
	case "friend_request", "friend_accept", "friend_remove", "block", "unblock", "mute", "unmute", "party_invite", "party_kick", "family_invite", "family_kick", "family_transfer":
		required = append(required, "target_id")
	case "party_accept", "party_decline", "family_accept", "family_decline":
		required = append(required, "group_id")
	case "family_create":
		required = append(required, "name")
	case "family_rank":
		required = append(required, "target_id", "rank")
	case "vault_deposit", "vault_withdraw":
		required = append(required, "amount", "request_id")
	case "report":
		required = append(required, "target_id", "reason")
	case "chat":
		required = append(required, "channel", "text")
		if c.Channel == "whisper" {
			required = append(required, "target_id")
		}
	default:
		return c, ErrInvalid
	}
	if len(fields) != len(required) {
		return c, ErrInvalid
	}
	for _, k := range required {
		if len(fields[k]) == 0 || bytes.Equal(fields[k], []byte("null")) {
			return c, ErrInvalid
		}
	}
	c = c.normalized()
	return c, c.Validate()
}

func (c Command) normalized() Command {
	c.TargetID = strings.ToLower(c.TargetID)
	c.GroupID = strings.ToLower(c.GroupID)
	c.RequestID = strings.ToLower(c.RequestID)
	return c
}

// Validate also protects direct service callers from invalid intent.
func (c Command) Validate() error {
	if c.TargetID != "" && !validID(c.TargetID) || c.GroupID != "" && !validID(c.GroupID) {
		return ErrInvalid
	}
	switch c.Action {
	case "list", "party_create", "party_leave", "family_leave", "family_disband", "family_leaderboard":
	case "friend_request", "friend_accept", "friend_remove", "block", "unblock", "mute", "unmute", "party_invite", "party_kick", "family_invite", "family_kick", "family_transfer":
		if c.TargetID == "" {
			return ErrInvalid
		}
	case "party_accept", "party_decline", "family_accept", "family_decline":
		if c.GroupID == "" {
			return ErrInvalid
		}
	case "family_create":
		if !plainText(c.Name, 3, 32) {
			return ErrInvalid
		}
	case "family_rank":
		if c.TargetID == "" || c.Rank != "captain" && c.Rank != "member" {
			return ErrInvalid
		}
	case "vault_deposit", "vault_withdraw":
		if c.Amount < 1 || !validID(c.RequestID) {
			return ErrInvalid
		}
	case "report":
		if c.TargetID == "" || !plainText(c.Reason, 1, 1000) {
			return ErrInvalid
		}
	case "chat":
		if !plainText(c.Text, 1, 1000) || c.Channel != "zone" && c.Channel != "party" && c.Channel != "family" && c.Channel != "whisper" || c.Channel == "whisper" && c.TargetID == "" {
			return ErrInvalid
		}
	default:
		return ErrInvalid
	}
	return nil
}

func validID(id string) bool {
	if len(id) != 36 || id[8] != '-' || id[13] != '-' || id[18] != '-' || id[23] != '-' {
		return false
	}
	compact := id[:8] + id[9:13] + id[14:18] + id[19:23] + id[24:]
	_, err := hex.DecodeString(compact)
	return err == nil
}
