package server

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"encoding/json"
	"errors"
	"log/slog"
	"maps"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"testing/fstest"
	"time"

	"github.com/go-jose/go-jose/v4"
	"github.com/go-jose/go-jose/v4/jwt"
)

// loginServer is a small one that can also lie.
type loginServer struct {
	*httptest.Server
	key     *ecdsa.PrivateKey // it publishes this one
	signs   *ecdsa.PrivateKey // and signs with this one
	claims  map[string]any    // put over the right ones
	seconds int               // that a token lasts
	down    atomic.Bool
	refuse  atomic.Bool // no new tokens
	renewed atomic.Int32
	left    atomic.Int32

	mu    sync.Mutex
	nonce string
}

func newLoginServer(t *testing.T) *loginServer {
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	l := &loginServer{key: key, signs: key, claims: map[string]any{}, seconds: 600}
	send := func(w http.ResponseWriter, v any) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(v)
	}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /.well-known/openid-configuration", func(w http.ResponseWriter, _ *http.Request) {
		send(w, map[string]any{"issuer": l.URL, "authorization_endpoint": l.URL + "/auth", "token_endpoint": l.URL + "/token", "jwks_uri": l.URL + "/keys",
			"end_session_endpoint": l.URL + "/end", "revocation_endpoint": l.URL + "/revoke", "id_token_signing_alg_values_supported": []string{"ES256"}})
	})
	mux.HandleFunc("GET /keys", func(w http.ResponseWriter, _ *http.Request) {
		send(w, jose.JSONWebKeySet{Keys: []jose.JSONWebKey{{Key: l.key.Public(), KeyID: "k", Algorithm: "ES256", Use: "sig"}}})
	})
	mux.HandleFunc("POST /token", func(w http.ResponseWriter, r *http.Request) {
		_, secret, basic := r.BasicAuth()
		if l.refuse.Load() || basic && secret != "s3cret" || !basic && r.PostFormValue("client_secret") != "s3cret" {
			w.WriteHeader(http.StatusBadRequest)
			send(w, map[string]string{"error": "invalid_grant"})
			return
		}
		if r.PostFormValue("grant_type") == "refresh_token" {
			l.renewed.Add(1)
			time.Sleep(20 * time.Millisecond) // so that others have to wait
		} else if r.PostFormValue("code") != "good" || r.PostFormValue("code_verifier") == "" {
			w.WriteHeader(http.StatusBadRequest)
			send(w, map[string]string{"error": "invalid_grant"})
			return
		}
		l.mu.Lock()
		claims := map[string]any{"iss": l.URL, "aud": "clinic", "sub": "person-no-42", "nonce": l.nonce, "name": "Asha", "email": "asha@example.org", "roles": []string{"staff", "doctor", "pilot"},
			"iat": time.Now().Unix(), "exp": time.Now().Add(time.Minute).Unix()}
		l.mu.Unlock()
		maps.Copy(claims, l.claims)
		signer, _ := jose.NewSigner(jose.SigningKey{Algorithm: jose.ES256, Key: jose.JSONWebKey{Key: l.signs, KeyID: "k"}}, nil)
		id, _ := jwt.Signed(signer).Claims(claims).Serialize()
		send(w, map[string]any{"access_token": "token-" + time.Now().Format("150405.000000"), "token_type": "Bearer", "expires_in": l.seconds,
			"refresh_token": "again", "id_token": id, "scope": "openid user/Patient.rs"})
	})
	mux.HandleFunc("POST /end", func(w http.ResponseWriter, r *http.Request) {
		if r.PostFormValue("id_token_hint") != "" {
			l.left.Add(1)
		}
	})
	mux.HandleFunc("POST /revoke", func(http.ResponseWriter, *http.Request) {})
	l.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if l.down.Load() {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		mux.ServeHTTP(w, r)
	}))
	t.Cleanup(l.Close)
	return l
}

type browser struct {
	*testing.T
	app     *App
	server  *loginServer
	log     *strings.Builder
	cookies map[string]*http.Cookie
}

