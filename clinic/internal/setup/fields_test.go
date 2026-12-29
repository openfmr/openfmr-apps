package setup

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"

	"github.com/openfmr/openfmr-apps/clinic/internal/vitals"
	"github.com/openfmr/openfmr-apps/kit/fhir"
)

const (
	one   = "11111111-1111-4111-8111-111111111111"
	two   = "22222222-2222-4222-8222-222222222222"
	three = "33333333-3333-4333-8333-333333333333"
)

func wrongIn(name, setup string) string {
	_, wrong := kinds[name].check(json.RawMessage(setup))
	var names []string
	for _, w := range wrong {
		names = append(names, w.Name)
	}
	return strings.Join(names, " ")
}

func TestOwnFields(t *testing.T) {
	options := func(n int) string {
		var all []string
		for i := range n {
			id := []byte(two)
			id[0], id[1] = "0123456789abcdef"[i/16], "0123456789abcdef"[i%16]
			all = append(all, `{"id":"`+string(id)+`","label":{"en":"`+string(id)+`"}}`)
		}
		return strings.Join(all, ",")
	}
	for field, want := range map[string]string{
		`{"id":"` + one + `","kind":"text","label":{"en":"Village","ar":"القرية"},"required":true}`:                                                                   "",
		`{"id":"phone","label":{"en":"Mobile"}}`:                                                                                                                      "",
		`{"id":"` + one + `","kind":"choice","label":{"en":"Smokes"},"options":[` + options(2) + `]}`:                                                                 "",
		`{"id":"` + one + `","kind":"choice","label":{"en":"Smokes"},"options":[` + options(50) + `]}`:                                                                "",
		`{"id":"` + one + `","kind":"choice","label":{"en":"Smokes"},"options":[` + options(51) + `]}`:                                                                "choices",
		`{"id":"` + one + `","kind":"choice","label":{"en":"Smokes"},"options":[` + options(1) + `]}`:                                                                 "choices",
		`{"id":"` + one + `","kind":"choice","label":{"en":"Smokes"}}`:                                                                                                "choices",
		`{"id":"` + one + `","kind":"text","label":{"en":"Smokes"},"options":[` + options(2) + `]}`:                                                                   "choices",
		`{"id":"` + one + `","kind":"choice","label":{"en":"Smokes"},"options":[{"id":"` + two + `","label":{"en":"A"}},{"id":"` + two + `","label":{"en":"B"}}]}`:    "choices",
		`{"id":"` + one + `","kind":"choice","label":{"en":"Smokes"},"options":[{"id":"` + two + `","label":{"en":"A"}},{"id":"` + three + `","label":{"en":"A "}}]}`: "choices", // nobody can tell them apart
		`{"id":"` + one + `","kind":"choice","label":{"en":"Smokes"},"options":[{"id":"` + two + `","label":{"en":"A"}},{"id":"` + three + `","label":{"en":" "}}]}`:  "choices",
		`{"id":"` + one + `","kind":"choice","label":{"en":"Smokes"},"options":[{"id":"a","label":{"en":"A"}},{"id":"` + three + `","label":{"en":"B"}}]}`:            "choices",
		`{"id":"` + one + `","kind":"text"}`:                                                   "question",
		`{"id":"` + one + `","kind":"text","label":{"en":" \u3164 "}}`:                         "question",
		`{"id":"` + one + `","kind":"text","label":{"English":"x"}}`:                           "question",
		`{"id":"` + one + `","kind":"text","label":{"en":"` + strings.Repeat("ф", 200) + `"}}`: "",
		`{"id":"` + one + `","kind":"text","label":{"en":"` + strings.Repeat("ф", 201) + `"}}`: "question",
		`{"id":"` + one + `","kind":"picture","label":{"en":"x"}}`:                             "setup",
		`{"id":"` + one + `","label":{"en":"x"}}`:                                              "setup", // of no kind
		`{"id":"phone","kind":"text","label":{"en":"x"}}`:                                      "setup", // answers would be kept in two places
		`{"id":"Village","kind":"text","label":{"en":"x"}}`:                                    "setup",
		`{"id":"givenName"}`: "setup", // twice
		`{"id":"` + one + `","kind":"text","label":{"en":"x"},"hidden":true,"required":true}`: "hiddenRequired",
	} {
		if got := wrongIn("patient-form", `{"fields":[{"id":"givenName"},`+field+`]}`); got != want {
			t.Errorf("%.120s: got %q, want %q", field, got, want)
		}
	}
	var many []string
	for i := range 60 {
		id := []byte(one)
		id[0], id[1] = "0123456789abcdef"[i/16], "0123456789abcdef"[i%16]
		many = append(many, `{"id":"`+string(id)+`","kind":"text","label":{"en":"x"}}`)
	}
	if got := wrongIn("patient-form", `{"fields":[{"id":"givenName"},`+strings.Join(many, ",")+`]}`); got != "tooMany" {
		t.Errorf("61 fields: got %q", got)
	}
	if got := wrongIn("patient-form", `{"fields":[{"id":"`+one+`","kind":"text","label":{"en":"Name"}}]}`); got != "names" {
		t.Errorf("an own field in place of the name: got %q", got)
	}
}

