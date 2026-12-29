package visits

import (
	"encoding/json"
	"errors"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"

	"github.com/openfmr/openfmr-apps/clinic/internal/setup"
	"github.com/openfmr/openfmr-apps/kit/fhir"
	"github.com/openfmr/openfmr-apps/kit/server"
)

const (
	newID      = "66666666-6666-4666-8666-666666666666"
	nurseFirst = `{"types":[{"id":"visit","names":{"ar":"زيارة أولى","en":"First visit"},"steps":[` +
		`{"id":"nurse","names":{"ar":"القياس","en":"Measuring"},"parts":["vitals"],"role":"nurse","required":true},` +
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
	started := i.must(i.do(i.start, `{"patientId":"p1","language":"en"}`, newID, "")).(*Visit)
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

func TestAVisitNeedsTheSetupOnlyToStart(t *testing.T) {
	i := begin(t)
	i.use(nurseFirst)
	i.must(i.do(i.start, `{"patientId":"p1"}`, newID, ""))
	// Someone who may not read the setup, after its older versions are gone too.
	i.refuse, i.past["PlanDefinition/clinic-workflow"] = "PlanDefinition", nil
	if now := i.visit(newID); now.Workflow == nil || now.WorkflowProblem != "" {
		t.Errorf("got %+v", now)
	}
	i.refuses("invalid steps", i.finish, `{"version":"1"}`, newID, "")
	i.refuses("invalid step", i.savePart, `{"kind":"note","text":"Cough"}`, newID, partID)
}

func TestAVisitThatStartedWithoutTheClinicsStepsSaysSo(t *testing.T) {
	for problem, prepare := range map[string]func(*imitation){
		"not_allowed": func(i *imitation) { i.use(nurseFirst); i.refuse = "PlanDefinition" },
		"broken":      func(i *imitation) { i.use(`{"types":[]}`) },
	} {
		i := begin(t)
		prepare(i)
		i.must(i.do(i.start, `{"patientId":"p1"}`, newID, ""))
		i.refuse = ""
		i.use(nurseFirst) // repaired, but this visit goes on as it began
		if now := i.visit(newID); now.Workflow != nil || now.WorkflowProblem != problem {
			t.Errorf("%s: got %+v", problem, now)
		}
		if done := i.must(i.do(i.finish, `{"version":"1"}`, newID, "")).(*Visit); !done.Finished {
			t.Errorf("%s: it can't be finished", problem)
		}
	}
}

func TestAVisitWithDamagedStepsOpensAndCanBeFinished(t *testing.T) {
	for name, c := range map[string]struct {
		damage  func(map[string]any)
		problem string
	}{
		"a version that is no number": {func(e map[string]any) {
			extensions(e, "workflow")[0]["valueReference"] = map[string]any{"reference": "PlanDefinition/clinic-workflow/_history/x.1"}
		}, ""},
		"a copy that is no setup": {func(e map[string]any) { extensions(e, "copy")[0]["valueString"] = `{"id":"visit","steps":[]}` }, "broken"},
		"no copy":                 {func(e map[string]any) { e["extension"] = []any{value("type", "valueCode", "visit")} }, "broken"},
	} {
		i := begin(t)
		i.use(nurseFirst)
		i.must(i.do(i.start, `{"patientId":"p1"}`, newID, ""))
		i.must(i.do(i.savePart, fever, newID, partID))
		c.damage(extensions(i.records["Encounter/"+newID], workflowPart)[0])
		if now := i.visit(newID); now.WorkflowProblem != c.problem || len(now.Parts) != 1 {
			t.Errorf("%s: got %+v", name, now)
		}
		if done := i.must(i.do(i.finish, `{"version":"1"}`, newID, "")).(*Visit); !done.Finished {
			t.Errorf("%s: it can't be finished", name)
		}
	}
}

func TestWhatIsKeptInTheRecord(t *testing.T) {
	i := begin(t)
	i.use(`{"types":[{"id":"v","names":{"ar":"زيارة","en":"Visit"},"steps":[{"id":"n","names":{"ar":"ملاحظة","en":"Note"},"parts":["notes"],"required":true}]}]}`)
	i.must(i.do(i.start, `{"patientId":"p1","language":"en"}`, newID, ""))
	i.must(i.do(i.skip, `{"step":"n","version":"1","reason":"No time"}`, newID, ""))
	record := i.records["Encounter/"+newID]
	words := func(ar, en string) string {
		return `[{"extension":[{"url":"lang","valueCode":"ar"},{"url":"content","valueString":"` + ar + `"}],"url":"http://hl7.org/fhir/StructureDefinition/translation"},` +
			`{"extension":[{"url":"lang","valueCode":"en"},{"url":"content","valueString":"` + en + `"}],"url":"http://hl7.org/fhir/StructureDefinition/translation"}]`
	}
	for _, c := range []struct {
		of   any
		want string
	}{
		{record["type"], `[{"_text":{"extension":` + words("زيارة", "Visit") + `},"text":"Visit"}]`},
		{record["extension"], `[{"extension":[{"url":"workflow","valueReference":{"reference":"PlanDefinition/clinic-workflow/_history/1"}},{"url":"type","valueCode":"v"},` +
			`{"url":"copy","valueString":"{\"id\":\"v\",\"names\":{\"ar\":\"زيارة\",\"en\":\"Visit\"},\"steps\":[{\"id\":\"n\",\"names\":{\"ar\":\"ملاحظة\",\"en\":\"Note\"},\"parts\":[\"notes\"],\"required\":true}]}"}],` +
			`"url":"https://openfmr.com/fhir/clinic-visit-workflow"},` +
			`{"extension":[{"url":"step","valueCode":"n"},{"url":"reason","valueString":"No time"},{"url":"at","valueDateTime":"2026-03-02T05:00:00Z"},` +
			`{"extension":` + words("ملاحظة", "Note") + `,"url":"name"},{"url":"part","valueCode":"notes"}],"url":"https://openfmr.com/fhir/clinic-skipped-step"}]`},
	} {
		if got, _ := json.Marshal(c.of); string(got) != c.want {
			t.Errorf("got  %s\nwant %s", got, c.want)
		}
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

const twoNotes = `{"types":[{"id":"visit","steps":[{"id":"nurse","names":{"en":"Nurse"},"parts":["vitals","notes"],"required":true},` +
	`{"id":"doctor","names":{"en":"Doctor"},"parts":["notes","diagnoses"]}]}]}`

func TestANoteBelongsToTheStepItWasWrittenIn(t *testing.T) {
	const second = "88888888-8888-4888-8888-888888888888"
	i := begin(t)
	i.use(twoNotes)
	i.must(i.do(i.start, `{"patientId":"p1"}`, newID, ""))
	i.must(i.do(i.savePart, fever, newID, "77777777-7777-4777-8777-777777777777"))
	for _, step := range []string{``, `,"step":"desk"`, `,"step":"notes"`} {
		i.refuses("invalid step", i.savePart, `{"kind":"note","text":"Whose?"`+step+`}`, newID, partID)
	}
	i.refuses("invalid step", i.savePart, `{"kind":"diagnosis","text":"Flu","step":"nurse"}`, newID, partID)
	i.refuses("bad_request", i.savePart, `{"step":"nurse",`+fever[1:], newID, partID)
	if saved := i.must(i.do(i.savePart, `{"kind":"note","text":"By the doctor","step":"doctor"}`, newID, partID)).(Part); saved.Step != "doctor" {
		t.Errorf("got %+v", saved)
	}
	// The doctor's note doesn't do the nurse's step.
	i.refuses("invalid steps", i.finish, `{"version":"1"}`, newID, "")
	i.must(i.do(i.savePart, `{"kind":"note","text":"By the nurse","step":"nurse"}`, newID, second))
	// Corrected with another step, or without one, each stays where it was written.
	for n, step := range []string{``, `,"step":"nurse"`} {
		saved := i.must(i.do(i.savePart, `{"version":"`+strconv.Itoa(n+1)+`","kind":"note","text":"Corrected `+strconv.Itoa(n)+`"`+step+`}`, newID, partID)).(Part)
		if saved.Step != "doctor" || inside(i.records["ClinicalImpression/"+partID], stepPart, "valueCode") != "doctor" {
			t.Errorf("got %+v", saved)
		}
	}
	if done := i.must(i.do(i.finish, `{"version":"1"}`, newID, "")).(*Visit); !done.Finished {
		t.Error("not finished")
	}
}

func TestARecordWithoutAKnownStepCountsForTheFirstOne(t *testing.T) {
	visit := &Visit{}
	visit.Workflow, _ = setup.ReadVisitType(`{"id":"v","steps":[{"id":"old","names":{"en":"Old"},"parts":["notes"],"hidden":true},{"id":"nurse","names":{"en":"Nurse"},"parts":["notes"],"required":true},` +
		`{"id":"doctor","names":{"en":"Doctor"},"parts":["notes"]},{"id":"rest","parts":["diagnoses"],"hidden":true}]}`)
	for _, c := range []struct {
		part Part
		want string
	}{
		{Part{Kind: "note"}, "nurse"}, {Part{Kind: "note", Step: "gone"}, "nurse"}, {Part{Kind: "note", Step: "rest"}, "nurse"},
		{Part{Kind: "note", Step: "doctor"}, "doctor"}, {Part{Kind: "note", Step: "old"}, "old"}, {Part{Kind: "diagnosis"}, "rest"}, {Part{Kind: "vital"}, ""},
	} {
		if got := visit.place(c.part); got != c.want {
			t.Errorf("%+v: got %q, want %q", c.part, got, c.want)
		}
	}
	visit.Parts = []Part{{Kind: "note"}, {Kind: "note"}}
	if !visit.done(visit.Workflow.Steps[1], nil) || visit.done(visit.Workflow.Steps[2], nil) {
		t.Error("two notes from elsewhere must do the first step, and only that")
	}
	// From before there were steps: the record says nothing, and is not changed to say something.
	i := begin(t)
	i.must(i.do(i.savePart, `{"kind":"note","text":"Old"}`, visitID, partID))
	record := i.records["ClinicalImpression/"+partID]
	if inside(record, stepPart, "valueCode") != "notes" {
		t.Errorf("got %v", record)
	}
	delete(record, "extension")
	if saved := i.must(i.do(i.savePart, `{"version":"1","kind":"note","text":"Corrected","step":"notes"}`, visitID, partID)).(Part); saved.Step != "" || saved.Text != "Corrected" {
		t.Errorf("got %+v", saved)
	}
	if done := i.must(i.do(i.finish, `{"version":"1"}`, visitID, "")).(*Visit); len(done.Parts) != 1 || !done.Finished {
		t.Errorf("got %+v", done)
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
	who := server.Session{Token: "t", UserName: "Nila", Roles: []string{"doctor"}}
	i.saves, i.loseAnswer = 0, true
	if _, err := i.skipAs(who, skip); !errors.Is(err, fhir.ErrUnreachable) {
		t.Fatalf("got %v", err)
	}
	visit := i.must(i.skipAs(who, skip)).(*Visit)
	got, _ := json.Marshal(visit.Skipped)
	if want := `[{"step":"nurse","names":{"ar":"القياس","en":"Measuring"},"parts":["vitals"],"reason":"Thermometer broken","by":"Nila","role":"doctor","at":"2026-03-02T05:00:00Z"}]`; string(got) != want || i.saves != 1 {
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

func (i *imitation) ask(visitForm string) {
	i.records["Questionnaire/clinic-visit-form"] = fhir.Record{"resourceType": "Questionnaire", "id": "clinic-visit-form", "meta": map[string]any{"versionId": "1"},
		"extension": []any{map[string]any{"url": "https://openfmr.com/fhir/clinic-setup", "valueString": visitForm}}}
}

const smokes = "99999999-9999-4999-8999-999999999999"

func TestWhatTheVisitFormRequiresIsNeededToFinish(t *testing.T) {
	i := begin(t)
	i.use(nurseFirst)
	i.must(i.do(i.start, `{"patientId":"p1"}`, newID, ""))
	i.ask(`{"vitals":[{"id":"temperature"},{"id":"weight","required":true}],"fields":[{"id":"` + smokes + `","kind":"yesNo","label":{"en":"Smokes?"},"required":true}]}`)

	// Something is measured, but not all that is required: the next step still waits.
	i.must(i.do(i.savePart, fever, newID, "77777777-7777-4777-8777-777777777777"))
	i.refuses("invalid step", i.savePart, `{"kind":"note","text":"Cough"}`, newID, partID)
	i.refuses("invalid steps", i.finish, `{"version":"1"}`, newID, "")

	// Skipped with a reason, nobody has to measure any more, but the question is still open.
	i.must(i.do(i.skip, `{"step":"nurse","version":"1","reason":"No scales"}`, newID, ""))
	i.must(i.do(i.savePart, `{"kind":"note","text":"Cough"}`, newID, partID))
	i.refuses("invalid "+smokes, i.finish, `{"version":"2"}`, newID, "")

	// A visit with the usual steps, of which none is required, needs them as well.
	i.must(i.do(i.savePart, fever, visitID, "78777777-7777-4777-8777-777777777777"))
	i.refuses("invalid weight", i.finish, `{"version":"1"}`, visitID, "")

	i.ask(`{"vitals":[{"id":"temperature"}],"fields":[]}`)
	i.must(i.do(i.finish, `{"version":"2"}`, newID, ""))
	i.must(i.do(i.finish, `{"version":"1"}`, visitID, ""))
}

func TestVitalSignsThatNobodyAsksForKeepNothingWaiting(t *testing.T) {
	i := begin(t)
	i.use(nurseFirst)
	i.must(i.do(i.start, `{"patientId":"p1"}`, newID, ""))
	i.ask(`{"vitals":[{"id":"temperature","hidden":true}],"fields":[]}`)
	i.must(i.do(i.savePart, `{"kind":"note","text":"Cough"}`, newID, partID))
	i.must(i.do(i.finish, `{"version":"1"}`, newID, ""))
}

func TestAStepsVitalSignsAreNotNeededWithoutSuchAStep(t *testing.T) {
	i := begin(t)
	i.use(`{"types":[{"id":"talk","steps":[{"id":"n","parts":["notes"]}]}]}`)
	i.must(i.do(i.start, `{"patientId":"p1"}`, newID, ""))
	i.ask(`{"vitals":[{"id":"weight","required":true}],"fields":[]}`)
	i.must(i.do(i.finish, `{"version":"1"}`, newID, ""))
}
