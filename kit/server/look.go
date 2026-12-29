package server

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"sync"

	"github.com/openfmr/openfmr-apps/kit/theme"
)

// The look is also for people who are not logged in, and they must never reach the engine. So
// the app keeps the last look that it read with somebody's login, and shows that to everybody.
type looks struct {
	usual *theme.Look // of the theme folder
	file  string      // keeps the clinic's setup over a restart, if it has a name

	mu    sync.Mutex
	now   *theme.Look
	setup []byte
}

const largestSetup = 200 << 10

func newLooks(usual *theme.Look, file string) *looks {
	return &looks{usual: usual, now: usual, file: file, setup: []byte("{}")}
}

func (l *looks) current() *theme.Look {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.now
}

// UsualLook is the look of the theme folder. A clinic's setup goes over it.
func (a *App) UsualLook() *theme.Look { return a.looks.usual }

// ShowLook shows a clinic's setup of the look to everybody from now on, also before a login.
// Without one, or if it can't be used, that is the look of the theme folder.
func (a *App) ShowLook(setup []byte) {
	if len(setup) == 0 {
		setup = []byte("{}")
	}
	l := a.looks
	l.mu.Lock()
	defer l.mu.Unlock()
	if bytes.Equal(setup, l.setup) {
		return
	}
	next, ok := l.build(setup)
	if !ok {
		a.Log.Error("the clinic's look can't be used, so the usual one is shown")
	}
	l.now, l.setup = next, bytes.Clone(setup)
	if l.file != "" && keep(l.file, setup) != nil {
		a.Log.Error("the clinic's look can't be kept for the next start; check CLINIC_LOOK_CACHE")
	}
}

func (l *looks) build(setup []byte) (*theme.Look, bool) {
	s, err := theme.ReadSetup(setup)
	if err != nil {
		return l.usual, false
	}
	next, wrong := l.usual.With(s)
	if len(wrong) > 0 {
		return l.usual, false
	}
	return next, true
}

// recall reads what an earlier run kept. A file that is missing or damaged stops nothing.
func (a *App) recallLook() {
	l := a.looks
	if l.file == "" {
		return
	}
	f, err := os.Open(l.file)
	if err != nil {
		return
	}
	defer f.Close()
	setup, err := io.ReadAll(io.LimitReader(f, largestSetup+1))
	if err != nil || len(setup) > largestSetup {
		return
	}
	if next, ok := l.build(setup); ok {
		l.now, l.setup = next, setup
	}
}

// keep replaces a file in one step, so that a power cut never leaves half of it.
func keep(name string, content []byte) error {
	f, err := os.CreateTemp(filepath.Dir(name), ".look-*")
	if err != nil {
		return err
	}
	_, err = f.Write(content)
	if closed := f.Close(); err == nil {
		err = closed
	}
	if err == nil {
		err = os.Rename(f.Name(), name)
	}
	if err != nil {
		_ = os.Remove(f.Name())
	}
	return err
}

// showLook answers before a login too, because the login screen has the clinic's name and logo.
func (a *App) showLook(w http.ResponseWriter, _ *http.Request) {
	l := a.looks.current()
	Send(w, http.StatusOK, map[string]any{"name": l.Name, "logo": l.Logo, "navigation": l.Navigation, "mode": l.Mode, "density": l.Density, "styles": l.ID})
}

func (a *App) showStyles(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "text/css; charset=utf-8")
	w.Header().Set("Cache-Control", "no-cache")
	_, _ = w.Write(a.looks.current().CSS)
}

func (a *App) showIcon(w http.ResponseWriter, r *http.Request) {
	icon := a.looks.current().Icon
	if icon == "" {
		http.ServeFileFS(w, r, a.Screens, "icon.svg")
		return
	}
	a.sendThemeFile(w, r, icon)
}

func (a *App) sendThemeFile(w http.ResponseWriter, r *http.Request, name string) {
	file, found := a.looks.current().File(name)
	if !found {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", file.Type)
	w.Header().Set("Cache-Control", "public, max-age=300")
	_, _ = w.Write(file.Content)
}

// checkLook says what is hard to read in a setup that somebody is working on. It keeps nothing.
func (a *App) checkLook(r *http.Request, _ Session) (any, error) {
	r.Body = http.MaxBytesReader(nil, r.Body, largestSetup)
	var raw json.RawMessage
	if err := Read(r, &raw); err != nil {
		return nil, err
	}
	setup, err := theme.ReadSetup(raw)
	if err != nil {
		return nil, &Problem{Status: http.StatusBadRequest, Code: "bad_request"}
	}
	return a.looks.usual.Advise(setup), nil
}
