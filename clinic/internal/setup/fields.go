package setup

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"

	"github.com/openfmr/openfmr-apps/kit/fhir"
	"github.com/openfmr/openfmr-apps/kit/setups"
)

// describeForm tells other programs the clinic's own questions. The answers name this version of
// the form, which says what is in it: going back to an earlier form brings back its version too.
func describeForm(record fhir.Record, setup json.RawMessage) {
	var form struct{ Fields []Field }
	_ = json.Unmarshal(setup, &form) // it was checked before
	record["version"] = formVersion(setup)
	record["subjectType"] = []any{"Patient"}
	items := []any{}
	for _, f := range form.Fields {
		if !f.Own() {
			continue
		}
		item := map[string]any{"linkId": f.ID, "type": setups.OwnKinds[f.Kind]}
		f.Label.Put(item, "text")
		if f.Required {
			item["required"] = true
		}
		if f.Hidden {
			item["extension"] = []any{map[string]any{"url": "http://hl7.org/fhir/StructureDefinition/questionnaire-hidden", "valueBoolean": true}}
		}
		var options []any
		for _, o := range f.Options {
			options = append(options, map[string]any{"valueCoding": o.Coding()})
		}
		if options != nil {
			item["answerOption"] = options
		}
		items = append(items, item)
	}
	if record["item"] = items; len(items) == 0 {
		delete(record, "item")
	}
}

// Form is a form that the clinic works with: which fields it has, and what it requires.
type Form struct {
	Vitals  []Vital // only of a visit form
	Fields  []Field
	Version string // as the screens know it
	Address string // for the answers: which form, in which version
}

// FormInUse reads the patient form or the visit form. Without fields the usual form counts. After
// an error nobody knows what the clinic requires.
func FormInUse(ctx context.Context, engine *fhir.Client, token, name string) (Form, error) {
	used, err := InUse(ctx, engine, token, name)
	if err != nil {
		return Form{}, err
	}
	form := Form{Version: used.Version, Address: "https://openfmr.com/fhir/" + recordID(name, false)}
	if used.Setup != nil {
		form.Address += "|" + formVersion(used.Setup)
		err = json.Unmarshal(used.Setup, &struct {
			Vitals *[]Vital
			Fields *[]Field
		}{&form.Vitals, &form.Fields})
	}
	return form, err
}

// formVersion is the version of a form in the engine's record of it.
func formVersion(setup json.RawMessage) string {
	sum := sha256.Sum256(setup)
	return hex.EncodeToString(sum[:8])
}
