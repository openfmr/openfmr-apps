package forms

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/openfmr/openfmr-apps/clinic/internal/enginetest"
	"github.com/openfmr/openfmr-apps/clinic/internal/setup"
	"github.com/openfmr/openfmr-apps/kit/fhir"
	"github.com/openfmr/openfmr-apps/kit/server"
)

const (
	smokes  = "11111111-1111-4111-8111-111111111111"
	village = "22222222-2222-4222-8222-222222222222"
	yes     = "33333333-3333-4333-8333-333333333333"
	no      = "44444444-4444-4444-8444-444444444444"
)

func field(kind string) setup.Field {
	f := setup.Field{ID: smokes, Kind: kind, Label: setup.Words{"en": "Smokes?", "ar": "هل تدخن؟"}}
	if kind == "choice" {
		f.Options = []setup.Option{{ID: yes, Label: setup.Words{"en": "Yes"}}, {ID: no, Label: setup.Words{"en": "No"}}}
	}
	return f
}

func TestEveryKindOfAnswer(t *testing.T) {
	for _, c := range []struct{ kind, typed, kept, json string }{
		{"text", "  a \n b ", "a b", `"valueString":"a b"`},
		{"longText", " a\nb ", "a\nb", `"valueString":"a\nb"`},
		{"number", "12.50", "12.50", `"valueDecimal":12.50`},
		{"number", "-3", "-3", `"valueDecimal":-3`},
		{"date", "1990-04", "1990-04", `"valueDate":"1990-04"`},
		{"yesNo", "no", "no", `"valueBoolean":false`},
		{"choice", no, no, `"code":"` + no + `"`},
	} {
		e := enginetest.Start(t)
		form := setup.Form{Fields: []setup.Field{field(c.kind)}, Address: "https://example.org/form|1"}
		sent := Sent{Typed: Values{smokes: c.typed}}
		if wrong := Check(form.Fields, nil, &sent); wrong != nil {
			t.Errorf("%s: refused %q", c.kind, c.typed)
		}
		record, err := Save(t.Context(), e.Client, "", About{Patient: "p1"}, form, sent)
		if err != nil {
			t.Fatal(err)
		}
		text, _ := json.Marshal(record)
		if !strings.Contains(string(text), c.json) || !strings.Contains(string(text), `"questionnaire":"https://example.org/form|1"`) {
			t.Errorf("%s: got %s", c.kind, text)
		}
		// It can be read without the form.
		a := In(record)
		if len(a) != 1 || a[0].Value != c.kept || a[0].Question["ar"] != "هل تدخن؟" || c.kind == "choice" && a[0].Choice["en"] != "No" {
			t.Errorf("%s: read back %+v", c.kind, a)
		}
	}
}

func TestRefusedAnswers(t *testing.T) {
	for kind, values := range map[string][]string{
		"text":     {strings.Repeat("ф", 201)},
		"longText": {strings.Repeat("ф", 1001)},
		"number":   {"1,5", "1e3", "01", ".5", "x", "1234567890.12345678901", "NaN"},
		"date":     {"1990-13", "1990-02-30", "0190", "90", "1990-4"},
		"yesNo":    {"maybe", "true"},
		"choice":   {"Yes", village},
	} {
		for _, value := range values {
			sent := Sent{Typed: Values{smokes: value}}
			if wrong := Check([]setup.Field{field(kind)}, nil, &sent); !slices.Equal(wrong, []string{smokes}) {
				t.Errorf("%s: accepted %.30q", kind, value)
			}
			// One that is there already never stops another correction.
			if wrong := Check([]setup.Field{field(kind)}, Values{smokes: value}, &sent); wrong != nil {
				t.Errorf("%s: refused %.30q, which was there before", kind, value)
			}
		}
	}
	sent := Sent{Typed: Values{village: "x"}}
	if wrong := Check([]setup.Field{field("text")}, nil, &sent); len(wrong) != 1 {
		t.Error("kept an answer to an unknown question")
	}
}

func TestRequired(t *testing.T) {
	needed, hidden := field("text"), field("text")
	needed.Required, hidden.Required, hidden.Hidden = true, true, true
	fields := []setup.Field{needed}
	for _, c := range []struct {
		now, typed Values
		missing    int
	}{{nil, nil, 1}, {Values{smokes: "x"}, nil, 0}, {nil, Values{smokes: "x"}, 0}, {Values{smokes: "x"}, Values{smokes: ""}, 1}} {
		if got := Unanswered(fields, c.now, c.typed); len(got) != c.missing {
			t.Errorf("%+v: missing %v", c, got)
		}
	}
	if got := Unanswered([]setup.Field{hidden, {ID: "phone", Required: true}}, nil, nil); len(got) != 0 {
		t.Errorf("missing %v", got)
	}
}

