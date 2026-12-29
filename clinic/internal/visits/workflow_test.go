package visits

import (
	"encoding/json"
	"errors"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"

	"github.com/openfmr/openfmr-apps/kit/fhir"
	"github.com/openfmr/openfmr-apps/kit/server"
)

const (
	newID      = "66666666-6666-4666-8666-666666666666"
	nurseFirst = `{"types":[{"id":"visit","names":{"en":"First visit"},"steps":[` +
		`{"id":"nurse","names":{"en":"Measuring"},"parts":["vitals"],"role":"nurse","required":true},` +
		`{"id":"doctor","parts":["notes","diagnoses"],"role":"doctor","after":["nurse"]}]}]}`
	oneStep  = `{"types":[{"id":"visit","steps":[{"id":"all","parts":["vitals","notes","diagnoses"]}]}]}`
	twoKinds = `{"types":[{"id":"first","names":{"en":"First visit"},"steps":[{"id":"all","parts":["notes"],"required":true}]},` +
		`{"id":"again","names":{"en":"Follow-up"},"steps":[{"id":"all","parts":["notes"]}]},` +
		`{"id":"old","hidden":true,"steps":[{"id":"all","parts":["notes"]}]}]}`
)

// use switches a workflow on.
func (i *imitation) use(setup string) {
	key := "PlanDefinition/clinic-workflow"
	record := fhir.Record{"resourceType": "PlanDefinition", "id": "clinic-workflow",
		"meta":      map[string]any{"versionId": strconv.Itoa(len(i.past[key]) + 1)},
		"extension": []any{map[string]any{"url": "https://openfmr.com/fhir/clinic-setup", "valueString": setup}}}
	i.records[key], i.past[key] = record, append(i.past[key], record)
}

func (i *imitation) visit(id string) *Visit {
	i.Helper()
	return i.must(i.do(i.show, "", id, "")).(*Visit)
}

func TestAVisitKeepsItsWorkflow(t *testing.T) {
	i := begin(t)
	i.use(nurseFirst)
	started := i.must(i.do(i.start, `{"patientId":"p1"}`, newID, "")).(*Visit)
	if started.Workflow == nil || len(started.Workflow.Steps) != 2 || text(i.records["Encounter/"+newID]["type"].([]any)[0].(map[string]any), "text") != "First visit" {
		t.Fatalf("got %+v", started)
	}
	i.use(oneStep)
	if now := i.visit(newID); now.Workflow == nil || len(now.Workflow.Steps) != 2 || now.WorkflowProblem != "" {
		t.Errorf("after a change: %+v", now)
	}
	i.refuses("invalid steps", i.finish, `{"version":"1"}`, newID, "")
	// One from before the clinic had a workflow goes on with the usual one.
	if old := i.visit(visitID); old.Workflow != nil || old.WorkflowProblem != "" || old.Skipped == nil {
		t.Errorf("an old visit: %+v", old)
	}
	i.must(i.do(i.finish, `{"version":"1"}`, visitID, ""))
}

func TestAWorkflowThatCannotBeReadIsSaidAndStopsNothing(t *testing.T) {
	i := begin(t)
	i.use(nurseFirst)
	i.must(i.do(i.start, `{"patientId":"p1"}`, newID, ""))
	i.refuse = "PlanDefinition"
	if now := i.visit(newID); now.Workflow != nil || now.WorkflowProblem != "not_allowed" {
		t.Errorf("got %+v", now)
	}
	i.refuse = ""
	i.past["PlanDefinition/clinic-workflow"] = nil
	if now := i.visit(newID); now.Workflow != nil || now.WorkflowProblem != "broken" {
		t.Errorf("got %+v", now)
	}
	if done := i.must(i.do(i.finish, `{"version":"1"}`, newID, "")).(*Visit); !done.Finished {
		t.Error("it can't be finished")
	}
}

func TestTheNextStepWaits(t *testing.T) {
	i := begin(t)
	i.use(nurseFirst)
	i.must(i.do(i.start, `{"patientId":"p1"}`, newID, ""))
	const note = `{"kind":"note","text":"Cough"}`
	i.refuses("invalid step", i.savePart, note, newID, partID)
	i.must(i.do(i.savePart, fever, newID, "77777777-7777-4777-8777-777777777777"))
	i.must(i.do(i.savePart, note, newID, partID))
	if done := i.must(i.do(i.finish, `{"version":"1"}`, newID, "")).(*Visit); !done.Finished {
		t.Error("not finished")
	}
}

func (i *imitation) skipAs(who server.Session, body string) (any, error) {
	r := httptest.NewRequestWithContext(i.Context(), "POST", "/", strings.NewReader(body))
	r.SetPathValue("id", newID)
	return i.skip(r, who)
}

