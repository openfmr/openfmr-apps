// Package vitals knows the vital signs: their codes, units and possible values.
package vitals

import (
	_ "embed"
	"encoding/json"
)

// vitals.json holds the codes, units and possible values of every vital sign. The screens
// start from a copy that is built into them. Whatever a clinic changes there, this one decides.
//
//go:embed vitals.json
var file []byte

// Coded is a LOINC code. Display is LOINC's own name for it, if that differs from our words.
type Coded struct{ Code, Display, Text string }

// Concept is the code as FHIR writes it.
func (c Coded) Concept() map[string]any {
	display := c.Display
	if display == "" {
		display = c.Text
	}
	return map[string]any{"text": c.Text, "coding": []any{map[string]any{"system": "http://loinc.org", "code": c.Code, "display": display}}}
}

// Vital is one vital sign.
type Vital struct {
	Coded
	Upper, Lower Coded // only blood pressure has them
	Units        map[string]struct {
		Text                    string
		Possible, LowerPossible [2]float64
	}
}

// All are the vital signs by their names, such as "temperature".
var All = func() (v map[string]Vital) {
	if err := json.Unmarshal(file, &v); err != nil {
		panic("vitals.json: " + err.Error())
	}
	return v
}()
