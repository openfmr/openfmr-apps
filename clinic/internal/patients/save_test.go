package patients

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"testing"

	"github.com/openfmr/openfmr-apps/clinic/internal/enginetest"
	"github.com/openfmr/openfmr-apps/clinic/internal/forms"
	"github.com/openfmr/openfmr-apps/clinic/internal/setup"
	"github.com/openfmr/openfmr-apps/kit/fhir"
	"github.com/openfmr/openfmr-apps/kit/server"
)

const (
	patientID = "aaaaaaaa-1111-4111-8111-111111111111"
	smokes    = "11111111-1111-4111-8111-111111111111"
	village   = "22222222-2222-4222-8222-222222222222"
	ownForm   = `{"fields":[{"id":"givenName"},{"id":"phone","required":true},{"id":"` + smokes + `","kind":"yesNo","label":{"en":"Smokes?"},"required":true},{"id":"` + village + `","kind":"text","label":{"en":"Village"}}]}`
)

func desk(t *testing.T) (*enginetest.Engine, func(string) (Patient, error)) {
	e := enginetest.Start(t)
	e.Put(enginetest.Setup("patient-form", ownForm))
	return e, func(body string) (Patient, error) {
		var f Form
		if err := json.Unmarshal([]byte(body), &f); err != nil {
			t.Fatal(err)
		}
		answer, err := save(t.Context(), e.Client, "", patientID, f)
		p, _ := answer.(Patient)
		return p, err
	}
}

func count(e *enginetest.Engine, kind string) (n int) {
	for key := range e.Records {
		if strings.HasPrefix(key, kind+"/") {
			n++
		}
	}
	return n
}

const whole = `{"form":"1","givenName":"Asha","phone":"1","answers":{"` + smokes + `":"no","` + village + `":"Hill"}}`

func TestTheServerRequiresToo(t *testing.T) {
	e, send := desk(t)
	for body, want := range map[string]string{
		`{"form":"1","givenName":"Asha","answers":{"` + smokes + `":"no"}}`:                     "invalid phone",
		`{"form":"1","givenName":"Asha","phone":" ","answers":{"` + smokes + `":"no"}}`:         "invalid phone",
		`{"form":"1","givenName":"Asha","phone":"1"}`:                                           "invalid " + smokes,
		`{"givenName":"Asha","phone":"1"}`:                                                      "invalid " + smokes, // a screen that doesn't say which form
		`{"form":"1","givenName":"Asha","phone":"1","answers":{"` + smokes + `":"perhaps"}}`:    "invalid " + smokes,
		`{"form":"1","phone":"1","answers":{"` + smokes + `":"no"}}`:                            "invalid givenName",
		`{"form":"","givenName":"Asha","phone":"1"}`:                                            "form_changed",
		`{"form":"1","givenName":"Asha","phone":"1","answers":{"` + smokes + `":"no","x":"y"}}`: "invalid x",
	} {
		_, err := send(body)
		var problem *server.Problem
		got := ""
		if errors.As(err, &problem) {
			if got = problem.Code; len(problem.Fields) > 0 {
				got += " " + problem.Fields[0].Name
			}
		}
		if got != want {
			t.Errorf("%s: got %q (%v), want %q", body, got, err, want)
		}
	}
	if len(e.Saves) > 0 {
		t.Errorf("saved %v", e.Saves)
	}
	// An older form is good enough if it has all that is required now.
	if p, err := send(strings.Replace(whole, `"form":"1"`, `"form":"0"`, 1)); err != nil || p.Read.Answers[village] != "Hill" || len(p.Answers) != 2 {
		t.Errorf("got %+v, %v", p, err)
	}
	// Nobody knows what the clinic requires, so nothing is saved.
	saves := len(e.Saves)
	e.Before = func(_, key string) int {
		if strings.HasPrefix(key, "Questionnaire/") {
			return http.StatusServiceUnavailable
		}
		return 0
	}
	if _, err := send(whole); !errors.Is(err, fhir.ErrUnreachable) || len(e.Saves) != saves {
		t.Errorf("got %v", err)
	}
}

// The patient and the answers are one record, so there is no half of it. After a lost answer the form
// is sent again, maybe corrected.
func TestTheAnswerToASaveIsLost(t *testing.T) {
	for _, typed := range []string{"no", "yes"} {
		e, send := desk(t)
		e.LoseAnswer = "Patient"
		if _, err := send(whole); !errors.Is(err, fhir.ErrUnreachable) {
			t.Fatalf("got %v", err)
		}
		tried := strings.Replace(whole, `"form":"1",`, "", 1)
		p, err := send(`{"tried":[` + tried + `],` + strings.Replace(whole, `:"no"`, `:"`+typed+`"`, 1)[1:])
		if err != nil || p.Read.Answers[smokes] != typed || p.Read.Answers[village] != "Hill" {
			t.Errorf("%s: got %+v, %v", typed, p, err)
		}
		if want := map[string]string{"no": "1", "yes": "2"}[typed]; p.Version != want || count(e, "Patient") != 1 || count(e, "QuestionnaireResponse") != 0 {
			t.Errorf("%s: version %s, saved %v", typed, p.Version, e.Saves)
		}
	}
}

