package setup

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/openfmr/openfmr-apps/kit/fhir"
)

const nurseThenDoctor = `{"types":[{"id":"visit","names":{"en":"First visit"},"steps":[` +
	`{"id":"nurse","parts":["vitals"],"role":"nurse","required":true},` +
	`{"id":"doctor","names":{"ar":"الفحص","en":"Examination"},"parts":["notes","diagnoses"],"role":"doctor","after":["nurse"]}]}]}`

func TestWorkflowIsKeptAsItIs(t *testing.T) {
	for _, setup := range []string{
		nurseThenDoctor,
		`{"types":[{"id":"v","steps":[{"id":"n","names":{"en":"Nurse"},"parts":["vitals","notes"]},{"id":"d","names":{"en":"Doctor"},"parts":["notes","diagnoses"]}]}]}`,
		`{"types":[{"id":"visit","steps":[{"id":"all","parts":["vitals","notes","diagnoses"]}]}]}`,
		`{"types":[{"id":"a","names":{"en":"A"},"steps":[{"id":"x","parts":["notes"]},{"id":"y","parts":["vitals"],"hidden":true}]},{"id":"b","hidden":true,"steps":[{"id":"x","parts":["notes"]}]}]}`,
	} {
		got, err := checked(kinds["workflow"], json.RawMessage(setup))
		if err != nil || string(got) != setup {
			t.Errorf("got  %s %v\nwant %s", got, err, setup)
		}
	}
	got, err := checked(kinds["workflow"], json.RawMessage(`{"types":[{"id":"v","names":{"en":" ","ar":" زيارة "},"steps":[{"id":"n","parts":["notes"],"names":{"en":""}}]}]}`))
	if want := `{"types":[{"id":"v","names":{"ar":"زيارة"},"steps":[{"id":"n","parts":["notes"]}]}]}`; err != nil || string(got) != want {
		t.Errorf("got %s %v", got, err)
	}
}

func TestWorkflowThatCouldStopTheClinicIsRefused(t *testing.T) {
	steps := func(s string) string { return `{"types":[{"id":"v","steps":[` + s + `]}]}` }
	for setup, want := range map[string]string{
		`{}`:           "setup",
		`{"types":[]}`: "setup",
		`{"types":[{"id":"v","steps":[{"id":"n","parts":["notes"]}]}],"more":1}`: "setup",
		steps(``): "steps",
		steps(`{"id":"n","parts":["notes"],"hidden":true}`):                                             "steps",
		steps(`{"id":"n","parts":[]}`):                                                                  "parts",
		steps(`{"id":"n","parts":["photos"]}`):                                                          "setup",
		steps(`{"id":"n","parts":["vitals"]},{"id":"m","names":{"en":"M"},"parts":["vitals","notes"]}`): "setup",
		steps(`{"id":"n","parts":["notes","notes"]}`):                                                   "setup",
		steps(`{"id":"n","parts":["notes"]},{"id":"m","parts":["notes"]}`):                              "stepNames",
		steps(`{"id":"n","names":{"en":"Note"},"parts":["notes"]},{"id":"m","names":{"en":"note","ar":"ملاحظة"},"parts":["notes"]}`):                                  "stepNames",
		steps(strings.Repeat(`{"id":"n","parts":["notes"]},`, 20) + `{"id":"m","parts":["notes"]}`):                                                                   "setup",
		steps(`{"id":"n","parts":["notes"]},{"id":"n","parts":["vitals"]}`):                                                                                           "setup",
		steps(`{"id":"N 1","parts":["notes"]}`):                                                                                                                       "setup",
		steps(`{"id":"n","parts":["notes"],"role":"king"}`):                                                                                                           "setup",
		steps(`{"id":"n","parts":["notes"]},{"id":"m","parts":["vitals"],"hidden":true,"required":true}`):                                                             "hiddenRequired",
		steps(`{"id":"n","parts":["notes"],"after":["n"]}`):                                                                                                           "after",
		steps(`{"id":"n","parts":["notes"],"after":["m"]},{"id":"m","parts":["vitals"]}`):                                                                             "after",
		steps(`{"id":"m","parts":["vitals"],"hidden":true},{"id":"n","parts":["notes"],"after":["m"]}`):                                                               "after",
		steps(`{"id":"m","parts":["vitals"]},{"id":"n","parts":["notes"],"after":["m","m"]}`):                                                                         "after",
		steps(`{"id":"n","parts":["notes"],"names":{"en":"` + strings.Repeat("a", 101) + `"}}`):                                                                       "setup",
		steps(`{"id":"n","parts":["notes"],"names":{"en":"a\u0007"}}`):                                                                                                "setup",
		steps(`{"id":"n","parts":["notes"],"names":{"<b>":"a"}}`):                                                                                                     "setup",
		`{"types":[{"id":"v","hidden":true,"steps":[{"id":"n","parts":["notes"]}]}]}`:                                                                                 "types",
		`{"types":[{"id":"v","steps":[{"id":"n","parts":["notes"]}]},{"id":"v","steps":[{"id":"n","parts":["notes"]}]}]}`:                                             "names",
		`{"types":[{"id":"v","names":{"en":"A"},"steps":[{"id":"n","parts":["notes"]}]},{"id":"w","steps":[{"id":"n","parts":["notes"]}]}]}`:                          "names",
		`{"types":[` + strings.Repeat(`{"id":"v","hidden":true,"steps":[{"id":"n","parts":["notes"]}]},`, 20) + `{"id":"w","steps":[{"id":"n","parts":["notes"]}]}]}`: "setup",
	} {
		_, wrong := kinds["workflow"].check(json.RawMessage(setup))
		if len(wrong) == 0 || wrong[0].Name != want {
			t.Errorf("%s: got %v, want %s", setup, wrong, want)
		}
	}
}