// What was read, tried, typed and is there now, for one answer.
func TestTwoPeople(t *testing.T) {
	for what, c := range map[string]struct {
		read, now, typed string
		tried            []string
		want             string
	}{
		"nothing typed":                         {"a", "b", "a", nil, "b"},
		"typed":                                 {"a", "a", "b", nil, "b"},
		"removed":                               {"a", "a", "", nil, ""},
		"both typed the same":                   {"a", "b", "b", nil, "b"},
		"a colleague was faster":                {"a", "c", "b", nil, "ask"},
		"a colleague removed it":                {"a", "", "b", nil, "ask"},
		"lost, but it had arrived":              {"a", "b", "b", []string{"b"}, "b"},
		"lost, then corrected":                  {"a", "b", "c", []string{"b"}, "c"},
		"lost, then typed as before":            {"a", "b", "a", []string{"b"}, "a"},
		"lost, then a colleague changed it":     {"a", "d", "c", []string{"b"}, "ask"},
		"lost and never arrived, then the same": {"", "", "b", []string{"b"}, "b"},
	} {
		e := enginetest.Start(t)
		form := setup.Form{Fields: []setup.Field{field("text")}}
		about := About{Patient: "p1"}
		if _, err := Save(t.Context(), e.Client, "", about, form, Sent{Typed: Values{smokes: c.now}}); err != nil {
			t.Fatal(err)
		}
		sent := Sent{Read: Values{smokes: c.read}, Typed: Values{smokes: c.typed}}
		for _, value := range c.tried {
			sent.Tried = append(sent.Tried, Values{smokes: value})
		}
		record, err := Save(t.Context(), e.Client, "", about, form, sent)
		got := ValuesIn(record)[smokes]
		if errors.Is(err, fhir.ErrChanged) {
			got = "ask"
		} else if err != nil {
			t.Fatal(err)
		}
		if got != c.want {
			t.Errorf("%s: got %q, want %q", what, got, c.want)
		}
		saves := len(e.Saves)
		if _, err := Save(t.Context(), e.Client, "", about, form, sent); err == nil && len(e.Saves) != saves && c.want != "ask" {
			// Pressing Save once more after the same form does nothing, unless it was put back to what it was.
			t.Errorf("%s: saved twice", what)
		}
	}
}

// Two people answer different questions in the same moment.
func TestBothStay(t *testing.T) {
	form := setup.Form{Fields: []setup.Field{field("text"), {ID: village, Kind: "text", Label: setup.Words{"en": "Village"}}}}
	about := About{Patient: "p1"}
	e := enginetest.Start(t)
	if _, err := Save(t.Context(), e.Client, "", about, form, Sent{Typed: Values{smokes: "x"}}); err != nil {
		t.Fatal(err)
	}
	e.Before = func(method, _ string) int {
		if method != http.MethodPut {
			return 0
		}
		e.Before = nil
		if _, err := Save(context.Background(), e.Client, "", about, form, Sent{Typed: Values{village: "Hill"}}); err != nil {
			t.Error(err)
		}
		return 0
	}
	record, err := Save(t.Context(), e.Client, "", about, form, Sent{Read: Values{smokes: "x"}, Typed: Values{smokes: "y"}})
	if err != nil || !reflect.DeepEqual(ValuesIn(record), Values{smokes: "y", village: "Hill"}) {
		t.Errorf("got %v, %v", ValuesIn(record), err)
	}
}

func TestOldAnswersStay(t *testing.T) {
	e := enginetest.Start(t)
	about := About{Patient: "p1"}
	old := setup.Form{Fields: []setup.Field{field("choice")}}
	if _, err := Save(t.Context(), e.Client, "", about, old, Sent{Typed: Values{smokes: yes}}); err != nil {
		t.Fatal(err)
	}
	key := "QuestionnaireResponse/" + about.recordID()
	record := e.Records[key]
	record["identifier"] = map[string]any{"value": "77"} // of another program
	now := setup.Form{Fields: []setup.Field{{ID: village, Kind: "text", Label: setup.Words{"en": "Village"}}}}
	saved, err := Save(t.Context(), e.Client, "", about, now, Sent{Typed: Values{village: "Hill"}})
	if err != nil {
		t.Fatal(err)
	}
	if a := In(saved); len(a) != 2 || a[0].Choice["en"] != "Yes" || a[0].Question["en"] != "Smokes?" || saved["identifier"] == nil {
		t.Errorf("got %+v", saved)
	}
	e.Records[key]["subject"] = map[string]any{"reference": "Patient/p2"}
	if _, err := Read(t.Context(), e.Client, "", about); err == nil {
		t.Error("showed the answers of somebody else")
	}
}

