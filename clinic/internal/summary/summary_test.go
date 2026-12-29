package summary

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/openfmr/openfmr-apps/kit/fhir"
)

type object = map[string]any

// ask answers each search of the summary as a test says.
func ask(t *testing.T, answer func(kind string, form url.Values) (int, []any, string)) (*Summary, error) {
	t.Helper()
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		r.ParseForm()
		if r.PostForm.Get("patient") != "p1" {
			t.Errorf("asked about %q", r.PostForm.Get("patient"))
		}
		status, records, next := answer(strings.TrimSuffix(strings.TrimPrefix(r.URL.Path, "/"), "/_search"), r.PostForm)
		entries := []any{}
		for _, record := range records {
			mode := "match"
			if record.(object)["resourceType"] == "Encounter" {
				mode = "include"
			}
			entries = append(entries, object{"resource": record, "search": object{"mode": mode}})
		}
		w.WriteHeader(status)
		json.NewEncoder(w).Encode(object{"resourceType": "Bundle", "entry": entries, "link": links(next)})
	}))
	t.Cleanup(s.Close)
	engine, err := fhir.New(s.URL)
	if err != nil {
		t.Fatal(err)
	}
	return about(t.Context(), engine, "t", "p1")
}

func links(next string) []any {
	if next == "" {
		return nil
	}
	return []any{object{"relation": "next", "url": "http://x/?_cursor=" + next}}
}

// with adds to a record of this patient.
func with(kind string, more object) object {
	record := object{"resourceType": kind, "id": "r", "subject": object{"reference": "Patient/p1"}}
	for k, v := range more {
		record[k] = v
	}
	return record
}

func in(visit string) object { return object{"reference": "Encounter/" + visit} }

func state(code string) object { return object{"coding": []any{object{"code": code}}} }

func temperature(value, at string, more object) object {
	record := with("Observation", object{"status": "final", "effectiveDateTime": at,
		"code":          object{"coding": []any{object{"system": "http://loinc.org", "code": "8310-5"}}},
		"valueQuantity": object{"value": json.Number(value), "system": "http://unitsofmeasure.org", "code": "Cel", "unit": "°C"}})
	for k, v := range more {
		record[k] = v
	}
	return record
}

func same(t *testing.T, got any, want string) {
	t.Helper()
	text, _ := json.Marshal(got)
	if string(text) != want {
		t.Errorf("got  %s\nwant %s", text, want)
	}
}

func TestLastValuesAndTheOnesBefore(t *testing.T) {
	s, err := ask(t, func(kind string, form url.Values) (int, []any, string) {
		if kind != "Observation" || form.Get("code") != "http://loinc.org|8310-5" {
			return 200, nil, ""
		}
		if form.Get("_cursor") == "" { // nothing here can be shown, so it must go on
			return 200, []any{
				temperature("41", "2026-05-01T08:00:00Z", object{"status": "entered-in-error"}),
				temperature("42", "2026-04-30T08:00:00Z", object{"encounter": in("mistake")}),
				temperature("43", "2026-04-29T08:00:00Z", object{"subject": object{"reference": "Patient/p2"}}),
				object{"resourceType": "Encounter", "id": "mistake", "status": "entered-in-error"},
			}, "two"
		}
		period := temperature("36.0", "", object{"effectivePeriod": object{"start": "2026-01-01"}})
		delete(period, "effectiveDateTime")
		return 200, []any{
			period, // the engine puts this one first, because it has no end
			temperature("37.0", "2026-03-02T08:00:00+05:45", object{"encounter": in("v1")}),
			temperature("38.5", "2026-03-02T03:00:00Z", object{"encounter": in("planned")}),
			object{"resourceType": "Encounter", "id": "v1", "status": "finished"},
			object{"resourceType": "Encounter", "id": "planned", "status": "planned"},
		}, ""
	})
	if err != nil {
		t.Fatal(err)
	}
	// 08:00 in Nepal is before 03:00 in UTC. The visit that was only planned has no screen.
	same(t, s, `{"vitals":[{"last":{"id":"r","kind":"vital","vital":"temperature","value":"38.5","unit":"Cel","recorded":"2026-03-02T03:00:00Z"},`+
		`"before":{"id":"r","kind":"vital","vital":"temperature","value":"37.0","unit":"Cel","recorded":"2026-03-02T08:00:00+05:45","visit":"v1"}}],"diagnoses":[],"notes":[]}`)
}

