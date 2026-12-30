package setups

import (
	"encoding/json"

	"github.com/openfmr/openfmr-apps/kit/server"
	"github.com/openfmr/openfmr-apps/kit/vitals"
)

// PatientForm is what the clinic made of the form for a patient: the fields that the app knows
// and its own ones, in one order.
type PatientForm struct {
	Fields []Field `json:"fields"`
}

// The fields of the patient form that the app itself knows. The names are those of the contract.
var patientFields = []string{"givenName", "familyName", "birthDate", "gender", "phone", "address"}

func CheckPatientForm(raw json.RawMessage) (any, []server.Field) {
	var form PatientForm
	if !Read(raw, &form) || len(form.Fields) == 0 {
		return nil, []server.Field{{Name: "setup", Code: "invalid"}}
	}
	wrong := CheckFields(form.Fields, patientFields)
	named := false
	for _, f := range form.Fields {
		named = named || !f.Hidden && (f.ID == "givenName" || f.ID == "familyName")
	}
	if !named {
		wrong = append(wrong, server.Field{Name: "names", Code: "invalid"}) // nobody could be registered
	}
	return form, wrong
}

// VisitForm is which vital signs a visit asks for, in which order, and the clinic's own fields.
type VisitForm struct {
	Vitals []Vital `json:"vitals"`
	Fields []Field `json:"fields"`
}

// Vital is what a clinic chose for one vital sign.
type Vital struct {
	ID       string `json:"id"`
	Hidden   bool   `json:"hidden,omitempty"`
	Required bool   `json:"required,omitempty"`
	Unit     string `json:"unit,omitempty"` // to start with; empty for the usual one
}

func CheckVisitForm(raw json.RawMessage) (any, []server.Field) {
	form := VisitForm{}
	if !Read(raw, &form) || form.Vitals == nil || form.Fields == nil {
		return nil, []server.Field{{Name: "setup", Code: "invalid"}}
	}
	wrong := CheckFields(form.Fields, nil)
	seen := map[string]bool{}
	for _, v := range form.Vitals {
		sign, known := vitals.All[v.ID]
		_, fits := sign.Units[v.Unit]
		if !known || seen[v.ID] || v.Unit != "" && !fits {
			wrong = append(wrong, server.Field{Name: "setup", Code: "invalid"})
		}
		if v.Hidden && v.Required {
			wrong = append(wrong, server.Field{Name: "hiddenRequired", Code: "invalid"})
		}
		seen[v.ID] = true
	}
	return form, wrong
}
