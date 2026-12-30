package visits

import (
	"context"
	"encoding/json"
	"net/http"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/openfmr/openfmr-apps/clinic/internal/forms"
	"github.com/openfmr/openfmr-apps/clinic/internal/setup"
	"github.com/openfmr/openfmr-apps/kit/fhir"
	"github.com/openfmr/openfmr-apps/kit/server"
)

// The first two are extensions of the Encounter. So what was skipped is saved with the version of the
// visit, and finishing can neither miss nor lose it. The visit has a copy of its kind of visit, so
// that waiting and finishing need neither the right to read the setup nor its older versions.
const (
	workflowPart = "https://openfmr.com/fhir/clinic-visit-workflow"
	skippedPart  = "https://openfmr.com/fhir/clinic-skipped-step"
	stepPart     = "https://openfmr.com/fhir/clinic-visit-step" // on a note, diagnosis or prescription: the step it was written in
)

// Skipped is a step that was left out, and why.
type Skipped struct {
	Step   string            `json:"step"`
	Names  map[string]string `json:"names,omitempty"` // the clinic's own words for it then, by language
	Parts  []string          `json:"parts"`
	Reason string            `json:"reason"`
	By     string            `json:"by,omitempty"`   // empty if the login has no name
	Role   string            `json:"role,omitempty"` // of that person
	At     string            `json:"at"`
}

var kindOf = map[string]string{"vitals": "vital", "notes": "note", "diagnoses": "diagnosis", "prescriptions": "prescription"}

// chosen is what a new visit starts with. Without a kind the usual workflow counts, and problem
// says why if the clinic has its own, which could not be read.
type chosen struct {
	kind             *setup.VisitType
	version, problem string
}

// choose finds the kind of visit to start, in the setup that is in use now. The screens know the
// usual one, and it requires nothing.
func (v *visits) choose(ctx context.Context, token, id string) (chosen, error) {
	used, err := setup.InUse(ctx, v.engine, token, "workflow")
	if err != nil {
		return chosen{}, err
	}
	if used.Setup == nil {
		if id != "" {
			return chosen{}, changed
		}
		return chosen{version: used.Version, problem: used.Problem}, nil
	}
	var w setup.Workflow
	if err := json.Unmarshal(used.Setup, &w); err != nil {
		return chosen{}, err
	}
	offered := slices.DeleteFunc(w.Types, func(t setup.VisitType) bool { return t.Hidden || id != "" && t.ID != id })
	switch {
	case len(offered) == 1:
		return chosen{kind: &offered[0], version: used.Version}, nil
	case id == "" && len(offered) > 1:
		return chosen{}, &server.Problem{Status: http.StatusUnprocessableEntity, Code: "invalid", Fields: []server.Field{{Name: "type", Code: "invalid"}}}
	}
	return chosen{}, changed // someone took it out of the setup
}

// keep writes into a new visit what it starts with.
func (c chosen) keep(encounter fhir.Record, language string) error {
	parts := []any{}
	if fhir.ValidID(c.version) {
		parts = append(parts, value("workflow", "valueReference", map[string]any{"reference": "PlanDefinition/clinic-workflow/_history/" + c.version}))
	}
	switch {
	case c.kind != nil:
		copied, err := json.Marshal(c.kind)
		if err != nil {
			return err
		}
		parts = append(parts, value("type", "valueCode", c.kind.ID), value("copy", "valueString", string(copied)))
		if len(c.kind.Names) > 0 {
			encounter["type"] = []any{map[string]any{"text": c.kind.Names.In(language), "_text": map[string]any{"extension": c.kind.Names.Translations()}}}
		}
	case c.problem != "":
		parts = append(parts, value("problem", "valueCode", c.problem))
	default:
		return nil
	}
	encounter["extension"] = []any{map[string]any{"url": workflowPart, "extension": parts}}
	return nil
}

// workflowOf returns the workflow that the visit started with, or nil if the usual one counts.
// Then problem says why, if the clinic had one that could not be used.
func workflowOf(encounter fhir.Record) (kind *setup.VisitType, problem string) {
	kept := extensions(encounter, workflowPart)
	if len(kept) == 0 {
		return nil, ""
	}
	if inside(kept[0], "problem", "valueCode") == "not_allowed" {
		return nil, "not_allowed"
	}
	if kind, ok := setup.ReadVisitType(inside(kept[0], "copy", "valueString")); ok {
		return kind, ""
	}
	return nil, "broken"
}