func (b *browser) open(method, address string) *httptest.ResponseRecorder {
	b.Helper()
	r := httptest.NewRequest(method, "http://127.0.0.1:8091"+address, nil)
	for _, c := range b.cookies {
		r.AddCookie(c)
	}
	w := httptest.NewRecorder()
	b.app.ServeHTTP(w, r)
	for _, c := range w.Result().Cookies() {
		if b.cookies[c.Name] = c; c.MaxAge < 0 {
			delete(b.cookies, c.Name)
		}
	}
	return w
}

// begin presses "Log in" and returns what the login server is asked.
func (b *browser) begin(in string) url.Values {
	b.Helper()
	w := b.open("GET", "/api/login/start"+in)
	to, _ := url.Parse(w.Header().Get("Location"))
	if w.Code != http.StatusSeeOther || to.Path != "/auth" {
		b.Fatalf("got %d to %s", w.Code, to)
	}
	b.server.mu.Lock()
	b.server.nonce = to.Query().Get("nonce")
	b.server.mu.Unlock()
	return to.Query()
}

func (b *browser) back(state string) string {
	b.Helper()
	return b.open("GET", "/api/login/callback?code=good&state="+url.QueryEscape(state)).Header().Get("Location")
}

func (b *browser) session() map[string]any {
	b.Helper()
	var s map[string]any
	_ = json.Unmarshal(b.open("GET", "/api/session").Body.Bytes(), &s)
	return s
}

func visitor(t *testing.T) *browser {
	l := newLoginServer(t)
	public, _ := url.Parse("http://127.0.0.1:8091")
	login, err := NewOIDC(OIDCConfig{Public: public, Issuer: l.URL, ClientID: "clinic", Secret: "s3cret", RoleClaim: "roles", Roles: []string{"doctor", "nurse", "staff"}})
	if err != nil {
		t.Fatal(err)
	}
	log := &strings.Builder{}
	a, err := New(Config{Public: public, Login: login, Sessions: NewMemory(time.Hour), Log: slog.New(slog.NewTextHandler(log, nil)),
		Screens: fstest.MapFS{"index.html": {}},
		Who:     func(context.Context, Session) (string, string, error) { return "", "", nil }})
	if err != nil {
		t.Fatal(err)
	}
	a.Handle("GET /api/token", func(_ *http.Request, s Session) (any, error) { return s.Token, nil })
	return &browser{t, a, l, log, map[string]*http.Cookie{}}
}

func TestLoginAtALoginServer(t *testing.T) {
	b := visitor(t)
	asked := b.begin("")
	if asked.Get("code_challenge_method") != "S256" || asked.Get("code_challenge") == "" || asked.Get("prompt") != "login" || asked.Get("scope") != "openid" ||
		asked.Get("redirect_uri") != "http://127.0.0.1:8091/api/login/callback" {
		t.Errorf("asked %v", asked)
	}
	if to := b.back(asked.Get("state")); to != "/" {
		t.Fatalf("got to %s", to)
	}
	s := b.session()
	// "pilot" is no role here, and the doctor comes first.
	if s["loggedIn"] != true || s["userName"] != "Asha" || s["rights"] != "openid user/Patient.rs" || !slices.Equal(s["roles"].([]any), []any{"doctor", "staff"}) ||
		s["person"] != (Person{b.server.URL, "person-no-42"}).Key() || s["loginCode"] != "person-no-42" {
		t.Errorf("got %v", s)
	}
	text, _ := json.Marshal(s)
	for _, secret := range []string{"token-", "again", "eyJ"} {
		if strings.Contains(string(text), secret) {
			t.Errorf("the browser got %s", text)
		}
	}
	// The code works once, and the login cookie is gone.
	if to := b.back(asked.Get("state")); to != "/login/failed" {
		t.Errorf("a second time: got to %s", to)
	}
	before := b.cookies["openfmr_session"].Value
	if to := b.back(b.begin("?in=tab").Get("state")); to != "/login/done" || b.cookies["openfmr_session"].Value == before {
		t.Errorf("in another tab: got to %s, or the session has the same number", to)
	}
	if b.open("DELETE", "/api/session").Code != http.StatusNoContent || b.server.left.Load() != 1 || b.session()["loggedIn"] != false {
		t.Error("the logout did not reach the login server")
	}
	for _, secret := range []string{asked.Get("state"), asked.Get("nonce"), "good", "token-", "person-no-42", "s3cret"} {
		if strings.Contains(b.log.String(), secret) {
			t.Errorf("%q is in the log", secret)
		}
	}
}

