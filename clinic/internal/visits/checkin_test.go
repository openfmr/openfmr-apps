package visits

import (
	"errors"
	"net/http"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/openfmr/openfmr-apps/clinic/internal/enginetest"
	"github.com/openfmr/openfmr-apps/clinic/internal/staff"
	"github.com/openfmr/openfmr-apps/kit/fhir"
	"github.com/openfmr/openfmr-apps/kit/server"
)

func booked(t *testing.T, status string) (*enginetest.Engine, *visits) {
	e := enginetest.Start(t)
	e.Put(fhir.Record{"resourceType": "Appointment", "id": "a1", "status": status,
		"participant": []any{map[string]any{"actor": map[string]any{"reference": "Patient/p1"}}}})
	return e, &visits{e.Client, time.Now}
}

func arrival() fhir.Record { return fhir.Record{"resourceType": "Encounter", "status": "in-progress"} }

func TestCheckingInTwiceGivesOneVisit(t *testing.T) {
	e, v := booked(t, "booked")
	// Two people read the appointment before either of them saves.
	first, _, err := v.arriving(t.Context(), "", "a1", "p1")
	if err != nil {
		t.Fatal(err)
	}
	second, _, _ := v.arriving(t.Context(), "", "a1", "p1")
	for i, appointment := range []fhir.Record{first, second} {
		if visit, err := v.checkIn(t.Context(), "", appointment, arrival(), []string{"v1", "v2"}[i]); err != nil || visit != "v1" {
			t.Errorf("%d: got %s, %v", i, visit, err)
		}
	}
	if _, visit, err := v.arriving(t.Context(), "", "a1", "p1"); err != nil || visit != "v1" {
		t.Errorf("later: got %s, %v", visit, err)
	}
	if e.Records["Encounter/v2"] != nil || e.Records["Appointment/a1"]["status"] != "arrived" {
		t.Errorf("got %v", e.Records)
	}
}

func TestTheAnswerToACheckInIsLost(t *testing.T) {
	e, v := booked(t, "booked")
	e.LoseAnswer = "Encounter"
	appointment, _, _ := v.arriving(t.Context(), "", "a1", "p1")
	if visit, err := v.checkIn(t.Context(), "", appointment, arrival(), "v1"); err != nil || visit != "v1" {
		t.Errorf("got %s, %v", visit, err)
	}
	// Nothing arrived, so nobody is told that it did.
	e, v = booked(t, "booked")
	appointment, _, _ = v.arriving(t.Context(), "", "a1", "p1")
	e.Before = func(method, _ string) int {
		if method == http.MethodPost {
			return http.StatusBadGateway
		}
		return 0
	}
	if visit, err := v.checkIn(t.Context(), "", appointment, arrival(), "v1"); !errors.Is(err, fhir.ErrUnreachable) || visit != "" {
		t.Errorf("got %q, %v", visit, err)
	}
}

func TestAnAppointmentThatNobodyCanComeTo(t *testing.T) {
	_, v := booked(t, "booked")
	if _, _, err := v.arriving(t.Context(), "", "a1", "p2"); !errors.Is(err, notFound) {
		t.Errorf("another patient's: got %v", err)
	}
	for _, status := range []string{"cancelled", "noshow", "entered-in-error"} {
		_, v := booked(t, status)
		if _, _, err := v.arriving(t.Context(), "", "a1", "p1"); !errors.Is(err, changed) {
			t.Errorf("%s: got %v", status, err)
		}
	}
}

func TestWhatEachRoleSeesOfAVisit(t *testing.T) {
	for role, want := range map[string][]string{"staff": {"vitals", "notes", "diagnoses", "prescriptions", "answers"}, "nurse": nil, "doctor": nil, "administrator": nil} {
		include, refused := sees(server.Session{Rights: staff.Rights("system", role)})
		if !reflect.DeepEqual(refused, want) || (len(include) == 0) != (role == "staff") {
			t.Errorf("%s: asks for %v, refused %v", role, strings.Join(include, " "), refused)
		}
	}
	if _, refused := sees(server.Session{}); refused != nil {
		t.Error("rights that are not known hide something")
	}
}
