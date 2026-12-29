package setup

import (
	"bytes"
	"encoding/json"
	"io"
	"slices"

	"github.com/openfmr/openfmr-apps/kit/fhir"
	"github.com/openfmr/openfmr-apps/kit/server"
)

// kind is one thing that a clinic can set up. To add one, add it to kinds. The screens hold
// the usual setup, which counts while the clinic has none of its own.
type kind struct {
	recordType string
	// check returns the setup as Go values, and what is wrong with it. If nothing is, the app can
	// work with it. Only what it returns is kept, so leave out nothing that matters.
	check func(json.RawMessage) (any, []server.Field)
	// describe may add to the record what other programs understand, such as the questions of a
	// form. The app itself reads only the setup.
	describe func(record fhir.Record, setup json.RawMessage)
}

var kinds = map[string]kind{
	"patient-form": {recordType: "Questionnaire", check: checkPatientForm},
}

// The fields of the patient form that the app itself knows. The names are those of the contract.
var patientFields = []string{"givenName", "familyName", "birthDate", "gender", "phone", "address"}

func checkPatientForm(raw json.RawMessage) (any, []server.Field) {
	var form struct {
		Fields []struct {
			ID       string `json:"id"`
			Hidden   bool   `json:"hidden,omitempty"`
			Required bool   `json:"required,omitempty"`
		} `json:"fields"`
	}
	if !read(raw, &form) || len(form.Fields) == 0 {
		return nil, []server.Field{{Name: "setup", Code: "invalid"}}
	}
	var wrong []server.Field
	named, seen := false, map[string]bool{}
	for _, f := range form.Fields {
		if !slices.Contains(patientFields, f.ID) || seen[f.ID] {
			wrong = append(wrong, server.Field{Name: "setup", Code: "invalid"})
		}
		if f.Hidden && f.Required {
			wrong = append(wrong, server.Field{Name: "hiddenRequired", Code: "invalid"})
		}
		seen[f.ID] = true
		named = named || !f.Hidden && (f.ID == "givenName" || f.ID == "familyName")
	}
	if !named {
		wrong = append(wrong, server.Field{Name: "names", Code: "invalid"}) // nobody could be registered
	}
	return form, wrong
}

// read refuses parts that this version of the app doesn't know, because they could matter.
func read(raw json.RawMessage, into any) bool {
	d := json.NewDecoder(bytes.NewReader(raw))
	d.DisallowUnknownFields()
	return d.Decode(into) == nil && d.Decode(new(json.RawMessage)) == io.EOF
}
