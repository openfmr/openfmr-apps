package forms

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"time"

	"github.com/openfmr/openfmr-apps/clinic/internal/setup"
	"github.com/openfmr/openfmr-apps/kit/fhir"
)

// The answers about a patient are inside the patient's own record, as a contained
// QuestionnaireResponse. So they are saved together with the patient or not at all, and whoever may
// see patients sees them, but not the answers given in a visit: rights in the engine are for a type
// of record.
//
// Before S3 they were a record of their own. Such answers are still found, and move into the patient
// when an answer is saved next. Until somebody did that who may read the old record, the ones in the
// patient have the status "in-progress", because there may be more.
const (
	inPatient   = "clinic-answers"
	inPatientAt = "https://openfmr.com/fhir/clinic-answers"
)

func contained(patient fhir.Record) fhir.Record {
	all, _ := patient["contained"].([]any)
	for _, one := range all {
		if record, _ := one.(map[string]any); record["resourceType"] == "QuestionnaireResponse" && record["id"] == inPatient {
			return record
		}
	}
	return nil
}

// Old reads the answers from before S3. Whoever may not see them gets known = false. There may be none.
func Old(ctx context.Context, engine *fhir.Client, token, patient string) (old fhir.Record, known bool, err error) {
	old, err = Read(ctx, engine, token, About{Patient: patient})
	var refused *fhir.Refused
	if errors.As(err, &refused) && refused.Status == http.StatusForbidden {
		return nil, false, nil
	}
	return old, err == nil, err
}

// Of returns the answers about a patient, for In and ValuesIn.
func Of(patient, old fhir.Record) fhir.Record {
	now := contained(patient)
	if now != nil && now["status"] == "completed" {
		return now
	}
	all := []any{}
	there := map[string]bool{}
	for _, record := range []fhir.Record{now, old} {
		for _, item := range items(record) {
			if id, _ := item["linkId"].(string); !there[id] {
				there[id] = true
				all = append(all, item)
			}
		}
	}
	return fhir.Record{"item": all}
}

// Put writes what the form changed into the patient's record, which is then still to be saved, and
// reports whether there was anything to do. It returns fhir.ErrChanged if somebody else changed an
// answer that this form changes too. Call Check first.
func Put(patient, old fhir.Record, known bool, form setup.Form, sent Sent) (bool, error) {
	answers := Of(patient, old)
	left, err := sent.changes(ValuesIn(answers))
	if err != nil || len(left) == 0 {
		return false, err
	}
	before := contained(patient)
	next := fhir.Record{}
	for key, value := range before {
		next[key] = value // also what this program doesn't know
	}
	next["resourceType"], next["id"], next["item"] = "QuestionnaireResponse", inPatient, answers["item"]
	next["questionnaire"], next["authored"] = form.Address, time.Now().UTC().Format(time.RFC3339)
	next["status"] = "in-progress"
	if known || before["status"] == "completed" {
		next["status"] = "completed"
	}
	fill(next, form.Fields, left)

	others, _ := patient["contained"].([]any)
	patient["contained"] = append(slices.DeleteFunc(slices.Clone(others), func(one any) bool {
		record, _ := one.(map[string]any)
		return record["resourceType"] == "QuestionnaireResponse" && record["id"] == inPatient
	}), map[string]any(next))
	links, _ := patient["extension"].([]any)
	if !slices.ContainsFunc(links, func(one any) bool { link, _ := one.(map[string]any); return link["url"] == inPatientAt }) {
		// The engine refuses a contained record that nothing refers to.
		patient["extension"] = append(slices.Clone(links), map[string]any{"url": inPatientAt, "valueReference": map[string]any{"reference": "#" + inPatient}})
	}
	return true, nil
}