func TestSkippingNeedsAReasonAndIsKept(t *testing.T) {
	i := begin(t)
	i.use(nurseFirst)
	i.must(i.do(i.start, `{"patientId":"p1"}`, newID, ""))
	i.records["Encounter/"+newID]["extension"] = append(i.records["Encounter/"+newID]["extension"].([]any), map[string]any{"url": "https://other.example", "valueString": "stays"})
	for body, want := range map[string]string{
		`{"step":"nurse","version":"1"}`:                                             "invalid reason",
		`{"step":"nurse","version":"1","reason":" \n "}`:                             "invalid reason",
		`{"step":"nurse","version":"1","reason":"a\u0007"}`:                          "invalid reason",
		`{"step":"nurse","version":"1","reason":"` + strings.Repeat("a", 501) + `"}`: "invalid reason",
		`{"step":"nurse","reason":"No cuff"}`:                                        "bad_request",
		`{"step":"nurse","version":"9","reason":"No cuff"}`:                          "changed_by_someone_else",
		`{"step":"desk","version":"1","reason":"No cuff"}`:                           "not_found",
	} {
		i.refuses(want, i.skip, body, newID, "")
	}
	const skip = `{"step":"nurse","version":"1","reason":" Thermometer broken "}`
	who := server.Session{Token: "t", UserName: "Nila", Role: "doctor"}
	i.saves, i.loseAnswer = 0, true
	if _, err := i.skipAs(who, skip); !errors.Is(err, fhir.ErrUnreachable) {
		t.Fatalf("got %v", err)
	}
	visit := i.must(i.skipAs(who, skip)).(*Visit)
	got, _ := json.Marshal(visit.Skipped)
	if want := `[{"step":"nurse","name":"Measuring","parts":["vitals"],"reason":"Thermometer broken","by":"Nila","role":"doctor","at":"2026-03-02T05:00:00Z"}]`; string(got) != want || i.saves != 1 {
		t.Errorf("%d saves, got %s", i.saves, got)
	}
	i.refuses("changed_by_someone_else", i.skip, `{"step":"nurse","version":"1","reason":"Another reason"}`, newID, "")
	i.refuses("changed_by_someone_else", i.skip, `{"step":"nurse","version":"2","reason":"Another reason"}`, newID, "")
	i.must(i.do(i.savePart, `{"kind":"note","text":"Cough"}`, newID, partID)) // the next step waits no more
	// Someone who still sees the visit from before can't finish over it.
	i.refuses("changed_by_someone_else", i.finish, `{"version":"1"}`, newID, "")
	done := i.must(i.do(i.finish, `{"version":"2"}`, newID, "")).(*Visit)
	if !done.Finished || len(done.Skipped) != 1 || len(extensions(i.records["Encounter/"+newID], "https://other.example")) != 1 {
		t.Errorf("got %+v", done)
	}
	i.refuses("changed_by_someone_else", i.skip, `{"step":"doctor","version":"3","reason":"Late"}`, newID, "")
}

func TestTheRestOfAStepCanBeSkipped(t *testing.T) {
	i := begin(t)
	i.must(i.do(i.start, `{"patientId":"p1"}`, newID, "")) // also in the usual workflow
	i.must(i.do(i.savePart, fever, newID, partID))
	visit := i.must(i.do(i.skip, `{"step":"vitals","version":"1","reason":"No cuff"}`, newID, "")).(*Visit)
	if len(visit.Skipped) != 1 || len(visit.Parts) != 1 || visit.Skipped[0].By != "" {
		t.Errorf("got %+v", visit)
	}
}

func TestKindsOfVisit(t *testing.T) {
	i := begin(t)
	i.refuses("changed_by_someone_else", i.start, `{"patientId":"p1","type":"first"}`, newID, "")
	i.use(twoKinds)
	i.refuses("invalid type", i.start, `{"patientId":"p1"}`, newID, "")
	i.refuses("changed_by_someone_else", i.start, `{"patientId":"p1","type":"old"}`, newID, "")
	i.refuses("changed_by_someone_else", i.start, `{"patientId":"p1","type":"gone"}`, newID, "")
	if visit := i.must(i.do(i.start, `{"patientId":"p1","type":"again"}`, newID, "")).(*Visit); visit.Workflow.ID != "again" {
		t.Errorf("got %+v", visit.Workflow)
	}
	i.saves = 0
	i.refuses("changed_by_someone_else", i.start, `{"patientId":"p1","type":"first"}`, newID, "") // it is there as another kind
	i.use(oneStep)
	i.must(i.do(i.start, `{"patientId":"p1","type":"again"}`, newID, "")) // only the answer was lost
	if i.saves != 0 {
		t.Error("starting again saved again")
	}
}
