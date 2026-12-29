package visits

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/openfmr/openfmr-apps/kit/fhir"
	"github.com/openfmr/openfmr-apps/kit/server"
)

const (
	visitID = "11111111-1111-4111-8111-111111111111"
	otherID = "22222222-2222-4222-8222-222222222222"
	partID  = "33333333-3333-4333-8333-333333333333"
)

// imitation is a tiny engine that keeps records in memory. The browser tests use the real one.
type imitation struct {
	*testing.T
	*visits
	records    map[string]fhir.Record   // by "Type/id"
	past       map[string][]fhir.Record // every version, the oldest first
	saves      int
	refuse     string // answers 403 about this type
	loseAnswer bool   // save, but answer as if the connection broke
}

func begin(t *testing.T) *imitation {
	i := &imitation{T: t, past: map[string][]fhir.Record{}, records: map[string]fhir.Record{
		"Patient/p1": {"resourceType": "Patient", "id": "p1", "name": []any{map[string]any{"text": "Asha Example"}}},
		"Patient/p2": {"resourceType": "Patient", "id": "p2"},
	}}
	s := httptest.NewServer(i)
	t.Cleanup(s.Close)
	client, err := fhir.New(s.URL)
	if err != nil {
		t.Fatal(err)
	}
	i.visits = &visits{client, func() time.Time { return time.Date(2026, 3, 2, 10, 0, 0, 0, time.FixedZone("", 5*3600)) }}
	i.must(i.do(i.start, `{"patientId":"p1"}`, visitID, ""))
	i.must(i.do(i.start, `{"patientId":"p2"}`, otherID, ""))
	i.saves = 0
	return i
}

func (i *imitation) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	key := strings.TrimPrefix(r.URL.Path, "/")
	if i.refuse != "" && strings.HasPrefix(key, i.refuse+"/") {
		w.WriteHeader(http.StatusForbidden)
		return
	}
	if of, ok := strings.CutSuffix(key, "/_history"); ok {
		entries := []any{}
		before, err := strconv.Atoi(r.URL.Query().Get("_before"))
		for _, record := range i.past[of] {
			if version, _ := strconv.Atoi(fhir.Version(record)); err != nil || version < before {
				entries = slices.Insert(entries, 0, any(map[string]any{"resource": record}))
			}
		}
		if len(i.past[of]) == 0 {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		json.NewEncoder(w).Encode(map[string]any{"resourceType": "Bundle", "entry": entries})
		return
	}
	if kind, ok := strings.CutSuffix(key, "/_search"); ok {
		entries := []any{}
		r.ParseForm()
		visit := i.records[kind+"/"+r.Form.Get("_id")]
		for _, record := range i.records {
			mode := "include"
			if text(record, "id") == text(visit, "id") {
				mode = "match"
			}
			entries = append(entries, map[string]any{"resource": record, "search": map[string]any{"mode": mode}})
		}
		if visit == nil {
			entries = nil
		}
		json.NewEncoder(w).Encode(map[string]any{"resourceType": "Bundle", "entry": entries})
		return
	}
	found := i.records[key]
	if r.Method == http.MethodPut {
		if want := r.Header.Get("If-Match"); want != "" && want != `W/"`+fhir.Version(found)+`"` {
			w.WriteHeader(http.StatusPreconditionFailed)
			return
		}
		d := json.NewDecoder(r.Body)
		d.UseNumber()
		record := fhir.Record{}
		if err := d.Decode(&record); err != nil {
			i.Error(err)
		}
		version, _ := strconv.Atoi(fhir.Version(found))
		record["meta"] = map[string]any{"versionId": strconv.Itoa(version + 1)}
		i.records[key], found = record, record
		i.past[key] = append(i.past[key], record)
		i.saves++
		if i.loseAnswer {
			i.loseAnswer = false
			w.WriteHeader(http.StatusBadGateway)
			return
		}
	}
	if found == nil {
		w.WriteHeader(http.StatusNotFound)
		return
	}
	json.NewEncoder(w).Encode(found)
}

type handler = func(*http.Request, server.Session) (any, error)

func (i *imitation) do(f handler, body, visit, part string) (any, error) {
	r := httptest.NewRequestWithContext(i.Context(), "PUT", "/", strings.NewReader(body))
	r.SetPathValue("id", visit)
	r.SetPathValue("part", part)
	return f(r, server.Session{Token: "t"})
}

