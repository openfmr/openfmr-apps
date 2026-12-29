package dashboard

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/openfmr/openfmr-apps/kit/fhir"
	"github.com/openfmr/openfmr-apps/kit/server"
)

// engine answers each search as a test says, and keeps the questions.
type engine struct {
	mu     sync.Mutex
	asked  []url.Values
	answer func(kind string, form url.Values) (int, any)
}

func (e *engine) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	r.ParseForm()
	e.mu.Lock()
	e.asked = append(e.asked, r.PostForm)
	e.mu.Unlock()
	status, answer := e.answer(strings.TrimSuffix(strings.TrimPrefix(r.URL.Path, "/"), "/_search"), r.PostForm)
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(answer)
}

func start(t *testing.T, answer func(kind string, form url.Values) (int, any)) (*blocks, *engine) {
	e := &engine{answer: answer}
	s := httptest.NewServer(e)
	t.Cleanup(s.Close)
	client, err := fhir.New(s.URL)
	if err != nil {
		t.Fatal(err)
	}
	return &blocks{client}, e
}

func ask(t *testing.T, f func(*http.Request, server.Session) (any, error), body string) (string, error) {
	t.Helper()
	answer, err := f(httptest.NewRequestWithContext(t.Context(), "POST", "/", strings.NewReader(body)), server.Session{Token: "t"})
	text, _ := json.Marshal(answer)
	return string(text), err
}

type object = map[string]any

const today = `{"from":"2026-03-02T00:00:00+05:45","to":"2026-03-03T00:00:00+05:45"}`

func TestVisitsWithTheirPatients(t *testing.T) {
	b, e := start(t, func(string, url.Values) (int, any) {
		return 200, object{"resourceType": "Bundle", "total": 37,
			"link": []any{object{"relation": "next", "url": "http://x/?_cursor=abc"}},
			"entry": []any{
				object{"resource": object{"resourceType": "Encounter", "id": "v1", "status": "in-progress",
					"subject": object{"reference": "Patient/p1"}, "period": object{"start": "2026-03-02T08:00:00Z"}}},
				object{"resource": object{"resourceType": "Encounter", "id": "v2", "status": "unknown", "meta": object{"lastUpdated": "2026-03-02T07:00:00Z"}}},
				object{"resource": object{"resourceType": "Patient", "id": "p1", "name": []any{object{"text": "Asha Example"}}}, "search": object{"mode": "include"}},
			}}
	})
	got, err := ask(t, b.today, today)
	want := `{"lines":[{"id":"v1","patient":{"id":"p1","name":"Asha Example"},"started":"2026-03-02T08:00:00Z","finished":false},` +
		`{"id":"v2","patient":{"id":"","name":""},"started":"2026-03-02T07:00:00Z","finished":false,"unclear":true}],"more":true,"total":37}`
	if err != nil || got != want {
		t.Errorf("got %s %v\nwant %s", got, err, want)
	}
	// The last moment before the day, so that what began earlier and still goes on is left out.
	if dates := strings.Join(e.asked[0]["date"], " "); dates != "sa2026-03-01T23:59:59.999+05:45 lt2026-03-03T00:00:00+05:45" {
		t.Errorf("asked for %s", dates)
	}
	if _, err := ask(t, b.unfinished, `{}`); err != nil || e.asked[1].Get("status") != unended {
		t.Errorf("unfinished visits: %v %v", err, e.asked[1])
	}
}

