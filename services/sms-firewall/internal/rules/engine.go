package rules

import (
	"strings"
	"sync"

	"github.com/smshub/sms-firewall/internal/model"
)

type Engine struct {
	mu              sync.RWMutex
	sourceBlocks    map[string]struct{}
	destBlocks      map[string]struct{}
	contentPatterns []string
}

func NewEngine() *Engine {
	return &Engine{
		sourceBlocks: make(map[string]struct{}),
		destBlocks:   make(map[string]struct{}),
	}
}

func (e *Engine) Evaluate(env model.MessageEnvelope) (action, reason string) {
	e.mu.RLock()
	defer e.mu.RUnlock()

	if _, ok := e.sourceBlocks[env.SourceAddr]; ok {
		return "BLOCK", "source_blocked"
	}
	if _, ok := e.destBlocks[env.DestinationAddr]; ok {
		return "BLOCK", "dest_blocked"
	}
	msg := strings.ToLower(env.ShortMessage)
	for _, p := range e.contentPatterns {
		if strings.Contains(msg, strings.ToLower(p)) {
			return "BLOCK", "content_match:" + p
		}
	}
	return "ALLOW", ""
}

func (e *Engine) AddSourceBlock(addr string) {
	e.mu.Lock()
	e.sourceBlocks[addr] = struct{}{}
	e.mu.Unlock()
}

func (e *Engine) RemoveSourceBlock(addr string) {
	e.mu.Lock()
	delete(e.sourceBlocks, addr)
	e.mu.Unlock()
}

func (e *Engine) ListSourceBlocks() []string {
	e.mu.RLock()
	defer e.mu.RUnlock()
	out := make([]string, 0, len(e.sourceBlocks))
	for k := range e.sourceBlocks {
		out = append(out, k)
	}
	return out
}

func (e *Engine) AddDestBlock(addr string) {
	e.mu.Lock()
	e.destBlocks[addr] = struct{}{}
	e.mu.Unlock()
}

func (e *Engine) RemoveDestBlock(addr string) {
	e.mu.Lock()
	delete(e.destBlocks, addr)
	e.mu.Unlock()
}

func (e *Engine) ListDestBlocks() []string {
	e.mu.RLock()
	defer e.mu.RUnlock()
	out := make([]string, 0, len(e.destBlocks))
	for k := range e.destBlocks {
		out = append(out, k)
	}
	return out
}

func (e *Engine) AddContentPattern(pattern string) {
	e.mu.Lock()
	e.contentPatterns = append(e.contentPatterns, pattern)
	e.mu.Unlock()
}

func (e *Engine) RemoveContentPattern(pattern string) {
	e.mu.Lock()
	defer e.mu.Unlock()
	filtered := e.contentPatterns[:0]
	for _, p := range e.contentPatterns {
		if p != pattern {
			filtered = append(filtered, p)
		}
	}
	e.contentPatterns = filtered
}

func (e *Engine) ListContentPatterns() []string {
	e.mu.RLock()
	defer e.mu.RUnlock()
	out := make([]string, len(e.contentPatterns))
	copy(out, e.contentPatterns)
	return out
}