func (i *imitation) must(answer any, err error) any {
	i.Helper()
	if err != nil {
		i.Fatal(err)
	}
	return answer
}

func (i *imitation) refuses(want string, f handler, body, visit, part string) {
	i.Helper()
	before := i.saves
	_, err := i.do(f, body, visit, part)
	got := "nothing"
	var problem *server.Problem
	if errors.As(err, &problem) {
		got = problem.Code
		if len(problem.Fields) > 0 {
			got += " " + problem.Fields[0].Name
		}
	} else if errors.Is(err, fhir.ErrBadAddress) {
		got = "not_found" // the kit answers this for it
	} else if err != nil {
		got = err.Error()
	}
	if got != want {
		i.Errorf("%s: got %q, want %q", body, got, want)
	}
	if i.saves != before {
		i.Errorf("%s: saved something", body)
	}
}

const fever = `{"kind":"vital","vital":"temperature","value":"37.0","unit":"Cel"}`

func TestVitalSignAsARecord(t *testing.T) {
	i := begin(t)
	saved := i.must(i.do(i.savePart, fever, visitID, partID)).(Part)
	if saved.Value != "37.0" || saved.Version != "1" || saved.ID != partID {
		t.Errorf("got %+v", saved)
	}
	got, _ := json.Marshal(i.records["Observation/"+partID])
	want := `{"category":[{"coding":[{"code":"vital-signs","system":"http://terminology.hl7.org/CodeSystem/observation-category"}]}],` +
		`"code":{"coding":[{"code":"8310-5","display":"Body temperature","system":"http://loinc.org"}],"text":"Body temperature"},` +
		`"effectiveDateTime":"2026-03-02T05:00:00Z","encounter":{"reference":"Encounter/` + visitID + `"},"id":"` + partID + `",` +
		`"meta":{"versionId":"1"},"resourceType":"Observation","status":"final","subject":{"reference":"Patient/p1"},` +
		`"valueQuantity":{"code":"Cel","system":"http://unitsofmeasure.org","unit":"°C","value":37.0}}`
	if string(got) != want {
		t.Errorf("got  %s\nwant %s", got, want)
	}
}

func TestBloodPressureIsOneRecord(t *testing.T) {
	i := begin(t)
	i.must(i.do(i.savePart, `{"kind":"vital","vital":"bloodPressure","value":"120","lowerValue":"80","unit":"mm[Hg]"}`, visitID, partID))
	record := i.records["Observation/"+partID]
	if numberIn(component(record, "8480-6")["valueQuantity"]) != "120" || numberIn(component(record, "8462-4")["valueQuantity"]) != "80" || record["valueQuantity"] != nil {
		t.Errorf("got %v", record)
	}
	saved := i.must(i.do(i.savePart, `{"version":"1","kind":"vital","vital":"bloodPressure","value":"125","lowerValue":"80","unit":"mm[Hg]"}`, visitID, partID)).(Part)
	if saved.Value != "125" || saved.LowerValue != "80" || saved.Version != "2" {
		t.Errorf("got %+v", saved)
	}
}

func TestRepeatingIsHarmless(t *testing.T) {
	i := begin(t)
	for _, body := range []string{`{"kind":"note","text":"Cough"}`, `{"version":"1","kind":"note","text":"Dry cough"}`} {
		i.saves, i.loseAnswer = 0, true
		if _, err := i.do(i.savePart, body, visitID, partID); !errors.Is(err, fhir.ErrUnreachable) {
			t.Fatalf("%s: got %v", body, err)
		}
		i.must(i.do(i.savePart, body, visitID, partID))
		if i.saves != 1 {
			t.Errorf("%s: saved %d times", body, i.saves)
		}
	}
	i.saves, i.loseAnswer = 0, true
	if _, err := i.do(i.finish, `{"version":"1"}`, visitID, ""); !errors.Is(err, fhir.ErrUnreachable) {
		t.Fatalf("finish: got %v", err)
	}
	visit := i.must(i.do(i.finish, `{"version":"1"}`, visitID, "")).(*Visit)
	if i.saves != 1 || !visit.Finished || visit.Ended != "2026-03-02T05:00:00Z" {
		t.Errorf("finish: %d saves, %+v", i.saves, visit)
	}
	i.saves = 0
	i.must(i.do(i.start, `{"patientId":"p1"}`, visitID, ""))
	if i.saves != 0 {
		t.Error("starting again saved again")
	}
}