func TestTheNewestVisitsComeFirst(t *testing.T) {
	b, _ := start(t, func(string, url.Values) (int, any) {
		entries := []any{}
		for _, began := range []string{"2026-03-02T08:00:00Z", "2026-03-02T09:00:00+05:00", "2026-03-02T07:00:00.5Z", "2026-03-01", "2026-03-02T07:00:00Z",
			"2026-01-01T00:00:00Z", "2026-01-02T00:00:00Z", "2026-01-03T00:00:00Z", "2026-01-04T00:00:00Z", "2026-01-05T00:00:00Z", "2025-12-31T00:00:00Z"} {
			entries = append(entries, object{"resource": object{"resourceType": "Encounter", "id": "v", "status": "in-progress", "period": object{"start": began}}})
		}
		return 200, object{"resourceType": "Bundle", "total": 11, "entry": entries}
	})
	answer, err := b.unfinished(httptest.NewRequestWithContext(t.Context(), "POST", "/", strings.NewReader(`{}`)), server.Session{})
	if err != nil {
		t.Fatal(err)
	}
	got := answer.(list[visit])
	var order []string
	for _, l := range got.Lines {
		order = append(order, l.Started)
	}
	if text := strings.Join(order[:5], " "); text != "2026-03-02T08:00:00Z 2026-03-02T07:00:00.5Z 2026-03-02T07:00:00Z 2026-03-02T09:00:00+05:00 2026-03-01" {
		t.Errorf("order: %s", text)
	}
	if len(order) != most || !got.More || order[most-1] != "2026-01-01T00:00:00Z" {
		t.Errorf("cut off: %d %v, last %s", len(order), got.More, order[len(order)-1])
	}
}

func TestEmptyListsAreNotNull(t *testing.T) {
	b, _ := start(t, func(string, url.Values) (int, any) { return 200, object{"resourceType": "Bundle"} })
	for name, f := range map[string]func(*http.Request, server.Session) (any, error){"unfinished": b.unfinished, "recent": b.recent} {
		if got, err := ask(t, f, `{}`); err != nil || got != `{"lines":[],"more":false}` {
			t.Errorf("%s: %s %v", name, got, err)
		}
	}
	if got, err := ask(t, b.numbers, today); err != nil || strings.Contains(got, "count") || !strings.Contains(got, "visitsToday") {
		t.Errorf("an engine that didn't count: %s %v", got, err)
	}
}

func TestNumbersShowOnlyWhatIsAllowed(t *testing.T) {
	refused := map[string]int{"Encounter": 403}
	b, _ := start(t, func(kind string, _ url.Values) (int, any) {
		if status := refused[kind]; status != 0 {
			return status, object{}
		}
		return 200, object{"resourceType": "Bundle", "total": 0}
	})
	if got, err := ask(t, b.numbers, today); err != nil || got != `{"numbers":[{"id":"patientsToday","count":0}]}` {
		t.Errorf("without visits: %s %v", got, err)
	}
	refused["Patient"] = 403
	var problem *fhir.Refused
	if _, err := ask(t, b.numbers, today); !errors.As(err, &problem) || problem.Status != 403 {
		t.Errorf("without any right: %v", err)
	}
	// A number that is missing because of a fault must not look like one that is not allowed.
	refused["Patient"] = 503
	if _, err := ask(t, b.numbers, today); !errors.Is(err, fhir.ErrUnreachable) {
		t.Errorf("with a fault: %v", err)
	}
}

func TestRefusesDaysThatAreNone(t *testing.T) {
	b, e := start(t, func(string, url.Values) (int, any) { return 200, object{"resourceType": "Bundle"} })
	for _, body := range []string{
		``, `{}`, `{"from":"today","to":"tomorrow"}`,
		`{"from":"2026-03-02","to":"2026-03-03"}`, // no time zone
		`{"from":"2026-03-02T00:00:00Z","to":"2026-03-02T00:00:00Z"}`,
		`{"from":"2026-03-02T00:00:00Z","to":"2026-03-09T00:00:00Z"}`,
		`{"from":"2026-03-02T00:00:00Z","to":"2026-03-03T00:00:00Z","patient":"p1"}`,
	} {
		var problem *server.Problem
		if _, err := ask(t, b.today, body); !errors.As(err, &problem) || problem.Code != "bad_request" {
			t.Errorf("%s: %v", body, err)
		}
	}
	if len(e.asked) > 0 {
		t.Error("asked the engine")
	}
	if _, err := ask(t, b.today, `{"from":"2026-10-25T00:00:00+02:00","to":"2026-10-26T00:00:00+01:00"}`); err != nil {
		t.Errorf("a day of 25 hours: %v", err)
	}
}

func TestASlowBlockEnds(t *testing.T) {
	r := httptest.NewRequestWithContext(t.Context(), "POST", "/", nil)
	limited(func(r *http.Request, _ server.Session) (any, error) {
		if ends, set := r.Context().Deadline(); !set || time.Until(ends) > timeLimit {
			t.Error("a block may take for ever")
		}
		return nil, nil
	})(r, server.Session{})
}
