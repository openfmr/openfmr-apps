package server

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"errors"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/coreos/go-oidc/v3/oidc"
	"golang.org/x/oauth2"
)

// OIDC logs people in at a login server that speaks OpenID Connect, such as Keycloak. The browser
// only carries a code that is worth nothing without the secret, which stays on this server.
type OIDC struct {
	OIDCConfig
	http *http.Client
	now  func() time.Time

	mu       sync.Mutex
	provider *oidc.Provider // nil until the login server has answered once
}

// OIDCConfig says which login server to use, and how this app is known there.
type OIDCConfig struct {
	Public    *url.URL // the address of the app, as in Config
	Issuer    string   // exactly as the login server names itself
	ClientID  string
	Secret    string
	Scopes    []string // to ask for besides "openid", if the login server doesn't give them by itself
	RoleClaim string   // the claim of the ID token that holds the roles, as text or a list
	// Roles are those that the app knows. Others are ignored. If a person has several, the one that is
	// first here is their first, because login servers name them in any order.
	Roles []string
}

const (
	callbackPath = "/api/login/callback"
	loginTime    = 15 * time.Minute // to type a password
)

// NewOIDC checks the settings. It does not need the login server to run yet.
func NewOIDC(c OIDCConfig) (*OIDC, error) {
	issuer, err := url.Parse(c.Issuer)
	if err != nil || issuer.Host == "" || issuer.RawQuery != "" || issuer.Fragment != "" || issuer.User != nil ||
		issuer.Scheme != "https" && (issuer.Scheme != "http" || !local(issuer.Hostname())) {
		return nil, errors.New("the address of the login server must use https, except on this computer")
	}
	if c.ClientID == "" || c.Secret == "" {
		return nil, errors.New("the login needs the client's name and secret from the login server")
	}
	return &OIDC{OIDCConfig: c, now: time.Now, http: &http.Client{
		Timeout: 10 * time.Second,
		// A secret must never follow a redirect to somewhere else.
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}}, nil
}

func (o *OIDC) Kind() string { return "oidc" }

// ready asks the login server for its addresses and keys, until it has answered once.
func (o *OIDC) ready(ctx context.Context) (*oidc.Provider, *oauth2.Config, error) {
	o.mu.Lock()
	provider := o.provider
	o.mu.Unlock()
	if provider == nil {
		var err error
		// The provider is kept, so it must not end with this request.
		if provider, err = oidc.NewProvider(oidc.ClientContext(context.WithoutCancel(ctx), o.http), o.Issuer); err != nil {
			return nil, nil, ErrLoginServer
		}
		o.mu.Lock()
		o.provider = provider
		o.mu.Unlock()
	}
	return provider, &oauth2.Config{ClientID: o.ClientID, ClientSecret: o.Secret, Endpoint: provider.Endpoint(),
		RedirectURL: o.Public.JoinPath(callbackPath).String(), Scopes: append([]string{oidc.ScopeOpenID}, o.Scopes...)}, nil
}

func (o *OIDC) cookie(value string, seconds int) *http.Cookie {
	c := &http.Cookie{Name: "openfmr_login", Value: value, Path: "/", MaxAge: seconds, HttpOnly: true, SameSite: http.SameSiteLaxMode}
	if o.Public.Scheme == "https" {
		c.Name, c.Secure = "__Host-openfmr_login", true
	}
	return c
}

