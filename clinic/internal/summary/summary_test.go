package summary

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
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
		kind := strings.TrimSuffix(strings.TrimPrefix(r.URL.Path, "/"), "/_search")
		if kind != "Encounter" && r.PostForm.Get("patient") != "p1" {
			t.Errorf("asked about %q", r.PostForm.Get("patient"))
		}
		status, records, next := answer(kind, r.PostForm)
		entries := []any{}
		for _, record := range records {
			mode := "match"
			if record.(object)["resourceType"] == "Encounter" && kind != "Encounter" {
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

func visit(id, status string) object {
	return object{"resourceType": "Encounter", "id": id, "status": status, "subject": object{"reference": "Patient/p1"}}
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
				visit("mistake", "entered-in-error"),
			}, "two"
		}
		period := temperature("36.0", "", object{"effectivePeriod": object{"start": "2026-01-01"}})
		delete(period, "effectiveDateTime")
		return 200, []any{
			period, // the engine puts this one first, because it has no end
			temperature("37.0", "2026-03-02T08:00:00+05:45", object{"encounter": in("v1")}),
			temperature("38.5", "2026-03-02T03:00:00Z", object{"encounter": in("planned")}),
			visit("v1", "finished"),
			visit("planned", "planned"),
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
		if kind != "Condition" || form.Get("recorded-date:missing") != "" {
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
			visit("v1", "in-progress"),
		}, "more"
	})
	if err != nil || !s.MoreDiagnoses {
		t.Fatalf("%v %+v", err, s)
	}
	same(t, s.Diagnoses, `[{"text":"Common  cold","recorded":"2026-03-03","visit":"v1","times":3},{"text":"Asthma","recorded":"2026-02-01","times":1,"unsure":true}]`)
}

