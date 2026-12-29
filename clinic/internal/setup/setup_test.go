package setup

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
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
	before  func() // runs once, right before the next save arrives
	after   func() // runs once, after the next read found its answer and before it is sent
}

// put is another program saving, or with nil deleting, without asking for a version.
func (e *engine) put(key string, record fhir.Record) fhir.Record {
	if record != nil {
		record["meta"] = map[string]any{"versionId": strconv.Itoa(len(e.records[key]) + 1), "lastUpdated": "2026-01-02T03:04:05Z"}
	}
	e.records[key] = append(e.records[key], record)
	return record
}

func (e *engine) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if e.status != 0 {
		w.WriteHeader(e.status)
		return
	}
	key, history := strings.CutSuffix(strings.TrimPrefix(r.URL.Path, "/"), "/_history")
	if first := e.before; r.Method == "PUT" && first != nil {
		e.before = nil
		first()
	}
	versions := e.records[key]
	switch {
	case r.Method == "PUT":
		if v := r.Header.Get("If-Match"); v != "" && v != `W/"`+strconv.Itoa(len(versions))+`"` {
			w.WriteHeader(http.StatusPreconditionFailed)
			return
		}
		var record fhir.Record
		json.NewDecoder(r.Body).Decode(&record)
		e.saves++
		json.NewEncoder(w).Encode(e.put(key, record))
	case len(versions) == 0:
		w.WriteHeader(http.StatusNotFound)
	case history:
		entries := []any{}
		for i := len(versions) - 1; i >= 0; i-- {
			entry := map[string]any{"response": map[string]any{"etag": `W/"` + strconv.Itoa(i+1) + `"`}}
			if versions[i] != nil {
				entry["resource"] = versions[i]
			}
			if before := r.URL.Query().Get("_before"); before == "" || i+1 < number(before) {
				entries = append(entries, entry)
			}
		}
		json.NewEncoder(w).Encode(map[string]any{"resourceType": "Bundle", "entry": entries})
	case versions[len(versions)-1] == nil:
		w.WriteHeader(http.StatusGone)
	default:
		if held := e.after; held != nil {
			e.after = nil
			held()
		}
		json.NewEncoder(w).Encode(versions[len(versions)-1])
	}
}

type tester struct {
	*engine
	store *store
}

func start(t *testing.T) tester {
	e := &engine{T: t, records: map[string][]fhir.Record{}}
	all := kinds // each kind is tested alone
	kinds = map[string]kind{"patient-form": all["patient-form"]}
	t.Cleanup(func() { kinds = all })
	s := httptest.NewServer(e)
	t.Cleanup(s.Close)
	client, err := fhir.New(s.URL)
	if err != nil {
		t.Fatal(err)
	}
	return tester{e, &store{engine: client}}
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
	if got := s.must(s.store.inUse, ""); got != `{"patient-form":{"problem":"unreachable"}}` {
		t.Errorf("unreachable: %s", got)
	}
	s.status = http.StatusUnauthorized
	if _, err := s.do(s.store.inUse, ""); err == nil {
		t.Error("the end of the login went unnoticed")
	}
}

// Go reads "Fields" as "fields", but the screens don't, so they must never get to see it.
func TestOnlyWhatWasUnderstoodIsKept(t *testing.T) {
	s := start(t)
	s.must(s.store.saveDraft, `{"setup":{"Fields":[{"ID":"phone"}],"fields":[{"ID":"givenName","hidden":false}]},"version":""}`)
	s.must(s.store.use, `{"draft":"1","current":""}`)
	if got := string(content(s.records[inUse][0])); got != `{"fields":[{"id":"givenName"}]}` {
		t.Errorf("kept: %s", got)
	}
	// Another program can write it as well.
	s.put(inUse, fhir.Record{"resourceType": "Questionnaire", "id": "clinic-patient-form", "extension": []any{map[string]any{"url": part, "valueString": `{"FIELDS":[{"Id":"familyName"}]}`}}})
	if got := s.must(s.store.inUse, ""); !strings.Contains(got, `{"fields":[{"id":"familyName"}]}`) {
		t.Errorf("sent: %s", got)
	}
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
	s.must(s.store.use, `{"draft":"1","current":""}`)
	s.put(inUse, nil)
	s.put(drafts, nil)
	const broken = `{"patient-form":{"problem":"broken"}}`
	if got := s.must(s.store.inUse, ""); got != broken {
		t.Errorf("deleted: %s", got)
	}
	s.must(s.store.saveDraft, `{"setup":`+longer+`,"version":""}`)
	s.must(s.store.use, `{"draft":"3","current":""}`)
	if got := s.must(s.store.inUse, ""); strings.Contains(got, "problem") || !strings.Contains(got, "gender") {
		t.Errorf("repaired: %s", got)
	}
	s.put(inUse, fhir.Record{"resourceType": "Questionnaire", "id": "clinic-patient-form"})
	if got := s.must(s.store.inUse, ""); !strings.Contains(got, `"problem":"broken"`) {
		t.Errorf("emptied: %s", got)
	}
}

