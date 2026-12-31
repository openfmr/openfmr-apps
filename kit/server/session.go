package server

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Session is what the server remembers about someone who is logged in. The browser only
// holds a random number that leads to it, never the token.
type Session struct {
	UserName string
	// Email is the person's address, only if the login server says that they confirmed it.
	Email   string
	Token   string
	Expires time.Time // when the token stops working
	// Rights are the scopes of the token, or "" if they are not known. The screens use them only
	// to leave out what someone can't do. Whether they may is always the engine's decision.
	Rights string
	// Roles are what the person does in the clinic, such as "nurse". The first chooses what the
	// screens offer. A role never gives or takes a right.
	Roles []string
	// Person is who logged in: the login server, and the person there. It never changes for the
	// same person, unlike a name, which two people can share.
	Person Person
	// Practitioner is the id of this person's record in the clinic, or "" if there is none.
	Practitioner string
	// Unlinked means that somebody looked for that record and there is none.
	Unlinked bool
	// Refresh gets the next token, and IDToken ends the login at the login server. They are as secret
	// as Token. A session with Refresh does not end with its token.
	Refresh, IDToken string
}

// Nameless reports whether nobody could tell from a record who made it. Such a person may look, but
// must not record anything about a patient. Practice logins are nameless on purpose.
func (s Session) Nameless() bool {
	return s.UserName == "" && s.Practitioner == "" && s.Person != (Person{}) && s.Person.Issuer != PracticeIssuer
}

// Named refuses whoever is Nameless.
func (s Session) Named() error {
	if s.Nameless() {
		return &Problem{Status: http.StatusForbidden, Code: "no_name"}
	}
	return nil
}

// Person is one login. Both parts together say who it is.
type Person struct{ Issuer, Subject string }

// Key is the same for the same person, and says nothing else. The screens may have it.
func (p Person) Key() string {
	if p == (Person{}) {
		return ""
	}
	sum := sha256.Sum256([]byte(strconv.Itoa(len(p.Issuer)) + " " + p.Issuer + p.Subject))
	return hex.EncodeToString(sum[:16])
}

// Role is the first role, or "".
func (s Session) Role() string {
	if len(s.Roles) == 0 {
		return ""
	}
	return s.Roles[0]
}

var scope = regexp.MustCompile(`^(?:system|user)/([A-Za-z]+|[*])[.]([*]|read|write|c?r?u?d?s?)$`)

// May reports whether the rights allow this with a type of record: "c" to create, "r" to read, "u" to
// change, "s" to search, or several of them. If the rights are not known it says yes, because the
// engine decides anyway. Use it only to leave out what would be refused.
func (s Session) May(what, kind string) bool {
	if s.Rights == "" {
		return true
	}
	allowed := ""
	for _, one := range strings.Fields(s.Rights) {
		if part := scope.FindStringSubmatch(one); part != nil && (part[1] == "*" || part[1] == kind) {
			allowed += map[string]string{"*": "cruds", "read": "rs", "write": "cud"}[part[2]] + part[2]
		}
	}
	for _, letter := range what {
		if !strings.ContainsRune(allowed, letter) {
			return false
		}
	}
	return true
}

// Store keeps sessions. Use one that several servers can share when you run more than one.
type Store interface {
	Create(ctx context.Context, s Session) (id string, err error)
	Get(ctx context.Context, id string) (s Session, found bool, err error)
	// Update replaces a session. If it has ended, it stays ended and found is false.
	Update(ctx context.Context, id string, s Session) (found bool, err error)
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

func (m *Memory) Update(_ context.Context, id string, s Session) (bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	found := m.sessions[sha256.Sum256([]byte(id))]
	if found == nil {
		return false, nil
	}
	found.Session = s
	return true, nil
}

func (m *Memory) Delete(_ context.Context, id string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.sessions, sha256.Sum256([]byte(id)))
	return nil
}

func (m *Memory) over(s *remembered) bool {
	now := m.now()
	return s.Refresh == "" && !now.Before(s.Expires) || now.Sub(s.used) >= m.idle
}
