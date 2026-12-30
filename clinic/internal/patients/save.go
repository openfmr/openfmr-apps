package patients

import (
	"cmp"
	"context"
	"errors"
	"net/http"
	"sync"

	"github.com/openfmr/openfmr-apps/clinic/internal/forms"
	"github.com/openfmr/openfmr-apps/clinic/internal/setup"
	"github.com/openfmr/openfmr-apps/kit/fhir"
	"github.com/openfmr/openfmr-apps/kit/server"
)

// both reads a patient, and the answers about them from before they were kept in the patient.
func both(ctx context.Context, engine *fhir.Client, token, id string) (record fhir.Record, before earlier, err error) {
	var oldErr error
	var wait sync.WaitGroup
	wait.Go(func() { record, err = engine.Read(ctx, token, "Patient", id) })
	wait.Go(func() { before.answers, before.known, oldErr = forms.Old(ctx, engine, token, id) })
	wait.Wait()
	return record, before, errors.Join(err, oldErr)
}

// earlier are answers that are not in the patient yet. If they are not known, this person may not see them.
type earlier struct {
	answers fhir.Record
	known   bool
}

func show(ctx context.Context, engine *fhir.Client, token, id string) (any, error) {
	record, before, err := both(ctx, engine, token, id)
	if err != nil {
		return nil, err
	}
	return patient(record, before), nil
}

// save checks everything first. The patient and the answers to the clinic's own questions are one
// record, so they are saved together or not at all.
func save(ctx context.Context, engine *fhir.Client, token, id string, f Form) (any, error) {
	var form setup.Form
	var record fhir.Record
	var before earlier
	var formErr, readErr, oldErr error
	var wait sync.WaitGroup
	wait.Go(func() { form, formErr = setup.FormInUse(ctx, engine, token, "patient-form") })
	wait.Go(func() { record, readErr = engine.Read(ctx, token, "Patient", id) })
	wait.Go(func() { before.answers, before.known, oldErr = forms.Old(ctx, engine, token, id) })
	wait.Wait()
	var refused *fhir.Refused
	if f.Version == "" && errors.As(readErr, &refused) && refused.Status == http.StatusNotFound {
		readErr = nil // it is new
	}
	if err := cmp.Or(formErr, readErr, oldErr); err != nil {
		return nil, err
	}
	if err := check(f); err != nil {
		return nil, err
	}
	now, sent := forms.ValuesIn(forms.Of(record, before.answers)), f.sent()
	wrong := append(f.missing(form.Fields), forms.Check(form.Fields, now, &sent)...)
	wrong = append(wrong, forms.Unanswered(form.Fields, now, sent.Typed)...)
	if len(wrong) > 0 {
		return nil, forms.Refuse(wrong, f.Form, form)
	}
	answer := func(record fhir.Record) (bool, error) {
		return forms.Put(record, before.answers, before.known, form, sent)
	}
	change := update
	if f.Version == "" {
		change = register
	}
	saved, err := change(ctx, engine, token, id, f, answer)
	if err != nil {
		return nil, server.Mistakes(err, places)
	}
	return patient(saved, before), nil
}

func (f Form) sent() forms.Sent {
	s := forms.Sent{Typed: f.Answers}
	if f.Read != nil {
		s.Read = f.Read.Answers
	}
	for _, t := range f.Tried {
		s.Tried = append(s.Tried, t.Answers)
	}
	return s
}

// missing returns the fields of the app that the clinic requires and that would stay empty.
func (f Form) missing(fields []setup.Field) []string {
	var was Details
	if f.Read != nil {
		was = f.Read.Details
	}
	is := f.Fields.over(was)
	values := map[string]string{"givenName": is.GivenName, "familyName": is.FamilyName, "birthDate": is.BirthDate,
		"gender": is.Gender, "phone": is.Phone, "address": is.Address}
	var missing []string
	for _, field := range fields {
		if value, known := values[field.ID]; known && field.Required && !field.Hidden && value == "" {
			missing = append(missing, field.ID)
		}
	}
	return missing
}
