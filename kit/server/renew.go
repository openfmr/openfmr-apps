package server

import (
	"context"
	"errors"
	"net/http"
	"time"
)

// Renewer is a Login whose tokens are short, and that can get new ones without asking the person.
type Renewer interface {
	// Renew returns the session with a new token. It returns ErrLoginEnded if the login server says
	// no, and ErrLoginServer if it didn't answer.
	Renew(ctx context.Context, s Session) (Session, error)
}

// Leaver is a Login that must be told when somebody logs out.
type Leaver interface {
	Leave(ctx context.Context, s Session) error
}

var (
	ErrLoginEnded  = errors.New("the login has ended")
	ErrLoginServer = errors.New("the login server can't be reached")
)

const (
	early     = time.Minute      // before a token ends, so that it doesn't end on its way to the engine
	renewTime = 15 * time.Second // for the login server to answer
	leaveTime = 5 * time.Second
)

// renewal is one that is going on. All requests of the same session wait for it, because many login
// servers accept the token for renewing only once.
type renewal struct {
	done  chan struct{}
	s     Session
	found bool
	err   error
}

// current returns a session with a token that still works.
func (a *App) current(ctx context.Context, id string) (Session, bool, error) {
	s, found, err := a.Sessions.Get(ctx, id)
	if err != nil || !found || !a.due(s) {
		return s, found, err
	}
	a.renewing.Lock()
	one := a.renewals[id]
	if one == nil {
		one = &renewal{done: make(chan struct{})}
		a.renewals[id] = one
		// It goes on if the browser that asked first leaves.
		go a.renew(context.WithoutCancel(ctx), id, one)
	}
	a.renewing.Unlock()
	select {
	case <-one.done:
		return one.s, one.found, one.err
	case <-ctx.Done():
		return Session{}, false, ctx.Err()
	}
}

func (a *App) due(s Session) bool {
	_, can := a.Login.(Renewer)
	return can && s.Refresh != "" && time.Until(s.Expires) < early
}

func (a *App) renew(ctx context.Context, id string, one *renewal) {
	ctx, cancel := context.WithTimeout(ctx, renewTime)
	defer cancel()
	defer func() {
		a.renewing.Lock()
		delete(a.renewals, id)
		a.renewing.Unlock()
		close(one.done)
	}()
	// Another one may have ended just before this one began.
	s, found, err := a.Sessions.Get(ctx, id)
	if err != nil || !found || !a.due(s) {
		one.s, one.found, one.err = s, found, err
		return
	}
	next, err := a.Login.(Renewer).Renew(ctx, s)
	switch {
	case errors.Is(err, ErrLoginEnded):
		one.err = a.Sessions.Delete(ctx, id)
	case err != nil && time.Now().Before(s.Expires):
		one.s, one.found = s, true // the old token still works for a moment
	case err != nil:
		one.err = ErrLoginServer
	default:
		a.recognise(ctx, &next)
		one.s = next
		one.found, one.err = a.Sessions.Update(ctx, id, next) // not if the person logged out meanwhile
	}
}

// recognise finds the clinic's own record of the person. An administrator may have made it since the login.
func (a *App) recognise(ctx context.Context, s *Session) {
	if a.Who == nil {
		return
	}
	practitioner, name, err := a.Who(ctx, *s)
	if err != nil {
		a.Log.Error("nobody could look up who logged in", "problem", describe(err))
		return
	}
	s.Practitioner, s.Unlinked = practitioner, practitioner == ""
	if name != "" {
		s.UserName = name
	}
}

// leave tells the login server that somebody logged out. If that fails, the session here has ended all
// the same, and the next login asks for a password anyway.
func (a *App) leave(r *http.Request, s Session) {
	login, can := a.Login.(Leaver)
	if !can {
		return
	}
	ctx, cancel := context.WithTimeout(context.WithoutCancel(r.Context()), leaveTime)
	defer cancel()
	if err := login.Leave(ctx, s); err != nil {
		a.Log.Error("the login server was not told about a logout")
	}
}
