package market

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/openfmr/openfmr-apps/kit/server"
)

func ask(t *testing.T, f func(*http.Request, server.Session) (any, error), kind, body string, rights string) (string, string) {
	t.Helper()
	r := httptest.NewRequest("POST", "/", strings.NewReader(body))
	r.SetPathValue("kind", kind)
	answer, err := f(r, server.Session{Rights: rights})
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

func TestWhatComesFromAMarketplace(t *testing.T) {
	var answer string
	status := 200
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Cookie") != "" || r.Header.Get("Authorization") != "" {
			t.Error("the marketplace gets a login")
		}
		w.Header().Set("Location", "https://example.org/")
		w.WriteHeader(status)
		_, _ = w.Write([]byte(answer))
	}))
	defer s.Close()
	m := &market{s.URL, &http.Client{Timeout: time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}}
	const all, item = "system/*.cruds", `{"id":"abc","code":""}`

	answer = `{"currency":"XXX","items":[{"id":"a","kind":"theme","name":"A"},{"id":"b","kind":"workflow","name":"B"}]}`
	if got, _ := ask(t, m.list, "theme", "", all); !strings.Contains(got, `"id":"a"`) || strings.Contains(got, `"id":"b"`) {
		t.Error(got)
	}
	answer = `{"kind":"theme","setup":{"mode":"dark"}}`
	if got, code := ask(t, m.take, "theme", item, all); got != `{"setup":{"mode":"dark"}}` {
		t.Error(got, code)
	}
	for text, want := range map[string]string{
		`{"kind":"workflow","setup":{"mode":"dark"}}`:           "market_unusable", // something else than asked for
		`{"kind":"theme","setup":{"styles":"x"}}`:               "market_unusable",
		`{"kind":"theme","setup":{"light":{"text":"#ffffff"}}}`: "market_unusable", // nobody could read it
		`{"kind":"theme","setup":{"name":"Another clinic"}}`:    "market_unusable",
		`{"kind":"theme"}`: "market_unusable",
		`<html>`:           "market_unreachable",
		`{"kind":"theme","setup":"` + strings.Repeat("x", mostAnswer) + `"}`: "market_unreachable",
	} {
		answer = text
		if got, code := ask(t, m.take, "theme", item, all); code != want {
			t.Errorf("%.50s: %s %s", text, got, code)
		}
	}
	for code, want := range map[int]string{402: "code_needed", 404: "not_found", 401: "market_unreachable", 302: "market_unreachable", 500: "market_unreachable"} {
		status = code
		if _, got := ask(t, m.take, "theme", item, all); got != want {
			t.Errorf("%d: %s, not %s", code, got, want)
		}
	}
	// Only for whoever may change this part, and only parts that can be shared.
	for _, f := range []func(*http.Request, server.Session) (any, error){m.list, m.take, m.check} {
		if _, code := ask(t, f, "theme", `{}`, "system/Patient.cruds"); code != "not_allowed" {
			t.Error(code)
		}
		if _, code := ask(t, f, "appointments", `{}`, all); code != "not_found" {
			t.Error(code)
		}
	}
}

func TestWithoutAMarketplace(t *testing.T) {
	m := &market{}
	if got, _ := ask(t, m.list, "theme", "", "system/*.cruds"); got != `{"address":"","currency":"","items":[]}` {
		t.Error(got)
	}
	if _, code := ask(t, m.take, "theme", `{"id":"abc"}`, "system/*.cruds"); code != "not_found" {
		t.Error(code)
	}
	if got, code := ask(t, m.check, "theme", `{"setup":{"mode":"dark"}}`, "system/*.cruds"); got == "" {
		t.Error(code)
	}
	for _, address := range []string{"http://market.example.org", "market", "https://a:b@market.example.org", "ftp://127.0.0.1"} {
		if Register(nil, address) == nil {
			t.Errorf("%s is accepted", address)
		}
	}
}