func TestLoginsThatGetNowhere(t *testing.T) {
	other, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	for name, lie := range map[string]func(*browser){
		"signed by somebody else": func(b *browser) { b.server.signs = other },
		"for another program":     func(b *browser) { b.server.claims["aud"] = "other" },
		"from another server":     func(b *browser) { b.server.claims["iss"] = "https://other.example.org" },
		"ended":                   func(b *browser) { b.server.claims["exp"] = time.Now().Add(-time.Minute).Unix() },
		"of an earlier login":     func(b *browser) { b.server.claims["nonce"] = "old" },
		"about nobody":            func(b *browser) { b.server.claims["sub"] = "" },
		"with a wrong at_hash":    func(b *browser) { b.server.claims["at_hash"] = "AAAAAAAAAAAAAAAAAAAAAA" },
	} {
		b := visitor(t)
		lie(b)
		if to := b.back(b.begin("").Get("state")); to != "/login/failed" || b.session()["loggedIn"] != false {
			t.Errorf("%s: got to %s, %v", name, to, b.session())
		}
	}
	b := visitor(t)
	b.begin("")
	if to := b.back("somebody else's"); to != "/login/failed" {
		t.Errorf("a wrong state: got to %s", to)
	}
	state := b.begin("").Get("state")
	if to := b.open("GET", "/api/login/callback?code=good&iss=https%3A%2F%2Fother.example.org&state="+state).Header().Get("Location"); to != "/login/failed" {
		t.Errorf("from another server: got to %s", to)
	}
	state = b.begin("").Get("state")
	b.cookies = map[string]*http.Cookie{}
	if to := b.back(state); to != "/login/failed" {
		t.Errorf("another browser: got to %s", to)
	}
}

func TestATokenIsRenewedOnceForAllWhoWait(t *testing.T) {
	b := visitor(t)
	b.server.seconds = 30 // sooner than a minute, so each request finds it due
	b.back(b.begin("").Get("state"))
	b.server.seconds = 600
	b.server.claims["roles"] = "nurse" // the login server has other ideas now
	b.server.claims["nonce"] = ""
	session := b.cookies["openfmr_session"]
	var wg sync.WaitGroup
	tokens := make([]string, 20)
	for i := range tokens {
		wg.Go(func() {
			r := httptest.NewRequest("GET", "http://127.0.0.1:8091/api/token", nil)
			r.AddCookie(session)
			w := httptest.NewRecorder()
			b.app.ServeHTTP(w, r)
			tokens[i] = w.Body.String()
		})
	}
	wg.Wait()
	if n := b.server.renewed.Load(); n != 1 || len(slices.Compact(tokens)) != 1 || !strings.Contains(tokens[0], "token-") {
		t.Errorf("renewed %d times, got %v", n, tokens)
	}
	if s := b.session(); !slices.Equal(s["roles"].([]any), []any{"nurse"}) {
		t.Errorf("got %v", s)
	}
}

// expired logs in, and makes the token end now.
func expired(t *testing.T) *browser {
	b := visitor(t)
	b.back(b.begin("").Get("state"))
	id := b.cookies["openfmr_session"].Value
	s, _, _ := b.app.Sessions.Get(t.Context(), id)
	s.Expires = time.Now().Add(-time.Minute)
	if found, _ := b.app.Sessions.Update(t.Context(), id, s); !found {
		t.Fatal("no session")
	}
	return b
}