// StepNames is what the clinic called a step when this visit started, by language. It is empty if
// the step has no words of its own.
func StepNames(encounter fhir.Record, step string) map[string]string {
	kind, _ := workflowOf(encounter)
	if kind == nil || step == "" {
		return nil
	}
	for _, s := range kind.Steps {
		if s.ID == step {
			return s.Names
		}
	}
	return nil
}

// MadeByMistake reports whether somebody withdrew the whole visit.
func MadeByMistake(encounter fhir.Record) bool {
	return text(encounter, "status") == "entered-in-error"
}

func (v *visits) skip(r *http.Request, s server.Session) (any, error) {
	if err := s.Named(); err != nil {
		return nil, err
	}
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
	visit, err := v.load(r.Context(), s, id)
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
	for _, part := range step.Parts {
		if slices.Contains(visit.Refused, part) {
			return nil, notAllowed // it may be done already
		}
	}
	// Something may be recorded in it already, and the rest be impossible to get.
	if !isOpen(encounter) || fhir.Version(encounter) != form.Version {
		return nil, changed
	}
	parts := []any{value("step", "valueCode", step.ID), value("reason", "valueString", form.Reason), value("at", "valueDateTime", v.moment())}
	if s.UserName != "" {
		parts = append(parts, value("by", "valueString", s.UserName))
	}
	if role := s.Role(); role != "" {
		parts = append(parts, value("role", "valueCode", role))
	}
	if len(step.Names) > 0 {
		parts = append(parts, map[string]any{"url": "name", "extension": step.Names.Translations()})
	}
	for _, p := range step.Parts {
		parts = append(parts, value("part", "valueCode", p))
	}
	all, _ := encounter["extension"].([]any)
	encounter["extension"] = append(all, map[string]any{"url": skippedPart, "extension": parts})
	if _, err := v.engine.Update(r.Context(), s.Token, encounter); err != nil {
		return nil, err
	}
	return v.load(r.Context(), s, id)
}

func skippedIn(encounter fhir.Record) []Skipped {
	list := []Skipped{}
	for _, e := range extensions(encounter, skippedPart) {
		s := Skipped{Step: inside(e, "step", "valueCode"), Names: map[string]string{}, Parts: []string{}, Reason: inside(e, "reason", "valueString"),
			By: inside(e, "by", "valueString"), Role: inside(e, "role", "valueCode"), At: inside(e, "at", "valueDateTime")}
		for _, p := range extensions(e, "part") {
			s.Parts = append(s.Parts, text(p, "valueCode"))
		}
		for _, name := range extensions(e, "name") {
			for _, n := range extensions(name, setup.Translation) {
				s.Names[inside(n, "lang", "valueCode")] = inside(n, "content", "valueString")
			}
		}
		list = append(list, s)
	}
	return list
}

// The steps of the usual workflow in clinic/web/src/visits/setup.ts. None is required.
var usualSteps = []setup.Step{{ID: "vitals", Parts: []string{"vitals"}}, {ID: "notes", Parts: []string{"notes"}}, {ID: "diagnoses", Parts: []string{"diagnoses"}},
	{ID: "prescriptions", Parts: []string{"prescriptions"}}}

func (visit *Visit) steps() []setup.Step {
	if visit.Workflow != nil {
		return visit.Workflow.Steps
	}
	return usualSteps
}

// step returns a step that people see, or nil.
func (visit *Visit) step(which func(setup.Step) bool) *setup.Step {
	for _, s := range visit.steps() {
		if !s.Hidden && which(s) {
			return &s
		}
	}
	return nil
}

// place finds the step that something belongs to: the one it was written in. If nobody recorded
// that, or the visit has no such step, it is the first one that people see with this kind of
// record. So it counts somewhere, and never for two steps. Draft.place on the screen does the same.
func (visit *Visit) place(p Part) string {
	holds := func(s setup.Step) bool {
		return slices.ContainsFunc(s.Parts, func(part string) bool { return kindOf[part] == p.Kind })
	}
	first := ""
	for _, s := range visit.steps() {
		if holds(s) && s.ID == p.Step {
			return s.ID
		}
		if first == "" && holds(s) {
			first = s.ID
		}
	}
	if shown := visit.step(holds); shown != nil {
		return shown.ID
	}
	return first
}

// asked are the vital signs of the clinic's visit form as it is now, or nil for the usual ones.
type asked []setup.Vital

// lacking returns the ids of the required vital signs that are not recorded.
func (visit *Visit) lacking(form asked) []string {
	var missing []string
	for _, v := range form {
		if v.Required && !v.Hidden && !slices.ContainsFunc(visit.Parts, func(p Part) bool { return p.Vital == v.ID }) {
			missing = append(missing, v.ID)
		}
	}
	return missing
}