func TestTheLastNotes(t *testing.T) {
	copied := `{"id":"visit","steps":[{"id":"doctor","names":{"en":"Doctor"},"parts":["notes"]}]}`
	s, err := ask(t, func(kind string, form url.Values) (int, []any, string) {
		if kind != "ClinicalImpression" {
			return 200, nil, ""
		}
		records := []any{object{"resourceType": "Encounter", "id": "v1", "status": "finished", "subject": object{"reference": "Patient/p1"}, "extension": []any{object{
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
		return 200, []any{with(kind, object{"status": "completed", "summary": strings.Repeat("ع", 501), "encounter": in("v1")}),
			with(kind, object{"status": "completed", "summary": strings.Repeat("ع", 501)}), visit("v1", "finished")}, ""
	})
	if len(s.Notes) != 2 || !s.Notes[0].Cut || s.MoreNotes || len([]rune(s.Notes[0].Text)) != 500 {
		t.Errorf("a long note: %+v", s)
	}
	if n := s.Notes[1]; n.Cut || len([]rune(n.Text)) != 501 {
		t.Errorf("a note that can be read nowhere else is cut: %+v", n)
	}
}

func TestTheNewestStateOfADiagnosisCounts(t *testing.T) {
	s, err := ask(t, func(kind string, _ url.Values) (int, []any, string) {
		if kind != "Condition" {
			return 200, nil, ""
		}
		return 200, []any{
			with(kind, object{"code": object{"text": "Asthma"}, "recordedDate": "2026-01-01", "clinicalStatus": state("resolved")}),
			with(kind, object{"code": object{"text": "asthma"}, "recordedDate": "2025-01-01", "clinicalStatus": state("active")}),
		}, ""
	})
	if err != nil {
		t.Fatal(err)
	}
	same(t, s.Diagnoses, `[{"text":"Asthma","recorded":"2026-01-01","times":2,"over":true}]`)
}

// The engine sorts those without the date that it sorts by last, so they can be on a later page.
func TestWhatTheEngineCannotSort(t *testing.T) {
	undated := func(value string, more object) object {
		record := temperature(value, "", more)
		delete(record, "effectiveDateTime")
		return record
	}
	odd := []any{}
	vitals := func(kind string, form url.Values) (int, []any, string) {
		if kind != "Observation" || form.Get("code") != "http://loinc.org|8310-5" {
			return 200, nil, ""
		}
		if form.Get("date:missing") == "true" {
			return 200, odd, ""
		}
		return 200, []any{temperature("36.1", "2020-01-02", object{"id": "a"}), temperature("36.0", "2020-01-01", object{"id": "b"})}, "more"
	}
	for name, more := range map[string]object{
		"issued":  {"issued": "2026-12-01T00:00:00Z"},
		"instant": {"effectiveInstant": "2026-12-01T00:00:00Z"},
		"end":     {"effectivePeriod": object{"end": "2026-12-01T00:00:00Z"}},
		"timing":  {"effectiveTiming": object{"event": []any{"2026-12-01T00:00:00Z", "2019-12-01T00:00:00Z"}}},
	} {
		odd = []any{undated("40.1", more)}
		s, err := ask(t, vitals)
		if err != nil || len(s.Vitals) != 1 || s.Vitals[0].Last.Value != "40.1" || s.Vitals[0].Before == nil || s.Vitals[0].Before.Value != "36.1" || s.Vitals[0].Undated {
			t.Errorf("%s: %v %+v", name, err, s)
		}
	}
	odd = nil
	s, err := ask(t, func(kind string, form url.Values) (int, []any, string) {
		if form.Get("date:missing") == "true" { // without an end
			return 200, []any{undated("40.1", nil)}, "more"
		}
		return vitals(kind, form)
	})
	if err != nil || !slices.Contains(s.Partial, "vitals") {
		t.Errorf("not all were looked at, and nothing says so: %v %+v", err, s)
	}
	odd = []any{undated("40.1", nil)}
	s, err = ask(t, vitals)
	if err != nil || len(s.Vitals) != 1 || s.Vitals[0].Last.Value != "36.1" || !s.Vitals[0].Undated {
		t.Errorf("without any date: %v %+v", err, s)
	}
	// Only one has a date: the other is not the one before.
	s, err = ask(t, func(kind string, form url.Values) (int, []any, string) {
		if kind != "Observation" || form.Get("code") != "http://loinc.org|8310-5" {
			return 200, nil, ""
		}
		return 200, []any{temperature("36.1", "2020-01-02", nil), undated("40.1", nil)}, ""
	})
	if err != nil || len(s.Vitals) != 1 || s.Vitals[0].Before != nil || !s.Vitals[0].Undated {
		t.Errorf("one with a date: %v %+v", err, s)
	}
}

// The engine sorts by the end of a date, so a page can be full of old ones that seem to be the newest.
func TestAPageThatSeemsNewest(t *testing.T) {
	period := func(value, start string) object {
		record := temperature(value, "", object{"effectivePeriod": object{"start": start}})
		delete(record, "effectiveDateTime")
		return record
	}
	for name, pages := range map[string][][]any{
		"periods without an end": {{period("36.0", "2019-01-01"), period("36.1", "2019-01-02")}, {temperature("40.1", "2026-12-01", nil), temperature("39.1", "2026-11-01", nil)}},
		"only periods":           {{period("36.0", "2019-01-01"), period("36.1", "2019-01-02")}, {period("40.1", "2026-12-01"), period("39.1", "2026-11-01")}},
		"one of them newer":      {{period("36.0", "2019-01-01"), temperature("40.1", "2026-12-01", nil)}, {temperature("39.1", "2026-11-01", nil)}},
		"only a year":            {{temperature("36.0", "2026", nil), temperature("36.1", "2026", nil)}, {temperature("40.1", "2026-12-01", nil), temperature("39.1", "2026-11-01", nil)}},
	} {
		s, err := ask(t, func(kind string, form url.Values) (int, []any, string) {
			if kind != "Observation" || form.Get("code") != "http://loinc.org|8310-5" || form.Get("date:missing") != "" {
				return 200, nil, ""
			}
			if form.Get("_cursor") == "" {
				return 200, pages[0], "two"
			}
			return 200, pages[1], ""
		})
		if err != nil || len(s.Vitals) != 1 || s.Vitals[0].Last.Value != "40.1" || s.Vitals[0].Before == nil || s.Vitals[0].Before.Value != "39.1" || s.Partial != nil {
			t.Errorf("%s: %v %+v", name, err, s)
		}
	}
}

func TestReferencesInEveryForm(t *testing.T) {
	long := object{"reference": "https://x.org/fhir/Patient/p1"}
	asked := ""
	s, err := ask(t, func(kind string, form url.Values) (int, []any, string) {
		if kind == "Encounter" { // the engine includes only those named in the short form
			asked = form.Get("_id")
			return 200, []any{visit("mistake", "entered-in-error")}, ""
		}
		if kind != "Observation" || form.Get("code") != "http://loinc.org|8310-5" {
			return 200, nil, ""
		}
		other := visit("other", "finished")
		other["subject"] = object{"reference": "Patient/p2"}
		return 200, []any{
			temperature("41.5", "2026-03-04", object{"encounter": object{"reference": "https://x.org/fhir/Encounter/mistake"}}),
			temperature("41.6", "2026-03-04", object{"encounter": object{"reference": "Encounter/mistake/_history/1"}}),
			temperature("37.5", "2026-03-03", object{"subject": long}),
			temperature("37.1", "2026-03-02", object{"encounter": in("other")}),
			other,
		}, ""
	})
	if err != nil || len(s.Vitals) != 1 || s.Vitals[0].Before == nil {
		t.Fatalf("%v %+v", err, s)
	}
	if v := s.Vitals[0]; asked != "mistake" || v.Last.Value != "37.5" || v.Before.Value != "37.1" || v.Before.Visit != "" {
		t.Errorf("asked for %q, got %+v before %+v", asked, v.Last, v.Before)
	}
}

func TestWhatHasNoWordsIsMentioned(t *testing.T) {
	s, err := ask(t, func(kind string, _ url.Values) (int, []any, string) {
		switch kind {
		case "Condition":
			return 200, []any{with(kind, object{"code": object{"coding": []any{object{"system": "http://snomed.info/sct", "code": "195967001"}}}})}, ""
		case "ClinicalImpression": // a mistake is not worth a word
			return 200, []any{with(kind, object{"status": "entered-in-error", "description": "x"})}, ""
		}
		return 200, nil, ""
	})
	if err != nil || strings.Join(s.Unread, " ") != "diagnoses" || len(s.Diagnoses) != 0 {
		t.Errorf("%v %+v", err, s)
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
