// Package market gets ready-made setups from a marketplace. It sends nothing about the clinic there,
// and installs nothing that this app would refuse to save. An administrator starts it, and can open
// every earlier version again.
package market

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/openfmr/openfmr-apps/clinic/internal/setup"
	"github.com/openfmr/openfmr-apps/kit/fhir"
	"github.com/openfmr/openfmr-apps/kit/release"
	"github.com/openfmr/openfmr-apps/kit/server"
	"github.com/openfmr/openfmr-apps/kit/setups"
)

// The list of a marketplace has 1000 items at most, each with short texts.
const mostAnswer = 2 << 20

type market struct {
	address string   // "" if this clinic uses none
	public  *url.URL // of this app
	engine  *fhir.Client
	http    *http.Client
	first   sync.Mutex // one key, also if two people come at once
}

var (
	notFound    = &server.Problem{Status: http.StatusNotFound, Code: "not_found"}
	notAllowed  = &server.Problem{Status: http.StatusForbidden, Code: "not_allowed"}
	unreachable = &server.Problem{Status: http.StatusBadGateway, Code: "market_unreachable"}
	unusable    = &server.Problem{Status: http.StatusUnprocessableEntity, Code: "market_unusable"}
)

// Register adds the addresses. Without the address of a marketplace, only files can be opened.
func Register(app *server.App, engine *fhir.Client, public *url.URL, address string) error {
	if address != "" {
		u, err := url.Parse(address)
		if err != nil || u.Host == "" || u.User != nil || u.RawQuery != "" || u.Scheme != "https" && !(u.Scheme == "http" && loopback(u.Hostname())) {
			return errors.New("the address of the marketplace must use https, except on this computer")
		}
	}
	m := newMarket(engine, public, address)
	app.Handle("GET /api/market/{kind}", m.list)
	app.Handle("POST /api/market/{kind}/buy", m.buy)
	app.Handle("POST /api/market/{kind}/install", m.install)
	app.Handle("POST /api/market/{kind}/check", m.check)
	return nil
}