func TestAColleagueChangesAnAnswer(t *testing.T) {
	e, send := desk(t)
	p, err := send(whole)
	if err != nil {
		t.Fatal(err)
	}
	form := func(family, answers string) string {
		read, _ := json.Marshal(p.Read)
		return `{"form":"1","version":"1","familyName":"` + family + `","read":` + string(read) + `,"answers":` + answers + `}`
	}
	if _, err := send(form("", `{"`+village+`":"Lake"}`)); err != nil {
		t.Fatal(err)
	}
	saves := len(e.Saves)
	mine := form("Rai", `{"`+village+`":"Sea"}`)
	if _, err := send(mine); !errors.Is(err, fhir.ErrChanged) || len(e.Saves) != saves {
		t.Errorf("got %v, saved %v", err, e.Saves[saves:])
	}
	var f Form
	_ = json.Unmarshal([]byte(mine), &f)
	record, before, err := both(t.Context(), e.Client, "", patientID)
	if err != nil {
		t.Fatal(err)
	}
	c := compare(record, forms.Of(record, before.answers), f)
	if c.Read.Answers[village] != "Lake" || c.Typed.Answers[village] != "Sea" || c.Typed.Answers[smokes] != "no" || c.Typed.FamilyName != "Rai" {
		t.Errorf("got %+v", c)
	}
	next := Form{Version: c.Version, Read: &c.Read, Fields: Fields{FamilyName: &c.Typed.FamilyName, Answers: c.Typed.Answers}}
	if _, err := save(t.Context(), e.Client, "", patientID, next); err != nil {
		t.Errorf("asked twice: %v", err)
	}
	// Another answer than the colleague's needs no question.
	if _, err := send(form("Rai", `{"`+smokes+`":"yes"}`)); err != nil {
		t.Errorf("another answer: %v", err)
	}
}

// old is a record with answers as this app kept them before S3.
func old(e *enginetest.Engine, answers string) {
	record, err := forms.Save(context.Background(), e.Client, "", forms.About{Patient: patientID},
		setup.Form{Fields: []setup.Field{{ID: village, Kind: "text"}, {ID: smokes, Kind: "yesNo"}}}, forms.Sent{Typed: forms.Values{village: answers, smokes: "yes"}})
	if err != nil || record == nil {
		panic(err)
	}
}

func TestAnswersFromBeforeMoveIntoThePatient(t *testing.T) {
	e, send := desk(t)
	e.Put(fhir.Record{"resourceType": "Patient", "id": patientID, "name": []any{map[string]any{"given": []any{"Asha"}}}, "contained": []any{map[string]any{"resourceType": "Organization", "id": "x"}}})
	old(e, "Hill")
	answer, err := show(t.Context(), e.Client, "", patientID)
	if p, _ := answer.(Patient); err != nil || p.Read.Answers[village] != "Hill" || p.Read.Answers[smokes] != "yes" {
		t.Fatalf("got %+v, %v", answer, err)
	}
	read := `"form":"1","version":"1","read":{"givenName":"Asha","answers":{"` + smokes + `":"yes","` + village + `":"Hill"}}`
	p, err := send(`{` + read + `,"phone":"1","answers":{"` + village + `":""}}`)
	if err != nil || p.Read.Answers[village] != "" || p.Read.Answers[smokes] != "yes" {
		t.Fatalf("got %+v, %v", p, err)
	}
	// What was removed stays removed, although the old record still has it.
	answer, _ = show(t.Context(), e.Client, "", patientID)
	if p := answer.(Patient); p.Read.Answers[village] != "" || p.Read.Answers[smokes] != "yes" {
		t.Errorf("it came back: %+v", p)
	}
	if all := e.Records["Patient/"+patientID]["contained"].([]any); len(all) != 2 {
		t.Errorf("another program's part is gone: %v", all)
	}
}

// Reception may not read answers given in a visit, and so not the old ones either.
func TestReceptionAnswersTheClinicsQuestions(t *testing.T) {
	e, send := desk(t)
	old(e, "Hill")
	e.Before = func(_, key string) int {
		if strings.HasPrefix(key, "QuestionnaireResponse") {
			return http.StatusForbidden
		}
		return 0
	}
	p, err := send(`{"form":"1","givenName":"Asha","phone":"1","answers":{"` + smokes + `":"no"}}`)
	if err != nil || p.Read.Answers[smokes] != "no" || p.Read.Answers[village] != "" {
		t.Fatalf("got %+v, %v", p, err)
	}
	// Somebody who may see the old ones is shown both, the newer answer first.
	e.Before = nil
	answer, err := show(t.Context(), e.Client, "", patientID)
	if p, _ := answer.(Patient); err != nil || p.Read.Answers[smokes] != "no" || p.Read.Answers[village] != "Hill" {
		t.Errorf("got %+v, %v", answer, err)
	}
}

func TestAnAnswerInTheSameMomentIsNotLost(t *testing.T) {
	e, send := desk(t)
	p, err := send(whole)
	if err != nil {
		t.Fatal(err)
	}
	read, _ := json.Marshal(p.Read)
	first := true
	e.Before = func(method, key string) int {
		if first && method == http.MethodPut && key == "Patient/"+patientID {
			first = false
			var f Form
			_ = json.Unmarshal([]byte(`{"form":"1","version":"1","read":`+string(read)+`,"answers":{"`+village+`":"Lake"}}`), &f)
			if _, err := save(t.Context(), e.Client, "", patientID, f); err != nil {
				t.Error(err)
			}
		}
		return 0
	}
	p, err = send(`{"form":"1","version":"1","read":` + string(read) + `,"answers":{"` + smokes + `":"yes"}}`)
	if err != nil || p.Read.Answers[village] != "Lake" || p.Read.Answers[smokes] != "yes" {
		t.Errorf("got %+v, %v", p, err)
	}
}
