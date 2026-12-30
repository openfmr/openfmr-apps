// Package market gets ready-made setups from a marketplace. It sends nothing about the clinic there,
// and gives the screens nothing that this app would refuse to save. Nothing is saved here: the
// screens show it as a draft, and an administrator decides.
package market

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"

	"github.com/openfmr/openfmr-apps/clinic/internal/setup"
	"github.com/openfmr/openfmr-apps/kit/server"
	"github.com/openfmr/openfmr-apps/kit/setups"
)

// The list of a marketplace has 1000 items at most, each with short texts.
const mostAnswer = 2 << 20

type market struct {
	address string // "" if this clinic uses none
	http    *http.Client
}

var (
	notFound    = &server.Problem{Status: http.StatusNotFound, Code: "not_found"}
	notAllowed  = &server.Problem{Status: http.StatusForbidden, Code: "not_allowed"}
	codeNeeded  = &server.Problem{Status: http.StatusPaymentRequired, Code: "code_needed"}
	unreachable = &server.Problem{Status: http.StatusBadGateway, Code: "market_unreachable"}
	unusable    = &server.Problem{Status: http.StatusUnprocessableEntity, Code: "market_unusable"}
)

// Register adds the addresses. Without the address of a marketplace, only files can be opened.
func Register(app *server.App, address string) error {
	if address != "" {
		u, err := url.Parse(address)
		if err != nil || u.Host == "" || u.User != nil || u.RawQuery != "" || u.Scheme != "https" && !(u.Scheme == "http" && loopback(u.Hostname())) {
			return errors.New("the address of the marketplace must use https, except on this computer")
		}
	}
	m := &market{strings.TrimRight(address, "/"), &http.Client{
		Timeout:       10 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}}
	app.Handle("GET /api/market/{kind}", m.list)
	app.Handle("POST /api/market/{kind}/take", m.take)
	app.Handle("POST /api/market/{kind}/check", m.check)
	return nil
}

func loopback(host string) bool {
	ip := net.ParseIP(host)
	return host == "localhost" || ip != nil && ip.IsLoopback()
}

// allowed says whether this person may change this part of the clinic, and whether it can be shared.
func allowed(r *http.Request, who server.Session) (string, error) {
	kind := r.PathValue("kind")
	if !slices.Contains(setups.Shared, kind) {
		return "", notFound
	}
	if !setup.MayChange(who, kind) {
		return "", notAllowed
	}
	return kind, nil
}

type item struct {
	ID      string `json:"id"`
	Kind    string `json:"kind"`
	Name    string `json:"name"`
	Summary string `json:"summary"`
	By      string `json:"by"`
	Price   int    `json:"price"`
}

type listed struct {
	Address  string `json:"address"` // of the marketplace, or "" if this clinic uses none
	Currency string `json:"currency"`
	Items    []item `json:"items"`
}

func (m *market) list(r *http.Request, who server.Session) (any, error) {
	kind, err := allowed(r, who)
	if err != nil || m.address == "" {
		return listed{Items: []item{}}, err
	}
	var all listed
	if err := m.ask(r.Context(), http.MethodGet, "/api/market/items", nil, &all); err != nil {
		return nil, err
	}
	found := slices.DeleteFunc(all.Items, func(i item) bool { return i.Kind != kind })
	if found == nil {
		found = []item{}
	}
	return listed{m.address, all.Currency, found}, nil
}

func (m *market) take(r *http.Request, who server.Session) (any, error) {
	kind, err := allowed(r, who)
	if err != nil {
		return nil, err
	}
	var sent struct{ ID, Code string }
	if err := server.Read(r, &sent); err != nil {
		return nil, err
	}
	if m.address == "" || sent.ID == "" {
		return nil, notFound
	}
	var got struct {
		Kind  string
		Setup json.RawMessage
	}
	if err := m.ask(r.Context(), http.MethodPost, "/api/market/items/"+url.PathEscape(sent.ID)+"/take", map[string]string{"code": sent.Code}, &got); err != nil {
		return nil, err
	}
	if got.Kind != kind {
		return nil, unusable
	}
	return usable(kind, got.Setup)
}

// check looks at what came in a file.
func (m *market) check(r *http.Request, who server.Session) (any, error) {
	kind, err := allowed(r, who)
	if err != nil {
		return nil, err
	}
	var sent struct{ Setup json.RawMessage }
	if err := server.Read(r, &sent); err != nil {
		return nil, unusable
	}
	return usable(kind, sent.Setup)
}

// usable checks it like something that a clinic saves, whoever reviewed it before: the marketplace
// can be newer than this app, or not be what it says.
func usable(kind string, content json.RawMessage) (any, error) {
	shared, wrong := setups.Share(kind, content)
	if len(wrong) > 0 {
		return nil, unusable
	}
	checked, err := setup.Check(kind, shared)
	if err != nil {
		return nil, unusable
	}
	return map[string]any{"setup": checked}, nil
}

func (m *market) ask(ctx context.Context, method, path string, body, answer any) error {
	var content io.Reader
	if body != nil {
		text, err := json.Marshal(body)
		if err != nil {
			return err
		}
		content = bytes.NewReader(text)
	}
	req, err := http.NewRequestWithContext(ctx, method, m.address+path, content)
	if err != nil {
		return unreachable
	}
	req.Header.Set("Accept", "application/json")
	if content != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	res, err := m.http.Do(req)
	if err != nil {
		return unreachable
	}
	defer res.Body.Close()
	switch res.StatusCode {
	case http.StatusOK:
	case http.StatusPaymentRequired:
		return codeNeeded
	case http.StatusNotFound:
		return notFound
	default:
		return unreachable
	}
	text, err := io.ReadAll(io.LimitReader(res.Body, mostAnswer+1))
	if err != nil || len(text) > mostAnswer || json.Unmarshal(text, answer) != nil {
		return unreachable
	}
	return nil
}
