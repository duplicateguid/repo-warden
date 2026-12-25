package terminal

import (
	"sync"
	"time"
)

// Manager tracks active terminal sessions with idle cleanup.
type Manager struct {
	mu       sync.Mutex
	sessions map[string]*Session
	maxIdle  time.Duration
	stopCh   chan struct{}
}

// NewManager creates a session manager with the given idle timeout.
func NewManager(maxIdle time.Duration) *Manager {
	m := &Manager{
		sessions: make(map[string]*Session),
		maxIdle:  maxIdle,
		stopCh:   make(chan struct{}),
	}
	go m.reapLoop()
	return m
}

// Create starts a new session and registers it.
func (m *Manager) Create(repoPath string, cols, rows uint16) (*Session, error) {
	sess, err := NewSession(repoPath, cols, rows)
	if err != nil {
		return nil, err
	}
	m.mu.Lock()
	m.sessions[sess.ID] = sess
	m.mu.Unlock()
	return sess, nil
}

// Get retrieves a session by ID.
func (m *Manager) Get(id string) *Session {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.sessions[id]
}

// Remove closes and removes a session.
func (m *Manager) Remove(id string) {
	m.mu.Lock()
	sess, ok := m.sessions[id]
	if ok {
		delete(m.sessions, id)
	}
	m.mu.Unlock()
	if ok {
		_ = sess.Close()
	}
}

// CloseAll closes all active sessions.
func (m *Manager) CloseAll() {
	close(m.stopCh)
	m.mu.Lock()
	defer m.mu.Unlock()
	for id, sess := range m.sessions {
		_ = sess.Close()
		delete(m.sessions, id)
	}
}

// Count returns the number of active sessions.
func (m *Manager) Count() int {
	m.mu.Lock()
	defer m.mu.Unlock()
	return len(m.sessions)
}

func (m *Manager) reapLoop() {
	ticker := time.NewTicker(30 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-ticker.C:
			m.reapIdle()
		case <-m.stopCh:
			return
		}
	}
}

func (m *Manager) reapIdle() {
	m.mu.Lock()
	var toRemove []string
	for id, sess := range m.sessions {
		if sess.IsClosed() || time.Since(sess.LastUsed()) > m.maxIdle {
			toRemove = append(toRemove, id)
		}
	}
	m.mu.Unlock()

	for _, id := range toRemove {
		m.Remove(id)
	}
}
