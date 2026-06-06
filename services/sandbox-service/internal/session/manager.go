package session

import (
	"sync"
	"time"
)

// Message represents a single SUBMIT_SM received in a session.
type Message struct {
	ID         string
	SessionID  string
	SourceAddr string
	DestAddr   string
	Text       string
	ReceivedAt time.Time
	DLRSentAt  *time.Time
	DLRStatus  string // "" / "DELIVRD" / "UNDELIV"
}

// SessionConfig holds per-session tunable DLR parameters.
type SessionConfig struct {
	DLRDelayMs     int64
	DLRSuccessRate float64
}

// Session represents one bound SMPP client connection with its own message ring buffer.
type Session struct {
	ID       string
	SystemID string
	BoundAt  time.Time
	Config   SessionConfig

	messages []*Message // ring buffer — length capped at maxMsgs
	maxMsgs  int
	mu       sync.Mutex
}

// AddMessage appends a message to the ring buffer. The oldest entry is discarded when full.
func (s *Session) AddMessage(msg *Message) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.messages = append(s.messages, msg)
	if len(s.messages) > s.maxMsgs {
		s.messages = s.messages[len(s.messages)-s.maxMsgs:]
	}
}

// Messages returns the last `limit` messages, or all messages if limit <= 0.
func (s *Session) Messages(limit int) []*Message {
	s.mu.Lock()
	defer s.mu.Unlock()
	msgs := make([]*Message, len(s.messages))
	copy(msgs, s.messages)
	if limit > 0 && len(msgs) > limit {
		msgs = msgs[len(msgs)-limit:]
	}
	return msgs
}

// Clear empties the session message store.
func (s *Session) Clear() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.messages = nil
}

// UpdateConfig replaces the session's DLR configuration.
func (s *Session) UpdateConfig(cfg SessionConfig) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.Config = cfg
}

// UpdateDLRStatus records the DLR outcome for a message, thread-safely.
func (s *Session) UpdateDLRStatus(msgID, status string, sentAt time.Time) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, m := range s.messages {
		if m.ID == msgID {
			t := sentAt
			m.DLRSentAt = &t
			m.DLRStatus = status
			return
		}
	}
}

// GetConfig returns a snapshot of the session's current config.
func (s *Session) GetConfig() SessionConfig {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.Config
}

// FindMessage locates a message by its ID.
func (s *Session) FindMessage(msgID string) (*Message, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, m := range s.messages {
		if m.ID == msgID {
			return m, true
		}
	}
	return nil, false
}

// MessageCount returns the total number of messages stored in this session.
func (s *Session) MessageCount() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.messages)
}

// Manager owns all active sessions indexed by session ID.
type Manager struct {
	mu            sync.RWMutex
	sessions      map[string]*Session
	maxMsgs       int
	defaultConfig SessionConfig
}

// NewManager constructs a Manager with the given default config and ring-buffer size.
func NewManager(defaultCfg SessionConfig, maxMsgs int) *Manager {
	return &Manager{
		sessions:      make(map[string]*Session),
		maxMsgs:       maxMsgs,
		defaultConfig: defaultCfg,
	}
}

// Register creates and stores a new Session, returning it.
func (m *Manager) Register(sessionID, systemID string) *Session {
	s := &Session{
		ID:       sessionID,
		SystemID: systemID,
		BoundAt:  time.Now(),
		Config:   m.defaultConfig,
		maxMsgs:  m.maxMsgs,
	}
	m.mu.Lock()
	m.sessions[sessionID] = s
	m.mu.Unlock()
	return s
}

// Get retrieves a session by ID.
func (m *Manager) Get(sessionID string) (*Session, bool) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	s, ok := m.sessions[sessionID]
	return s, ok
}

// Deregister removes a session from the manager.
func (m *Manager) Deregister(sessionID string) {
	m.mu.Lock()
	delete(m.sessions, sessionID)
	m.mu.Unlock()
}

// List returns a snapshot of all active sessions.
func (m *Manager) List() []*Session {
	m.mu.RLock()
	defer m.mu.RUnlock()
	out := make([]*Session, 0, len(m.sessions))
	for _, s := range m.sessions {
		out = append(out, s)
	}
	return out
}

// Stats returns aggregate counts across all sessions.
func (m *Manager) Stats() (submitted, delivered, failed int64) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	for _, s := range m.sessions {
		s.mu.Lock()
		for _, msg := range s.messages {
			submitted++
			switch msg.DLRStatus {
			case "DELIVRD":
				delivered++
			case "UNDELIV":
				failed++
			}
		}
		s.mu.Unlock()
	}
	return
}