func (visit *Visit) skipped(s setup.Step) bool {
	return slices.ContainsFunc(visit.Skipped, func(k Skipped) bool { return k.Step == s.ID })
}

// done says whether a step was skipped, or something is recorded in every part of it, with all
// vital signs that the clinic requires. Most visits need no medicine, so prescriptions keep a step
// waiting only if there is nothing else in it. Draft.isDone on the screen says the same.
func (visit *Visit) done(s setup.Step, form asked) bool {
	if visit.skipped(s) {
		return true
	}
	return !slices.ContainsFunc(s.Parts, func(part string) bool {
		if part == "vitals" {
			// The clinic can have hidden all of them. Then there is nothing to wait for.
			if form != nil && !slices.ContainsFunc(form, func(v setup.Vital) bool { return !v.Hidden }) {
				return false
			}
			if len(visit.lacking(form)) > 0 {
				return true
			}
		}
		if part == "prescriptions" && len(s.Parts) > 1 {
			return false
		}
		return !slices.ContainsFunc(visit.Parts, func(p Part) bool { return p.Kind == kindOf[part] && visit.place(p) == s.ID })
	})
}

// begin checks the step of something new, and fills it in if only one is possible.
func (v *visits) begin(ctx context.Context, who server.Session, encounter fhir.Record, form *Part) error {
	refused := &server.Problem{Status: http.StatusUnprocessableEntity, Code: "invalid", Fields: []server.Field{{Name: "step", Code: "invalid"}}}
	visit := &Visit{}
	visit.Workflow, _ = workflowOf(encounter)
	var possible []setup.Step
	for _, s := range visit.steps() {
		if !s.Hidden && (form.Step == "" || form.Step == s.ID) && slices.ContainsFunc(s.Parts, func(p string) bool { return kindOf[p] == form.Kind }) {
			possible = append(possible, s)
		}
	}
	if len(possible) == 0 && form.Step == "" {
		return nil // no step asks for it, but nobody is kept from recording something
	}
	if len(possible) != 1 {
		return refused // no such step, or nobody said which one
	}
	step := possible[0]
	if form.Kind != "vital" {
		form.Step = step.ID
	}
	if len(step.After) == 0 {
		return nil
	}
	visit, err := v.load(ctx, who, text(encounter, "id"))
	if err != nil {
		return err
	}
	visitForm, err := setup.FormInUse(ctx, v.engine, who.Token, "visit-form")
	if err != nil {
		return err
	}
	if visit.step(func(s setup.Step) bool { return slices.Contains(step.After, s.ID) && !visit.done(s, visitForm.Vitals) }) != nil {
		return refused // it must wait
	}
	return nil
}

// complete refuses to finish a visit that lacks what the clinic requires: a step that is neither
// done nor skipped with a reason, a vital sign, or an answer to one of its own questions. The
// screen says so earlier; this counts for whatever else calls the server.
func (v *visits) complete(ctx context.Context, who server.Session, encounter fhir.Record) error {
	id := text(encounter, "id")
	visit, err := v.load(ctx, who, id)
	if err != nil {
		return err
	}
	if len(visit.Refused) > 0 {
		return notAllowed // who can't see what is recorded can't tell whether anything is missing
	}
	form, err := setup.FormInUse(ctx, v.engine, who.Token, "visit-form")
	if err != nil {
		return err // nobody knows what is required
	}
	problem := &server.Problem{Status: http.StatusUnprocessableEntity, Code: "invalid"}
	missing := func(names ...string) {
		for _, name := range names {
			problem.Fields = append(problem.Fields, server.Field{Name: name, Code: "invalid"})
		}
	}
	if visit.step(func(s setup.Step) bool { return s.Required && !visit.done(s, form.Vitals) }) != nil {
		missing("steps")
	}
	// Without a step that asks for them, or if it was skipped, nobody can be expected to measure.
	if visit.step(func(s setup.Step) bool { return slices.Contains(s.Parts, "vitals") && !visit.skipped(s) }) != nil {
		missing(visit.lacking(form.Vitals)...)
	}
	unanswered, err := forms.UnansweredIn(ctx, v.engine, who.Token, form, forms.About{Patient: visit.Patient.ID, Visit: id})
	if err != nil {
		return err
	}
	missing(unanswered...)
	if len(problem.Fields) > 0 {
		return problem
	}
	return nil
}

// value is a part of an extension. Kind is the FHIR name for the type of what is in it.
func value(url, kind string, content any) map[string]any {
	return map[string]any{"url": url, kind: content}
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

func inside(extension map[string]any, url, kind string) string {
	for _, e := range extensions(extension, url) {
		return text(e, kind)
	}
	return ""
}
