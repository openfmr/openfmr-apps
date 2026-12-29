package visits

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/openfmr/openfmr-apps/clinic/internal/setup"
	"github.com/openfmr/openfmr-apps/kit/fhir"
	"github.com/openfmr/openfmr-apps/kit/server"
)

// Both are extensions of the Encounter. So what was skipped is saved with the version of the
// visit, and finishing can neither miss nor lose it.
const (
	workflowPart = "https://openfmr.com/fhir/clinic-visit-workflow" // the kind of visit, and the version of the setup it started with
	skippedPart  = "https://openfmr.com/fhir/clinic-skipped-step"
)

// Skipped is a step that was left out, and why.
type Skipped struct {
	Step   string   `json:"step"`
	Name   string   `json:"name,omitempty"` // the clinic's own words for it then
	Parts  []string `json:"parts"`
	Reason string   `json:"reason"`
	By     string   `json:"by,omitempty"`   // empty if the login has no name
	Role   string   `json:"role,omitempty"` // of that person
	At     string   `json:"at"`
}

var kindOf = map[string]string{"vitals": "vital", "notes": "note", "diagnoses": "diagnosis"}

// choose finds the kind of visit to start, in the setup that is in use now. It returns nil if the
// usual workflow counts. The screens know the usual one, and it requires nothing.
func (v *visits) choose(ctx context.Context, token, id string) (*setup.VisitType, string, error) {
	used, err := setup.InUse(ctx, v.engine, token, "workflow")
	if err != nil {
		return nil, "", err
	}
	if used.Setup == nil {
		if id != "" {
			return nil, "", changed
		}
		return nil, "", nil
	}
	var w setup.Workflow
	if err := json.Unmarshal(used.Setup, &w); err != nil {
		return nil, "", err
	}
	offered := slices.DeleteFunc(w.Types, func(t setup.VisitType) bool { return t.Hidden || id != "" && t.ID != id })
	switch {
	case len(offered) == 1:
		return &offered[0], used.Version, nil
	case id == "" && len(offered) > 1:
		return nil, "", &server.Problem{Status: http.StatusUnprocessableEntity, Code: "invalid", Fields: []server.Field{{Name: "type", Code: "invalid"}}}
	}
	return nil, "", changed // someone took it out of the setup
}

func keepWorkflow(encounter fhir.Record, t *setup.VisitType, version string) {
	encounter["extension"] = []any{extension(workflowPart, "type", t.ID, "version", version)}
	if name := t.Name(); name != "" {
		encounter["type"] = []any{map[string]any{"text": name}}
	}
}

// workflowOf returns the workflow that the visit started with, or nil if the usual one counts.
// Then problem says why, if the visit has one that can't be used.
func (v *visits) workflowOf(ctx context.Context, token string, encounter fhir.Record) (t *setup.VisitType, problem string, err error) {
	kept := extensions(encounter, workflowPart)
	if len(kept) == 0 {
		return nil, "", nil
	}
	version := inside(kept[0], "version")
	if !fhir.ValidID(version) {
		return nil, "broken", nil
	}
	used, err := setup.At(ctx, v.engine, token, "workflow", version)
	var refused *fhir.Refused
	if errors.As(err, &refused) {
		switch refused.Status {
		case http.StatusForbidden:
			return nil, "not_allowed", nil
		case http.StatusNotFound, http.StatusGone:
			return nil, "broken", nil
		}
	}
	if err != nil {
		return nil, "", err // it may be there again in a moment
	}
	var w setup.Workflow
	if used.Setup != nil && json.Unmarshal(used.Setup, &w) == nil {
		for _, t := range w.Types {
			if t.ID == inside(kept[0], "type") {
				return &t, "", nil
			}
		}
	}
	return nil, cmp.Or(used.Problem, "broken"), nil
}

