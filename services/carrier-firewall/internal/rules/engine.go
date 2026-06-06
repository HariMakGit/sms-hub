package rules

import (
	"strings"
	"sync"

	"github.com/smshub/carrier-firewall/internal/model"
)

// Engine holds GT and IMSI block lists for carrier-level filtering.
// GT (Global Title) = E.164 signalling address of a carrier node.
// IMSI = 15-digit subscriber identity from SS7/Diameter metadata.
type Engine struct {
	mu           sync.RWMutex
	blockedGTs   map[string]struct{} // exact GT match on source or dest
	blockedIMSIs map[string]struct{} // exact IMSI from metadata["imsi"]
	gtPrefixes   []string            // prefix-based GT blocking
}

func NewEngine() *Engine {
	return &Engine{
		blockedGTs:   make(map[string]struct{}),
		blockedIMSIs: make(map[string]struct{}),
	}
}

func (e *Engine) Evaluate(env model.MessageEnvelope) (action, reason string) {
	e.mu.RLock()
	defer e.mu.RUnlock()

	if _, ok := e.blockedGTs[env.SourceAddr]; ok {
		return "BLOCK", "source_gt_blocked"
	}
	if _, ok := e.blockedGTs[env.DestinationAddr]; ok {
		return "BLOCK", "dest_gt_blocked"
	}
	if imsi, ok := env.Metadata["imsi"]; ok && imsi != "" {
		if _, blocked := e.blockedIMSIs[imsi]; blocked {
			return "BLOCK", "imsi_blocked"
		}
	}
	for _, prefix := range e.gtPrefixes {
		if strings.HasPrefix(env.SourceAddr, prefix) {
			return "BLOCK", "source_gt_prefix:" + prefix
		}
	}
	return "ALLOW", ""
}

func (e *Engine) AddBlockedGT(gt string) {
	e.mu.Lock()
	e.blockedGTs[gt] = struct{}{}
	e.mu.Unlock()
}

func (e *Engine) RemoveBlockedGT(gt string) {
	e.mu.Lock()
	delete(e.blockedGTs, gt)
	e.mu.Unlock()
}

func (e *Engine) ListBlockedGTs() []string {
	e.mu.RLock()
	defer e.mu.RUnlock()
	out := make([]string, 0, len(e.blockedGTs))
	for k := range e.blockedGTs {
		out = append(out, k)
	}
	return out
}

func (e *Engine) AddBlockedIMSI(imsi string) {
	e.mu.Lock()
	e.blockedIMSIs[imsi] = struct{}{}
	e.mu.Unlock()
}

func (e *Engine) RemoveBlockedIMSI(imsi string) {
	e.mu.Lock()
	delete(e.blockedIMSIs, imsi)
	e.mu.Unlock()
}

func (e *Engine) ListBlockedIMSIs() []string {
	e.mu.RLock()
	defer e.mu.RUnlock()
	out := make([]string, 0, len(e.blockedIMSIs))
	for k := range e.blockedIMSIs {
		out = append(out, k)
	}
	return out
}

func (e *Engine) AddGTPrefix(prefix string) {
	e.mu.Lock()
	e.gtPrefixes = append(e.gtPrefixes, prefix)
	e.mu.Unlock()
}

func (e *Engine) RemoveGTPrefix(prefix string) {
	e.mu.Lock()
	defer e.mu.Unlock()
	filtered := e.gtPrefixes[:0]
	for _, p := range e.gtPrefixes {
		if p != prefix {
			filtered = append(filtered, p)
		}
	}
	e.gtPrefixes = filtered
}

func (e *Engine) ListGTPrefixes() []string {
	e.mu.RLock()
	defer e.mu.RUnlock()
	out := make([]string, len(e.gtPrefixes))
	copy(out, e.gtPrefixes)
	return out
}
