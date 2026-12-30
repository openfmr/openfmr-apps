package forms

import (
	"context"
	"net/http"
	"slices"
	"strings"

	"github.com/openfmr/openfmr-apps/clinic/internal/setup"
	"github.com/openfmr/openfmr-apps/kit/fhir"
	"github.com/openfmr/openfmr-apps/kit/server"
)

type inVisit struct{ engine *fhir.Client }

// Register adds the addresses of the clinic's own questions in a visit.
func Register(app *server.App, engine *fhir.Client) {
	v := &inVisit{engine}
	app.Handle("GET /api/visits/{id}/answers", v.show)
	app.Handle("PUT /api/visits/{id}/answers", v.save)
}

type given struct {
	Answers []Answer `json:"answers"`
}

// visit returns the record of a visit, and whose answers belong to it.
func (v *inVisit) visit(ctx context.Context, token, id string) (fhir.Record, About, error) {
	encounter, err := v.engine.Read(ctx, token, "Encounter", id)
	if err != nil {
		return nil, About{}, err
	}
	return encounter, About{Patient: strings.TrimPrefix(reference(encounter, "subject"), "Patient/"), Visit: id}, nil
}

func (v *inVisit) show(r *http.Request, s server.Session) (any, error) {
	_, whose, err := v.visit(r.Context(), s.Token, r.PathValue("id"))
	if err != nil {
		return nil, err
	}
	record, err := Read(r.Context(), v.engine, s.Token, whose)
	if err != nil {
		return nil, err
	}
	return given{In(record)}, nil
}

func (v *inVisit) save(r *http.Request, s server.Session) (any, error) {
	if err := s.Named(); err != nil {
		return nil, err
	}
	var form struct {
		Form    string   `json:"form"`
		Read    Values   `json:"read"`
		Answers Values   `json:"answers"`
		Tried   []Values `json:"tried"`
	}
	if err := server.Read(r, &form); err != nil {
		return nil, err
	}
	encounter, whose, err := v.visit(r.Context(), s.Token, r.PathValue("id"))
	if err != nil {
		return nil, err
	}
	asked, err := setup.FormInUse(r.Context(), v.engine, s.Token, "visit-form")
	if err != nil {
		return nil, err
	}
	record, err := Read(r.Context(), v.engine, s.Token, whose)
	if err != nil {
		return nil, err
	}
	sent := Sent{form.Read, form.Answers, form.Tried}
	if wrong := Check(asked.Fields, ValuesIn(record), &sent); len(wrong) > 0 {
		return nil, Refuse(wrong, &form.Form, asked)
	}
	// Someone finished the visit, but repeating what is saved already is harmless.
	left, err := sent.changes(ValuesIn(record))
	if err != nil {
		return nil, err
	}
	status, _ := encounter["status"].(string)
	if len(left) > 0 && !slices.Contains([]string{"in-progress", "arrived", "triaged", "onleave"}, status) {
		return nil, fhir.ErrChanged
	}
	if record, err = Save(r.Context(), v.engine, s.Token, whose, asked, sent); err != nil {
		return nil, err
	}
	return given{In(record)}, nil
}

// Refuse says what is wrong in a form, by the ids of its fields. If the screen showed another
// version of the form than the one in use, that is the reason, and it must fetch the new one.
func Refuse(wrong []string, shown *string, now setup.Form) error {
	if shown != nil && *shown != now.Version {
		return &server.Problem{Status: http.StatusConflict, Code: "form_changed"}
	}
	problem := &server.Problem{Status: http.StatusUnprocessableEntity, Code: "invalid"}
	for _, id := range wrong {
		problem.Fields = append(problem.Fields, server.Field{Name: id, Code: "invalid"})
	}
	return problem
}

// UnansweredIn returns the ids of the clinic's required questions without an answer in a visit.
// Ask it before the visit is finished. After an error nobody knows.
func UnansweredIn(ctx context.Context, engine *fhir.Client, token string, form setup.Form, visit About) ([]string, error) {
	if len(Unanswered(form.Fields, nil, nil)) == 0 {
		return nil, nil // nothing is required
	}
	record, err := Read(ctx, engine, token, visit)
	if err != nil {
		return nil, err
	}
	return Unanswered(form.Fields, ValuesIn(record), nil), nil
}
