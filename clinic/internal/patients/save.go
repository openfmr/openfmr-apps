package patients

import (
	"context"
	"errors"
	"net/http"
	"sync"

	"github.com/openfmr/openfmr-apps/clinic/internal/forms"
	"github.com/openfmr/openfmr-apps/clinic/internal/setup"
	"github.com/openfmr/openfmr-apps/kit/fhir"
	"github.com/openfmr/openfmr-apps/kit/server"
)

// A patient and the answers to the clinic's own questions are two records.

const notAllowed = "not_allowed"

// both reads a patient and the answers about them. Whoever may not read the answers still sees
// the patient, and `problem` says so.
func both(ctx context.Context, engine *fhir.Client, token, id string) (record, answers fhir.Record, problem string, err error) {
	var answersErr error
	var wait sync.WaitGroup
	wait.Go(func() { record, err = engine.Read(ctx, token, "Patient", id) })
	wait.Go(func() { answers, answersErr = forms.Read(ctx, engine, token, forms.About{Patient: id}) })
	wait.Wait()
	if err == nil && code(answersErr) == notAllowed {
		return record, nil, notAllowed, nil
	}
	return record, answers, "", errors.Join(err, answersErr)
}

func show(ctx context.Context, engine *fhir.Client, token, id string) (any, error) {
	record, answers, problem, err := both(ctx, engine, token, id)
	if err != nil {
		return nil, err
	}
	p := patient(record, answers)
	p.AnswersProblem = problem
	return p, nil
}

// save checks everything first, so that a patient is not saved without what the clinic requires.
// Then it saves the patient, and then the answers. If only the second fails, the answer says so,
// and the same form can be sent again.
func save(ctx context.Context, engine *fhir.Client, token, id string, f Form) (any, error) {
	about, sent := forms.About{Patient: id}, f.sent()
	var form setup.Form
	var answers fhir.Record
	var formErr, answersErr error
	var wait sync.WaitGroup
	wait.Go(func() { form, formErr = setup.FormInUse(ctx, engine, token, "patient-form") })
	wait.Go(func() { answers, answersErr = forms.Read(ctx, engine, token, about) })
	wait.Wait()
	if formErr != nil {
		return nil, formErr
	}
	allowed := code(answersErr) != notAllowed
	if answersErr != nil && allowed {
		return nil, answersErr
	}
	if err := check(f); err != nil {
		return nil, err
	}
	wrong := f.missing(form.Fields)
	if allowed {
		now := forms.ValuesIn(answers)
		wrong = append(wrong, forms.Check(form.Fields, now, &sent)...)
		wrong = append(wrong, forms.Unanswered(form.Fields, now, sent.Typed)...)
	}
	if len(wrong) > 0 {
		return nil, forms.Refuse(wrong, f.Form, form)
	}
	if err := sent.Conflict(forms.ValuesIn(answers)); allowed && err != nil {
		return nil, err
	}

	change := update
	if f.Version == "" {
		change = register
	}
	record, err := change(ctx, engine, token, id, f)
	if err != nil {
		return nil, server.Mistakes(err, places)
	}
	saved, err := forms.Save(ctx, engine, token, about, form, sent)
	if err == nil {
		return patient(record, saved), nil
	}
	p := patient(record, answers)
	if !allowed && !sent.Changes() {
		return p, nil
	}
	p.Read.Answers = sent.Read // nothing that the form knew about them has changed
	p.AnswersProblem = code(err)
	return p, nil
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

// code is what the screens call a problem with the answers.
func code(err error) string {
	var problem *server.Problem
	var refused *fhir.Refused
	switch {
	case err == nil:
		return ""
	case errors.As(err, &problem):
		return problem.Code
	case errors.Is(err, fhir.ErrChanged):
		return "changed_by_someone_else"
	case errors.Is(err, fhir.ErrUnreachable), errors.Is(err, context.DeadlineExceeded):
		return "engine_unreachable"
	case errors.As(err, &refused) && refused.Status == http.StatusForbidden:
		return notAllowed
	case errors.As(err, &refused) && refused.Status == http.StatusUnauthorized:
		return "login_needed"
	}
	return "internal"
}