func TestAPartStaysInItsVisit(t *testing.T) {
	i := begin(t)
	i.must(i.do(i.savePart, fever, otherID, partID))
	i.refuses("not_found", i.savePart, `{"version":"1","kind":"vital","vital":"temperature","value":"41.0","unit":"Cel"}`, visitID, partID)
	i.refuses("not_found", i.savePart, fever, visitID, partID)
	i.refuses("not_found", i.savePart, `{"version":"1","kind":"vital","vital":"pulse","value":"41","unit":"/min"}`, otherID, partID)
	i.refuses("not_found", i.start, `{"patientId":"p1"}`, otherID, "")
	// The right visit, but another patient: such a record is broken, and must not be changed.
	i.records["Observation/"+partID]["subject"] = map[string]any{"reference": "Patient/p1"}
	i.refuses("not_found", i.savePart, `{"version":"1","kind":"vital","vital":"temperature","value":"41.0","unit":"Cel"}`, otherID, partID)
	if visit := i.must(i.do(i.show, "", otherID, "")).(*Visit); len(visit.Parts) != 0 {
		t.Errorf("shows %v", visit.Parts)
	}
}

func TestSomeoneElseChangedIt(t *testing.T) {
	i := begin(t)
	i.must(i.do(i.savePart, `{"kind":"diagnosis","text":"Flu"}`, visitID, partID))
	i.must(i.do(i.savePart, `{"version":"1","kind":"diagnosis","text":"Cold"}`, visitID, partID))
	i.refuses("changed_by_someone_else", i.savePart, `{"version":"1","kind":"diagnosis","text":"Measles"}`, visitID, partID)
	i.refuses("changed_by_someone_else", i.savePart, `{"kind":"diagnosis","text":"Measles"}`, visitID, partID)
	i.records["Encounter/"+visitID]["meta"] = map[string]any{"versionId": "7"}
	i.refuses("changed_by_someone_else", i.finish, `{"version":"1"}`, visitID, "")
}

func TestAFinishedVisitStaysAsItIs(t *testing.T) {
	i := begin(t)
	i.must(i.do(i.savePart, fever, visitID, partID))
	// A colleague's part does not change the version of the visit, so finishing must answer with everything.
	i.must(i.do(i.savePart, `{"kind":"note","text":"From a colleague"}`, visitID, "55555555-5555-4555-8555-555555555555"))
	if visit := i.must(i.do(i.finish, `{"version":"1"}`, visitID, "")).(*Visit); !visit.Finished || len(visit.Parts) != 2 {
		t.Errorf("got %+v", visit)
	}
	i.refuses("changed_by_someone_else", i.savePart, `{"version":"1","kind":"vital","vital":"temperature","value":"41.0","unit":"Cel"}`, visitID, partID)
	i.refuses("changed_by_someone_else", i.savePart, `{"kind":"note","text":"Late"}`, visitID, "44444444-4444-4444-8444-444444444444")
	i.must(i.do(i.savePart, fever, visitID, partID)) // only a repeated save
	i.records["Encounter/"+visitID]["status"] = "entered-in-error"
	i.refuses("not_found", i.finish, `{"version":"2"}`, visitID, "")
	i.refuses("not_found", i.show, "", visitID, "")
}

func TestUnknownPartsOfARecordAreKept(t *testing.T) {
	i := begin(t)
	i.must(i.do(i.savePart, fever, visitID, partID))
	record := i.records["Observation/"+partID]
	record["device"] = map[string]any{"display": "Thermometer"}
	i.must(i.do(i.savePart, `{"version":"1","kind":"vital","vital":"temperature","value":"98.6","unit":"[degF]"}`, visitID, partID))
	record = i.records["Observation/"+partID]
	if text(object(record["device"]), "display") != "Thermometer" || text(object(record["valueQuantity"]), "code") != "[degF]" || numberIn(record["valueQuantity"]) != "98.6" {
		t.Errorf("got %v", record)
	}
}

