package social

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/project-mission/project-mission/server/internal/testutil"
	"github.com/project-mission/project-mission/server/migrations"
	"github.com/redis/go-redis/v9"
)

func TestSocialPersistenceIntegration(t *testing.T) {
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
	policy, err := LoadPolicy("../../../content/social.json")
	if err != nil {
		t.Fatal(err)
	}
	s := NewService(db, rdb, policy, nil)
	ids := make([]string, 9)
	for i := range ids {
		ids[i] = fmt.Sprintf("aaaaaaaa-aaaa-4aaa-8aaa-%012d", i+1)
		if _, err = db.Exec(ctx, `INSERT INTO players(id,email,password_hash) VALUES($1,$2,'hash')`, ids[i], fmt.Sprintf("social%d@example.com", i)); err != nil {
			t.Fatal(err)
		}
		if _, err = db.Exec(ctx, `INSERT INTO characters(player_id,name,coins,xp) VALUES($1,$2,1000,$3)`, ids[i], fmt.Sprintf("Social%d", i), i*100); err != nil {
			t.Fatal(err)
		}
	}
	do := func(a int, c Command) State {
		t.Helper()
		st, e := s.Execute(ctx, ids[a], c)
		if e != nil {
			t.Fatalf("%s: %v", c.Action, e)
		}
		return st
	}
	deny := func(a int, c Command, want error) {
		t.Helper()
		_, e := s.Execute(ctx, ids[a], c)
		if !errors.Is(e, want) {
			t.Fatalf("%s: got %v want %v", c.Action, e, want)
		}
	}
	target := func(action string, b int) Command { return Command{Action: action, TargetID: ids[b]} }
	t.Run("canonical social identity and self target rejection", func(t *testing.T) {
		st, e := s.Execute(ctx, strings.ToUpper(ids[0]), Command{Action: "list"})
		if e != nil || st.SelfID != ids[0] {
			t.Fatal(st, e)
		}
		for _, action := range []string{"friend_request", "friend_accept", "friend_remove", "block", "unblock", "mute", "unmute", "report", "party_invite", "party_kick", "family_invite", "family_kick", "family_rank", "family_transfer"} {
			deny(0, Command{Action: action, TargetID: strings.ToUpper(ids[0]), Rank: "captain", Reason: "Self"}, ErrInvalid)
		}
	})
	t.Run("friends direction block remove and persistence", func(t *testing.T) {
		st := do(0, Command{Action: "friend_request", TargetID: strings.ToUpper(ids[1])})
		if len(st.Friends) != 1 || st.Friends[0].Status != "outgoing" {
			t.Fatal(st)
		}
		deny(0, target("friend_accept", 1), ErrNotFound)
		deny(1, target("friend_request", 0), ErrConflict)
		st = do(1, Command{Action: "list"})
		if len(st.Friends) != 1 || st.Friends[0].Status != "incoming" {
			t.Fatal(st)
		}
		do(1, target("friend_accept", 0))
		st, e := NewService(db, rdb, policy, nil).Execute(ctx, ids[0], Command{Action: "list"})
		if e != nil || len(st.Friends) != 1 || st.Friends[0].Status != "accepted" {
			t.Fatal(st, e)
		}
		do(1, target("friend_remove", 0))
		if st = do(0, Command{Action: "list"}); len(st.Friends) != 0 {
			t.Fatal(st)
		}
		do(0, target("friend_request", 1))
		do(1, target("block", 0))
		deny(0, target("friend_request", 1), ErrDenied)
		deny(1, target("friend_accept", 0), ErrDenied)
		st = do(1, target("mute", 0))
		if len(st.Preferences) != 1 || !st.Preferences[0].Blocked || !st.Preferences[0].Muted {
			t.Fatal(st)
		}
		st = do(1, target("unblock", 0))
		if st.Preferences[0].Blocked || !st.Preferences[0].Muted {
			t.Fatal(st)
		}
		do(1, target("unmute", 0))
		do(0, target("friend_request", 1))
		do(1, target("friend_accept", 0))
		deny(0, target("block", 0), ErrInvalid)
		deny(0, Command{Action: "friend_request", TargetID: "00000000-0000-0000-0000-000000000000"}, ErrNotFound)
		do(0, Command{Action: "report", TargetID: ids[1], Reason: "Repeated harassment"})
		var n int
		if e = db.QueryRow(ctx, `SELECT count(*) FROM player_reports WHERE reporter=$1 AND target_id=$2`, ids[0], ids[1]).Scan(&n); e != nil || n != 1 {
			t.Fatal(n, e)
		}
	})
	t.Run("party invitation ownership expiry capacity and leader succession", func(t *testing.T) {
		st := do(0, Command{Action: "party_create"})
		party := st.Party.ID
		deny(0, Command{Action: "party_kick", TargetID: strings.ToUpper(ids[0])}, ErrInvalid)
		if st = do(0, Command{Action: "list"}); st.Party == nil || len(st.Party.Members) != 1 {
			t.Fatal("self kick damaged party", st)
		}
		deny(0, Command{Action: "party_create"}, ErrConflict)
		deny(1, Command{Action: "party_accept", GroupID: party}, ErrNotFound)
		do(0, target("party_invite", 1))
		st = do(1, Command{Action: "list"})
		if len(st.PartyInvites) != 1 {
			t.Fatal(st)
		}
		do(1, Command{Action: "party_decline", GroupID: party})
		deny(1, Command{Action: "party_accept", GroupID: party}, ErrNotFound)
		do(0, target("party_invite", 1))
		if _, e := db.Exec(ctx, `UPDATE party_invites SET expires_at=now()-interval '1 second'`); e != nil {
			t.Fatal(e)
		}
		deny(1, Command{Action: "party_accept", GroupID: party}, ErrNotFound)
		do(0, target("party_invite", 1))
		do(1, Command{Action: "party_accept", GroupID: strings.ToUpper(party)})
		deny(1, target("party_invite", 2), ErrDenied)
		deny(1, target("party_kick", 0), ErrDenied)
		for _, b := range []int{2, 3, 4} {
			do(0, target("party_invite", b))
		}
		var wg sync.WaitGroup
		errs := make(chan error, 3)
		for _, b := range []int{2, 3, 4} {
			wg.Add(1)
			go func(b int) {
				defer wg.Done()
				_, e := s.Execute(ctx, ids[b], Command{Action: "party_accept", GroupID: party})
				errs <- e
			}(b)
		}
		wg.Wait()
		close(errs)
		success, full := 0, 0
		for e := range errs {
			switch {
			case e == nil:
				success++
			case errors.Is(e, ErrFull):
				full++
			default:
				t.Fatal(e)
			}
		}
		if success != 2 || full != 1 {
			t.Fatal(success, full)
		}
		st = do(0, Command{Action: "list"})
		if len(st.Party.Members) != 4 {
			t.Fatal(st)
		}
		do(0, target("party_kick", 1))
		if st = do(1, Command{Action: "list"}); st.Party != nil {
			t.Fatal(st)
		}
		st = do(0, Command{Action: "party_leave"})
		if st.Party != nil {
			t.Fatal(st)
		}
		for _, b := range []int{2, 3, 4} {
			st = do(b, Command{Action: "list"})
			if st.Party != nil {
				do(b, Command{Action: "party_leave"})
			}
		}
		var n int
		if e := db.QueryRow(ctx, `SELECT count(*) FROM parties`).Scan(&n); e != nil || n != 0 {
			t.Fatal(n, e)
		}
	})
	t.Run("families ranks invitations vault retry and atomic concurrency", func(t *testing.T) {
		st := do(0, Command{Action: "family_create", Name: "The Night Crew"})
		family := st.Family.ID
		deny(0, Command{Action: "family_kick", TargetID: strings.ToUpper(ids[0])}, ErrInvalid)
		if st = do(0, Command{Action: "list"}); st.Family == nil || memberRank(st.Family, ids[0]) != "boss" {
			t.Fatal("self kick damaged family", st)
		}
		if st.Family.BaseKey != policy.FamilyBase || st.Family.Members[0].Rank != "boss" {
			t.Fatal(st)
		}
		deny(6, Command{Action: "family_create", Name: "the night crew"}, ErrConflict)
		deny(1, Command{Action: "family_accept", GroupID: family}, ErrNotFound)
		do(0, target("family_invite", 1))
		do(1, Command{Action: "family_decline", GroupID: family})
		deny(1, Command{Action: "family_accept", GroupID: family}, ErrNotFound)
		do(0, target("family_invite", 1))
		if _, e := db.Exec(ctx, `UPDATE family_invites SET expires_at=now()-interval '1 second'`); e != nil {
			t.Fatal(e)
		}
		deny(1, Command{Action: "family_accept", GroupID: family}, ErrNotFound)
		do(0, target("family_invite", 1))
		do(1, Command{Action: "family_accept", GroupID: strings.ToUpper(family)})
		deny(1, target("family_invite", 2), ErrDenied)
		do(0, Command{Action: "family_rank", TargetID: ids[1], Rank: "captain"})
		do(1, target("family_invite", 2))
		do(0, Command{Action: "family_rank", TargetID: ids[1], Rank: "member"})
		deny(2, Command{Action: "family_accept", GroupID: family}, ErrDenied)
		do(0, Command{Action: "family_rank", TargetID: ids[1], Rank: "captain"})
		do(2, Command{Action: "family_accept", GroupID: family})
		deny(2, Command{Action: "family_rank", TargetID: ids[1], Rank: "member"}, ErrDenied)
		do(0, Command{Action: "family_rank", TargetID: ids[2], Rank: "captain"})
		deny(1, target("family_kick", 2), ErrDenied)
		do(0, Command{Action: "family_rank", TargetID: ids[2], Rank: "member"})
		deny(1, target("family_kick", 0), ErrDenied)
		deny(2, target("family_kick", 1), ErrDenied)
		deny(0, Command{Action: "family_leave"}, ErrDenied)
		do(0, target("family_invite", 3))
		do(3, target("block", 0))
		deny(3, Command{Action: "family_accept", GroupID: family}, ErrNotFound)
		do(3, target("unblock", 0))
		request := "00000000-0000-0000-0000-000000000001"
		deposit := Command{Action: "vault_deposit", Amount: 600, RequestID: request}
		do(2, deposit)
		do(2, deposit)
		var retryWG sync.WaitGroup
		for i := 0; i < 8; i++ {
			retryWG.Add(1)
			go func() {
				defer retryWG.Done()
				if _, e := s.Execute(ctx, ids[2], deposit); e != nil {
					t.Error(e)
				}
			}()
		}
		retryWG.Wait()
		deny(2, Command{Action: "vault_deposit", Amount: 601, RequestID: request}, ErrConflict)
		deny(2, Command{Action: "vault_withdraw", Amount: 1, RequestID: "00000000-0000-0000-0000-000000000002"}, ErrDenied)
		deny(2, Command{Action: "vault_deposit", Amount: 500, RequestID: "00000000-0000-0000-0000-000000000003"}, ErrFunds)
		deny(0, Command{Action: "family_disband"}, ErrFunds)
		var coins int64
		if e := db.QueryRow(ctx, `SELECT coins FROM characters WHERE player_id=$1`, ids[2]).Scan(&coins); e != nil || coins != 400 {
			t.Fatal(coins, e)
		}
		var wg sync.WaitGroup
		errs := make(chan error, 2)
		for b := 0; b < 2; b++ {
			wg.Add(1)
			go func(b int) {
				defer wg.Done()
				_, e := s.Execute(ctx, ids[b], Command{Action: "vault_withdraw", Amount: 400, RequestID: fmt.Sprintf("00000000-0000-0000-0000-%012d", b+10)})
				errs <- e
			}(b)
		}
		wg.Wait()
		close(errs)
		success, funds := 0, 0
		for e := range errs {
			switch {
			case e == nil:
				success++
			case errors.Is(e, ErrFunds):
				funds++
			default:
				t.Fatal(e)
			}
		}
		if success != 1 || funds != 1 {
			t.Fatal(success, funds)
		}
		st = do(0, Command{Action: "list"})
		if st.Family.VaultCoins != 200 {
			t.Fatal(st)
		}
		var total int64
		if e := db.QueryRow(ctx, `SELECT (SELECT sum(coins) FROM characters)+(SELECT sum(vault_coins) FROM families)`).Scan(&total); e != nil || total != 9000 {
			t.Fatal("coin conservation", total, e)
		}
		standings := do(0, Command{Action: "family_leaderboard"}).Leaderboard
		if len(standings) != 1 || standings[0].XP != 300 || standings[0].Members != 3 {
			t.Fatal(standings)
		}
		do(1, target("family_kick", 2))
		if st = do(2, Command{Action: "list"}); st.Family != nil {
			t.Fatal(st)
		}
		do(0, target("family_transfer", 1))
		deny(0, Command{Action: "family_disband"}, ErrDenied)
		do(0, Command{Action: "family_leave"})
		do(1, Command{Action: "vault_withdraw", Amount: 200, RequestID: "00000000-0000-0000-0000-000000000020"})
		do(1, Command{Action: "family_disband"})
		if st = do(1, Command{Action: "list"}); st.Family != nil {
			t.Fatal(st)
		}
	})
	t.Run("family capacity concurrent accepts", func(t *testing.T) {
		limited := policy
		limited.FamilyMaxMembers = 3
		service := NewService(db, rdb, limited, nil)
		st, e := service.Execute(ctx, ids[5], Command{Action: "family_create", Name: "Capacity Crew"})
		if e != nil {
			t.Fatal(e)
		}
		for _, b := range []int{6, 7, 8} {
			if _, e = service.Execute(ctx, ids[5], target("family_invite", b)); e != nil {
				t.Fatal(e)
			}
		}
		var wg sync.WaitGroup
		errs := make(chan error, 3)
		for _, b := range []int{6, 7, 8} {
			wg.Add(1)
			go func(b int) {
				defer wg.Done()
				_, e := service.Execute(ctx, ids[b], Command{Action: "family_accept", GroupID: st.Family.ID})
				errs <- e
			}(b)
		}
		wg.Wait()
		close(errs)
		success, full := 0, 0
		for e := range errs {
			switch {
			case e == nil:
				success++
			case errors.Is(e, ErrFull):
				full++
			default:
				t.Fatal(e)
			}
		}
		if success != 2 || full != 1 {
			t.Fatal(success, full)
		}
	})
	t.Run("transaction rollback and account cascade", func(t *testing.T) {
		// A ledger failure must roll back both sides of the transfer.
		if _, e := db.Exec(ctx, `ALTER TABLE family_vault_ledger ADD CONSTRAINT test_ledger_failure CHECK(amount<>123)`); e != nil {
			t.Fatal(e)
		}
		before := do(5, Command{Action: "list"}).Family.VaultCoins
		var beforeCoins int64
		if e := db.QueryRow(ctx, `SELECT coins FROM characters WHERE player_id=$1`, ids[5]).Scan(&beforeCoins); e != nil {
			t.Fatal(e)
		}
		transfer := Command{Action: "vault_deposit", Amount: 123, RequestID: "00000000-0000-0000-0000-000000000030"}
		if _, e := s.Execute(ctx, ids[5], transfer); e == nil {
			t.Fatal("ledger constraint ignored")
		}
		if after := do(5, Command{Action: "list"}).Family.VaultCoins; after != before {
			t.Fatal(before, after)
		}
		var afterCoins int64
		if e := db.QueryRow(ctx, `SELECT coins FROM characters WHERE player_id=$1`, ids[5]).Scan(&afterCoins); e != nil || afterCoins != beforeCoins {
			t.Fatal("failed ledger debited character", beforeCoins, afterCoins, e)
		}
		var receipts int
		if e := db.QueryRow(ctx, `SELECT count(*) FROM family_vault_ledger WHERE player_id=$1 AND request_id=$2`, ids[5], transfer.RequestID).Scan(&receipts); e != nil || receipts != 0 {
			t.Fatal("failed ledger retained retry key", receipts, e)
		}
		if _, e := db.Exec(ctx, `ALTER TABLE family_vault_ledger DROP CONSTRAINT test_ledger_failure`); e != nil {
			t.Fatal(e)
		}
		// The failed key can be retried successfully, then replayed without another debit.
		for i := 0; i < 2; i++ {
			if st := do(5, transfer); st.Family.VaultCoins != before+transfer.Amount {
				t.Fatal("retry changed vault twice", st)
			}
		}
		if e := db.QueryRow(ctx, `SELECT coins FROM characters WHERE player_id=$1`, ids[5]).Scan(&afterCoins); e != nil || afterCoins != beforeCoins-transfer.Amount {
			t.Fatal("retry changed character twice", beforeCoins, afterCoins, e)
		}
		if e := db.QueryRow(ctx, `SELECT count(*) FROM family_vault_ledger WHERE player_id=$1 AND request_id=$2`, ids[5], transfer.RequestID).Scan(&receipts); e != nil || receipts != 1 {
			t.Fatal("retry receipts", receipts, e)
		}
		if _, e := db.Exec(ctx, `DELETE FROM players WHERE id=$1`, ids[0]); e != nil {
			t.Fatal(e)
		}
		if len(do(1, Command{Action: "list"}).Friends) != 0 {
			t.Fatal("orphaned friend")
		}
	})
}