func newMarket(engine *fhir.Client, public *url.URL, address string) *market {
	return &market{address: strings.TrimRight(address, "/"), public: public, engine: engine, http: &http.Client{
		Timeout:       15 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}}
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

type listed struct {
	Address  string            `json:"address"` // of the marketplace, or "" if this clinic uses none
	Openfmr  string            `json:"openfmr"` // the version of this app
	Currency string            `json:"currency"`
	Selling  bool              `json:"selling"`
	Items    []json.RawMessage `json:"items"` // as the marketplace says them
}

func (m *market) list(r *http.Request, who server.Session) (any, error) {
	kind, err := allowed(r, who)
	if err != nil || m.address == "" {
		return listed{Openfmr: release.Version, Items: []json.RawMessage{}}, err
	}
	all := listed{}
	if err := m.ask(r.Context(), who, "items", map[string]any{"kind": kind, "openfmr": release.Version}, &all); err != nil {
		return nil, err
	}
	all.Address, all.Openfmr = m.address, release.Version
	if all.Items == nil {
		all.Items = []json.RawMessage{}
	}
	return all, nil
}

// buy answers with the page where somebody pays. After that they come back here, and the screen
// installs what they bought.
func (m *market) buy(r *http.Request, who server.Session) (any, error) {
	kind, err := allowed(r, who)
	if err != nil {
		return nil, err
	}
	var sent struct {
		ID    string
		Price int
	}
	if err := server.Read(r, &sent); err != nil {
		return nil, err
	}
	var got struct {
		Address string `json:"address"`
	}
	if err := m.ask(r.Context(), who, "order", map[string]any{"item": sent.ID, "price": sent.Price, "openfmr": release.Version, "back": m.public.JoinPath("setup", kind).String()}, &got); err != nil {
		return nil, err
	}
	if !strings.HasPrefix(got.Address, m.address+"/") {
		return nil, unreachable // nobody is sent anywhere else to pay
	}
	return got, nil
}

// install gets a build from the marketplace, and switches it on.
func (m *market) install(r *http.Request, who server.Session) (any, error) {
	kind, err := allowed(r, who)
	if err != nil {
		return nil, err
	}
	var sent struct {
		ID     string
		Number int // 0 is the newest
	}
	if err := server.Read(r, &sent); err != nil {
		return nil, err
	}
	var got struct {
		Kind, Label string
		Number      int
		Setup       json.RawMessage
	}
	if err := m.ask(r.Context(), who, "install", map[string]any{"item": sent.ID, "number": sent.Number, "openfmr": release.Version}, &got); err != nil {
		return nil, err
	}
	if got.Kind != kind {
		return nil, unusable
	}
	content, err := usable(kind, got.Setup)
	if err != nil {
		return nil, err
	}
	if err := setup.Install(r.Context(), m.engine, who, kind, content); err != nil {
		return nil, err
	}
	// If this gets lost, the marketplace offers it once more, and installing it again changes nothing.
	_ = m.ask(r.Context(), who, "installed", map[string]any{"item": sent.ID, "number": got.Number}, &struct{}{})
	return map[string]string{"label": got.Label}, nil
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
	content, err := usable(kind, sent.Setup)
	if err != nil {
		return nil, err
	}
	return map[string]any{"setup": content}, nil
}

// usable checks it like something that a clinic saves, whoever reviewed it before: the marketplace
// can be newer than this app, or not be what it says.
func usable(kind string, content json.RawMessage) (json.RawMessage, error) {
	shared, wrong := setups.Share(kind, content)
	if len(wrong) > 0 {
		return nil, unusable
	}
	checked, err := setup.Check(kind, shared)
	if err != nil {
		return nil, unusable
	}
	return checked, nil
}

// ask asks the marketplace something as this clinic.
func (m *market) ask(ctx context.Context, who server.Session, what string, body, answer any) error {
	if m.address == "" {
		return notFound
	}
	key, err := m.key(ctx, who)
	if err != nil {
		return err
	}
	text, err := json.Marshal(body)
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, m.address+"/api/market/clinic/"+what, bytes.NewReader(text))
	if err != nil {
		return unreachable
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Clinic "+key)
	res, err := m.http.Do(req)
	if err != nil {
		return unreachable
	}
	defer res.Body.Close()
	text, err = io.ReadAll(io.LimitReader(res.Body, mostAnswer+1))
	if err != nil || len(text) > mostAnswer {
		return unreachable
	}
	if res.StatusCode == http.StatusOK {
		if json.Unmarshal(text, answer) != nil {
			return unreachable
		}
		return nil
	}
	var problem server.Problem
	_ = json.Unmarshal(text, &problem)
	if slices.Contains(known, problem.Code) {
		return &server.Problem{Status: res.StatusCode, Code: problem.Code}
	}
	return unreachable
}

// What the marketplace may say to the person. Everything else is a fault between the two programs.
var known = []string{"not_found", "not_bought", "not_compatible", "bought_already", "payments_off", "changed_by_someone_else"}

const (
	keyRecord = "clinic-marketplace"
	keyPart   = "https://openfmr.com/fhir/marketplace-key"
)

// key is how the marketplace knows this clinic again. The app makes it up the first time, and keeps it
// in the engine with the rest of the setup, so it is in the same backup. It opens only what this clinic
// bought, and never goes to a browser.
func (m *market) key(ctx context.Context, who server.Session) (string, error) {
	record, err := m.engine.Read(ctx, who.Token, "Basic", keyRecord)
	var refused *fhir.Refused
	if errors.As(err, &refused) && (refused.Status == http.StatusNotFound || refused.Status == http.StatusGone) {
		m.first.Lock()
		defer m.first.Unlock()
		record, err = m.engine.Read(ctx, who.Token, "Basic", keyRecord)
		if err != nil {
			record, err = m.engine.CreateFixed(ctx, who.Token, keyRecord, fhir.Record{
				"resourceType": "Basic", "code": map[string]any{"text": "marketplace"},
				"extension": []any{map[string]any{"url": keyPart, "valueString": strings.ToLower(rand.Text())}},
			})
		}
	}
	if err != nil {
		return "", err
	}
	extensions, _ := record["extension"].([]any)
	for _, e := range extensions {
		if one, _ := e.(map[string]any); one["url"] == keyPart {
			key, _ := one["valueString"].(string)
			return key, nil
		}
	}
	return "", errors.New("the clinic's key for the marketplace is damaged")
}