func TestImpossibleValuesAreRefused(t *testing.T) {
	i := begin(t)
	for body, want := range map[string]string{
		`{"kind":"vital","vital":"temperature","value":"370","unit":"Cel"}`:                        "invalid value",
		`{"kind":"vital","vital":"temperature","value":"37.0","unit":"[degF]"}`:                    "invalid value",
		`{"kind":"vital","vital":"temperature","value":"037","unit":"Cel"}`:                        "invalid value",
		`{"kind":"vital","vital":"temperature","value":"37,0","unit":"Cel"}`:                       "invalid value",
		`{"kind":"vital","vital":"temperature","value":"37.00000000","unit":"Cel"}`:                "invalid value",
		`{"kind":"vital","vital":"temperature","value":"37.0","unit":"K"}`:                         "invalid unit",
		`{"kind":"vital","vital":"oxygen","value":"101","unit":"%"}`:                               "invalid value",
		`{"kind":"vital","vital":"bloodPressure","value":"120","unit":"mm[Hg]"}`:                   "invalid lowerValue",
		`{"kind":"vital","vital":"bloodPressure","value":"80","lowerValue":"120","unit":"mm[Hg]"}`: "invalid lowerValue",
		`{"kind":"vital","vital":"temperature","value":"37.0","lowerValue":"1","unit":"Cel"}`:      "bad_request",
		`{"kind":"vital","vital":"mood","value":"1","unit":"%"}`:                                   "bad_request",
		`{"kind":"photo"}`:                                               "bad_request",
		`{"kind":"note","text":" \n "}`:                                  "invalid text",
		`{"kind":"note","text":"a\u0007"}`:                               "invalid text",
		`{"kind":"diagnosis","text":"` + strings.Repeat("字", 501) + `"}`: "invalid text",
	} {
		i.refuses(want, i.savePart, body, visitID, partID)
	}
	i.refuses("bad_request", i.savePart, fever, visitID, "not-a-uuid")
	i.refuses("bad_request", i.start, `{"patientId":"p1"}`, "visit1", "")
	i.refuses("not_found", i.savePart, fever, "a/b", partID)
	i.refuses("not_found", i.savePart, `{"version":"1",`+fever[1:], visitID, partID)
	// Unusual, but possible.
	i.must(i.do(i.savePart, `{"kind":"vital","vital":"temperature","value":"42.5","unit":"Cel"}`, visitID, partID))
}

func TestValuesOfOtherPrograms(t *testing.T) {
	i := begin(t)
	quantity := func(value, unit, code, comparator string) map[string]any {
		q := map[string]any{"value": json.Number(value)}
		for key, v := range map[string]string{"unit": unit, "code": code, "comparator": comparator} {
			if v != "" {
				q[key] = v
			}
		}
		if code != "" {
			q["system"] = ucum
		}
		return q
	}
	pressure := func(upper, lower map[string]any) fhir.Record {
		r := fhir.Record{"component": []any{}}
		for _, c := range []struct {
			code string
			q    map[string]any
		}{{"8480-6", upper}, {"8462-4", lower}} {
			if c.q != nil {
				r["component"] = append(r["component"].([]any), map[string]any{"code": concept(loinc, c.code), "valueQuantity": c.q})
			}
		}
		return r
	}
	for _, c := range []struct {
		code   string
		record fhir.Record
		want   Part
	}{
		{"29463-7", fhir.Record{"valueQuantity": quantity("70.50", "", "kg", "")}, Part{Vital: "weight", Value: "70.50", Unit: "kg"}},
		{"29463-7", fhir.Record{"valueQuantity": quantity("3500", "g", "g", "")}, Part{Vital: "weight", Shown: "3500 g"}},
		{"8302-2", fhir.Record{"valueQuantity": quantity("1.75", "", "m", "")}, Part{Vital: "height", Shown: "1.75 m"}},
		{"8310-5", fhir.Record{"valueQuantity": quantity("98.6", "F", "", "")}, Part{Vital: "temperature", Shown: "98.6 F"}},
		{"8310-5", fhir.Record{"valueQuantity": quantity("37", "", "", "")}, Part{Vital: "temperature", Shown: "37", UnitMissing: true}},
		{"2708-6", fhir.Record{"valueQuantity": quantity("70", "%", "%", "<")}, Part{Vital: "oxygen", Shown: "<70 %"}},
		{"85354-9", pressure(quantity("16", "", "kPa", ""), quantity("11", "", "kPa", "")), Part{Vital: "bloodPressure", Shown: "16 / 11 kPa"}},
		{"85354-9", pressure(quantity("120", "mmHg", "mm[Hg]", ""), quantity("11", "", "kPa", "")), Part{Vital: "bloodPressure", Shown: "120 mmHg / 11 kPa"}},
		{"85354-9", pressure(quantity("120", "mmHg", "mm[Hg]", ""), nil), Part{Vital: "bloodPressure", Shown: "120 mmHg / –"}},
	} {
		c.record["resourceType"], c.record["id"], c.record["code"] = "Observation", "x", concept(loinc, c.code)
		c.record["subject"] = map[string]any{"reference": "Patient/p1"}
		c.record["encounter"] = map[string]any{"reference": "Encounter/" + visitID}
		c.want.ID, c.want.Kind = "x", "vital"
		if got, ok := partOf(i.records["Encounter/"+visitID], c.record); !ok || got != c.want {
			t.Errorf("got %+v %v, want %+v", got, ok, c.want)
		}
	}
}

