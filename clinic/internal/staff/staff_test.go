package staff

import (
	"net/http"
	"strings"
	"testing"

	"github.com/openfmr/openfmr-apps/clinic/internal/enginetest"
	"github.com/openfmr/openfmr-apps/kit/fhir"
	"github.com/openfmr/openfmr-apps/kit/server"
)

// The table that the maintainer decided on 2026-12-29, written out once more, so that a change of the
// rights needs a change here too.
func TestRightsAreThoseOfTheTable(t *testing.T) {
	want := map[string]string{
		"staff":         "Patient:save Appointment:save Schedule:save Encounter:save Observation:- ClinicalImpression:- Condition:- QuestionnaireResponse:- AllergyIntolerance:look MedicationRequest:- Practitioner:look Questionnaire:look PlanDefinition:look Basic:look",
		"nurse":         "Patient:save Appointment:save Schedule:save Encounter:save Observation:save ClinicalImpression:save Condition:save QuestionnaireResponse:save AllergyIntolerance:save MedicationRequest:look Practitioner:look Questionnaire:look PlanDefinition:look Basic:look",
		"doctor":        "Patient:save Appointment:save Schedule:save Encounter:save Observation:save ClinicalImpression:save Condition:save QuestionnaireResponse:save AllergyIntolerance:save MedicationRequest:save Practitioner:look Questionnaire:look PlanDefinition:look Basic:look",
		"administrator": "Patient:save Appointment:save Schedule:save Encounter:save Observation:look ClinicalImpression:look Condition:look QuestionnaireResponse:look AllergyIntolerance:look MedicationRequest:look Practitioner:save Questionnaire:save PlanDefinition:save Basic:save",
	}
	for role, row := range want {
		s := server.Session{Rights: Rights("system", role)}
		for _, cell := range strings.Fields(row) {
			kind, may, _ := strings.Cut(cell, ":")
			got := "-"
			if s.May("rs", kind) {
				got = "look"
			}
			if s.May("crus", kind) {
				got = "save"
			}
			if got != may || s.May("d", kind) || may == "-" && (s.May("r", kind) || s.May("s", kind) || s.May("c", kind) || s.May("u", kind)) {
				t.Errorf("%s, %s: got %s, want %s", role, kind, got, may)
			}
		}
		if s.May("r", "AuditEvent") {
			t.Errorf("%s may read what is not in the table", role)
		}
	}
}

func TestRightsAddUp(t *testing.T) {
	both := server.Session{Rights: Rights("user", "administrator", "doctor")}
	if !both.May("crus", "MedicationRequest") || !both.May("crus", "Basic") || !strings.HasPrefix(both.Rights, "user/") {
		t.Errorf("got %s", both.Rights)
	}
	if got := Rights("system", "cleaner"); got != "" {
		t.Errorf("an unknown role got %s", got)
	}
}

func TestWhoFindsOnlyThePerson(t *testing.T) {
	const issuer = "https://login.example.org"
	login := func(system, value string) []any { return []any{map[string]any{"system": system, "value": value}} }
	e := enginetest.Start(t)
	who := func(subject string) string {
		id, name, err := Who(e.Client)(t.Context(), server.Session{Person: server.Person{Issuer: issuer, Subject: subject}})
		if err != nil {
			t.Fatal(err)
		}
		return id + " " + name
	}
	for id, of := range map[string]fhir.Record{
		"a": {"name": []any{map[string]any{"text": "Asha"}}, "identifier": login(issuer, "1")},
		"b": {"active": false, "identifier": login(issuer, "2")},
		"c": {"identifier": login("https://other.example.org", "3")},
		"d": {"identifier": login(issuer, "4")},
		"e": {"identifier": login(issuer, "4")},
	} {
		of["resourceType"], of["id"] = "Practitioner", id
		e.Put(of)
	}
	for subject, want := range map[string]string{"1": "a Asha", "2": " ", "3": " ", "4": " ", "5": " ", "": " "} {
		if got := who(subject); got != want {
			t.Errorf("%q: got %q, want %q", subject, got, want)
		}
	}
	people, err := all(t.Context(), e.Client, "")
	if err != nil || len(people) != 4 {
		t.Errorf("got %v, %v", people, err)
	}
	e.Before = func(string, string) int { return http.StatusServiceUnavailable }
	if _, _, err := Who(e.Client)(t.Context(), server.Session{Person: server.Person{Issuer: issuer, Subject: "1"}}); err == nil {
		t.Error("an engine that doesn't answer looked like nobody")
	}
}
