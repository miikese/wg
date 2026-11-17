package auth

import (
	"context"
	"fmt"
	"time"

	"github.com/redis/go-redis/v9"
)

// Limiter shares a fixed-window request allowance across gateway instances.
type Limiter struct {
	client *redis.Client
	limit  int
	window time.Duration
}

// NewLimiter constructs a Redis-backed authentication limiter.
func NewLimiter(client *redis.Client, limit int, window time.Duration) *Limiter {
	return &Limiter{client: client, limit: limit, window: window}
}

// Allow atomically consumes an allowance and reports the window's remaining TTL.
func (l *Limiter) Allow(ctx context.Context, ip string) (bool, time.Duration, error) {
	const script = `local count = redis.call('INCR', KEYS[1])
if count == 1 then redis.call('PEXPIRE', KEYS[1], ARGV[1]) end
return {count, redis.call('PTTL', KEYS[1])}`
	result, err := l.client.Eval(ctx, script, []string{"mission:auth:rate:" + ip}, l.window.Milliseconds()).Slice()
	if err != nil {
		return false, 0, err
	}
	if len(result) != 2 {
		return false, 0, fmt.Errorf("invalid limiter result")
	}
	count, countOK := result[0].(int64)
	ttl, ttlOK := result[1].(int64)
	if !countOK || !ttlOK || ttl < 0 {
		return false, 0, fmt.Errorf("invalid limiter values")
	}
	return count <= int64(l.limit), time.Duration(ttl) * time.Millisecond, nil
}