func TestValueThatCannotBeExpressedIsNotOverwritten(t *testing.T) {
	i := begin(t)
	saved := i.must(i.do(i.savePart, `{"kind":"vital","vital":"oxygen","value":"95","unit":"%"}`, visitID, partID)).(Part)
	quantity := i.records["Observation/"+partID]["valueQuantity"].(map[string]any)
	quantity["comparator"] = "<"
	i.refuses("changed_by_someone_else", i.savePart, `{"kind":"vital","vital":"oxygen","value":"96","unit":"%","version":"`+saved.Version+`"}`, visitID, partID)
	if now := i.records["Observation/"+partID]["valueQuantity"].(map[string]any); numberIn(now) != "95" || now["comparator"] != "<" {
		t.Errorf("got %v", now)
	}
}

func TestRuledOutAndUnclear(t *testing.T) {
	i := begin(t)
	i.must(i.do(i.savePart, `{"kind":"diagnosis","text":"Tuberculosis"}`, visitID, partID))
	i.records["Condition/"+partID]["verificationStatus"] = concept(hl7+"condition-ver-status", "refuted")
	i.records["Encounter/"+visitID]["status"] = "unknown"
	visit := i.must(i.do(i.show, "", visitID, "")).(*Visit)
	if len(visit.Parts) != 0 || visit.Finished || !visit.Unclear {
		t.Errorf("got %+v", visit)
	}
	i.refuses("changed_by_someone_else", i.finish, `{"version":"1"}`, visitID, "")
	i.refuses("changed_by_someone_else", i.savePart, fever, visitID, "44444444-4444-4444-8444-444444444444")
}

func TestList(t *testing.T) {
	var asked []string
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		r.ParseForm()
		asked = append(asked, r.PostFormValue("patient")+" "+r.PostFormValue("_sort")+" "+r.PostFormValue("_cursor"))
		io.WriteString(w, `{"resourceType":"Bundle","link":[{"relation":"next","url":"http://x.example/?_cursor=c2"}],"entry":[
			{"search":{"mode":"match"},"resource":{"resourceType":"Encounter","id":"v2","status":"in-progress","subject":{"reference":"Patient/p1"},"period":{"start":"2026-03-02T05:00:00Z"}}},
			{"search":{"mode":"match"},"resource":{"resourceType":"Encounter","id":"v1","status":"finished","subject":{"reference":"Patient/p1"},"meta":{"lastUpdated":"2026-01-02T05:00:00Z"}}},
			{"search":{"mode":"include"},"resource":{"resourceType":"Condition","id":"c1","code":{"text":"Flu"},"subject":{"reference":"Patient/p1"},"encounter":{"reference":"Encounter/v1"}}}]}`)
	}))
	defer s.Close()
	client, _ := fhir.New(s.URL)
	r := httptest.NewRequestWithContext(t.Context(), "POST", "/", strings.NewReader(`{"cursor":"c1"}`))
	r.SetPathValue("id", "p1")
	answer, err := (&visits{client, time.Now}).list(r, server.Session{})
	if err != nil {
		t.Fatal(err)
	}
	got, _ := json.Marshal(answer)
	if want := `{"visits":[{"id":"v2","started":"2026-03-02T05:00:00Z","finished":false},{"id":"v1","started":"2026-01-02T05:00:00Z","finished":true,"diagnoses":["Flu"]}],"cursor":"c2"}`; string(got) != want {
		t.Errorf("got %s", got)
	}
	if !slices.Equal(asked, []string{"p1 -date c1"}) {
		t.Errorf("asked %q", asked)
	}
}
