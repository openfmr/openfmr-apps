package market

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strings"
	"testing"

	"github.com/openfmr/openfmr-apps/clinic/internal/enginetest"
	"github.com/openfmr/openfmr-apps/kit/fhir"
	"github.com/openfmr/openfmr-apps/kit/release"
	"github.com/openfmr/openfmr-apps/kit/server"
)

// shop imitates a marketplace.
type shop struct {
	*httptest.Server
	status int
	answer string
	keys   []string
	asked  []string // the last part of each address, and what was sent
}

func open(t *testing.T) (*market, *shop, *enginetest.Engine) {
	s := &shop{status: 200}
	s.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Cookie") != "" || strings.Contains(r.Header.Get("Authorization"), "secret-token") {
			t.Error("the marketplace gets a login")
		}
		s.keys = append(s.keys, r.Header.Get("Authorization"))
		var sent json.RawMessage
		_ = json.NewDecoder(r.Body).Decode(&sent)
		what := strings.TrimPrefix(r.URL.Path, "/api/market/clinic/")
		s.asked = append(s.asked, what+string(sent))
		w.Header().Set("Location", "https://example.org/")
		w.WriteHeader(s.status)
		answer := s.answer
		if what == "installed" {
			answer = "{}"
		}
		_, _ = w.Write([]byte(answer))
	}))
	t.Cleanup(s.Close)
	engine := enginetest.Start(t)
	public, _ := url.Parse("https://clinic.example.org")
	return newMarket(engine.Client, public, s.URL), s, engine
}

func ask(t *testing.T, f func(*http.Request, server.Session) (any, error), kind, body string, rights string) (string, string) {
	t.Helper()
	r := httptest.NewRequest("POST", "/", strings.NewReader(body))
	r.SetPathValue("kind", kind)
	answer, err := f(r, server.Session{Rights: rights, Token: "secret-token"})
	var problem *server.Problem
	if errors.As(err, &problem) {
		return "", problem.Code
	}
	if err != nil {
		t.Fatal(err)
	}
	text, _ := json.Marshal(answer)
	return string(text), ""
}

const all, item = "system/*.cruds", `{"id":"abc","number":0}`

func inUse(e *enginetest.Engine) string {
	record := e.Records["Basic/clinic-theme"]
	if record == nil {
		return ""
	}
	return record["extension"].([]any)[0].(map[string]any)["valueString"].(string)
}

func TestInstallingSwitchesOnAndKeepsWhatBelongsToTheClinic(t *testing.T) {
	m, s, engine := open(t)
	s.answer = `{"kind":"theme","number":3,"label":"1.2","setup":{"mode":"dark"}}`
	if got, code := ask(t, m.install, "theme", item, all); got != `{"label":"1.2"}` {
		t.Fatal(got, code)
	}
	if got := inUse(engine); got != `{"mode":"dark"}` {
		t.Error(got)
	}
	if want := `installed{"item":"abc","number":3}`; s.asked[len(s.asked)-1] != want || !strings.Contains(s.asked[0], `"openfmr":"`+release.Version+`"`) {
		t.Error(s.asked)
	}
	// The clinic's name stays, and a draft of a colleague is not touched.
	engine.Put(fhir.Record{"resourceType": "Basic", "id": "clinic-theme", "extension": []any{map[string]any{"url": "https://openfmr.com/fhir/clinic-setup", "valueString": `{"name":"City Clinic","mode":"light"}`}}})
	engine.Put(fhir.Record{"resourceType": "Basic", "id": "clinic-theme-draft", "extension": []any{map[string]any{"url": "https://openfmr.com/fhir/clinic-setup", "valueString": `{"textSize":110}`}}})
	draft := fhir.Version(engine.Records["Basic/clinic-theme-draft"])
	if _, code := ask(t, m.install, "theme", item, all); code != "" {
		t.Fatal(code)
	}
	if got := inUse(engine); got != `{"name":"City Clinic","mode":"dark"}` || fhir.Version(engine.Records["Basic/clinic-theme-draft"]) != draft {
		t.Error(got)
	}
	// What was switched on by hand is also there as a draft. That one goes, or it would undo the installation.
	engine.Put(fhir.Record{"resourceType": "Basic", "id": "clinic-theme-draft", "extension": []any{map[string]any{"url": "https://openfmr.com/fhir/clinic-setup", "valueString": `{"mode":"dark","name":"City Clinic"}`}}})
	s.answer = `{"kind":"theme","number":4,"label":"1.3","setup":{"mode":"light"}}`
	if _, code := ask(t, m.install, "theme", item, all); code != "" {
		t.Fatal(code)
	}
	if left := engine.Records["Basic/clinic-theme-draft"]["extension"]; left != nil || inUse(engine) != `{"name":"City Clinic","mode":"light"}` {
		t.Error(left, inUse(engine))
	}
	// One key, made once, that nobody could guess.
	if first := s.keys[0]; len(first) != len("Clinic ")+26 || slices.ContainsFunc(s.keys, func(k string) bool { return k != first }) {
		t.Error(s.keys)
	}
}