// Register adds the two addresses that a browser opens. They answer with a page, not with JSON.
func (o *OIDC) Register(mux *http.ServeMux, start func(http.ResponseWriter, *http.Request, Session) error) {
	mux.HandleFunc("GET /api/login/start", func(w http.ResponseWriter, r *http.Request) {
		_, config, err := o.ready(r.Context())
		if err != nil {
			http.Redirect(w, r, "/login/unreachable", http.StatusSeeOther)
			return
		}
		// Only the browser that began can end this login, and only once.
		state, nonce, verifier, then := rand.Text(), rand.Text(), oauth2.GenerateVerifier(), "here"
		if r.URL.Query().Get("in") == "tab" {
			then = "tab"
		} else if to := r.URL.Query().Get("to"); ownPage.MatchString(to) {
			then = "to:" + to
		}
		http.SetCookie(w, o.cookie(strings.Join([]string{state, nonce, verifier, then}, "."), int(loginTime.Seconds())))
		// People share computers. Without prompt=login the login server would let the next person in as
		// the one before, without a password.
		http.Redirect(w, r, config.AuthCodeURL(state, oidc.Nonce(nonce), oauth2.S256ChallengeOption(verifier), oauth2.SetAuthURLParam("prompt", "login")), http.StatusSeeOther)
	})
	mux.HandleFunc("GET "+callbackPath, func(w http.ResponseWriter, r *http.Request) {
		kept, _ := r.Cookie(o.cookie("", 0).Name)
		http.SetCookie(w, o.cookie("", -1))
		s, then, err := o.finish(r, kept)
		if err == nil {
			err = start(w, r, s)
		}
		switch {
		case errors.Is(err, ErrLoginServer):
			http.Redirect(w, r, "/login/unreachable", http.StatusSeeOther)
		case err != nil:
			http.Redirect(w, r, "/login/failed", http.StatusSeeOther)
		case then == "tab":
			http.Redirect(w, r, "/login/done", http.StatusSeeOther)
		case strings.HasPrefix(then, "to:") && ownPage.MatchString(then[3:]):
			http.Redirect(w, r, "/"+then[3:], http.StatusSeeOther)
		default:
			http.Redirect(w, r, "/", http.StatusSeeOther)
		}
	})
}

// ownPage is a page of this app without its first "/", such as "admin/42". It must not hold anything
// that could lead to another site, because everybody can make a link to the login.
var ownPage = regexp.MustCompile(`^[a-z0-9]+(/[a-z0-9]+){0,3}$`)

var errLogin = errors.New("the login did not work")

// finish turns the code that the browser brought into a session.
func (o *OIDC) finish(r *http.Request, kept *http.Cookie) (Session, string, error) {
	if kept == nil {
		return Session{}, "", errLogin
	}
	parts := strings.Split(kept.Value, ".")
	asked := r.URL.Query()
	if len(parts) != 4 || subtle.ConstantTimeCompare([]byte(parts[0]), []byte(asked.Get("state"))) != 1 || asked.Get("code") == "" {
		return Session{}, "", errLogin
	}
	// If the login server names itself, it must be the right one.
	if iss := asked.Get("iss"); iss != "" && iss != o.Issuer {
		return Session{}, "", errLogin
	}
	_, config, err := o.ready(r.Context())
	if err != nil {
		return Session{}, "", err
	}
	token, err := config.Exchange(oidc.ClientContext(r.Context(), o.http), asked.Get("code"), oauth2.VerifierOption(parts[2]))
	if err != nil {
		return Session{}, "", o.why(err)
	}
	s, err := o.session(r.Context(), token, parts[1])
	return s, parts[3], err
}

// why tells a login server that said no from one that didn't answer.
func (o *OIDC) why(err error) error {
	var refused *oauth2.RetrieveError
	if errors.As(err, &refused) && refused.Response != nil && refused.Response.StatusCode >= 400 && refused.Response.StatusCode < 500 && refused.Response.StatusCode != http.StatusTooManyRequests {
		return errLogin
	}
	return ErrLoginServer
}

// session believes only an ID token whose signature, issuer, audience, times and nonce are right.
func (o *OIDC) session(ctx context.Context, token *oauth2.Token, nonce string) (Session, error) {
	provider, _, err := o.ready(ctx)
	if err != nil {
		return Session{}, err
	}
	raw, _ := token.Extra("id_token").(string)
	id, err := provider.Verifier(&oidc.Config{ClientID: o.ClientID, Now: o.now}).Verify(ctx, raw)
	if err != nil || id.Subject == "" || id.Nonce != nonce || token.AccessToken == "" {
		return Session{}, errLogin
	}
	if id.AccessTokenHash != "" && id.VerifyAccessToken(token.AccessToken) != nil {
		return Session{}, errLogin // the two tokens don't belong together
	}
	var claims map[string]any
	if id.Claims(&claims) != nil {
		return Session{}, errLogin
	}
	name, _ := claims["name"].(string)
	rights, _ := token.Extra("scope").(string)
	expires := token.Expiry
	if expires.IsZero() {
		expires = id.Expiry
	}
	return Session{UserName: strings.TrimSpace(name), Email: confirmedEmail(claims), Token: token.AccessToken, Expires: expires, Rights: rights,
		Roles: o.roles(claims[o.RoleClaim]), Person: Person{id.Issuer, id.Subject}, Refresh: token.RefreshToken, IDToken: raw}, nil
}