const visitForm = `{"vitals":[{"id":"weight","required":true},{"id":"bloodPressure","required":true},{"id":"pulse","hidden":true}],"fields":[{"id":"` + smokes + `","kind":"text","label":{"en":"Smokes?"},"required":true}]}`

func visit(t *testing.T) *enginetest.Engine {
	e := enginetest.Start(t)
	e.Put(enginetest.Setup("visit-form", visitForm))
	e.Put(fhir.Record{"resourceType": "Encounter", "id": "v1", "status": "in-progress", "subject": map[string]any{"reference": "Patient/p1"}})
	return e
}

func put(e *enginetest.Engine, body string) (string, error) {
	r := httptest.NewRequest("PUT", "/", strings.NewReader(body))
	r.SetPathValue("id", "v1")
	answer, err := (&inVisit{e.Client}).save(r, server.Session{})
	text, _ := json.Marshal(answer)
	return string(text), err
}

func TestInAVisit(t *testing.T) {
	e := visit(t)
	if _, err := put(e, `{"form":"1","answers":{"`+smokes+`":"a lot"}}`); err != nil {
		t.Fatal(err)
	}
	record := e.Records["QuestionnaireResponse/"+About{Visit: "v1"}.recordID()]
	if reference(record, "encounter") != "Encounter/v1" || reference(record, "subject") != "Patient/p1" {
		t.Errorf("got %v", record)
	}
	for body, want := range map[string]string{
		`{"form":"1","answers":{"` + village + `":"x"}}`:                       "invalid",
		`{"form":"0","answers":{"` + village + `":"x"}}`:                       "form_changed",
		`{"form":"1","answers":{"` + smokes + `":"never"},"read":{}}`:          fhir.ErrChanged.Error(),
		`{"form":"1","answers":{"` + smokes + `":"a lot"},"read":{},"more":1}`: "bad_request",
	} {
		if _, err := put(e, body); err == nil || err.Error() != want {
			t.Errorf("%s: got %v, want %s", body, err, want)
		}
	}
	e.Records["Encounter/v1"]["status"] = "finished"
	if _, err := put(e, `{"form":"1","answers":{"`+smokes+`":"a lot"}}`); err != nil {
		t.Errorf("repeating a save after the end: %v", err)
	}
	if _, err := put(e, `{"form":"1","answers":{"`+smokes+`":"never"},"read":{"`+smokes+`":"a lot"}}`); !errors.Is(err, fhir.ErrChanged) {
		t.Errorf("changed a finished visit: %v", err)
	}
}

func TestMissingInVisit(t *testing.T) {
	e := visit(t)
	missing := func(vitals, fields []string) {
		t.Helper()
		got, err := MissingInVisit(t.Context(), e.Client, "", "v1")
		if err != nil || !reflect.DeepEqual(got, Missing{vitals, fields}) {
			t.Errorf("got %v, %v, want %v and %v", got, err, vitals, fields)
		}
	}
	missing([]string{"weight", "bloodPressure"}, []string{smokes})
	code := func(code string) map[string]any {
		return map[string]any{"coding": []any{map[string]any{"system": "http://loinc.org", "code": code}}}
	}
	value := map[string]any{"value": 70}
	e.Put(fhir.Record{"resourceType": "Observation", "id": "o1", "status": "entered-in-error", "code": code("29463-7"), "valueQuantity": value})
	missing([]string{"weight", "bloodPressure"}, []string{smokes})
	e.Put(fhir.Record{"resourceType": "Observation", "id": "o2", "status": "final", "code": code("29463-7"), "valueQuantity": value})
	e.Put(fhir.Record{"resourceType": "Observation", "id": "o3", "status": "final", "code": code("85354-9"), "component": []any{
		map[string]any{"code": code("8480-6"), "valueQuantity": value}, map[string]any{"code": code("8462-4"), "valueQuantity": value}}})
	missing([]string{}, []string{smokes})
	if _, err := put(e, `{"form":"1","answers":{"`+smokes+`":"a lot"}}`); err != nil {
		t.Fatal(err)
	}
	missing([]string{}, []string{})
	e.Before = func(string, string) int { return http.StatusServiceUnavailable }
	if _, err := MissingInVisit(t.Context(), e.Client, "", "v1"); err == nil {
		t.Error("nobody knows, but it says that nothing is missing")
	}
	delete(e.Records, "Questionnaire/clinic-visit-form")
	e.Before = nil
	missing([]string{}, []string{})
}
