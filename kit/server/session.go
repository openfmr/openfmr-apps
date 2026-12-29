package server

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"errors"
	"sync"
	"time"
)

// Session is what the server remembers about someone who is logged in. The browser only
// holds a random number that leads to it, never the token.
type Session struct {
	UserName string
	Token    string
	Expires  time.Time // when the token stops working
	// Rights are the scopes of the token, or "" if they are not known. The screens use them only
	// to leave out what someone can't do. Whether they may is always the engine's decision.
	Rights string
	// Role is what the person does in the clinic, such as "nurse", or "" if it is not known. It
	// only chooses what the screens offer first, and never gives or takes a right.
	Role string
}

// Store keeps sessions. Use one that several servers can share when you run more than one.
type Store interface {
	Create(ctx context.Context, s Session) (id string, err error)
	Get(ctx context.Context, id string) (s Session, found bool, err error)
	Delete(ctx context.Context, id string) error
}

// Memory keeps sessions in this program. They end when it stops.
type Memory struct {
	idle time.Duration
	max  int
	now  func() time.Time

	mu       sync.Mutex
	sessions map[[32]byte]*remembered
}

type remembered struct {
	Session
	used time.Time
}

// NewMemory returns a store that ends a session after it was not used for the idle time.
func NewMemory(idle time.Duration) *Memory {
	return &Memory{idle: idle, max: 10_000, now: time.Now, sessions: map[[32]byte]*remembered{}}
}

func (m *Memory) Create(_ context.Context, s Session) (string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if len(m.sessions) >= m.max {
		for key, old := range m.sessions {
			if m.over(old) {
				delete(m.sessions, key)
			}
		}
		if len(m.sessions) >= m.max {
			return "", errors.New("too many sessions")
		}
	}
	id := rand.Text()
	m.sessions[sha256.Sum256([]byte(id))] = &remembered{s, m.now()}
	return id, nil
}

func (m *Memory) Get(_ context.Context, id string) (Session, bool, error) {
	key := sha256.Sum256([]byte(id))
	m.mu.Lock()
	defer m.mu.Unlock()
	found := m.sessions[key]
	if found == nil {
		return Session{}, false, nil
	}
	if m.over(found) {
		delete(m.sessions, key)
		return Session{}, false, nil
	}
	found.used = m.now()
	return found.Session, true, nil
}

func (m *Memory) Delete(_ context.Context, id string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.sessions, sha256.Sum256([]byte(id)))
	return nil
}

func (m *Memory) over(s *remembered) bool {
	now := m.now()
	return !now.Before(s.Expires) || now.Sub(s.used) >= m.idle
}
