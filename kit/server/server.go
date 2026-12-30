// Package server is the part that every OpenFMR application shares: it serves the screens,
// holds the login session, and keeps tokens and patient data away from places they don't belong.
package server

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"log/slog"
	"net/http"
	"net/url"
	"path"
	"strings"
	"sync"
	"time"

	"github.com/openfmr/openfmr-apps/kit/fhir"
	"github.com/openfmr/openfmr-apps/kit/theme"
)

// Config says how to run an app.
type Config struct {
	Public   *url.URL // the address that people type, such as https://clinic.example.org
	Screens  fs.FS    // the built screens, with an index.html
	Login    Login
	Sessions Store
	// Who finds the clinic's own record of a person who logs in. It may be nil. A login never fails
	// because of it: if it finds nobody, the person has no record.
	Who  func(ctx context.Context, s Session) (practitioner, name string, err error)
	Log  *slog.Logger
	Look *theme.Look // of the theme folder; the default look if nil
	// LookCache is a file that keeps the look a clinic chose on screen, so that the login screen
	// has it after a restart too. It may be empty.
	LookCache string
	// Forms are other places that a form may be sent to, such as "https://pay.example.org".
	Forms []string
	// Trial makes the screens say that this is a test version. With the practice login they always do.
	Trial bool
}

// App is an application. Add its own addresses with Handle, then serve it.
type App struct {
	Config
	mux     *http.ServeMux
	handler http.Handler
	cookie  string
	looks   *looks

	renewing sync.Mutex
	renewals map[string]*renewal
}

// New returns an app that has its login and screens, and nothing else yet.
func New(c Config) (*App, error) {
	if c.Public == nil || c.Public.Host == "" || (c.Public.Scheme != "http" && c.Public.Scheme != "https") {
		return nil, errors.New("the public address must look like https://clinic.example.org")
	}
	if c.Public.Scheme == "http" && !local(c.Public.Hostname()) {
		return nil, errors.New("the public address must use https, except on this computer")
	}
	index, err := fs.ReadFile(c.Screens, "index.html")
	if err != nil {
		return nil, errors.New("the screens are not built yet")
	}
	if c.Look == nil {
		c.Look = theme.Default()
	}
	a := &App{Config: c, mux: http.NewServeMux(), cookie: "openfmr_session", looks: newLooks(c.Look, c.LookCache), renewals: map[string]*renewal{}}
	a.recallLook()
	if a.secure() {
		a.cookie = "__Host-openfmr_session" // browsers then refuse it from other subdomains
	}
	a.mux.HandleFunc("GET /api/session", a.showSession)
	a.mux.HandleFunc("DELETE /api/session", a.endSession)
	a.mux.HandleFunc("/api/", func(w http.ResponseWriter, _ *http.Request) { Fail(w, http.StatusNotFound, "not_found") })
	a.mux.HandleFunc("GET /api/look", a.showLook)
	a.Handle("POST /api/look/check", a.checkLook)
	a.mux.HandleFunc("GET /theme.css", a.showStyles)
	a.mux.HandleFunc("GET /theme/{file}", func(w http.ResponseWriter, r *http.Request) { a.sendThemeFile(w, r, r.PathValue("file")) })
	a.mux.HandleFunc("GET /icon", a.showIcon)
	a.mux.Handle("/", screens(c.Screens, index))
	c.Login.Register(a.mux, a.start)
	a.handler = a.logged(a.guarded(http.NewCrossOriginProtection().Handler(a.mux)))
	return a, nil
}

func (a *App) ServeHTTP(w http.ResponseWriter, r *http.Request) { a.handler.ServeHTTP(w, r) }

// Handle adds an address that needs a login. What the function returns is sent as JSON.
func (a *App) Handle(pattern string, f func(*http.Request, Session) (any, error)) {
	a.mux.HandleFunc(pattern, func(w http.ResponseWriter, r *http.Request) {
		s, ok := a.session(w, r)
		if !ok {
			return
		}
		answer, err := f(r, s)
		if err != nil {
			a.failed(w, r, err)
			return
		}
		Send(w, http.StatusOK, answer)
	})
}

// HandleOpen adds an address that needs no login. The function gets the session if there is one.
func (a *App) HandleOpen(pattern string, f func(*http.Request, Session) (any, error)) {
	a.mux.HandleFunc(pattern, func(w http.ResponseWriter, r *http.Request) {
		var s Session
		if c, err := r.Cookie(a.cookie); err == nil {
			s, _, _ = a.current(r.Context(), c.Value) // otherwise like somebody who is not logged in
		}
		answer, err := f(r, s)
		if err != nil {
			a.failed(w, r, err)
			return
		}
		Send(w, http.StatusOK, answer)
	})
}

// HandlePage adds an address that a browser opens, such as the way back from a payment. It returns
// where the browser goes next. Never take that from the request.
func (a *App) HandlePage(pattern string, f func(*http.Request) string) {
	a.mux.HandleFunc(pattern, func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, f(r), http.StatusSeeOther)
	})
}

