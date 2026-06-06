package carrier

import (
	"context"
	"fmt"
	"log/slog"
	"sync"
	"time"

	"github.com/smshub/delivery-manager/internal/metrics"
)

// Pool manages one SMPP session per carrier, transparently reconnecting on failure.
type Pool struct {
	mu       sync.Mutex
	sessions map[string]*Session
	creds    map[string]Credentials // keyed by carrier_id
	dlrFn    DLRHandler
}

// NewPool creates a Pool using the provided credential map and DLR callback.
func NewPool(creds map[string]Credentials, dlrFn DLRHandler) *Pool {
	return &Pool{
		sessions: make(map[string]*Session),
		creds:    creds,
		dlrFn:    dlrFn,
	}
}

// Get returns a live SMPP session for the carrier. If the existing session is
// closed or absent, it reconnects with up to 3 attempts and exponential backoff.
func (p *Pool) Get(ctx context.Context, carrierID, host string, port int32) (*Session, error) {
	p.mu.Lock()
	s := p.sessions[carrierID]
	p.mu.Unlock()

	if s != nil && !s.Closed() {
		return s, nil
	}

	creds, ok := p.creds[carrierID]
	if !ok {
		return nil, fmt.Errorf("no credentials for carrier %q", carrierID)
	}

	backoff := time.Second
	for attempt := 1; attempt <= 3; attempt++ {
		metrics.CarrierReconnectsTotal.WithLabelValues(carrierID).Inc()
		ns, err := Connect(ctx, host, port, creds, p.dlrFn)
		if err == nil {
			p.mu.Lock()
			p.sessions[carrierID] = ns
			p.mu.Unlock()
			slog.Info("carrier connected", "carrier", carrierID, "addr", fmt.Sprintf("%s:%d", host, port))
			return ns, nil
		}
		slog.Warn("carrier connect failed",
			"carrier", carrierID,
			"addr", fmt.Sprintf("%s:%d", host, port),
			"attempt", attempt,
			"err", err,
		)
		if attempt < 3 {
			select {
			case <-ctx.Done():
				return nil, ctx.Err()
			case <-time.After(backoff):
			}
			backoff *= 2
		}
	}
	return nil, fmt.Errorf("could not connect to carrier %s after 3 attempts", carrierID)
}

// CloseAll gracefully closes every open session.
func (p *Pool) CloseAll() {
	p.mu.Lock()
	defer p.mu.Unlock()
	for _, s := range p.sessions {
		s.Close()
	}
}
