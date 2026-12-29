package server

import (
	"bytes"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/openfmr/openfmr-apps/kit/fhir"
)

type testLogin struct{}

func (testLogin) Kind() string { return "test" }
func (testLogin) Register(mux *http.ServeMux, start func(http.ResponseWriter, *http.Request, Session) error) {
	mux.HandleFunc("POST /api/login/test", func(w http.ResponseWriter, r *http.Request) {
		_ = start(w, r, Session{UserName: "Nurse", Token: "secret-token", Expires: time.Now().Add(time.Hour)})
	})
}

func app(t *testing.T, public string) (*App, *bytes.Buffer) {
	t.Helper()
	u, _ := url.Parse(public)
	log := &bytes.Buffer{}
	a, err := New(Config{Public: u, Login: testLogin{}, Sessions: NewMemory(time.Hour), Log: slog.New(slog.NewTextHandler(log, nil)),
		Screens: fstest.MapFS{"index.html": {Data: []byte("the screens")}, "assets/a.js": {Data: []byte("js")}}})
	if err != nil {
		t.Fatal(err)
	}
	return a, log
}

func ask(a *App, method, address string, cookie *http.Cookie, headers ...string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(method, address, nil)
	if cookie != nil {
		r.AddCookie(cookie)
	}
	for i := 0; i < len(headers); i += 2 {
		r.Header.Set(headers[i], headers[i+1])
	}
	w := httptest.NewRecorder()
	a.ServeHTTP(w, r)
	return w
}

const home = "https://clinic.example.org"

func login(t *testing.T, a *App) *http.Cookie {
	t.Helper()
	w := ask(a, "POST", home+"/api/login/test", nil)
	c := w.Result().Cookies()
	if len(c) != 1 {
		t.Fatalf("cookies: %v", c)
	}
	return c[0]
}

func TestTheTokenNeverReachesTheBrowser(t *testing.T) {
	a, log := app(t, home)
	c := login(t, a)
	if !c.HttpOnly || !c.Secure || c.SameSite != http.SameSiteLaxMode || !strings.HasPrefix(c.Name, "__Host-") {
		t.Errorf("weak cookie: %v", c)
	}
	w := ask(a, "GET", home+"/api/session", c)
	if !strings.Contains(w.Body.String(), `"loggedIn":true`) {
		t.Errorf("got %s", w.Body)
	}
	if strings.Contains(c.Value+w.Body.String()+log.String(), "secret-token") {
		t.Error("the token got out")
	}
}

func TestLogoutEndsTheSessionOnTheServer(t *testing.T) {
	a, _ := app(t, home)
	a.Handle("GET /api/x", func(*http.Request, Session) (any, error) { return "ok", nil })
	c := login(t, a)
	if w := ask(a, "GET", home+"/api/x", c); w.Code != 200 {
		t.Fatalf("got %d", w.Code)
	}
	ask(a, "DELETE", home+"/api/session", c)
	if w := ask(a, "GET", home+"/api/x", c); w.Code != 401 {
		t.Fatalf("the old cookie still works: %d", w.Code)
	}
}

func TestOtherSitesCannotAct(t *testing.T) {
	a, _ := app(t, home)
	if w := ask(a, "POST", home+"/api/login/test", nil, "Sec-Fetch-Site", "cross-site"); w.Code != 403 {
		t.Errorf("another site got %d", w.Code)
	}
	if w := ask(a, "GET", "https://evil.example/api/session", nil); w.Code != 421 {
		t.Errorf("another host name got %d", w.Code)
	}
}

func TestProblemsAndLogsHoldNoPatientData(t *testing.T) {
	a, log := app(t, home)
	var err error
	a.Handle("GET /api/patients/{id}", func(*http.Request, Session) (any, error) { return nil, err })
	for _, c := range []struct {
		err    error
		status int
		code   string
	}{
		{errors.New("Asha has flu"), 500, "internal"},
		{fhir.ErrUnreachable, 502, "engine_unreachable"},
		{fhir.ErrChanged, 409, "changed_by_someone_else"},
		{&fhir.Refused{Status: 403}, 403, "not_allowed"},
		{&fhir.Refused{Status: 404}, 404, "not_found"},
		{&fhir.Refused{Status: 422, Issues: []fhir.Issue{{Diagnostics: "Asha"}}}, 422, "invalid"},
		{&fhir.Refused{Status: 400}, 400, "bad_request"},
		{&fhir.Refused{Status: 413}, 413, "too_large"},
		{fhir.ErrBadAddress, 404, "not_found"},
		{&fhir.Refused{Status: 401}, 401, "login_needed"},
	} {
		err = c.err
		w := ask(a, "GET", home+"/api/patients/patient-77", login(t, a))
		if w.Code != c.status || !strings.Contains(w.Body.String(), c.code) || strings.Contains(w.Body.String(), "Asha") {
			t.Errorf("%v: got %d %s", c.err, w.Code, w.Body)
		}
	}
	if s := log.String(); strings.Contains(s, "Asha") || strings.Contains(s, "patient-77") || !strings.Contains(s, "/api/patients/{id}") {
		t.Errorf("log: %s", s)
	}
}

