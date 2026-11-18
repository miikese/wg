package social

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/redis/go-redis/v9"
)

func TestPresenceLeasesAndSharedLimits(t *testing.T) {
	server := miniredis.RunT(t)
	rdb := redis.NewClient(&redis.Options{Addr: server.Addr()})
	defer func() { _ = rdb.Close() }()
	p, err := LoadPolicy("../../../content/social.json")
	if err != nil {
		t.Fatal(err)
	}
	s := NewService(nil, rdb, p, nil)
	other := NewService(nil, rdb, p, nil)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	a := "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa"
	lease1 := "bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbbb"
	lease2 := "cccccccc-cccc-4ccc-8ccc-cccccccccccc"
	if err = s.TouchPresence(ctx, strings.ToUpper(a), strings.ToUpper(lease1)); err != nil {
		t.Fatal(err)
	}
	if err = s.TouchPresence(ctx, a, lease2); err != nil {
		t.Fatal(err)
	}
	if err = s.DropPresence(ctx, a, lease1); err != nil {
		t.Fatal(err)
	}
	if yes, e := other.Online(ctx, a); e != nil || !yes {
		t.Fatal("one disconnect erased other lease", yes, e)
	}
	if n, e := rdb.ZCard(ctx, "mission:social:presence:"+a).Result(); e != nil || n != 1 {
		t.Fatal(n, e)
	}
	server.FastForward(seconds(p.PresenceTTLSeconds) + time.Second)
	if yes, e := s.Online(ctx, a); e != nil || yes {
		t.Fatal("crash never expired", yes, e)
	}
	if e := s.TouchPresence(ctx, a, "bad"); !errors.Is(e, ErrInvalid) {
		t.Fatal(e)
	}
	// Expired members are pruned by a renewal, even if the key itself was kept alive.
	if e := rdb.ZAdd(ctx, "mission:social:presence:"+a, redis.Z{Score: 1, Member: lease1}).Err(); e != nil {
		t.Fatal(e)
	}
	if e := s.TouchPresence(ctx, a, lease2); e != nil {
		t.Fatal(e)
	}
	if n, e := rdb.ZCard(ctx, "mission:social:presence:"+a).Result(); e != nil || n != 1 {
		t.Fatal(n, e)
	}
	var wg sync.WaitGroup
	errs := make(chan error, 20)
	for i := 0; i < 20; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			service := s
			if i%2 == 1 {
				service = other
			}
			actor := a
			if i%2 == 1 {
				actor = strings.ToUpper(a)
			}
			errs <- service.AllowRequest(ctx, actor, true)
		}(i)
	}
	wg.Wait()
	close(errs)
	allowed, limited := 0, 0
	for e := range errs {
		switch {
		case e == nil:
			allowed++
		case errors.Is(e, ErrRate):
			limited++
		default:
			t.Fatal(e)
		}
	}
	if allowed != p.ChatRateLimit || limited != 20-p.ChatRateLimit {
		t.Fatal(allowed, limited)
	}
	// Chat and generic request budgets are independent.
	if e := s.AllowRequest(ctx, a, false); e != nil {
		t.Fatal(e)
	}
	server.FastForward(seconds(p.ChatRateWindowSeconds) + time.Second)
	if e := other.AllowRequest(ctx, a, true); e != nil {
		t.Fatal(e)
	}
	server.Close()
	if e := s.AllowRequest(ctx, a, true); e == nil {
		t.Fatal("Redis failure bypassed limit")
	}
	if _, e := s.Online(ctx, a); e == nil {
		t.Fatal("Redis failure hidden")
	}
	if e := s.TouchPresence(ctx, a, lease1); e == nil {
		t.Fatal("presence succeeded after Redis failure")
	}
	if sub, e := s.Subscribe(ctx, a); e == nil {
		_ = sub.Close()
		t.Fatal("subscription succeeded after failure")
	}
}