func (v *visits) skip(r *http.Request, s server.Session) (any, error) {
	id := r.PathValue("id")
	var form struct{ Step, Reason, Version string }
	if err := server.Read(r, &form); err != nil {
		return nil, err
	}
	if form.Version == "" {
		return nil, badRequest
	}
	form.Reason = strings.TrimSpace(form.Reason)
	if form.Reason == "" || utf8.RuneCountInString(form.Reason) > maxText || strings.ContainsFunc(form.Reason, unicode.IsControl) {
		return nil, &server.Problem{Status: http.StatusUnprocessableEntity, Code: "invalid", Fields: []server.Field{{Name: "reason", Code: "invalid"}}}
	}
	encounter, err := v.read(r.Context(), s.Token, id)
	if err != nil {
		return nil, err
	}
	visit, err := v.load(r.Context(), s.Token, id)
	if err != nil {
		return nil, err
	}
	for _, before := range visit.Skipped {
		if before.Step == form.Step {
			if before.Reason == form.Reason {
				return visit, nil // the last answer was lost
			}
			return nil, changed
		}
	}
	step := visit.step(func(s setup.Step) bool { return s.ID == form.Step })
	if step == nil {
		return nil, notFound
	}
	// Something may be recorded in it already, and the rest be impossible to get.
	if !isOpen(encounter) || fhir.Version(encounter) != form.Version {
		return nil, changed
	}
	parts := []string{"step", step.ID, "reason", form.Reason, "at", v.moment(), "by", s.UserName, "role", s.Role}
	if len(step.Names) > 0 {
		parts = append(parts, "name", step.Name())
	}
	for _, p := range step.Parts {
		parts = append(parts, "part", p)
	}
	all, _ := encounter["extension"].([]any)
	encounter["extension"] = append(all, extension(skippedPart, parts...))
	if _, err := v.engine.Update(r.Context(), s.Token, encounter); err != nil {
		return nil, err
	}
	return v.load(r.Context(), s.Token, id)
}

func skippedIn(encounter fhir.Record) []Skipped {
	list := []Skipped{}
	for _, e := range extensions(encounter, skippedPart) {
		s := Skipped{Step: inside(e, "step"), Name: inside(e, "name"), Parts: []string{}, Reason: inside(e, "reason"),
			By: inside(e, "by"), Role: inside(e, "role"), At: inside(e, "at")}
		for _, p := range extensions(e, "part") {
			s.Parts = append(s.Parts, text(p, "valueString"))
		}
		list = append(list, s)
	}
	return list
}

// The steps of the usual workflow in clinic/web/src/visits/setup.ts. None is required.
var usualSteps = []setup.Step{{ID: "vitals", Parts: []string{"vitals"}}, {ID: "notes", Parts: []string{"notes"}}, {ID: "diagnoses", Parts: []string{"diagnoses"}}}

// step returns a step of the visit's workflow that people see, or nil.
func (visit *Visit) step(which func(setup.Step) bool) *setup.Step {
	steps := usualSteps
	if visit.Workflow != nil {
		steps = visit.Workflow.Steps
	}
	for _, s := range steps {
		if !s.Hidden && which(s) {
			return &s
		}
	}
	return nil
}

// done says whether something is recorded in every part of a step, or the step was skipped.
func (visit *Visit) done(s setup.Step) bool {
	if slices.ContainsFunc(visit.Skipped, func(k Skipped) bool { return k.Step == s.ID }) {
		return true
	}
	return !slices.ContainsFunc(s.Parts, func(part string) bool {
		return !slices.ContainsFunc(visit.Parts, func(p Part) bool { return p.Kind == kindOf[part] })
	})
}

// waits says whether another step must be done before something new is recorded in this part.
func (visit *Visit) waits(kind string) bool {
	step := visit.step(func(s setup.Step) bool {
		return slices.ContainsFunc(s.Parts, func(p string) bool { return kindOf[p] == kind })
	})
	return step != nil && visit.step(func(s setup.Step) bool { return slices.Contains(step.After, s.ID) && !visit.done(s) }) != nil
}

// complete refuses to finish a visit while a required step is neither done nor skipped with a
// reason. The screen says so earlier; this counts for whatever else calls the server.
func (v *visits) complete(ctx context.Context, token string, encounter fhir.Record) error {
	if len(extensions(encounter, workflowPart)) > 0 {
		visit, err := v.load(ctx, token, text(encounter, "id"))
		if err != nil {
			return err
		}
		if visit.step(func(s setup.Step) bool { return s.Required && !visit.done(s) }) != nil {
			return &server.Problem{Status: http.StatusUnprocessableEntity, Code: "invalid", Fields: []server.Field{{Name: "steps", Code: "invalid"}}}
		}
	}
	// What else must be there before a visit is finished is asked here.
	return nil
}

// extension holds texts by name. Empty ones are left out.
func extension(url string, namesAndTexts ...string) map[string]any {
	parts := []any{}
	for i := 0; i < len(namesAndTexts); i += 2 {
		if namesAndTexts[i+1] != "" {
			parts = append(parts, map[string]any{"url": namesAndTexts[i], "valueString": namesAndTexts[i+1]})
		}
	}
	return map[string]any{"url": url, "extension": parts}
}

func extensions(of map[string]any, url string) []map[string]any {
	var found []map[string]any
	all, _ := of["extension"].([]any)
	for _, e := range all {
		if text(object(e), "url") == url {
			found = append(found, object(e))
		}
	}
	return found
}

func inside(extension map[string]any, name string) string {
	for _, e := range extensions(extension, name) {
		return text(e, "valueString")
	}
	return ""
}
