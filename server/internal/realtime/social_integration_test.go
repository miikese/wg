package realtime_test

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/project-mission/project-mission/server/internal/auth"
	"github.com/project-mission/project-mission/server/internal/health"
	"github.com/project-mission/project-mission/server/internal/houses"
	"github.com/project-mission/project-mission/server/internal/httpapi"
	"github.com/project-mission/project-mission/server/internal/protocol"
	"github.com/project-mission/project-mission/server/internal/realtime"
	"github.com/project-mission/project-mission/server/internal/skills"
	"github.com/project-mission/project-mission/server/internal/social"
	"github.com/project-mission/project-mission/server/internal/testutil"
	"github.com/project-mission/project-mission/server/internal/wardrobe"
	"github.com/project-mission/project-mission/server/internal/world"
	"github.com/project-mission/project-mission/server/migrations"
	"github.com/redis/go-redis/v9"
)

type socialPeer struct {
	conn      *websocket.Conn
	responses chan protocol.ServerMessage
	chats     chan social.Chat
	snapshots chan protocol.ServerMessage
	done      chan struct{}
}

func newSocialPeer(ctx context.Context, c *websocket.Conn) *socialPeer {
	p := &socialPeer{conn: c, responses: make(chan protocol.ServerMessage, 64), chats: make(chan social.Chat, 64), snapshots: make(chan protocol.ServerMessage, 16), done: make(chan struct{})}
	go func() {
		defer close(p.done)
		for {
			_, raw, err := c.Read(ctx)
			if err != nil {
				return
			}
			var m protocol.ServerMessage
			if err = json.Unmarshal(raw, &m); err != nil {
				return
			}
			var output chan protocol.ServerMessage
			switch m.Type {
			case "social", "error":
				output = p.responses
			case "snapshot":
				output = p.snapshots
			case "chat":
				var chat social.Chat
				if err = json.Unmarshal(m.Chat, &chat); err != nil {
					return
				}
				select {
				case p.chats <- chat:
				case <-ctx.Done():
					return
				}
				continue
			default:
				continue
			}
			select {
			case output <- m:
			case <-ctx.Done():
				return
			}
		}
	}()
	return p
}

func (p *socialPeer) call(ctx context.Context, t *testing.T, c social.Command, wantError string) social.State {
	t.Helper()
	raw, err := json.Marshal(c)
	if err != nil {
		t.Fatal(err)
	}
	message, err := json.Marshal(protocol.ClientMessage{Version: 1, Type: "social", Social: raw})
	if err != nil {
		t.Fatal(err)
	}
	send(ctx, t, p.conn, string(message))
	var response protocol.ServerMessage
	select {
	case response = <-p.responses:
	case <-p.done:
		t.Fatal("socket ended during", c.Action)
	case <-ctx.Done():
		t.Fatal("social response timeout", c.Action)
	}
	if wantError != "" {
		if response.Error == nil || response.Error.Code != wantError {
			t.Fatal(c.Action, response)
		}
		return social.State{}
	}
	if response.Type != "social" || response.Action != c.Action {
		t.Fatal(c.Action, response)
	}
	if c.Action == "chat" {
		if string(response.Social) != `{"sent":true}` {
			t.Fatal(response)
		}
		return social.State{}
	}
	var state social.State
	if err = json.Unmarshal(response.Social, &state); err != nil {
		t.Fatal(err)
	}
	if state.SelfID == "" {
		t.Fatal("missing authenticated social identity", state)
	}
	return state
}

func (p *socialPeer) chat(ctx context.Context, t *testing.T, channel, text, sender string) social.Chat {
	t.Helper()
	select {
	case c := <-p.chats:
		if c.Channel != channel || c.Text != text || c.SenderID != sender {
			t.Fatal("wrong chat", c)
		}
		return c
	case <-p.done:
		t.Fatal("socket ended awaiting chat")
	case <-ctx.Done():
		t.Fatal("chat timeout")
	}
	return social.Chat{}
}
func (p *socialPeer) quiet(t *testing.T) {
	t.Helper()
	select {
	case c := <-p.chats:
		t.Fatal("unauthorized chat delivered", c)
	case <-time.After(150 * time.Millisecond):
	}
}
func (p *socialPeer) snapshot(ctx context.Context, t *testing.T, zone string) {
	t.Helper()
	select {
	case m := <-p.snapshots:
		if m.ZoneID != zone {
			t.Fatal(m)
		}
	case <-ctx.Done():
		t.Fatal("snapshot timeout")
	}
}

