package server

import (
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"net/url"
	"time"
)

// Login is the replaceable part that finds out who someone is.
type Login interface {
	// Kind tells the screens what to show, such as "practice".
	Kind() string
	// Register adds the addresses that the login needs. It calls start when someone has
	// proved who they are.
	Register(mux *http.ServeMux, start func(http.ResponseWriter, *http.Request, Session) error)
}

// Practice logs in everybody, with a token from the engine's own development login.
// It only works when the app and the engine's login are on this computer.
type Practice struct {
	tokenURL string
	http     *http.Client
}

// NewPractice needs the public address of the app and the address that gives tokens.
func NewPractice(public *url.URL, tokenURL string) (*Practice, error) {
	token, err := url.Parse(tokenURL)
	if err != nil || !local(public.Hostname()) || !local(token.Hostname()) {
		return nil, errors.New("the practice login lets everybody in, so it only works on this computer")
	}
	return &Practice{tokenURL: tokenURL, http: &http.Client{Timeout: 10 * time.Second}}, nil
}

func local(host string) bool {
	ip := net.ParseIP(host)
	return host == "localhost" || ip != nil && ip.IsLoopback()
}

func (p *Practice) Kind() string { return "practice" }

func (p *Practice) Register(mux *http.ServeMux, start func(http.ResponseWriter, *http.Request, Session) error) {
	mux.HandleFunc("POST /api/login/practice", func(w http.ResponseWriter, r *http.Request) {
		asked := time.Now()
		req, err := http.NewRequestWithContext(r.Context(), http.MethodPost, p.tokenURL, nil)
		if err != nil {
			Fail(w, http.StatusInternalServerError, "internal")
			return
		}
		res, err := p.http.Do(req)
		if err != nil {
			Fail(w, http.StatusBadGateway, "engine_unreachable")
			return
		}
		defer res.Body.Close()
		var answer struct {
			Token   string `json:"access_token"`
			Seconds int    `json:"expires_in"`
		}
		if res.StatusCode != http.StatusOK || json.NewDecoder(io.LimitReader(res.Body, 1<<16)).Decode(&answer) != nil || answer.Token == "" {
			Fail(w, http.StatusBadGateway, "engine_unreachable")
			return
		}
		s := Session{Token: answer.Token, Expires: asked.Add(time.Duration(answer.Seconds) * time.Second)}
		if err := start(w, r, s); err != nil {
			Fail(w, http.StatusInternalServerError, "internal")
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})
}
