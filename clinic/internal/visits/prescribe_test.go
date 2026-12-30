package visits

import (
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/openfmr/openfmr-apps/clinic/internal/setup"
	"github.com/openfmr/openfmr-apps/kit/fhir"
	"github.com/openfmr/openfmr-apps/kit/server"
)

func (i *imitation) prescribing(body, visit, id string) (any, error) {
	r := httptest.NewRequestWithContext(i.Context(), "PUT", "/", strings.NewReader(body))
	r.SetPathValue("id", visit)
	r.SetPathValue("prescription", id)
	return i.prescribe(r, server.Session{Token: "t", UserName: "Doctor Example"})
}

func TestPrescriptionIsAPartOfItsStep(t *testing.T) {
	i := begin(t)
	i.must(i.prescribing(`{"medicine":"Paracetamol"}`, visitID, partID))
	visit := i.must(i.do(i.show, "", visitID, "")).(*Visit)
	if len(visit.Parts) != 1 || visit.Parts[0].Kind != "prescription" || visit.Parts[0].Step != "prescriptions" || visit.Parts[0].Text != "Paracetamol" || visit.Parts[0].By != "Doctor Example" {
		t.Errorf("%+v", visit.Parts)
	}
	if !visit.done(setup.Step{ID: "prescriptions", Parts: []string{"prescriptions"}}, nil) {
		t.Error("its step is not done")
	}
	// Nobody can change it as if it were a note.
	i.refuses("bad_request", i.savePart, `{"kind":"prescription","text":"Aspirin","version":"1"}`, visitID, partID)
	if _, err := i.prescribing(`{"medicine":"Paracetamol"}`, otherID, partID); err == nil || err.Error() != "not_found" {
		t.Errorf("it went into another visit: %v", err)
	}
	if _, err := i.prescribing(`{"medicine":"Paracetamol","step":"gone"}`, visitID, otherID); err == nil {
		t.Error("it went into a step that is not there")
	}
	i.records["Encounter/"+visitID]["status"] = "finished"
	if _, err := i.prescribing(`{"medicine":"Ibuprofen"}`, visitID, otherID); err == nil || err.Error() != "changed_by_someone_else" {
		t.Errorf("a finished visit got one: %v", err)
	}
}

func TestMostVisitsNeedNoMedicine(t *testing.T) {
	visit := &Visit{Parts: []Part{{ID: "n", Kind: "note", Step: "all"}}}
	all := setup.Step{ID: "all", Parts: []string{"notes", "prescriptions"}}
	alone := setup.Step{ID: "alone", Parts: []string{"prescriptions"}}
	visit.Workflow = &setup.VisitType{Steps: []setup.Step{all, alone}}
	if !visit.done(all, nil) || visit.done(alone, nil) {
		t.Error("prescriptions must keep a step waiting only if there is nothing else in it")
	}
}

func TestWhoSavedLast(t *testing.T) {
	i := begin(t)
	save := func(body, name string) Part {
		r := httptest.NewRequestWithContext(t.Context(), "PUT", "/", strings.NewReader(body))
		r.SetPathValue("id", visitID)
		r.SetPathValue("part", partID)
		return i.must(i.savePart(r, server.Session{Token: "t", UserName: name, Practitioner: "dr"})).(Part)
	}
	if p := save(`{"kind":"diagnosis","text":"Cold"}`, "Nurse Example"); p.By != "Nurse Example" {
		t.Errorf("%+v", p)
	}
	if p := save(`{"kind":"diagnosis","text":"Flu","version":"1"}`, "Doctor Example"); p.By != "Doctor Example" {
		t.Errorf("%+v", p)
	}
	recorder, _ := i.records["Condition/"+partID]["recorder"].(fhir.Record)
	if recorder["reference"] != "Practitioner/dr" {
		t.Errorf("%v", recorder)
	}
}
