package patients

import (
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"testing"

	"github.com/openfmr/openfmr-apps/clinic/internal/enginetest"
	"github.com/openfmr/openfmr-apps/clinic/internal/forms"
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
	if p, err := send(strings.Replace(whole, `"form":"1"`, `"form":"0"`, 1)); err != nil || p.AnswersProblem != "" || p.Read.Answers[village] != "Hill" || len(p.Answers) != 2 {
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

// The patient is saved and the answers are not. The form goes on with what it got back.
func TestTheSecondSaveFails(t *testing.T) {
	for _, arrived := range []bool{false, true} {
		e, send := desk(t)
		down := true
		if arrived {
			e.LoseAnswer = "QuestionnaireResponse"
		} else {
			e.Before = func(method, key string) int {
				if down && method == http.MethodPut && strings.HasPrefix(key, "QuestionnaireResponse/") {
					return http.StatusServiceUnavailable
				}
				return 0
			}
		}
		p, err := send(whole)
		if err != nil || p.Version == "" || p.AnswersProblem != "engine_unreachable" || len(p.Read.Answers) != 0 {
			t.Fatalf("arrived %v: got %+v, %v", arrived, p, err)
		}
		again := func(typed string) string {
			read, _ := json.Marshal(p.Read)
			tried := strings.Replace(whole, `"form":"1",`, "", 1)
			return `{"version":"` + p.Version + `","read":` + string(read) + `,"tried":[` + tried + `],` + typed[1:]
		}
		// Repeating it whole works too, as after a lost answer.
		body := again(whole)
		if p2, err := send(body); !arrived && (err != nil || p2.AnswersProblem == "") {
			t.Errorf("still down: got %+v, %v", p2, err)
		}
		down = false
		p, err = send(strings.Replace(body, `"form":"1","givenName":"Asha","phone":"1","answers":{"`+smokes+`":"no"`, `"form":"1","givenName":"Asha","phone":"1","answers":{"`+smokes+`":"yes"`, 1))
		if err != nil || p.AnswersProblem != "" || p.Read.Answers[smokes] != "yes" || p.Read.Answers[village] != "Hill" {
			t.Errorf("arrived %v: got %+v, %v", arrived, p, err)
		}
		if p.Version != "1" || count(e, "Patient") != 1 || count(e, "QuestionnaireResponse") != 1 {
			t.Errorf("arrived %v: saved %v", arrived, e.Saves)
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
	record, answers, _, err := both(t.Context(), e.Client, "", patientID)
	if err != nil {
		t.Fatal(err)
	}
	c := compare(record, answers, f)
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

func TestWhoMayNotSeeAnswers(t *testing.T) {
	e, send := desk(t)
	if _, err := send(whole); err != nil {
		t.Fatal(err)
	}
	e.Before = func(_, key string) int {
		if strings.HasPrefix(key, "QuestionnaireResponse/") {
			return http.StatusForbidden
		}
		return 0
	}
	answer, err := show(t.Context(), e.Client, "", patientID)
	if p, _ := answer.(Patient); err != nil || p.Name != "Asha" || p.AnswersProblem != "not_allowed" || p.Answers == nil {
		t.Errorf("got %+v, %v", answer, err)
	}
	if p, err := send(`{"form":"1","version":"1","read":{"givenName":"Asha","phone":"1"},"phone":"2"}`); err != nil || p.Read.Phone != "2" {
		t.Errorf("a correction of the phone: got %+v, %v", p, err)
	}
	if p, err := send(`{"form":"1","version":"2","read":{"givenName":"Asha","phone":"2"},"answers":{"` + smokes + `":"yes"}}`); err != nil || p.AnswersProblem != "not_allowed" {
		t.Errorf("an answer: got %+v, %v", p, err)
	}
	if _, answers, _, _ := both(t.Context(), e.Client, "", patientID); forms.ValuesIn(answers)[smokes] != "" {
		t.Error("leaked an answer")
	}
}