func TestVisitForm(t *testing.T) {
	var usual []string
	for id := range vitals.All {
		usual = append(usual, `{"id":"`+id+`"}`)
	}
	for form, want := range map[string]string{
		`{"vitals":[` + strings.Join(usual, ",") + `],"fields":[]}`: "",
		`{"vitals":[],"fields":[]}`:                                 "",
		`{"vitals":[{"id":"weight","unit":"[lb_av]","required":true}],"fields":[{"id":"` + one + `","kind":"yesNo","label":{"ar":"x"}}]}`: "",
		`{"vitals":[]}`: "setup",
		`{"fields":[]}`: "setup",
		`{"vitals":[{"id":"weight","unit":"Cel"}],"fields":[]}`:                  "setup",
		`{"vitals":[{"id":"mood"}],"fields":[]}`:                                 "setup",
		`{"vitals":[{"id":"weight"},{"id":"weight"}],"fields":[]}`:               "setup",
		`{"vitals":[{"id":"weight","hidden":true,"required":true}],"fields":[]}`: "hiddenRequired",
		`{"vitals":[],"fields":[{"id":"phone"}]}`:                                "setup",
		`{"vitals":[],"fields":[{"id":"` + one + `","kind":"text","label":{}}]}`: "question",
	} {
		if got := wrongIn("visit-form", form); got != want {
			t.Errorf("%s: got %q, want %q", form, got, want)
		}
	}
	// The screens go through these lists, so an empty one must not become null.
	if kept, err := checked(kinds["visit-form"], json.RawMessage(`{"vitals":[],"fields":[]}`)); err != nil || string(kept) != `{"vitals":[],"fields":[]}` {
		t.Errorf("kept %s, %v", kept, err)
	}
}

// Other programs can read the questions, in every language.
func TestQuestionsInTheRecord(t *testing.T) {
	setup := json.RawMessage(`{"fields":[{"id":"givenName"},{"id":"` + one + `","kind":"choice","label":{"ar":"هل تدخن؟","en":"Smokes?"},"options":[{"id":"` + two + `","label":{"en":"Yes"}},{"id":"` + three + `","label":{"en":"No"}}],"required":true}]}`)
	r := fhir.Record{}
	describeForm(r, setup)
	items := r["item"].([]any)
	item := items[0].(map[string]any)
	if len(items) != 1 || item["linkId"] != one || item["type"] != "choice" || item["text"] != "Smokes?" || item["required"] != true || len(item["answerOption"].([]any)) != 2 {
		t.Errorf("got %v", r)
	}
	if got := WordsIn(item, "text"); !reflect.DeepEqual(got, Words{"ar": "هل تدخن؟", "en": "Smokes?"}) {
		t.Errorf("the words come back as %v", got)
	}
	version := r["version"]
	describeForm(r, json.RawMessage(`{"fields":[{"id":"givenName"}]}`))
	if r["item"] != nil || r["version"] == version {
		t.Errorf("without own fields: %v", r)
	}
}