func TestWhenATokenIsNotRenewed(t *testing.T) {
	b := expired(t)
	b.server.down.Store(true)
	if w := b.open("GET", "/api/token"); w.Code != http.StatusBadGateway || !strings.Contains(w.Body.String(), "login_unreachable") {
		t.Errorf("unreachable: got %d %s", w.Code, w.Body)
	}
	b.server.down.Store(false)
	if w := b.open("GET", "/api/token"); w.Code != http.StatusOK {
		t.Errorf("reachable again: got %d", w.Code)
	}
	b = expired(t)
	b.server.refuse.Store(true)
	if w := b.open("GET", "/api/token"); w.Code != http.StatusUnauthorized {
		t.Errorf("refused: got %d", w.Code)
	}
	b = expired(t)
	b.server.claims["sub"] = "somebody else"
	if w := b.open("GET", "/api/token"); w.Code != http.StatusUnauthorized {
		t.Errorf("about somebody else: got %d", w.Code)
	}
	// Whoever logs out while it is renewed is out.
	b = expired(t)
	id := b.cookies["openfmr_session"].Value
	done := make(chan struct{})
	go func() { _, _, _ = b.app.current(context.Background(), id); close(done) }()
	time.Sleep(5 * time.Millisecond)
	_ = b.app.Sessions.Delete(t.Context(), id)
	<-done
	if _, found, _ := b.app.Sessions.Get(t.Context(), id); found {
		t.Error("the session came back")
	}
}

func TestTheLoginServerIsAway(t *testing.T) {
	b := visitor(t)
	b.server.down.Store(true)
	if to := b.open("GET", "/api/login/start").Header().Get("Location"); to != "/login/unreachable" {
		t.Errorf("got to %s", to)
	}
	b.server.down.Store(false)
	state := b.begin("").Get("state")
	b.server.down.Store(true)
	if to := b.back(state); to != "/login/unreachable" {
		t.Errorf("coming back: got to %s", to)
	}
}

func TestLoginServersThatAreRefused(t *testing.T) {
	near, _ := url.Parse("http://127.0.0.1:8091")
	for _, issuer := range []string{"", "http://login.example.org", "login.example.org", "https://x@login.example.org", "https://login.example.org?a=b"} {
		if _, err := NewOIDC(OIDCConfig{Public: near, Issuer: issuer, ClientID: "c", Secret: "s"}); err == nil {
			t.Errorf("accepted %q", issuer)
		}
	}
	if _, err := NewOIDC(OIDCConfig{Public: near, Issuer: "https://login.example.org", ClientID: "c"}); err == nil {
		t.Error("accepted no secret")
	}
}

func TestNamed(t *testing.T) {
	who := Person{"https://login.example.org", "1"}
	for _, one := range []struct {
		s  Session
		ok bool
	}{{Session{Person: who}, false}, {Session{Person: who, UserName: "A"}, true}, {Session{Person: who, Practitioner: "p"}, true}, {Session{Person: Person{PracticeIssuer, "nurse"}}, true}} {
		err := one.s.Named()
		var problem *Problem
		if (err == nil) != one.ok || err != nil && !errors.As(err, &problem) {
			t.Errorf("%+v: got %v", one.s, err)
		}
	}
}

func TestOnlyAConfirmedAddressIsKnown(t *testing.T) {
	for _, c := range []struct {
		confirmed any
		email     string
	}{{true, "asha@example.org"}, {false, ""}, {nil, ""}, {"true", ""}} {
		if got := confirmedEmail(map[string]any{"email": "asha@example.org", "email_verified": c.confirmed}); got != c.email {
			t.Errorf("%v: %q", c.confirmed, got)
		}
	}
}

func TestTheLoginLeadsBackOnlyIntoThisApp(t *testing.T) {
	for asked, want := range map[string]string{
		"contribute": "/contribute", "admin/42ab/3": "/admin/42ab/3", "": "/", "/evil.example.org": "/", "//evil.example.org": "/", "https://evil.example.org": "/",
		`\evil.example.org`: "/", "evil.example.org": "/", "a/../b": "/", "a\r\nSet-Cookie: x=y": "/", "contribute\n": "/", "a?b=c": "/", "@evil": "/", "a//b": "/",
	} {
		b := visitor(t)
		if got := b.back(b.begin("?to=" + url.QueryEscape(asked)).Get("state")); got != want {
			t.Errorf("%q leads to %q", asked, got)
		}
	}
}
