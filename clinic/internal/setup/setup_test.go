package setup

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"

	"github.com/openfmr/openfmr-apps/kit/fhir"
	"github.com/openfmr/openfmr-apps/kit/server"
)

// engine keeps records like the real one: with versions, and refusing to save over a newer one.
type engine struct {
	*testing.T
	records map[string][]fhir.Record
	status  int // answers everything with this, if set
	saves   int
	deleted bool // as if another program had deleted everything
}

func (e *engine) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if e.status != 0 {
		w.WriteHeader(e.status)
		return
	}
	key, history := strings.CutSuffix(strings.TrimPrefix(r.URL.Path, "/"), "/_history")
	versions := e.records[key]
	switch {
	case r.Method == "PUT":
		if v := r.Header.Get("If-Match"); v != "" && v != `W/"`+strconv.Itoa(len(versions))+`"` {
			w.WriteHeader(http.StatusPreconditionFailed)
			return
		}
		var record fhir.Record
		json.NewDecoder(r.Body).Decode(&record)
		record["meta"] = map[string]any{"versionId": strconv.Itoa(len(versions) + 1), "lastUpdated": "2026-01-02T03:04:05Z"}
		e.records[key] = append(versions, record)
		e.saves++
		e.deleted = false
		json.NewEncoder(w).Encode(record)
	case e.deleted:
		w.WriteHeader(http.StatusGone)
	case len(versions) == 0:
		w.WriteHeader(http.StatusNotFound)
	case history:
		entries := []any{}
		for i := len(versions) - 1; i >= 0; i-- {
			entries = append(entries, map[string]any{"resource": versions[i]})
		}
		json.NewEncoder(w).Encode(map[string]any{"resourceType": "Bundle", "entry": entries})
	default:
		json.NewEncoder(w).Encode(versions[len(versions)-1])
	}
}

type tester struct {
	*engine
	store *store
}

func start(t *testing.T) tester {
	e := &engine{T: t, records: map[string][]fhir.Record{}}
	s := httptest.NewServer(e)
	t.Cleanup(s.Close)
	client, err := fhir.New(s.URL)
	if err != nil {
		t.Fatal(err)
	}
	return tester{e, &store{client}}
}

func (t tester) do(f func(*http.Request, server.Session) (any, error), body string) (string, error) {
	r := httptest.NewRequestWithContext(t.Context(), "POST", "/", strings.NewReader(body))
	r.SetPathValue("name", "patient-form")
	answer, err := f(r, server.Session{})
	text, _ := json.Marshal(answer)
	return string(text), err
}

func (t tester) must(f func(*http.Request, server.Session) (any, error), body string) string {
	t.Helper()
	answer, err := t.do(f, body)
	if err != nil {
		t.Fatalf("%s: %v", body, err)
	}
	return answer
}

func (t tester) refuses(want string, f func(*http.Request, server.Session) (any, error), body string) {
	t.Helper()
	if _, err := t.do(f, body); err == nil || !strings.Contains(err.Error(), want) {
		t.Errorf("%s: got %v, want %s", body, err, want)
	}
}

const (
	short  = `{"fields":[{"id":"givenName"},{"id":"phone","required":true}]}`
	longer = `{"fields":[{"id":"familyName"},{"id":"gender"}]}`
	inUse  = "Questionnaire/clinic-patient-form"
	drafts = "Questionnaire/clinic-patient-form-draft"
)

func TestFromDraftToUseAndBack(t *testing.T) {
	s := start(t)
	if got := s.must(s.store.inUse, ""); got != `{"patient-form":{}}` {
		t.Errorf("before any setup: %s", got)
	}
	s.must(s.store.saveDraft, `{"setup":`+short+`,"version":""}`)
	if got := s.must(s.store.inUse, ""); strings.Contains(got, "phone") {
		t.Errorf("a draft is in use: %s", got)
	}
	s.must(s.store.use, `{"draft":"1","current":""}`)
	if got := s.must(s.store.inUse, ""); !strings.Contains(got, `"required":true`) || !strings.Contains(got, `"version":"1"`) {
		t.Errorf("switched on: %s", got)
	}
	saves := s.saves
	s.must(s.store.use, `{"draft":"1","current":""}`) // the first answer got lost
	if s.saves != saves {
		t.Error("switching on again saved a second version")
	}
	s.must(s.store.saveDraft, `{"setup":`+longer+`,"version":"1"}`)
	s.must(s.store.use, `{"draft":"2","current":"1"}`)
	got := s.must(s.store.versions, `{}`)
	if a, b := strings.Index(got, "gender"), strings.Index(got, "phone"); a < 0 || b < a {
		t.Errorf("older versions: %s", got)
	}
	s.must(s.store.saveDraft, `{"setup":null,"version":"2"}`)
	if got := s.must(s.store.one, ""); strings.Count(got, "gender") != 1 {
		t.Errorf("after discarding the draft: %s", got)
	}
	if r := s.records[inUse][1]; r["status"] != "active" || s.records[drafts][0]["status"] != "draft" {
		t.Errorf("status: %v", r["status"])
	}
}