// Problem is an error that the screens can explain. They choose the words by Code.
type Problem struct {
	Status int     `json:"-"`
	Code   string  `json:"code"`
	Fields []Field `json:"fields,omitempty"`
}

// Field is a mistake in one part of what someone filled in.
type Field struct {
	Name string `json:"name"`
	Code string `json:"code"`
}

func (p *Problem) Error() string { return p.Code }

func (a *App) failed(w http.ResponseWriter, r *http.Request, err error) {
	var problem *Problem
	var refused *fhir.Refused
	switch {
	case errors.As(err, &problem):
		Send(w, problem.Status, problem)
	case errors.Is(err, context.Canceled):
		// The browser left, so nobody reads the answer.
	case errors.Is(err, fhir.ErrUnreachable), errors.Is(err, context.DeadlineExceeded):
		Fail(w, http.StatusBadGateway, "engine_unreachable")
	case errors.Is(err, fhir.ErrChanged):
		Fail(w, http.StatusConflict, "changed_by_someone_else")
	case errors.As(err, &refused) && refused.Status == http.StatusUnauthorized:
		// The cookie stays: in another tab it may already belong to a new login.
		a.end(r)
		Fail(w, http.StatusUnauthorized, "login_needed")
	case errors.As(err, &refused) && refused.Status == http.StatusForbidden:
		Fail(w, http.StatusForbidden, "not_allowed")
	case errors.As(err, &refused) && (refused.Status == http.StatusNotFound || refused.Status == http.StatusGone):
		Fail(w, http.StatusNotFound, "not_found")
	case errors.Is(err, fhir.ErrBadAddress):
		Fail(w, http.StatusNotFound, "not_found")
	case errors.As(err, &refused) && refused.Status == http.StatusBadRequest:
		Fail(w, http.StatusBadRequest, "bad_request")
	case errors.As(err, &refused) && refused.Status == http.StatusRequestEntityTooLarge:
		Fail(w, http.StatusRequestEntityTooLarge, "too_large")
	case errors.As(err, &refused) && refused.Status == http.StatusUnprocessableEntity:
		a.failed(w, r, Mistakes(err, nil))
	default:
		a.Log.Error("request failed", "route", r.Pattern, "problem", describe(err))
		Fail(w, http.StatusInternalServerError, "internal")
	}
}

// describe says what kind of error it is. The text of an unknown error could hold patient data.
func describe(err error) string {
	var refused *fhir.Refused
	if errors.As(err, &refused) {
		return refused.Error()
	}
	return "unexpected error"
}

