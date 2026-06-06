package limiter

import (
	"sync"

	"golang.org/x/time/rate"
)

// Map is a per-key token-bucket rate limiter. Keys are typically API keys or tenant IDs.
// Limiters are created lazily on first use.
type Map struct {
	mu       sync.Mutex
	limiters map[string]*rate.Limiter
	tps      int
}

// NewMap creates a Map where each key gets a token bucket of defaultTPS tokens/sec.
// The burst is equal to the TPS value.
func NewMap(defaultTPS int) *Map {
	return &Map{
		limiters: make(map[string]*rate.Limiter),
		tps:      defaultTPS,
	}
}

// Allow reports whether the given key's rate limiter permits a single event.
// A limiter is created for the key if one does not already exist.
func (m *Map) Allow(key string) bool {
	m.mu.Lock()
	l, ok := m.limiters[key]
	if !ok {
		l = rate.NewLimiter(rate.Limit(m.tps), m.tps)
		m.limiters[key] = l
	}
	m.mu.Unlock()
	return l.Allow()
}