func TestTwoAdministrators(t *testing.T) {
	s := start(t)
	s.must(s.store.saveDraft, `{"setup":`+short+`,"version":""}`)
	s.refuses("changed by someone else", s.store.saveDraft, `{"setup":`+longer+`,"version":""}`)
	s.must(s.store.saveDraft, `{"setup":`+longer+`,"version":"1"}`)
	// The first one still looks at version 1, and must not switch on what they never saw.
	s.refuses("changed by someone else", s.store.use, `{"draft":"1","current":""}`)
	s.must(s.store.use, `{"draft":"2","current":""}`)
	s.must(s.store.saveDraft, `{"setup":`+short+`,"version":"2"}`)
	s.refuses("changed by someone else", s.store.use, `{"draft":"3","current":""}`)
}

func TestNothingBrokenIsUsed(t *testing.T) {
	s := start(t)
	for _, setup := range []string{
		`{}`, `[]`, `"x"`, `{"fields":[]}`, `{"fields":[{"id":"phone"}]}`, `{"fields":[{"id":"givenName","hidden":true}]}`,
		`{"fields":[{"id":"givenName"},{"id":"givenName"}]}`, `{"fields":[{"id":"givenName"},{"id":"shoeSize"}]}`,
		`{"fields":[{"id":"givenName"},{"id":"phone","hidden":true,"required":true}]}`, `{"fields":[{"id":"givenName","new":1}]}`,
	} {
		s.refuses("invalid", s.store.saveDraft, `{"setup":`+setup+`,"version":""}`)
	}
	s.refuses("too_large", s.store.saveDraft, `{"setup":"`+strings.Repeat("x", maxSize)+`","version":""}`)
	// Another program broke it. The clinic goes on working, and is told.
	s.records[inUse] = []fhir.Record{{"resourceType": "Questionnaire", "id": "clinic-patient-form", "extension": []any{map[string]any{"url": part, "valueString": "{oops"}}}}
	if got := s.must(s.store.inUse, ""); got != `{"patient-form":{"problem":"broken"}}` {
		t.Errorf("broken: %s", got)
	}
	s.status = http.StatusForbidden
	if got := s.must(s.store.inUse, ""); got != `{"patient-form":{"problem":"not_allowed"}}` {
		t.Errorf("not allowed: %s", got)
	}
	s.status = http.StatusServiceUnavailable // must not look like "the clinic has no setup"
	s.refuses("can't be reached", s.store.inUse, "")
}

func TestOtherPartsOfTheRecordStay(t *testing.T) {
	s := start(t)
	other := map[string]any{"url": "https://example.org/other", "valueString": "keep"}
	s.records[inUse] = []fhir.Record{{"resourceType": "Questionnaire", "id": "clinic-patient-form", "title": "Ours", "extension": []any{other}, "meta": map[string]any{"versionId": "1"}}}
	s.must(s.store.saveDraft, `{"setup":`+short+`,"version":""}`)
	s.must(s.store.use, `{"draft":"1","current":"1"}`)
	r := s.records[inUse][1]
	if extensions, _ := r["extension"].([]any); r["title"] != "Ours" || len(extensions) != 2 {
		t.Errorf("got %v", r)
	}
}

func TestAfterADeletion(t *testing.T) {
	s := start(t)
	s.must(s.store.saveDraft, `{"setup":`+short+`,"version":""}`)
	s.deleted = true
	if got := s.must(s.store.inUse, ""); got != `{"patient-form":{}}` {
		t.Errorf("got %s", got)
	}
	s.must(s.store.saveDraft, `{"setup":`+longer+`,"version":""}`)
}