// confirmedEmail is "" unless the login server says that the address is the person's own.
func confirmedEmail(claims map[string]any) string {
	email, _ := claims["email"].(string)
	if confirmed, _ := claims["email_verified"].(bool); !confirmed {
		return ""
	}
	return strings.TrimSpace(email)
}

func (o *OIDC) roles(claim any) []string {
	named := []string{}
	switch claim := claim.(type) {
	case string:
		named = strings.Fields(claim)
	case []any:
		for _, one := range claim {
			if s, ok := one.(string); ok {
				named = append(named, s)
			}
		}
	}
	found := []string{}
	for _, role := range o.Roles {
		if slices.Contains(named, role) {
			found = append(found, role)
		}
	}
	return found
}

// Renew gets a new token for a session. It returns ErrLoginEnded if the login server says no.
func (o *OIDC) Renew(ctx context.Context, s Session) (Session, error) {
	provider, config, err := o.ready(ctx)
	if err != nil {
		return s, err
	}
	token, err := config.TokenSource(oidc.ClientContext(ctx, o.http), &oauth2.Token{RefreshToken: s.Refresh}).Token()
	if err != nil {
		if errors.Is(o.why(err), errLogin) {
			return s, ErrLoginEnded
		}
		return s, ErrLoginServer
	}
	next := s
	next.Token, next.Expires = token.AccessToken, token.Expiry
	if token.Expiry.IsZero() {
		next.Expires = o.now().Add(5 * time.Minute) // it doesn't say, so ask again soon
	}
	if token.RefreshToken != "" {
		next.Refresh = token.RefreshToken
	}
	if rights, _ := token.Extra("scope").(string); rights != "" {
		next.Rights = rights
	}
	if raw, _ := token.Extra("id_token").(string); raw != "" {
		// A new one may lack the nonce, but must be about the same person.
		var claims struct {
			Nonce string `json:"nonce"`
		}
		id, err := provider.Verifier(&oidc.Config{ClientID: o.ClientID, Now: o.now}).Verify(ctx, raw)
		if err != nil || id.Claims(&claims) != nil || (Person{id.Issuer, id.Subject}) != s.Person {
			return s, ErrLoginEnded
		}
		fresh, err := o.session(ctx, token, claims.Nonce)
		if err != nil {
			return s, ErrLoginEnded
		}
		next.IDToken, next.Roles, next.Email = fresh.IDToken, fresh.Roles, fresh.Email
	}
	return next, nil
}

// Leave ends the session at the login server too. The ID token goes there straight from this
// server, because in the address of a page it would stay in the browser's history.
func (o *OIDC) Leave(ctx context.Context, s Session) error {
	provider, _, err := o.ready(ctx)
	if err != nil {
		return err
	}
	var has struct {
		End    string `json:"end_session_endpoint"`
		Revoke string `json:"revocation_endpoint"`
	}
	if err := provider.Claims(&has); err != nil {
		return ErrLoginServer
	}
	// The first ends the login, the second at least makes sure that no new tokens come.
	ended := o.tell(ctx, has.End, url.Values{"id_token_hint": {s.IDToken}, "client_id": {o.ClientID}})
	revoked := o.tell(ctx, has.Revoke, url.Values{"token": {s.Refresh}, "token_type_hint": {"refresh_token"}, "client_id": {o.ClientID}, "client_secret": {o.Secret}})
	if ended != nil {
		return ended
	}
	return revoked
}

func (o *OIDC) tell(ctx context.Context, address string, form url.Values) error {
	if address == "" {
		return errors.New("the login server has no address for this")
	}
	r, err := http.NewRequestWithContext(ctx, http.MethodPost, address, strings.NewReader(form.Encode()))
	if err != nil {
		return ErrLoginServer
	}
	r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	res, err := o.http.Do(r)
	if err != nil {
		return ErrLoginServer // the error itself could hold the address
	}
	defer res.Body.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(res.Body, 1<<16))
	if res.StatusCode >= 400 {
		return errors.New("the login server refused to end the login")
	}
	return nil
}
