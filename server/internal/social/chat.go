package social

import (
	"context"
	"encoding/json"
	"strings"
	"time"
	"unicode"

	"github.com/jackc/pgx/v5"
)

// Filter can replace or reject chat text; errors fail closed.
type Filter func(context.Context, string) (string, error)

// WordFilter masks complete case-insensitive words from the content vocabulary.
func WordFilter(words []string) Filter {
	vocabulary := make(map[string]bool, len(words))
	for _, w := range words {
		vocabulary[strings.ToLower(w)] = true
	}
	return func(ctx context.Context, text string) (string, error) {
		if err := ctx.Err(); err != nil {
			return "", err
		}
		var out strings.Builder
		var word strings.Builder
		flush := func() {
			w := word.String()
			if vocabulary[strings.ToLower(w)] {
				out.WriteString(strings.Repeat("*", len([]rune(w))))
			} else {
				out.WriteString(w)
			}
			word.Reset()
		}
		for _, r := range text {
			if unicode.IsLetter(r) || unicode.IsNumber(r) {
				word.WriteRune(r)
			} else {
				flush()
				out.WriteRune(r)
			}
		}
		flush()
		return out.String(), nil
	}
}

// Chat contains only server-derived sender/scope/time and filtered text.
type Chat struct {
	SenderID    string    `json:"sender_id"`
	CharacterID string    `json:"character_id"`
	Name        string    `json:"name"`
	Channel     string    `json:"channel"`
	ScopeID     string    `json:"scope_id"`
	Text        string    `json:"text"`
	SentAt      time.Time `json:"sent_at"`
}

// SendChat routes only to the current authorized audience. Zone members are supplied by the world owner.
func (s *Service) SendChat(ctx context.Context, actor string, c Command, zone string, zoneCharacters []string) error {
	actor, c = strings.ToLower(actor), c.normalized()
	if c.Action != "chat" || c.Validate() != nil || !validID(actor) || !plainText(c.Text, 1, s.policy.ChatMaxRunes) {
		return ErrInvalid
	}
	if c.Channel == "whisper" && c.TargetID == actor {
		return ErrInvalid
	}
	if err := s.AllowRequest(ctx, actor, true); err != nil {
		return err
	}
	text, err := s.filter(ctx, c.Text)
	if err != nil {
		return ErrFiltered
	}
	if !plainText(text, 1, s.policy.ChatMaxRunes) {
		return ErrFiltered
	}
	tx, err := s.db.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if _, err = tx.Exec(ctx, `SELECT pg_advisory_xact_lock(8008)`); err != nil {
		return err
	}
	chat := Chat{SenderID: actor, Channel: c.Channel, Text: text, SentAt: time.Now().UTC()}
	if err = tx.QueryRow(ctx, `SELECT id::text,name FROM characters WHERE player_id=$1`, actor).Scan(&chat.CharacterID, &chat.Name); err != nil {
		return domainError(err)
	}
	var recipients []string
	switch c.Channel {
	case "zone":
		if zone == "" {
			return ErrDenied
		}
		chat.ScopeID = zone
		present := false
		for _, id := range zoneCharacters {
			if id == chat.CharacterID {
				present = true
			}
		}
		if !present {
			return ErrDenied
		}
		rows, e := tx.Query(ctx, `SELECT player_id::text FROM characters WHERE id::text=ANY($1::text[])`, zoneCharacters)
		if e != nil {
			return e
		}
		for rows.Next() {
			var id string
			if e = rows.Scan(&id); e != nil {
				rows.Close()
				return e
			}
			recipients = append(recipients, id)
		}
		e = rows.Err()
		rows.Close()
		if e != nil {
			return e
		}
	case "party", "family":
		g, e := s.readGroup(ctx, tx, actor, c.Channel == "family")
		if e != nil {
			return e
		}
		if g == nil {
			return ErrDenied
		}
		chat.ScopeID = g.ID
		for _, m := range g.Members {
			recipients = append(recipients, m.PlayerID)
		}
	case "whisper":
		var exists bool
		if err = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM characters WHERE player_id=$1)`, c.TargetID).Scan(&exists); err != nil {
			return err
		}
		if !exists {
			return ErrNotFound
		}
		denied, e := blocked(ctx, tx, actor, c.TargetID)
		if e != nil {
			return e
		}
		if denied {
			return ErrDenied
		}
		online, e := s.Online(ctx, c.TargetID)
		if e != nil {
			return e
		}
		if !online {
			return ErrNotFound
		}
		chat.ScopeID = c.TargetID
		recipients = []string{actor, c.TargetID}
	}
	raw, err := json.Marshal(chat)
	if err != nil {
		return err
	}
	for _, recipient := range recipients {
		yes, e := deliveryAllowed(ctx, tx, recipient, chat)
		if e != nil {
			return e
		}
		if !yes {
			continue
		}
		if err = s.redis.Publish(ctx, "mission:social:inbox:"+recipient, raw).Err(); err != nil {
			return err
		}
	}
	return tx.Commit(ctx)
}

// DeliveryAllowed rechecks block/mute and group membership just before socket delivery.
func (s *Service) DeliveryAllowed(ctx context.Context, recipient string, chat Chat) (bool, error) {
	recipient = strings.ToLower(recipient)
	tx, err := s.db.Begin(ctx)
	if err != nil {
		return false, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	return deliveryAllowed(ctx, tx, recipient, chat)
}
func deliveryAllowed(ctx context.Context, tx pgx.Tx, recipient string, chat Chat) (bool, error) {
	var deny bool
	err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM social_preferences WHERE (player_id=$1 AND target_id=$2 AND (blocked OR muted)) OR (player_id=$2 AND target_id=$1 AND blocked))`, recipient, chat.SenderID).Scan(&deny)
	if err != nil || deny {
		return false, err
	}
	switch chat.Channel {
	case "whisper":
		return recipient == chat.SenderID || recipient == chat.ScopeID, nil
	case "zone":
		return true, nil // Transport rechecks authoritative zone membership.
	case "party":
		var allowed bool
		err = tx.QueryRow(ctx, `SELECT count(*)=2 OR ($1::uuid=$2::uuid AND count(*)=1) FROM party_members WHERE party_id=$3::uuid AND player_id IN ($1::uuid,$2::uuid)`, recipient, chat.SenderID, chat.ScopeID).Scan(&allowed)
		return allowed, err
	case "family":
		var allowed bool
		err = tx.QueryRow(ctx, `SELECT count(*)=2 OR ($1::uuid=$2::uuid AND count(*)=1) FROM family_members WHERE family_id=$3::uuid AND player_id IN ($1::uuid,$2::uuid)`, recipient, chat.SenderID, chat.ScopeID).Scan(&allowed)
		return allowed, err
	default:
		return false, ErrInvalid
	}
}
