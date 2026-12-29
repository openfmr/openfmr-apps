package setup

import (
	"encoding/json"

	"github.com/openfmr/openfmr-apps/kit/server"
)

func init() {
	kinds["patient-form"] = kind{recordType: "Questionnaire", check: checkPatientForm, describe: describeForm}
}

// PatientForm is what the clinic made of the form for a patient: the fields that the app knows
// and its own ones, in one order.
type PatientForm struct {
	Fields []Field `json:"fields"`
}

// The fields of the patient form that the app itself knows. The names are those of the contract.
var patientFields = []string{"givenName", "familyName", "birthDate", "gender", "phone", "address"}

func checkPatientForm(raw json.RawMessage) (any, []server.Field) {
	var form PatientForm
	if !read(raw, &form) || len(form.Fields) == 0 {
		return nil, []server.Field{{Name: "setup", Code: "invalid"}}
	}
	wrong := checkFields(form.Fields, patientFields)
	named := false
	for _, f := range form.Fields {
		named = named || !f.Hidden && (f.ID == "givenName" || f.ID == "familyName")
	}
	if !named {
		wrong = append(wrong, server.Field{Name: "names", Code: "invalid"}) // nobody could be registered
	}
	return form, wrong
}
