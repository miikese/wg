package social

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/project-mission/project-mission/server/internal/testutil"
	"github.com/project-mission/project-mission/server/migrations"
	"github.com/redis/go-redis/v9"
)

func TestChatPrivacyAndModerationIntegration(t *testing.T) {
	deps := testutil.StartDependencies(t)
	if err := migrations.Apply(deps.DatabaseURL, false); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	db, err := pgxpool.New(ctx, deps.DatabaseURL)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	rdb := redis.NewClient(&redis.Options{Addr: deps.RedisAddr})
	defer func() { _ = rdb.Close() }()
	p, err := LoadPolicy("../../../content/social.json")
	if err != nil {
		t.Fatal(err)
	}
	p.ChatRateLimit = 100
	s := NewService(db, rdb, p, WordFilter([]string{"curse"}))
	ids, chars := make([]string, 3), make([]string, 3)
	inboxes := make([]<-chan *redis.Message, 3)
	for i := range ids {
		if err = db.QueryRow(ctx, `INSERT INTO players(email,password_hash) VALUES($1,'hash') RETURNING id::text`, fmt.Sprintf("chat%d@example.com", i)).Scan(&ids[i]); err != nil {
			t.Fatal(err)
		}
		if err = db.QueryRow(ctx, `INSERT INTO characters(player_id,name) VALUES($1,$2) RETURNING id::text`, ids[i], fmt.Sprintf("Chat%d", i)).Scan(&chars[i]); err != nil {
			t.Fatal(err)
		}
		sub, e := s.Subscribe(ctx, ids[i])
		if e != nil {
			t.Fatal(e)
		}
		defer func() { _ = sub.Close() }()
		inboxes[i] = sub.Channel()
		if e = s.TouchPresence(ctx, ids[i], ids[i]); e != nil {
			t.Fatal(e)
		}
	}
	do := func(i int, c Command) State {
		t.Helper()
		st, e := s.Execute(ctx, ids[i], c)
		if e != nil {
			t.Fatal(c, e)
		}
		return st
	}
	receive := func(i int, channel, text string) Chat {
		t.Helper()
		select {
		case msg := <-inboxes[i]:
			var chat Chat
			if e := json.Unmarshal([]byte(msg.Payload), &chat); e != nil {
				t.Fatal(e)
			}
			if chat.Channel != channel || chat.Text != text || chat.SenderID != ids[0] || chat.CharacterID != chars[0] || chat.Name != "Chat0" || chat.SentAt.IsZero() {
				t.Fatal(chat)
			}
			return chat
		case <-ctx.Done():
			t.Fatal("chat delivery timeout")
			return Chat{}
		}
	}
	quiet := func(i int) {
		t.Helper()
		select {
		case msg := <-inboxes[i]:
			t.Fatal("private chat leaked", i, msg.Payload)
		case <-time.After(100 * time.Millisecond):
		}
	}
	sendChat := func(channel, target, zone string, audience []string, text string) {
		t.Helper()
		if e := s.SendChat(ctx, strings.ToUpper(ids[0]), Command{Action: "chat", Channel: channel, TargetID: strings.ToUpper(target), Text: text}, zone, audience); e != nil {
			t.Fatal(e)
		}
	}
	if e := s.SendChat(ctx, ids[0], Command{Action: "chat", Channel: "whisper", TargetID: strings.ToUpper(ids[0]), Text: "self"}, "", nil); !errors.Is(e, ErrInvalid) {
		t.Fatal(e)
	}
	sendChat("whisper", ids[1], "", nil, "Curse!")
	receive(0, "whisper", "*****!")
	receive(1, "whisper", "*****!")
	quiet(2)
	sendChat("zone", "", "hub", chars[:2], "Hello hub")
	receive(0, "zone", "Hello hub")
	receive(1, "zone", "Hello hub")
	quiet(2)
	if e := s.SendChat(ctx, ids[0], Command{Action: "chat", Channel: "zone", Text: "forged"}, "hub", chars[1:]); !errors.Is(e, ErrDenied) {
		t.Fatal(e)
	}
	party := do(0, Command{Action: "party_create"}).Party.ID
	do(0, Command{Action: "party_invite", TargetID: ids[1]})
	do(1, Command{Action: "party_accept", GroupID: party})
	sendChat("party", "", "", nil, "Party only")
	receive(0, "party", "Party only")
	saved := receive(1, "party", "Party only")
	quiet(2)
	if yes, e := s.DeliveryAllowed(ctx, ids[2], saved); e != nil || yes {
		t.Fatal(yes, e)
	}
	do(1, Command{Action: "party_leave"})
	if yes, e := s.DeliveryAllowed(ctx, ids[1], saved); e != nil || yes {
		t.Fatal("stale membership delivered", yes, e)
	}
	if e := s.SendChat(ctx, ids[1], Command{Action: "chat", Channel: "party", Text: "outsider"}, "", nil); !errors.Is(e, ErrDenied) {
		t.Fatal(e)
	}
	family := do(0, Command{Action: "family_create", Name: "Chat Family"}).Family.ID
	do(0, Command{Action: "family_invite", TargetID: ids[1]})
	do(1, Command{Action: "family_accept", GroupID: family})
	sendChat("family", "", "", nil, "Family only")
	receive(0, "family", "Family only")
	saved = receive(1, "family", "Family only")
	quiet(2)
	do(1, Command{Action: "mute", TargetID: ids[0]})
	if yes, e := s.DeliveryAllowed(ctx, ids[1], saved); e != nil || yes {
		t.Fatal("mute ignored", yes, e)
	}
	sendChat("whisper", ids[1], "", nil, "Muted")
	receive(0, "whisper", "Muted")
	quiet(1)
	do(1, Command{Action: "unmute", TargetID: ids[0]})
	do(1, Command{Action: "block", TargetID: ids[0]})
	if e := s.SendChat(ctx, ids[0], Command{Action: "chat", Channel: "whisper", TargetID: ids[1], Text: "blocked"}, "", nil); !errors.Is(e, ErrDenied) {
		t.Fatal(e)
	}
	sendChat("family", "", "", nil, "Block skips recipient")
	receive(0, "family", "Block skips recipient")
	quiet(1)
	do(1, Command{Action: "unblock", TargetID: ids[0]})
	do(1, Command{Action: "family_leave"})
	if yes, e := s.DeliveryAllowed(ctx, ids[1], saved); e != nil || yes {
		t.Fatal("former family delivered", yes, e)
	}
	rejected := NewService(db, rdb, p, func(context.Context, string) (string, error) { return "", errors.New("moderator unavailable") })
	if e := rejected.SendChat(ctx, ids[0], Command{Action: "chat", Channel: "zone", Text: "hello"}, "hub", chars); !errors.Is(e, ErrFiltered) {
		t.Fatal(e)
	}
	quiet(0)
	if e := s.DropPresence(ctx, ids[1], ids[1]); e != nil {
		t.Fatal(e)
	}
	if e := s.SendChat(ctx, ids[0], Command{Action: "chat", Channel: "whisper", TargetID: ids[1], Text: "offline"}, "", nil); !errors.Is(e, ErrNotFound) {
		t.Fatal(e)
	}
}
