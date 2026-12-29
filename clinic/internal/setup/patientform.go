package setup

import (
	"encoding/json"
	"slices"

	"github.com/openfmr/openfmr-apps/kit/server"
)

func init() {
	kinds["patient-form"] = kind{recordType: "Questionnaire", check: checkPatientForm}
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
