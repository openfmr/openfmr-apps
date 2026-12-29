package forms

import (
	"context"
	"net/http"
	"net/url"
	"slices"
	"strings"

	"github.com/openfmr/openfmr-apps/clinic/internal/setup"
	"github.com/openfmr/openfmr-apps/clinic/internal/vitals"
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

// Missing are the ids of what the clinic requires in a visit and what is not recorded.
type Missing struct{ Vitals, Fields []string }

// MissingInVisit looks for what is still missing. Ask it before a visit is finished. The vital
// signs are apart, because the step that asks for them can be skipped. After an error nobody knows.
func MissingInVisit(ctx context.Context, engine *fhir.Client, token, visitID string) (Missing, error) {
	missing := Missing{Vitals: []string{}, Fields: []string{}}
	form, err := setup.FormInUse(ctx, engine, token, "visit-form")
	if err != nil {
		return Missing{}, err
	}
	needed := func(v setup.Vital) bool { return v.Required && !v.Hidden }
	if slices.ContainsFunc(form.Vitals, needed) {
		recorded, err := vitalsIn(ctx, engine, token, visitID)
		if err != nil {
			return Missing{}, err
		}
		for _, v := range form.Vitals {
			if needed(v) && !recorded[v.ID] {
				missing.Vitals = append(missing.Vitals, v.ID)
			}
		}
	}
	if len(Unanswered(form.Fields, nil, nil)) == 0 {
		return missing, nil
	}
	v := &inVisit{engine}
	_, whose, err := v.visit(ctx, token, visitID)
	if err != nil {
		return Missing{}, err
	}
	record, err := Read(ctx, engine, token, whose)
	if err != nil {
		return Missing{}, err
	}
	missing.Fields = append(missing.Fields, Unanswered(form.Fields, ValuesIn(record), nil)...)
	return missing, nil
}

// vitalsIn returns the names of the vital signs that have a value in a visit.
func vitalsIn(ctx context.Context, engine *fhir.Client, token, visitID string) (map[string]bool, error) {
	recorded := map[string]bool{}
	for cursor := ""; ; {
		page, err := engine.Search(ctx, token, "Observation", url.Values{"encounter": {visitID}, "_count": {"100"}}, cursor)
		if err != nil {
			return nil, err
		}
		for _, o := range page.Matches {
			if o["status"] == "entered-in-error" || o["status"] == "cancelled" {
				continue
			}
			for name, sign := range vitals.All {
				if has(o, sign.Code) && (sign.Lower.Code == "" && o["valueQuantity"] != nil || sign.Lower.Code != "" && (measured(o, sign.Upper.Code) || measured(o, sign.Lower.Code))) {
					recorded[name] = true
				}
			}
		}
		if cursor = page.Cursor; cursor == "" {
			return recorded, nil
		}
	}
}

// has reports whether a record, or one of its components, has this LOINC code.
func has(record map[string]any, code string) bool {
	concept, _ := record["code"].(map[string]any)
	codings, _ := concept["coding"].([]any)
	return slices.ContainsFunc(codings, func(c any) bool {
		coding, _ := c.(map[string]any)
		return coding["system"] == "http://loinc.org" && coding["code"] == code
	})
}

func measured(record map[string]any, code string) bool {
	components, _ := record["component"].([]any)
	return slices.ContainsFunc(components, func(c any) bool {
		component, _ := c.(map[string]any)
		return has(component, code) && component["valueQuantity"] != nil
	})
}
