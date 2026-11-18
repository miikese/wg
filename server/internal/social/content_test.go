package social

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestPolicyValidationAndFilter(t *testing.T) {
	p, err := LoadPolicy("../../../content/social.json")
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "social.json")
	cases := []func(*Policy){func(p *Policy) { p.PartyMaxMembers = 5 }, func(p *Policy) { p.FamilyMaxMembers = 0 }, func(p *Policy) { p.InviteTTLSeconds = 0 }, func(p *Policy) { p.PresenceHeartbeatSeconds = p.PresenceTTLSeconds }, func(p *Policy) { p.ChatMaxRunes = 0 }, func(p *Policy) { p.ChatRateLimit = 0 }, func(p *Policy) { p.RequestRateWindowSeconds = 0 }, func(p *Policy) { p.MaxVaultTransfer = -1 }, func(p *Policy) { p.BlockedWords = []string{"two words"} }, func(p *Policy) { p.FamilyBase = "\n" }}
	for i, edit := range cases {
		bad := p
		edit(&bad)
		raw, e := json.Marshal(bad)
		if e != nil {
			t.Fatal(e)
		}
		if e = os.WriteFile(path, raw, 0600); e != nil {
			t.Fatal(e)
		}
		if _, e = LoadPolicy(path); e == nil {
			t.Fatal("bad policy accepted", i)
		}
	}
	for _, raw := range []string{`{}`, `{"unknown":true}`, `{} {}`} {
		if err = os.WriteFile(path, []byte(raw), 0600); err != nil {
			t.Fatal(err)
		}
		if _, err = LoadPolicy(path); err == nil {
			t.Fatal(raw)
		}
	}
	filter := WordFilter([]string{"curse", "méchant"})
	out, err := filter(context.Background(), "Curse! curses, méchant.")
	if err != nil || out != "*****! curses, *******." {
		t.Fatal(out, err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err = filter(ctx, "hi"); err == nil {
		t.Fatal("canceled filter succeeded")
	}
}

func TestStrictSocialCommands(t *testing.T) {
	id := "00000000-0000-0000-0000-000000000001"
	good := []string{`{"action":"list"}`, `{"action":"friend_request","target_id":"` + id + `"}`, `{"action":"family_rank","target_id":"` + id + `","rank":"captain"}`, `{"action":"vault_deposit","amount":1,"request_id":"` + id + `"}`, `{"action":"chat","channel":"zone","text":"Hello"}`}
	for _, raw := range good {
		if _, err := DecodeCommand([]byte(raw)); err != nil {
			t.Fatal(raw, err)
		}
	}
	upper := "AAAAAAAA-AAAA-4AAA-8AAA-AAAAAAAAAAAA"
	for _, field := range []string{"target_id", "group_id", "request_id"} {
		action := "friend_request"
		extra := ""
		if field == "group_id" {
			action = "party_accept"
		}
		if field == "request_id" {
			action = "vault_deposit"
			extra = `,"amount":1`
		}
		c, e := DecodeCommand([]byte(`{"action":"` + action + `","` + field + `":"` + upper + `"` + extra + `}`))
		if e != nil || c.TargetID+c.GroupID+c.RequestID != strings.ToLower(upper) {
			t.Fatal(c, e)
		}
	}
	bad := []string{`{}`, `{"action":"unknown"}`, `{"action":"list","target_id":""}`, `{"action":"list","amount":null}`, `{"action":"friend_request","target_id":"bad"}`, `{"action":"family_rank","target_id":"` + id + `","rank":"boss"}`, `{"action":"chat","channel":"whisper","text":"hi"}`, `{"action":"chat","channel":"zone","text":"hi","target_id":"` + id + `"}`, `{"action":"report","target_id":"` + id + `","reason":"\n"}`, `{"action":"vault_deposit","amount":-1,"request_id":"` + id + `"}`, `{"action":"list"} {}`, `{"action":null}`}
	for _, raw := range bad {
		if _, err := DecodeCommand([]byte(raw)); err == nil {
			t.Fatal("accepted", raw)
		}
	}
	if plainText(strings.Repeat("é", 501), 1, 500) || plainText(" hi", 1, 500) || plainText("hi\x00", 1, 500) {
		t.Fatal("unsafe text accepted")
	}
}
