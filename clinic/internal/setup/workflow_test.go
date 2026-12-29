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
		steps(`{"id":"n","parts":["notes"],"hidden":true}`):                                                                                                           "steps",
		steps(`{"id":"n","parts":[]}`):                                                                                                                                "parts",
		steps(`{"id":"n","parts":["photos"]}`):                                                                                                                        "setup",
		steps(`{"id":"n","parts":["notes"]},{"id":"m","parts":["notes"]}`):                                                                                            "setup",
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
	got, _ := json.Marshal(record)
	want := `{"action":[{"action":[{"id":"visit.nurse","requiredBehavior":"must-unless-documented","title":"vitals"},` +
		`{"id":"visit.doctor","relatedAction":[{"actionId":"visit.nurse","relationship":"after-end"}],"requiredBehavior":"could","title":"الفحص"}],` +
		`"id":"visit","title":"First visit"}],"title":"Visits"}`
	if string(got) != want {
		t.Errorf("got  %s\nwant %s", got, want)
	}
}