func TestTheSameDiagnosisIsOneLine(t *testing.T) {
	s, err := ask(t, func(kind string, form url.Values) (int, []any, string) {
		if kind != "Condition" {
			return 200, nil, ""
		}
		cold := func(words, at string, more object) object {
			record := with(kind, object{"code": object{"text": words}, "recordedDate": at})
			for k, v := range more {
				record[k] = v
			}
			return record
		}
		return 200, []any{
			cold("Common  cold", "2026-03-03", object{"encounter": in("v1")}),
			cold("common cold", "2026-03-02", object{"clinicalStatus": state("active")}),
			cold("Common cold", "2026-03-01", object{"clinicalStatus": state("resolved")}),
			cold("Asthma", "2026-02-01", object{"verificationStatus": state("provisional")}),
			cold("Malaria", "2026-02-01", object{"verificationStatus": object{"coding": []any{object{"system": "http://terminology.hl7.org/CodeSystem/condition-ver-status", "code": "refuted"}}}}),
			object{"resourceType": "Encounter", "id": "v1", "status": "in-progress"},
		}, "more"
	})
	if err != nil || !s.MoreDiagnoses {
		t.Fatalf("%v %+v", err, s)
	}
	same(t, s.Diagnoses, `[{"text":"Common  cold","recorded":"2026-03-03","visit":"v1","times":2},{"text":"Common cold","recorded":"2026-03-01","times":1,"over":true},{"text":"Asthma","recorded":"2026-02-01","times":1,"unsure":true}]`)
}

func TestTheLastNotes(t *testing.T) {
	copied := `{"id":"visit","steps":[{"id":"doctor","names":{"en":"Doctor"},"parts":["notes"]}]}`
	s, err := ask(t, func(kind string, form url.Values) (int, []any, string) {
		if kind != "ClinicalImpression" {
			return 200, nil, ""
		}
		records := []any{object{"resourceType": "Encounter", "id": "v1", "status": "finished", "extension": []any{object{
			"url": "https://openfmr.com/fhir/clinic-visit-workflow", "extension": []any{object{"url": "copy", "valueString": copied}}}}}}
		for day := 9; day > 4; day-- {
			records = append(records, with(kind, object{"status": "completed", "summary": strings.Repeat("ع", 490+day), "date": fmt.Sprintf("2026-03-0%d", day),
				"encounter": in("v1"), "extension": []any{object{"url": "https://openfmr.com/fhir/clinic-visit-step", "valueCode": "doctor"}}}))
		}
		return 200, records, ""
	})
	if err != nil || len(s.Notes) != 3 || !s.MoreNotes {
		t.Fatalf("%v %+v", err, s)
	}
	if n := s.Notes[0]; n.Cut || n.Recorded != "2026-03-09" || n.Visit != "v1" || n.Step["en"] != "Doctor" {
		t.Errorf("%+v", n)
	}
	s, _ = ask(t, func(kind string, _ url.Values) (int, []any, string) {
		if kind != "ClinicalImpression" {
			return 200, nil, ""
		}
		return 200, []any{with(kind, object{"status": "completed", "summary": strings.Repeat("ع", 501)})}, ""
	})
	if len(s.Notes) != 1 || !s.Notes[0].Cut || s.MoreNotes || len([]rune(s.Notes[0].Text)) != 500 {
		t.Errorf("a long note: %+v", s)
	}
}

func TestRefusedIsNamedAndFailedFails(t *testing.T) {
	s, err := ask(t, func(kind string, _ url.Values) (int, []any, string) {
		if kind == "ClinicalImpression" {
			return 200, []any{with(kind, object{"status": "completed", "summary": "Cough"})}, ""
		}
		return 403, nil, ""
	})
	if err != nil || strings.Join(s.Refused, " ") != "diagnoses vitals" || len(s.Notes) != 1 {
		t.Errorf("%v %+v", err, s)
	}
	_, err = ask(t, func(kind string, _ url.Values) (int, []any, string) {
		if kind == "Condition" {
			return 503, nil, ""
		}
		return 403, nil, ""
	})
	if !errors.Is(err, fhir.ErrUnreachable) {
		t.Errorf("one part fails, but the answer is %v", err)
	}
	if _, err := about(t.Context(), nil, "t", "../x"); err == nil {
		t.Error("asked about something that is no id")
	}
}
