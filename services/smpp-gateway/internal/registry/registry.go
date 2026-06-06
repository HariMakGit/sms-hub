package registry

import "sync"

// Session is the interface the DLR dispatcher uses to push deliver_sm back to an ESME.
type Session interface {
	ID() string
	TenantID() string
	SendDeliverSM(srcAddr, dstAddr, text string) error
}

// Registry tracks bound sessions and maps outbound message UUIDs to the session
// that submitted them, so incoming DLRs can be dispatched back to the right ESME.
type Registry struct {
	mu      sync.RWMutex
	session map[string]Session // sessionID → Session
	pending map[string]Session // messageUUID → Session
}

func New() *Registry {
	return &Registry{
		session: make(map[string]Session),
		pending: make(map[string]Session),
	}
}

// Register records a newly-bound session.
func (r *Registry) Register(s Session) {
	r.mu.Lock()
	r.session[s.ID()] = s
	r.mu.Unlock()
}

// Deregister removes a session and purges all of its pending message entries.
func (r *Registry) Deregister(s Session) {
	id := s.ID()
	r.mu.Lock()
	defer r.mu.Unlock()
	delete(r.session, id)
	for uuid, sess := range r.pending {
		if sess.ID() == id {
			delete(r.pending, uuid)
		}
	}
}

// TrackMessage associates a Pulsar message UUID with the session that submitted it.
// Called immediately after a successful SUBMIT_SM publish.
func (r *Registry) TrackMessage(messageUUID string, s Session) {
	r.mu.Lock()
	r.pending[messageUUID] = s
	r.mu.Unlock()
}

// ResolveMessage looks up and removes the session entry for messageUUID.
// Returns nil when the UUID is unknown or the session has already disconnected.
func (r *Registry) ResolveMessage(messageUUID string) Session {
	r.mu.Lock()
	defer r.mu.Unlock()
	s, ok := r.pending[messageUUID]
	if !ok {
		return nil
	}
	delete(r.pending, messageUUID)
	return s
}
