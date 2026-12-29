package setup

import (
	"encoding/json"

	"github.com/openfmr/openfmr-apps/clinic/internal/vitals"
	"github.com/openfmr/openfmr-apps/kit/server"
)

func init() {
	kinds["visit-form"] = kind{recordType: "Questionnaire", check: checkVisitForm, describe: describeForm}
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

func checkVisitForm(raw json.RawMessage) (any, []server.Field) {
	form := VisitForm{}
	if !read(raw, &form) || form.Vitals == nil || form.Fields == nil {
		return nil, []server.Field{{Name: "setup", Code: "invalid"}}
	}
	wrong := checkFields(form.Fields, nil)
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
