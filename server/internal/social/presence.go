package social

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/redis/go-redis/v9"
)

// PresenceHeartbeat returns the configured renewal interval.
func (s *Service) PresenceHeartbeat() time.Duration {
	return seconds(s.policy.PresenceHeartbeatSeconds)
}

// TouchPresence renews one socket lease; multiple sockets cannot erase each other.
func (s *Service) TouchPresence(ctx context.Context, player, lease string) error {
	player, lease = strings.ToLower(player), strings.ToLower(lease)
	if !validID(player) || !validID(lease) {
		return ErrInvalid
	}
	const script = `redis.call('ZREMRANGEBYSCORE',KEYS[1],'-inf',ARGV[1])
 redis.call('ZADD',KEYS[1],ARGV[2],ARGV[3])
 redis.call('PEXPIRE',KEYS[1],ARGV[4])
 return 1`
	now := time.Now().UnixMilli()
	ttl := seconds(s.policy.PresenceTTLSeconds).Milliseconds()
	return s.redis.Eval(ctx, script, []string{"mission:social:presence:" + player}, now, now+ttl, lease, ttl).Err()
}

// DropPresence removes only this socket's lease. Crashes expire automatically.
func (s *Service) DropPresence(ctx context.Context, player, lease string) error {
	player, lease = strings.ToLower(player), strings.ToLower(lease)
	return s.redis.ZRem(ctx, "mission:social:presence:"+player, lease).Err()
}

// Online derives availability from unexpired Redis leases.
func (s *Service) Online(ctx context.Context, player string) (bool, error) {
	player = strings.ToLower(player)
	n, err := s.redis.ZCount(ctx, "mission:social:presence:"+player, fmt.Sprint(time.Now().UnixMilli()+1), "+inf").Result()
	return n > 0, err
}

func (s *Service) populatePresence(ctx context.Context, state *State) {
	state.PresenceAvailable = true
	var members []*Member
	for i := range state.Friends {
		if state.Friends[i].Status == "accepted" {
			members = append(members, &state.Friends[i].Member)
		}
	}
	for _, group := range []*Group{state.Party, state.Family} {
		if group != nil {
			for i := range group.Members {
				members = append(members, &group.Members[i])
			}
		}
	}
	pipe := s.redis.Pipeline()
	commands := make([]*redis.IntCmd, len(members))
	for i, member := range members {
		commands[i] = pipe.ZCount(ctx, "mission:social:presence:"+member.PlayerID, fmt.Sprint(time.Now().UnixMilli()+1), "+inf")
	}
	if _, err := pipe.Exec(ctx); err != nil {
		state.PresenceAvailable = false
		return
	}
	for i, command := range commands {
		members[i].Online = command.Val() > 0
	}
}

// AllowRequest applies an account-wide Redis limit across sockets and gateways.
func (s *Service) AllowRequest(ctx context.Context, player string, chat bool) error {
	player = strings.ToLower(player)
	kind, limit, window := "request", s.policy.RequestRateLimit, s.policy.RequestRateWindowSeconds
	if chat {
		kind, limit, window = "chat", s.policy.ChatRateLimit, s.policy.ChatRateWindowSeconds
	}
	const script = `local count=redis.call('INCR',KEYS[1])
 if count==1 then redis.call('PEXPIRE',KEYS[1],ARGV[1]) end
 return count`
	n, err := s.redis.Eval(ctx, script, []string{"mission:social:rate:" + kind + ":" + player}, seconds(window).Milliseconds()).Int64()
	if err != nil {
		return err
	}
	if n > int64(limit) {
		return ErrRate
	}
	return nil
}

// Subscribe confirms the private Pub/Sub subscription before publishing presence.
func (s *Service) Subscribe(ctx context.Context, player string) (*redis.PubSub, error) {
	player = strings.ToLower(player)
	sub := s.redis.Subscribe(ctx, "mission:social:inbox:"+player)
	if _, err := sub.Receive(ctx); err != nil {
		_ = sub.Close()
		return nil, err
	}
	return sub, nil
}