// Two people save the very first one, or the first after a deletion, in the same moment.
func TestTheFirstOneWins(t *testing.T) {
	for _, gone := range []bool{false, true} {
		s := start(t)
		if gone {
			s.put(drafts, fhir.Record{"resourceType": "Questionnaire", "id": "clinic-patient-form-draft"})
			s.put(drafts, nil)
		}
		s.before = func() {
			s.put(drafts, fhir.Record{"resourceType": "Questionnaire", "id": "clinic-patient-form-draft", "extension": []any{map[string]any{"url": part, "valueString": short}}})
		}
		s.refuses("changed by someone else", s.store.saveDraft, `{"setup":`+longer+`,"version":""}`)
		if got := s.must(s.store.one, ""); !strings.Contains(got, "phone") || strings.Contains(got, "gender") {
			t.Errorf("deleted before: %v, got %s", gone, got)
		}
	}
}

func number(s string) int { n, _ := strconv.Atoi(s); return n }

func TestForOtherPartsOfTheServer(t *testing.T) {
	s := start(t)
	var told []string
	OnUse("patient-form", func(u Used) { told = append(told, u.Version+string(u.Setup)+u.Problem) })
	t.Cleanup(func() { delete(watchers, "patient-form") })
	read := func() string {
		u, err := InUse(t.Context(), s.store.engine, "", "patient-form")
		if err != nil {
			t.Fatal(err)
		}
		return u.Version + string(u.Setup) + u.Problem
	}
	if got := read(); got != "" {
		t.Errorf("before any setup: %s", got)
	}
	s.must(s.store.saveDraft, `{"setup":`+short+`,"version":""}`)
	s.must(s.store.use, `{"draft":"1","current":""}`)
	s.must(s.store.saveDraft, `{"setup":`+longer+`,"version":"1"}`)
	s.must(s.store.use, `{"draft":"2","current":"1"}`)
	if got := read(); got != "2"+longer {
		t.Errorf("in use: %s", got)
	}
	if u, err := At(t.Context(), s.store.engine, "", "patient-form", "1"); err != nil || string(u.Setup) != short {
		t.Errorf("version 1: %s, %v", u.Setup, err)
	}
	for _, version := range []string{"7", "x", ""} {
		if _, err := At(t.Context(), s.store.engine, "", "patient-form", version); err == nil {
			t.Errorf("version %q was found", version)
		}
	}
	if want := []string{"", "1" + short, "2" + longer, "2" + longer}; !slices.Equal(told, want) {
		t.Errorf("told %q, want %q", told, want)
	}
	s.status = http.StatusForbidden
	if got := read(); got != "not_allowed" {
		t.Errorf("not allowed: %s", got)
	}
	s.status = http.StatusServiceUnavailable
	if _, err := InUse(t.Context(), s.store.engine, "", "patient-form"); err == nil {
		t.Error("unreachable looks like the usual setup")
	}
	if len(told) != 4 {
		t.Errorf("told what nobody knows: %q", told[4:])
	}
}

// A slow read that began before a new setup was switched on must not bring back the old one.
func TestAnOldReadTellsNobody(t *testing.T) {
	s := start(t)
	s.must(s.store.saveDraft, `{"setup":`+short+`,"version":""}`)
	s.must(s.store.use, `{"draft":"1","current":""}`)
	s.must(s.store.saveDraft, `{"setup":`+longer+`,"version":"1"}`)
	var told []string
	OnUse("patient-form", func(u Used) { told = append(told, u.Version+string(u.Setup)) })
	t.Cleanup(func() { delete(watchers, "patient-form") })
	s.after = func() { s.must(s.store.use, `{"draft":"2","current":"1"}`) }
	if got := s.must(s.store.inUse, ""); !strings.Contains(got, "phone") {
		t.Fatalf("this read was not the old one: %s", got)
	}
	if want := []string{"2" + longer}; !slices.Equal(told, want) {
		t.Errorf("told %q, want %q", told, want)
	}
	s.must(s.store.inUse, "")
	s.must(s.store.use, `{"draft":"2","current":"1"}`) // as if the first answer got lost
	if len(told) != 3 || told[2] != told[0] {
		t.Errorf("told %q", told)
	}
}

// What a clinic writes must not grow past the limit when it is kept.
func TestSizeOfWhatIsKept(t *testing.T) {
	type words struct{ Text string }
	k := kind{check: func(raw json.RawMessage) (any, []server.Field) {
		var w words
		_ = json.Unmarshal(raw, &w)
		return w, nil
	}}
	kept, err := checked(k, json.RawMessage(`{"Text":"`+strings.Repeat("&", 60<<10)+`"}`))
	if err != nil || len(kept) > 61<<10 {
		t.Errorf("kept %d characters, %v", len(kept), err)
	}
	if _, err := checked(k, json.RawMessage(`{"Text":"`+strings.Repeat("\u2028", maxSize/3)+`"}`)); err == nil {
		t.Error("kept more than allowed")
	}
}