func TestWorkflowForOtherPrograms(t *testing.T) {
	record := fhir.Record{}
	describeWorkflow(record, json.RawMessage(nurseThenDoctor))
	raw, _ := json.Marshal(record)
	var plan struct {
		Title  string
		Action []struct {
			ID, Title string
			Action    []struct {
				ID, Title, RequiredBehavior string
				RelatedAction               []struct{ ActionID, Relationship string }
				Translated                  struct {
					Extension []struct {
						URL       string
						Extension []struct{ ValueCode, ValueString string }
					}
				} `json:"_title"`
			}
		}
	}
	if err := json.Unmarshal(raw, &plan); err != nil {
		t.Fatal(err)
	}
	kind := plan.Action[0]
	nurse, doctor := kind.Action[0], kind.Action[1]
	if kind.Title != "First visit" || nurse.Title != "vitals" || nurse.RequiredBehavior != "must-unless-documented" ||
		doctor.RequiredBehavior != "could" || doctor.RelatedAction[0].ActionID != nurse.ID || doctor.RelatedAction[0].Relationship != "after-end" {
		t.Errorf("got %s", raw)
	}
	// A name always has its language next to it.
	if words := doctor.Translated.Extension; len(words) != 2 || words[0].URL != Translation || words[0].Extension[0].ValueCode != "ar" || words[1].Extension[1].ValueString != "Examination" {
		t.Errorf("got %+v", words)
	}
}

func TestIDsFitInFHIR(t *testing.T) {
	setup := func(id string) json.RawMessage {
		return json.RawMessage(`{"types":[{"id":"` + id + `","steps":[{"id":"` + id + `","parts":["notes"]}]}]}`)
	}
	id := strings.Repeat("a", 30)
	record := fhir.Record{}
	describeWorkflow(record, setup(id))
	step := record["action"].([]any)[0].(map[string]any)["action"].([]any)[0].(map[string]any)["id"].(string)
	if _, wrong := checkWorkflow(setup(id)); len(wrong) > 0 || !fhir.ValidID(step) {
		t.Errorf("%s: %v", step, wrong)
	}
	if _, wrong := checkWorkflow(setup(id + "a")); len(wrong) == 0 {
		t.Error("31 characters are accepted")
	}
}

func TestTheCopyInAVisitIsReadAsStrictlyAsASetup(t *testing.T) {
	const good = `{"id":"v","steps":[{"id":"n","parts":["notes"],"required":true}]}`
	if got, ok := ReadVisitType(good); !ok || !got.Steps[0].Required {
		t.Errorf("got %+v", got)
	}
	for _, raw := range []string{``, `null`, good + `,` + good, `{"id":"v","steps":[]}`, `{"id":"v","hidden":true,"steps":[{"id":"n","parts":["notes"]}]}`,
		`{"id":"v","steps":[{"id":"n","parts":["photos"]}]}`, `{"id":"v","steps":[{"id":"n","parts":["notes"],"after":["m"]}]}`, `{"id":"v","more":1,"steps":[{"id":"n","parts":["notes"]}]}`} {
		if got, ok := ReadVisitType(raw); ok {
			t.Errorf("%s: got %+v", raw, got)
		}
	}
}