func TestSocialGatewayIntegration(t *testing.T) {
	deps := testutil.StartDependencies(t)
	if err := migrations.Apply(deps.DatabaseURL, false); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	db, err := pgxpool.New(ctx, deps.DatabaseURL)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	rdb := redis.NewClient(&redis.Options{Addr: deps.RedisAddr})
	defer func() { _ = rdb.Close() }()
	if err = wardrobe.SeedItems(ctx, db, "../../../content/items.json"); err != nil {
		t.Fatal(err)
	}
	layouts, err := houses.Load("../../../content/houses")
	if err != nil {
		t.Fatal(err)
	}
	tokens, err := auth.NewTokens(strings.Repeat("s", 32), 2*time.Minute, 3*time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	tree, err := skills.LoadTree("../../../content/skills.json")
	if err != nil {
		t.Fatal(err)
	}
	accounts, err := auth.NewService(ctx, db, auth.NewPasswords(1), tokens, tree)
	if err != nil {
		t.Fatal(err)
	}
	content, err := world.LoadContent("../../../content/world.json")
	if err != nil {
		t.Fatal(err)
	}
	clock, err := world.NewClock(time.Now(), 24*time.Minute, content.Clock)
	if err != nil {
		t.Fatal(err)
	}
	w, err := world.Start(ctx, content, clock, layouts)
	if err != nil {
		t.Fatal(err)
	}
	defer w.Close()
	policy, err := social.LoadPolicy("../../../content/social.json")
	if err != nil {
		t.Fatal(err)
	}
	// Exercise production budgets independently below; this long flow uses a larger test budget.
	policy.ChatRateLimit = 100
	policy.RequestRateLimit = 1000
	policy.PresenceTTLSeconds = 3
	policy.PresenceHeartbeatSeconds = 1
	socials := social.NewService(db, rdb, policy, social.WordFilter([]string{"curse"}))
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	h := realtime.NewHouseHandler(ctx, w, tokens, accounts, logger, wardrobe.NewService(db), houses.NewService(db, layouts)).WithSocial(socials)
	defer func() {
		if e := h.Shutdown(context.WithoutCancel(ctx)); e != nil {
			t.Error(e)
		}
	}()
	server := httptest.NewServer(httpapi.NewRouter(logger, health.NewHandler(nil, time.Second), http.NotFoundHandler(), h))
	defer server.Close()
	url := "ws" + strings.TrimPrefix(server.URL, "http") + "/api/v1/ws"
	ids, access := make([]string, 3), make([]string, 3)
	peers := make([]*socialPeer, 3)
	for i := range ids {
		player, e := accounts.Register(ctx, fmt.Sprintf("social-gateway%d@example.com", i), "social gateway password")
		if e != nil {
			t.Fatal(e)
		}
		ids[i] = player.ID
		if _, e = accounts.CreateCharacter(ctx, player.ID, fmt.Sprintf("GatewaySocial%d", i)); e != nil {
			t.Fatal(e)
		}
		pair, e := accounts.Login(ctx, player.Email, "social gateway password")
		if e != nil {
			t.Fatal(e)
		}
		access[i] = pair.AccessToken
		c := dial(ctx, t, url, access[i])
		send(ctx, t, c, `{"version":1,"type":"join_zone","zone_id":"hub"}`)
		readType(ctx, t, c, "snapshot")
		readType(ctx, t, c, "world_time")
		peers[i] = newSocialPeer(ctx, c)
	}
	a, b, outsider := peers[0], peers[1], peers[2]
	a.call(ctx, t, social.Command{Action: "friend_request", TargetID: ids[1]}, "")
	if st := b.call(ctx, t, social.Command{Action: "list"}, ""); len(st.Friends) != 1 || st.Friends[0].Status != "incoming" || st.Friends[0].Online {
		t.Fatal("pending presence exposed", st)
	}
	b.call(ctx, t, social.Command{Action: "friend_accept", TargetID: ids[0]}, "")
	if st := a.call(ctx, t, social.Command{Action: "list"}, ""); st.SelfID != ids[0] || len(st.Friends) != 1 || !st.Friends[0].Online || !st.PresenceAvailable {
		t.Fatal(st)
	}
	// A second socket has a distinct lease and cannot clear the active socket's presence.
	second := dial(ctx, t, url, access[0])
	send(ctx, t, second, `{"version":1,"type":"social","social":{"action":"list"}}`)
	readType(ctx, t, second, "social")
	if n, e := rdb.ZCard(ctx, "mission:social:presence:"+ids[0]).Result(); e != nil || n != 2 {
		t.Fatal(n, e)
	}
	_ = second.CloseNow()
	deadline := time.Now().Add(3 * time.Second)
	for {
		n, e := rdb.ZCard(ctx, "mission:social:presence:"+ids[0]).Result()
		if e != nil {
			t.Fatal(e)
		}
		if n == 1 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("duplicate lease cleanup", n)
		}
		time.Sleep(10 * time.Millisecond)
	}
	time.Sleep(3200 * time.Millisecond)
	if yes, e := socials.Online(ctx, ids[0]); e != nil || !yes {
		t.Fatal("heartbeat failed", yes, e)
	}
	a.call(ctx, t, social.Command{Action: "chat", Channel: "zone", Text: "Curse!"}, "")
	a.chat(ctx, t, "zone", "*****!", ids[0])
	b.chat(ctx, t, "zone", "*****!", ids[0])
	outsider.chat(ctx, t, "zone", "*****!", ids[0])
	party := a.call(ctx, t, social.Command{Action: "party_create"}, "").Party.ID
	a.call(ctx, t, social.Command{Action: "party_invite", TargetID: ids[1]}, "")
	if st := b.call(ctx, t, social.Command{Action: "list"}, ""); len(st.PartyInvites) != 1 || st.PartyInvites[0].GroupID != party {
		t.Fatal(st)
	}
	outsider.call(ctx, t, social.Command{Action: "party_accept", GroupID: party}, "social_not_found")
	b.call(ctx, t, social.Command{Action: "party_accept", GroupID: party}, "")
	a.call(ctx, t, social.Command{Action: "chat", Channel: "party", Text: "Private party"}, "")
	a.chat(ctx, t, "party", "Private party", ids[0])
	b.chat(ctx, t, "party", "Private party", ids[0])
	outsider.quiet(t)
	outsider.call(ctx, t, social.Command{Action: "chat", Channel: "party", Text: "intrusion"}, "social_denied")
	family := a.call(ctx, t, social.Command{Action: "family_create", Name: "Gateway Crew"}, "").Family.ID
	a.call(ctx, t, social.Command{Action: "family_invite", TargetID: ids[1]}, "")
	b.call(ctx, t, social.Command{Action: "family_accept", GroupID: family}, "")
	a.call(ctx, t, social.Command{Action: "family_rank", TargetID: ids[1], Rank: "captain"}, "")
	a.call(ctx, t, social.Command{Action: "chat", Channel: "family", Text: "Private family"}, "")
	a.chat(ctx, t, "family", "Private family", ids[0])
	b.chat(ctx, t, "family", "Private family", ids[0])
	outsider.quiet(t)
	// The sender's identity/name and the whisper scope come from the server.
	a.call(ctx, t, social.Command{Action: "chat", Channel: "whisper", TargetID: ids[1], Text: "Hello friend"}, "")
	c := b.chat(ctx, t, "whisper", "Hello friend", ids[0])
	if c.Name != "GatewaySocial0" || c.ScopeID != ids[1] {
		t.Fatal(c)
	}
	a.chat(ctx, t, "whisper", "Hello friend", ids[0])
	outsider.quiet(t)
	b.call(ctx, t, social.Command{Action: "mute", TargetID: ids[0]}, "")
	a.call(ctx, t, social.Command{Action: "chat", Channel: "party", Text: "Muted party"}, "")
	a.chat(ctx, t, "party", "Muted party", ids[0])
	b.quiet(t)
	b.call(ctx, t, social.Command{Action: "unmute", TargetID: ids[0]}, "")
	b.call(ctx, t, social.Command{Action: "block", TargetID: ids[0]}, "")
	a.call(ctx, t, social.Command{Action: "chat", Channel: "whisper", TargetID: ids[1], Text: "blocked"}, "social_denied")
	if st := a.call(ctx, t, social.Command{Action: "list"}, ""); len(st.Friends) != 0 {
		t.Fatal("block did not remove friendship", st)
	}
	b.call(ctx, t, social.Command{Action: "report", TargetID: ids[0], Reason: "Chat harassment"}, "")
	b.call(ctx, t, social.Command{Action: "unblock", TargetID: ids[0]}, "")
	// Isolate hub and each house through actual authoritative transfers.
	houseSend(ctx, t, a.conn, "enter_house", ids[0], "")
	a.snapshot(ctx, t, "house:"+ids[0])
	houseSend(ctx, t, b.conn, "enter_house", ids[1], "")
	b.snapshot(ctx, t, "house:"+ids[1])
	a.call(ctx, t, social.Command{Action: "chat", Channel: "zone", Text: "Private home"}, "")
	a.chat(ctx, t, "zone", "Private home", ids[0])
	b.quiet(t)
	outsider.quiet(t)
	outsider.call(ctx, t, social.Command{Action: "chat", Channel: "zone", Text: "Hub only"}, "")
	outsider.chat(ctx, t, "zone", "Hub only", ids[2])
	a.quiet(t)
	b.quiet(t)
	a.call(ctx, t, social.Command{Action: "chat", Channel: "party", Text: "Across instances"}, "")
	a.chat(ctx, t, "party", "Across instances", ids[0])
	b.chat(ctx, t, "party", "Across instances", ids[0])
	outsider.quiet(t)
	// Server balances, role checks, durable retry keys, and private ledger state reach the public socket.
	if _, err = db.Exec(ctx, `UPDATE characters SET coins=100 WHERE player_id=$1`, ids[1]); err != nil {
		t.Fatal(err)
	}
	deposit := social.Command{Action: "vault_deposit", Amount: 50, RequestID: "00000000-0000-0000-0000-000000000090"}
	if st := b.call(ctx, t, deposit, ""); st.Family.VaultCoins != 50 {
		t.Fatal(st)
	}
	if st := b.call(ctx, t, deposit, ""); st.Family.VaultCoins != 50 {
		t.Fatal("retry duplicated", st)
	}
	outsider.call(ctx, t, social.Command{Action: "vault_withdraw", Amount: 1, RequestID: "00000000-0000-0000-0000-000000000091"}, "social_not_found")
	b.call(ctx, t, social.Command{Action: "vault_withdraw", Amount: 50, RequestID: "00000000-0000-0000-0000-000000000092"}, "")
	if st := outsider.call(ctx, t, social.Command{Action: "family_leaderboard"}, ""); len(st.Leaderboard) != 1 || st.Family != nil || st.Party != nil || len(st.Preferences) != 0 {
		t.Fatal("private state leaked", st)
	}
	// Invalid nested actor fields close only the offending connection.
	forged := dial(ctx, t, url, access[2])
	send(ctx, t, forged, `{"version":1,"type":"social","social":{"action":"list","actor_id":"`+ids[0]+`"}}`)
	if m := readType(ctx, t, forged, "error"); m.Error == nil || m.Error.Code != "invalid_input" {
		t.Fatal(m)
	}
	if _, _, e := forged.Read(ctx); websocket.CloseStatus(e) != websocket.StatusPolicyViolation {
		t.Fatal(e)
	}
	_ = forged.CloseNow()
	// Both limits are account-wide even when a fresh socket is opened.
	limitedPolicy := policy
	limitedPolicy.ChatRateLimit = 2
	limitedPolicy.RequestRateLimit = 100
	limited := realtime.NewHandler(ctx, w, tokens, accounts, logger).WithSocial(social.NewService(db, rdb, limitedPolicy, nil))
	defer func() {
		if e := limited.Shutdown(context.WithoutCancel(ctx)); e != nil {
			t.Error(e)
		}
	}()
	limitedServer := httptest.NewServer(httpapi.NewRouter(logger, health.NewHandler(nil, time.Second), http.NotFoundHandler(), limited))
	defer limitedServer.Close()
	if err = rdb.Del(ctx, "mission:social:rate:chat:"+ids[2], "mission:social:rate:request:"+ids[2]).Err(); err != nil {
		t.Fatal(err)
	}
	limitedURL := "ws" + strings.TrimPrefix(limitedServer.URL, "http") + "/api/v1/ws"
	limitedPeer := newSocialPeer(ctx, dial(ctx, t, limitedURL, access[2]))
	for i := 0; i < 2; i++ {
		limitedPeer.call(ctx, t, social.Command{Action: "chat", Channel: "whisper", TargetID: ids[0], Text: "Limited"}, "")
		limitedPeer.chat(ctx, t, "whisper", "Limited", ids[2])
		outsider.chat(ctx, t, "whisper", "Limited", ids[2])
		a.chat(ctx, t, "whisper", "Limited", ids[2])
	}
	limitedPeer.call(ctx, t, social.Command{Action: "chat", Channel: "whisper", TargetID: ids[0], Text: "Too many"}, "rate_limited")
	limitedPeer.call(ctx, t, social.Command{Action: "chat", Channel: "zone", Text: "Not joined"}, "not_joined")
	_ = limitedPeer.conn.CloseNow()
	<-limitedPeer.done
	reconnected := newSocialPeer(ctx, dial(ctx, t, limitedURL, access[2]))
	reconnected.call(ctx, t, social.Command{Action: "chat", Channel: "whisper", TargetID: ids[0], Text: "New socket"}, "rate_limited")
	if err = rdb.Set(ctx, "mission:social:rate:request:"+ids[2], 100, time.Minute).Err(); err != nil {
		t.Fatal(err)
	}
	reconnected.call(ctx, t, social.Command{Action: "list"}, "rate_limited")
	_ = reconnected.conn.CloseNow()
	<-reconnected.done
	// Reconnect preserves family/party/preferences; disconnect removes presence, not membership.
	_ = b.conn.CloseNow()
	<-b.done
	deadline = time.Now().Add(3 * time.Second)
	for {
		yes, e := socials.Online(ctx, ids[1])
		if e != nil {
			t.Fatal(e)
		}
		if !yes {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("server disconnect cleanup pending")
		}
		time.Sleep(10 * time.Millisecond)
	}
	b = newSocialPeer(ctx, dial(ctx, t, url, access[1]))
	send(ctx, t, b.conn, `{"version":1,"type":"join_zone","zone_id":"hub"}`)
	b.snapshot(ctx, t, "hub")
	if st := b.call(ctx, t, social.Command{Action: "list"}, ""); st.Family == nil || st.Family.ID != family || st.Party == nil || st.Party.ID != party {
		t.Fatal("reconnect lost membership", st)
	}
	if err = h.Shutdown(ctx); err != nil {
		t.Fatal(err)
	}
	for _, p := range []*socialPeer{a, b, outsider} {
		select {
		case <-p.done:
		case <-ctx.Done():
			t.Fatal("shutdown left socket reader")
		}
	}
	for _, id := range ids {
		if yes, e := socials.Online(ctx, id); e != nil || yes {
			t.Fatal("shutdown left presence", id, yes, e)
		}
	}
}
