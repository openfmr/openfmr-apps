package patients

import (
	"encoding/json"
	"slices"
	"testing"

	"github.com/openfmr/openfmr-apps/kit/fhir"
)

func TestName(t *testing.T) {
	for record, want := range map[string]string{
		`{}`: "",
		`{"name":[{"family":"Rai","given":["Asha","Maya"]}]}`:                                 "Asha Maya Rai",
		`{"name":[{"text":"王秀英","family":"王","given":["秀英"]}]}`:                               "王秀英",
		`{"name":[{"given":["Suharto"]}]}`:                                                    "Suharto",
		`{"name":[{"use":"old","family":"Before"},{"use":"nickname","text":"Ash"}]}`:          "Ash",
		`{"name":[{"use":"usual","text":"Ash"},{"use":"official","text":"Asha Rai"}]}`:        "Asha Rai",
		`{"name":[{"use":"official"},{"use":"old","text":"Only one"}]}`:                       "Only one",
		`{"name":[{"family":"أحمد","given":["ليلى"]},{"use":"temp","text":"Unknown child"}]}`: "ليلى أحمد",
	} {
		var r fhir.Record
		if err := json.Unmarshal([]byte(record), &r); err != nil {
			t.Fatal(err)
		}
		if got := Name(r); got != want {
			t.Errorf("%s: got %q", record, got)
		}
	}
}

func TestConditions(t *testing.T) {
	got := conditions(" Asha\x00 Rai,x ")["name"]
	if !slices.Equal(got, []string{"Asha", `Rai\,x`}) {
		t.Errorf("got %q", got)
	}
}
