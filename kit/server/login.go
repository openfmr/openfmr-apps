package server

import (
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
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
	logins   map[string]Session
	http     *http.Client
}

// NewPractice needs the public address of the app, the address it listens on, and the one that gives tokens.
// Logins says who one can be, by name, with their Rights and Roles. The one named "" is for everybody who
// presses the button. The others are for trying out what someone with fewer rights sees. An app without
// an engine has no address for tokens, "", and its sessions no token.
func NewPractice(public *url.URL, listen, tokenURL string, logins map[string]Session) (*Practice, error) {
	token, err := url.Parse(tokenURL)
	if tokenURL == "" {
		token = public
	}
	host, _, listenErr := net.SplitHostPort(listen)
	// The listen address counts most: who calls from the network can claim any host name.
	if err != nil || listenErr != nil || !local(host) || !local(public.Hostname()) || !local(token.Hostname()) {
		return nil, errors.New("the practice login lets everybody in, so it only works on this computer")
	}
	return &Practice{tokenURL: tokenURL, logins: logins, http: &http.Client{Timeout: 10 * time.Second}}, nil
}

// PracticeIssuer stands for the login server of the practice logins.
const PracticeIssuer = "urn:openfmr:practice"

func local(host string) bool {
	ip := net.ParseIP(host)
	return host == "localhost" || ip != nil && ip.IsLoopback()
}

func (p *Practice) Kind() string { return "practice" }

func (p *Practice) Register(mux *http.ServeMux, start func(http.ResponseWriter, *http.Request, Session) error) {
	mux.HandleFunc("POST /api/login/practice", func(w http.ResponseWriter, r *http.Request) {
		var who struct{ As string }
		if r.ContentLength != 0 {
			if err := Read(r, &who); err != nil {
				Fail(w, http.StatusBadRequest, "bad_request")
				return
			}
		}
		s, known := p.logins[who.As]
		if !known {
			Fail(w, http.StatusBadRequest, "bad_request")
			return
		}
		s.Person = Person{PracticeIssuer, "everybody"}
		if who.As != "" {
			s.Person.Subject = who.As
		}
		if p.tokenURL == "" {
			s.Expires = time.Now().Add(12 * time.Hour)
			if err := start(w, r, s); err != nil {
				Fail(w, http.StatusInternalServerError, "internal")
				return
			}
			w.WriteHeader(http.StatusNoContent)
			return
		}
		form := url.Values{}
		if s.Rights != "" {
			form.Set("scope", s.Rights)
		}
		asked := time.Now()
		req, err := http.NewRequestWithContext(r.Context(), http.MethodPost, p.tokenURL, strings.NewReader(form.Encode()))
		if err != nil {
			Fail(w, http.StatusInternalServerError, "internal")
			return
		}
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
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
		s.Token, s.Expires = answer.Token, asked.Add(time.Duration(answer.Seconds)*time.Second)
		if err := start(w, r, s); err != nil {
			Fail(w, http.StatusInternalServerError, "internal")
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})
}