// Send answers with JSON.
func Send(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

// Fail answers with a problem that has no more to say than its code.
func Fail(w http.ResponseWriter, status int, code string) { Send(w, status, &Problem{Code: code}) }

// Read reads the JSON that the screens sent.
func Read(r *http.Request, into any) error {
	d := json.NewDecoder(io.LimitReader(r.Body, 1<<20))
	d.DisallowUnknownFields()
	if d.Decode(into) != nil || d.Decode(new(json.RawMessage)) != io.EOF {
		return &Problem{Status: http.StatusBadRequest, Code: "bad_request"}
	}
	return nil
}

func (a *App) secure() bool { return a.Public.Scheme == "https" }

func (a *App) setCookie(w http.ResponseWriter, value string, maxAge int) {
	http.SetCookie(w, &http.Cookie{Name: a.cookie, Value: value, Path: "/", MaxAge: maxAge,
		HttpOnly: true, Secure: a.secure(), SameSite: http.SameSiteLaxMode})
}

// start begins a session. An older one of the same browser ends.
func (a *App) start(w http.ResponseWriter, r *http.Request, s Session) error {
	a.end(r)
	a.recognise(r.Context(), &s)
	id, err := a.Sessions.Create(r.Context(), s)
	if err != nil {
		return err
	}
	a.setCookie(w, id, 0)
	return nil
}

func (a *App) end(r *http.Request) {
	if c, err := r.Cookie(a.cookie); err == nil {
		if a.Sessions.Delete(r.Context(), c.Value) != nil {
			a.Log.Error("a session could not be ended")
		}
	}
}

// forget ends the session and removes the cookie.
func (a *App) forget(w http.ResponseWriter, r *http.Request) {
	a.end(r)
	a.setCookie(w, "", -1)
}

func (a *App) session(w http.ResponseWriter, r *http.Request) (Session, bool) {
	c, err := r.Cookie(a.cookie)
	if err != nil {
		Fail(w, http.StatusUnauthorized, "login_needed")
		return Session{}, false
	}
	s, found, err := a.current(r.Context(), c.Value)
	if err != nil {
		noSession(w, err)
		return Session{}, false
	}
	if !found {
		Fail(w, http.StatusUnauthorized, "login_needed")
	}
	return s, found
}

// noSession says that nobody knows just now whether the person is logged in. The session stays.
func noSession(w http.ResponseWriter, err error) {
	if errors.Is(err, ErrLoginServer) {
		Fail(w, http.StatusBadGateway, "login_unreachable")
		return
	}
	Fail(w, http.StatusServiceUnavailable, "internal")
}

func (a *App) showSession(w http.ResponseWriter, r *http.Request) {
	answer := map[string]any{"login": a.Login.Kind(), "loggedIn": false}
	if a.Trial {
		answer["trial"] = true
	}
	if c, err := r.Cookie(a.cookie); err == nil {
		s, found, err := a.current(r.Context(), c.Value)
		if err != nil {
			noSession(w, err)
			return
		}
		if found {
			answer["loggedIn"], answer["userName"], answer["rights"] = true, s.UserName, s.Rights
			answer["roles"], answer["person"], answer["practitioner"] = s.Roles, s.Person.Key(), s.Practitioner
			if s.Unlinked && s.Person.Issuer != PracticeIssuer {
				answer["loginCode"] = s.Person.Subject
			}
		}
	}
	Send(w, http.StatusOK, answer)
}

func (a *App) endSession(w http.ResponseWriter, r *http.Request) {
	if c, err := r.Cookie(a.cookie); err == nil {
		if s, found, err := a.Sessions.Get(r.Context(), c.Value); err == nil && found {
			a.end(r) // first here, because the login server may be slow
			a.leave(r, s)
		}
	}
	a.forget(w, r)
	w.WriteHeader(http.StatusNoContent)
}

// guarded refuses other host names, so that a web page can't point its own domain at this
// app, and sets the headers that limit what a page may do.
func (a *App) guarded(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/livez" {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		if !strings.EqualFold(r.Host, a.Public.Host) {
			Fail(w, http.StatusMisdirectedRequest, "wrong_address")
			return
		}
		h := w.Header()
		h.Set("Content-Security-Policy", "default-src 'none'; script-src 'self'; style-src 'self'; img-src 'self'; font-src 'self'; connect-src 'self'; manifest-src 'self'; base-uri 'none'; form-action "+strings.Join(append([]string{"'self'"}, a.Forms...), " ")+"; frame-ancestors 'none'")
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Referrer-Policy", "no-referrer")
		h.Set("Cross-Origin-Opener-Policy", "same-origin")
		h.Set("Cross-Origin-Resource-Policy", "same-origin")
		if a.secure() {
			h.Set("Strict-Transport-Security", "max-age=31536000")
		}
		if strings.HasPrefix(r.URL.Path, "/api/") {
			h.Set("Cache-Control", "no-store")
		}
		next.ServeHTTP(w, r)
	})
}

// logged writes one line for each request to the API. It names the route, not the address,
// because an address can hold the id of a patient.
func (a *App) logged(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		began := time.Now()
		seen := &status{ResponseWriter: w, code: http.StatusOK}
		next.ServeHTTP(seen, r)
		if strings.HasPrefix(r.URL.Path, "/api/") {
			_, route := a.mux.Handler(r)
			a.Log.Info("request", "route", route, "status", seen.code, "ms", time.Since(began).Milliseconds())
		}
	})
}

type status struct {
	http.ResponseWriter
	code int
}

func (s *status) WriteHeader(code int) {
	s.code = code
	s.ResponseWriter.WriteHeader(code)
}

func (s *status) Unwrap() http.ResponseWriter { return s.ResponseWriter }

// screens serves the built files. Every other address gets index.html, which shows the right screen.
func screens(files fs.FS, index []byte) http.Handler {
	server := http.FileServerFS(files)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			w.Header().Set("Allow", "GET, HEAD")
			w.WriteHeader(http.StatusMethodNotAllowed)
			return
		}
		name := strings.TrimPrefix(path.Clean(r.URL.Path), "/")
		info, err := fs.Stat(files, name)
		switch {
		case err == nil && !info.IsDir() && name != "index.html":
			if strings.HasPrefix(name, "assets/") { // their names change with their content
				w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
			}
			server.ServeHTTP(w, r)
		case strings.HasPrefix(name, "assets/"):
			http.NotFound(w, r)
		default:
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			w.Header().Set("Cache-Control", "no-cache")
			_, _ = w.Write(index)
		}
	})
}

// Run serves the app until ctx ends, and lets running requests finish.
func Run(ctx context.Context, address string, a *App) error {
	s := &http.Server{Addr: address, Handler: a, ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout: 30 * time.Second, WriteTimeout: 60 * time.Second, IdleTimeout: 2 * time.Minute, MaxHeaderBytes: 32 << 10}
	stopped := make(chan error, 1)
	go func() { stopped <- s.ListenAndServe() }()
	select {
	case err := <-stopped:
		return err
	case <-ctx.Done():
		ending, cancel := context.WithTimeout(context.WithoutCancel(ctx), 10*time.Second)
		defer cancel()
		return s.Shutdown(ending)
	}
}
