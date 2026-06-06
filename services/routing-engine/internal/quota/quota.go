package quota

import (
	"context"
	"fmt"
	"time"

	"github.com/redis/go-redis/v9"
)

// checkAndIncrScript atomically increments a counter, sets its TTL on first
// use, and rolls back (DECR) if the new value exceeds the limit.
// Returns 1 if the call is allowed, 0 if throttled.
const checkAndIncrScript = `
local current = redis.call('INCR', KEYS[1])
if current == 1 then
    redis.call('PEXPIRE', KEYS[1], ARGV[1])
end
if current > tonumber(ARGV[2]) then
    redis.call('DECR', KEYS[1])
    return 0
end
return 1
`

// Enforcer uses Valkey atomic counters to enforce per-carrier TPS and daily limits.
type Enforcer struct {
	client *redis.Client
	script *redis.Script
}

func New(addr string) *Enforcer {
	client := redis.NewClient(&redis.Options{
		Addr:         addr,
		DialTimeout:  5 * time.Second,
		ReadTimeout:  2 * time.Second,
		WriteTimeout: 2 * time.Second,
	})
	return &Enforcer{
		client: client,
		script: redis.NewScript(checkAndIncrScript),
	}
}

// Ping verifies the Valkey connection.
func (e *Enforcer) Ping(ctx context.Context) error {
	return e.client.Ping(ctx).Err()
}

// Close releases the Valkey connection pool.
func (e *Enforcer) Close() error {
	return e.client.Close()
}

// AllowTPS checks whether carrierID is under its per-second limit.
// Returns true if the message should be allowed.
// tpsLimit == 0 means unlimited.
func (e *Enforcer) AllowTPS(ctx context.Context, carrierID string, tpsLimit int) (bool, error) {
	if tpsLimit <= 0 {
		return true, nil
	}
	key := fmt.Sprintf("quota:carrier:%s:tps:%d", carrierID, time.Now().Unix())
	result, err := e.script.Run(ctx, e.client,
		[]string{key},
		1100,     // 1.1 s TTL — slightly over 1 s to avoid edge-case gaps
		tpsLimit,
	).Int()
	if err != nil {
		return false, fmt.Errorf("valkey TPS check: %w", err)
	}
	return result == 1, nil
}

// AllowDaily checks whether carrierID is under its daily message limit.
// Returns true if the message should be allowed.
// dailyLimit == 0 means unlimited.
func (e *Enforcer) AllowDaily(ctx context.Context, carrierID string, dailyLimit int64) (bool, error) {
	if dailyLimit <= 0 {
		return true, nil
	}
	now := time.Now().UTC()
	midnight := time.Date(now.Year(), now.Month(), now.Day()+1, 0, 0, 0, 0, time.UTC)
	ttlMs := midnight.Sub(now).Milliseconds()

	key := fmt.Sprintf("quota:carrier:%s:daily:%s", carrierID, now.Format("20060102"))
	result, err := e.script.Run(ctx, e.client,
		[]string{key},
		ttlMs,
		dailyLimit,
	).Int()
	if err != nil {
		return false, fmt.Errorf("valkey daily check: %w", err)
	}
	return result == 1, nil
}