func TestScreens(t *testing.T) {
	a, _ := app(t, home)
	for address, want := range map[string]int{"/": 200, "/patients/1": 200, "/assets/a.js": 200, "/assets/old.js": 404, "/api/none": 404, "/livez": 204} {
		w := ask(a, "GET", home+address, nil)
		if w.Code != want {
			t.Errorf("%s: got %d", address, w.Code)
		}
		if address == "/" && (w.Header().Get("Content-Security-Policy") == "" || w.Header().Get("Cache-Control") != "no-cache") {
			t.Errorf("headers: %v", w.Header())
		}
	}
}

func TestSessionsEnd(t *testing.T) {
	now := time.Now()
	m := NewMemory(time.Hour)
	m.now = func() time.Time { return now }
	id, _ := m.Create(t.Context(), Session{Expires: now.Add(100 * time.Minute)})
	for _, step := range []struct {
		after time.Duration
		want  bool
	}{{50 * time.Minute, true}, {40 * time.Minute, true}, {20 * time.Minute, false}} {
		now = now.Add(step.after)
		if _, found, _ := m.Get(t.Context(), id); found != step.want {
			t.Errorf("after %v more: found is %v", step.after, found)
		}
	}
	id, _ = m.Create(t.Context(), Session{Expires: now.Add(9 * time.Hour)})
	now = now.Add(time.Hour)
	if _, found, _ := m.Get(t.Context(), id); found {
		t.Error("an idle session still works")
	}
}

func TestPracticeLoginWithFewerRights(t *testing.T) {
	var scope string
	engine := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		scope = r.PostFormValue("scope")
		_, _ = w.Write([]byte(`{"access_token":"t","expires_in":60}`))
	}))
	defer engine.Close()
	near, _ := url.Parse("http://127.0.0.1:8091")
	login, err := NewPractice(near, "127.0.0.1:1", engine.URL, map[string]Session{"": {}, "reader": {Rights: "system/*.rs"}})
	if err != nil {
		t.Fatal(err)
	}
	a, err := New(Config{Public: near, Login: login, Sessions: NewMemory(time.Hour), Log: slog.New(slog.DiscardHandler),
		Screens: fstest.MapFS{"index.html": {}}})
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		body, scope string
		status      int
	}{{"", "", 204}, {`{"as":"reader"}`, "system/*.rs", 204}, {`{"as":"system/*.cruds"}`, "", 400}, {`{"scope":"x"}`, "", 400}, {`{} {}`, "", 400}} {
		scope = ""
		w := httptest.NewRecorder()
		a.ServeHTTP(w, httptest.NewRequest("POST", near.String()+"/api/login/practice", strings.NewReader(c.body)))
		if w.Code != c.status || scope != c.scope {
			t.Errorf("%q: got %d with scope %q", c.body, w.Code, scope)
		}
	}
}

func TestUnsafeSetupsAreRefused(t *testing.T) {
	far, _ := url.Parse(home)
	near, _ := url.Parse("http://127.0.0.1:8091")
	if _, err := NewPractice(far, "127.0.0.1:1", "http://127.0.0.1:8090/dev/token", nil); err == nil {
		t.Error("practice login on a public address")
	}
	if _, err := NewPractice(near, "127.0.0.1:1", "https://login.example.org/token", nil); err == nil {
		t.Error("practice login with a far token address")
	}
	for _, listen := range []string{":8091", "0.0.0.0:8091", "[::]:8091", "192.168.1.5:8091", "8091"} {
		if _, err := NewPractice(near, listen, "http://127.0.0.1:8090/dev/token", nil); err == nil {
			t.Errorf("practice login while listening on %s", listen)
		}
	}
	plain, _ := url.Parse("http://clinic.example.org")
	if _, err := New(Config{Public: plain}); err == nil {
		t.Error("a public address without https")
	}
}
