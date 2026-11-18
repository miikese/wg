// Package social implements durable social relationships and private chat routing.
package social

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

// Policy contains data-driven social limits and moderation vocabulary.
type Policy struct {
	PartyMaxMembers          int      `json:"party_max_members"`
	FamilyMaxMembers         int      `json:"family_max_members"`
	InviteTTLSeconds         int      `json:"invite_ttl_seconds"`
	PresenceTTLSeconds       int      `json:"presence_ttl_seconds"`
	PresenceHeartbeatSeconds int      `json:"presence_heartbeat_seconds"`
	ChatMaxRunes             int      `json:"chat_max_runes"`
	ChatRateLimit            int      `json:"chat_rate_limit"`
	ChatRateWindowSeconds    int      `json:"chat_rate_window_seconds"`
	RequestRateLimit         int      `json:"request_rate_limit"`
	RequestRateWindowSeconds int      `json:"request_rate_window_seconds"`
	MaxVaultTransfer         int64    `json:"max_vault_transfer"`
	FamilyBase               string   `json:"family_base"`
	BlockedWords             []string `json:"blocked_words"`
}

// LoadPolicy rejects unknown fields and unsafe policy values.
func LoadPolicy(path string) (Policy, error) {
	var p Policy
	raw, err := os.ReadFile(path) //nolint:gosec // Content paths come from operator configuration, never client input.
	if err != nil {
		return p, err
	}
	d := json.NewDecoder(bytes.NewReader(raw))
	d.DisallowUnknownFields()
	if err = d.Decode(&p); err != nil {
		return p, err
	}
	if err = d.Decode(new(any)); !errors.Is(err, io.EOF) {
		return p, fmt.Errorf("trailing social JSON")
	}
	if p.PartyMaxMembers != 4 || p.FamilyMaxMembers < 2 || p.FamilyMaxMembers > 1000 ||
		p.InviteTTLSeconds < 1 || p.InviteTTLSeconds > 3600 || p.PresenceTTLSeconds < 3 || p.PresenceTTLSeconds > 300 ||
		p.PresenceHeartbeatSeconds < 1 || p.PresenceHeartbeatSeconds > (p.PresenceTTLSeconds-1)/2 ||
		p.ChatMaxRunes < 1 || p.ChatMaxRunes > 1000 || p.ChatRateLimit < 1 || p.ChatRateLimit > 100 ||
		p.ChatRateWindowSeconds < 1 || p.ChatRateWindowSeconds > 3600 || p.RequestRateLimit < 1 || p.RequestRateLimit > 1000 ||
		p.RequestRateWindowSeconds < 1 || p.RequestRateWindowSeconds > 3600 || p.MaxVaultTransfer < 1 || p.MaxVaultTransfer > 1000000000 ||
		!plainText(p.FamilyBase, 1, 64) {
		return p, fmt.Errorf("invalid social policy")
	}
	for _, w := range p.BlockedWords {
		if !plainText(w, 1, 64) || strings.ContainsAny(w, " \t\n") {
			return p, fmt.Errorf("invalid filter word")
		}
	}
	return p, nil
}

func seconds(n int) time.Duration { return time.Duration(n) * time.Second }
func plainText(s string, min, max int) bool {
	if !utf8.ValidString(s) || strings.TrimSpace(s) != s || utf8.RuneCountInString(s) < min || utf8.RuneCountInString(s) > max {
		return false
	}
	for _, r := range s {
		if unicode.IsControl(r) {
			return false
		}
	}
	return true
}