func TestNothingWrongIsInstalled(t *testing.T) {
	m, s, engine := open(t)
	for text, want := range map[string]string{
		`{"kind":"workflow","setup":{"mode":"dark"}}`:           "market_unusable", // something else than asked for
		`{"kind":"theme","setup":{"styles":"x"}}`:               "market_unusable",
		`{"kind":"theme","setup":{"light":{"text":"#ffffff"}}}`: "market_unusable", // nobody could read it
		`{"kind":"theme","setup":{"name":"Another clinic"}}`:    "market_unusable",
		`{"kind":"theme"}`: "market_unusable",
		`<html>`:           "market_unreachable",
		`{"kind":"theme","setup":"` + strings.Repeat("x", mostAnswer) + `"}`: "market_unreachable",
	} {
		s.answer = text
		if got, code := ask(t, m.install, "theme", item, all); code != want {
			t.Errorf("%.50s: %s %s", text, got, code)
		}
	}
	for code, want := range map[int]string{402: "not_bought", 409: "not_compatible", 404: "not_found", 401: "market_unreachable", 302: "market_unreachable", 500: "market_unreachable"} {
		s.status, s.answer = code, `{"code":"`+want+`"}`
		if _, got := ask(t, m.install, "theme", item, all); got != want {
			t.Errorf("%d: %s, not %s", code, got, want)
		}
	}
	if got := inUse(engine); got != "" {
		t.Error("something was installed: ", got)
	}
}

func TestBuying(t *testing.T) {
	m, s, _ := open(t)
	s.answer = `{"address":"` + s.URL + `/checkout/x"}`
	if got, code := ask(t, m.buy, "theme", `{"id":"abc","price":500}`, all); !strings.Contains(got, "/checkout/x") {
		t.Error(got, code)
	}
	if !strings.Contains(s.asked[0], `"back":"https://clinic.example.org/setup/theme"`) {
		t.Error(s.asked)
	}
	s.answer = `{"address":"https://pay.example.org/"}`
	if _, code := ask(t, m.buy, "theme", `{"id":"abc","price":500}`, all); code != "market_unreachable" {
		t.Error("somebody is sent elsewhere to pay")
	}
}

func TestOnlyWhoMayChangeThisPart(t *testing.T) {
	m, s, _ := open(t)
	for _, f := range []func(*http.Request, server.Session) (any, error){m.list, m.buy, m.install, m.check} {
		if _, code := ask(t, f, "theme", `{}`, "system/Patient.cruds"); code != "not_allowed" {
			t.Error(code)
		}
		if _, code := ask(t, f, "appointments", `{}`, all); code != "not_found" {
			t.Error(code)
		}
	}
	if len(s.asked) > 0 {
		t.Error(s.asked)
	}
}

func TestWithoutAMarketplace(t *testing.T) {
	m := newMarket(nil, &url.URL{}, "")
	if got, _ := ask(t, m.list, "theme", "", all); got != `{"address":"","openfmr":"`+release.Version+`","currency":"","selling":false,"items":[]}` {
		t.Error(got)
	}
	for _, f := range []func(*http.Request, server.Session) (any, error){m.buy, m.install} {
		if _, code := ask(t, f, "theme", `{"id":"abc"}`, all); code != "not_found" {
			t.Error(code)
		}
	}
	if got, code := ask(t, m.check, "theme", `{"setup":{"mode":"dark"}}`, all); got != `{"setup":{"mode":"dark"}}` {
		t.Error(got, code)
	}
	for _, address := range []string{"http://market.example.org", "market", "https://a:b@market.example.org", "ftp://127.0.0.1"} {
		if Register(nil, nil, nil, address) == nil {
			t.Errorf("%s is accepted", address)
		}
	}
}
