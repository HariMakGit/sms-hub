package store

import (
	"context"
	"fmt"
	"time"

	"github.com/redis/go-redis/v9"
)

// RuleStore is the interface all fraud rules use to access shared state.
// It is kept minimal so rules are easy to unit-test with a mock.
type RuleStore interface {
	// Increment atomically increments the counter at key, sets the TTL to
	// windowSec if the key is new, and returns the new count.
	Increment(ctx context.Context, key string, windowSec int) (int64, error)

	// IsMember reports whether member belongs to the set at setKey.
	IsMember(ctx context.Context, setKey, member string) (bool, error)

	// AddMember adds member to the set at setKey (no expiry – used for grey-route list).
	AddMember(ctx context.Context, setKey, member string) error

	// RemMember removes member from the set at setKey.
	RemMember(ctx context.Context, setKey, member string) error

	// Members returns all members of the set at setKey.
	Members(ctx context.Context, setKey string) ([]string, error)
}

// ValkeyStore implements RuleStore using go-redis against a Valkey (or Redis) server.
type ValkeyStore struct {
	client *redis.Client
}

// NewValkeyStore creates a ValkeyStore connected to addr (host:port).
func NewValkeyStore(addr string) *ValkeyStore {
	c := redis.NewClient(&redis.Options{
		Addr:         addr,
		DialTimeout:  5 * time.Second,
		ReadTimeout:  2 * time.Second,
		WriteTimeout: 2 * time.Second,
	})
	return &ValkeyStore{client: c}
}

// Ping checks connectivity.
func (s *ValkeyStore) Ping(ctx context.Context) error {
	return s.client.Ping(ctx).Err()
}

// Close releases the underlying connection pool.
func (s *ValkeyStore) Close() error {
	return s.client.Close()
}

// Increment uses a Lua script to atomically INCR + EXPIRE only when the key is fresh.
var incrementScript = redis.NewScript(`
local n = redis.call('INCR', KEYS[1])
if n == 1 then
  redis.call('EXPIRE', KEYS[1], ARGV[1])
end
return n
`)

func (s *ValkeyStore) Increment(ctx context.Context, key string, windowSec int) (int64, error) {
	res, err := incrementScript.Run(ctx, s.client, []string{key}, windowSec).Int64()
	if err != nil {
		return 0, fmt.Errorf("increment %s: %w", key, err)
	}
	return res, nil
}

func (s *ValkeyStore) IsMember(ctx context.Context, setKey, member string) (bool, error) {
	ok, err := s.client.SIsMember(ctx, setKey, member).Result()
	if err != nil {
		return false, fmt.Errorf("sismember %s %s: %w", setKey, member, err)
	}
	return ok, nil
}

func (s *ValkeyStore) AddMember(ctx context.Context, setKey, member string) error {
	if err := s.client.SAdd(ctx, setKey, member).Err(); err != nil {
		return fmt.Errorf("sadd %s %s: %w", setKey, member, err)
	}
	return nil
}

func (s *ValkeyStore) RemMember(ctx context.Context, setKey, member string) error {
	if err := s.client.SRem(ctx, setKey, member).Err(); err != nil {
		return fmt.Errorf("srem %s %s: %w", setKey, member, err)
	}
	return nil
}

func (s *ValkeyStore) Members(ctx context.Context, setKey string) ([]string, error) {
	members, err := s.client.SMembers(ctx, setKey).Result()
	if err != nil {
		return nil, fmt.Errorf("smembers %s: %w", setKey, err)
	}
	return members, nil
}
