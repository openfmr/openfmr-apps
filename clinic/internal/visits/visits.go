// Package visits starts, fills in and finishes visits.
package visits

import (
	"context"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/openfmr/openfmr-apps/clinic/internal/patients"
	"github.com/openfmr/openfmr-apps/clinic/internal/setup"
	"github.com/openfmr/openfmr-apps/kit/fhir"
	"github.com/openfmr/openfmr-apps/kit/server"
)

// Line is what a list shows about a visit.
type Line struct {
	ID        string   `json:"id"`
	Started   string   `json:"started"`
	Finished  bool     `json:"finished"`
	Unclear   bool     `json:"unclear,omitempty"` // nobody recorded whether it is finished
	Diagnoses []string `json:"diagnoses,omitempty"`
}

// Person is what a visit shows about its patient.
type Person struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	BirthDate string `json:"birthDate,omitempty"`
	Gender    string `json:"gender,omitempty"`
}

// Visit is one visit with everything recorded in it.
type Visit struct {
	ID       string `json:"id"`
	Version  string `json:"version"`
	Patient  Person `json:"patient"`
	Started  string `json:"started"`
	Ended    string `json:"ended,omitempty"`
	Finished bool   `json:"finished"`
	Unclear  bool   `json:"unclear,omitempty"` // like in Line; nothing can be recorded then
	Parts    []Part `json:"parts"`

	// The workflow that the visit started with. Without one, the usual one counts, and
	// WorkflowProblem says why if there should have been one: "broken" or "not_allowed".
	Workflow        *setup.VisitType `json:"workflow,omitempty"`
	WorkflowProblem string           `json:"workflowProblem,omitempty"`
	Skipped         []Skipped        `json:"skipped"`

	// Refused are the parts that this person may not see: "vitals", "notes", "diagnoses",
	// "prescriptions" or "answers".
	Refused []string `json:"refused,omitempty"`
}

// Visits that are only planned, were cancelled or were entered by mistake are not shown.
var (
	open   = []string{"in-progress", "arrived", "triaged", "onleave"}
	closed = []string{"finished", "unknown"}
)

var (
	badRequest = &server.Problem{Status: http.StatusBadRequest, Code: "bad_request"}
	notAllowed = &server.Problem{Status: http.StatusForbidden, Code: "not_allowed"}
	notFound   = &server.Problem{Status: http.StatusNotFound, Code: "not_found"}
	changed    = &server.Problem{Status: http.StatusConflict, Code: "changed_by_someone_else"}
)

// Each part of a visit is a type of record, and people have rights for each type.
var seen = []struct{ part, kind string }{
	{"vitals", "Observation"}, {"notes", "ClinicalImpression"}, {"diagnoses", "Condition"},
	{"prescriptions", "MedicationRequest"}, {"answers", "QuestionnaireResponse"},
}

// sees returns what to ask the engine for together with a visit, and the parts that this person may
// not see. The engine would refuse the whole question because of one of them.
func sees(s server.Session) (include, refused []string) {
	for _, one := range seen {
		if !s.May("rs", one.kind) {
			refused = append(refused, one.part)
		} else if one.part != "answers" { // the package forms reads these
			include = append(include, one.kind+":encounter")
		}
	}
	return include, refused
}

type visits struct {
	engine *fhir.Client
	now    func() time.Time
}

// Register adds the addresses about visits.
func Register(app *server.App, engine *fhir.Client) {
	v := &visits{engine, time.Now}
	app.Handle("POST /api/patients/{id}/visits", v.list)
	app.Handle("GET /api/visits/{id}", v.show)
	app.Handle("PUT /api/visits/{id}", v.start)
	app.Handle("PUT /api/visits/{id}/parts/{part}", v.savePart)
	app.Handle("PUT /api/visits/{id}/prescriptions/{prescription}", v.prescribe)
	app.Handle("POST /api/visits/{id}/skip", v.skip)
	app.Handle("POST /api/visits/{id}/finish", v.finish)
}

func (v *visits) list(r *http.Request, s server.Session) (any, error) {
	patient := r.PathValue("id")
	if !fhir.ValidID(patient) {
		return nil, notFound
	}
	var question struct{ Cursor string }
	if err := server.Read(r, &question); err != nil {
		return nil, err
	}
	conditions := url.Values{
		"patient": {patient},
		"status":  {strings.Join(append(slices.Clone(open), closed...), ",")},
		"_sort":   {"-date"},
		"_count":  {"20"},
	}
	var refused []string
	if s.May("rs", "Condition") {
		conditions.Set("_revinclude", "Condition:encounter")
	} else {
		refused = []string{"diagnoses"}
	}
	page, err := v.engine.Search(r.Context(), s.Token, "Encounter", conditions, question.Cursor)
	if err != nil {
		return nil, err
	}
	answer := struct {
		Visits  []Line   `json:"visits"`
		Cursor  string   `json:"cursor,omitempty"`
		Refused []string `json:"refused,omitempty"`
	}{[]Line{}, page.Cursor, refused}
	for _, encounter := range page.Matches {
		line := Line{ID: text(encounter, "id"), Started: started(encounter), Finished: isFinished(encounter), Unclear: isUnclear(encounter)}
		for _, part := range partsOf(encounter, page.Included) {
			line.Diagnoses = append(line.Diagnoses, part.Text)
		}
		answer.Visits = append(answer.Visits, line)
	}
	return answer, nil
}

func (v *visits) show(r *http.Request, s server.Session) (any, error) {
	return v.load(r.Context(), s, r.PathValue("id"))
}

func (v *visits) load(ctx context.Context, who server.Session, id string) (*Visit, error) {
	if !fhir.ValidID(id) {
		return nil, notFound
	}
	include, refused := sees(who)
	// The engine refuses to include more than 1,000 records, so this list is never cut off in silence.
	page, err := v.engine.Search(ctx, who.Token, "Encounter", url.Values{
		"_id":         {id},
		"_include":    {"Encounter:subject:Patient"},
		"_revinclude": include,
	}, "")
	if err != nil {
		return nil, err
	}
	if len(page.Matches) != 1 || !shown(page.Matches[0]) {
		return nil, notFound
	}
	encounter := page.Matches[0]
	visit := &Visit{ID: id, Version: fhir.Version(encounter), Started: started(encounter),
		Finished: isFinished(encounter), Unclear: isUnclear(encounter), Parts: partsOf(encounter, page.Included), Skipped: skippedIn(encounter), Refused: refused}
	if visit.Finished {
		visit.Ended = text(object(encounter["period"]), "end")
	}
	for _, record := range page.Included {
		if text(record, "resourceType") == "Patient" && reference(encounter, "subject") == "Patient/"+text(record, "id") {
			visit.Patient = Person{text(record, "id"), patients.Name(record), text(record, "birthDate"), text(record, "gender")}
		}
	}
	if visit.Patient.ID == "" {
		return nil, notFound // recording something without knowing about whom is not safe
	}
	visit.Workflow, visit.WorkflowProblem = workflowOf(encounter)
	return visit, nil
}

var uuid = regexp.MustCompile(`^[0-9a-f]{8}(-[0-9a-f]{4}){3}-[0-9a-f]{12}$`)

func (v *visits) start(r *http.Request, s server.Session) (any, error) {
	id := r.PathValue("id")
	var form struct {
		PatientID string `json:"patientId"`
		Type      string `json:"type"`
		// AppointmentID says that the patient came for an appointment. An appointment has one visit at most.
		AppointmentID string `json:"appointmentId"`
		Language      string `json:"language"` // of the screen, for the words in Encounter.type
	}
	if err := server.Read(r, &form); err != nil {
		return nil, err
	}
	if !uuid.MatchString(id) {
		return nil, badRequest
	}
	// The engine would refuse an unknown patient too, but with an answer that looks like a mistake in a form.
	if _, err := v.engine.Read(r.Context(), s.Token, "Patient", form.PatientID); err != nil {
		return nil, err
	}
	var appointment fhir.Record
	if form.AppointmentID != "" {
		var visit string
		var err error
		if appointment, visit, err = v.arriving(r.Context(), s.Token, form.AppointmentID, form.PatientID); err != nil {
			return nil, err
		}
		if visit != "" {
			return v.load(r.Context(), s, visit) // the patient is checked in already
		}
	}
	encounter, err := v.engine.Read(r.Context(), s.Token, "Encounter", id)
	if absent(err) {
		record := fhir.Record{
			"resourceType": "Encounter",
			"status":       "in-progress",
			"class": map[string]any{"system": "http://terminology.hl7.org/CodeSystem/v3-ActCode",
				"code": "AMB", "display": "ambulatory"},
			"subject": map[string]any{"reference": "Patient/" + form.PatientID},
			"period":  map[string]any{"start": v.moment()},
		}
		start, err := v.choose(r.Context(), s.Token, form.Type)
		if err != nil {
			return nil, err
		}
		if err := start.keep(record, form.Language); err != nil {
			return nil, err
		}
		if appointment != nil {
			visit, err := v.checkIn(r.Context(), s.Token, appointment, record, id)
			if err != nil {
				return nil, err
			}
			return v.load(r.Context(), s, visit)
		}
		if encounter, err = v.engine.CreateAs(r.Context(), s.Token, id, record); err != nil {
			return nil, err
		}
	} else if err != nil {
		return nil, err
	}
	if reference(encounter, "subject") != "Patient/"+form.PatientID {
		return nil, notFound // the id belongs to a visit of another patient
	}
	visit, err := v.load(r.Context(), s, id)
	if err != nil {
		return nil, err
	}
	if kept := extensions(encounter, workflowPart); form.Type != "" && (len(kept) == 0 || inside(kept[0], "type", "valueCode") != form.Type) {
		return nil, changed // it started as another kind, and the answer to that was lost
	}
	return visit, nil
}

func (v *visits) finish(r *http.Request, s server.Session) (any, error) {
	id := r.PathValue("id")
	var form struct {
		Version string `json:"version"`
	}
	if err := server.Read(r, &form); err != nil {
		return nil, err
	}
	if form.Version == "" {
		return nil, badRequest
	}
	encounter, err := v.read(r.Context(), s.Token, id)
	if err != nil {
		return nil, err
	}
	if isUnclear(encounter) {
		return nil, changed
	}
	// Already finished: the last answer was lost, or a colleague was faster. Both are fine.
	if isOpen(encounter) {
		if fhir.Version(encounter) != form.Version {
			return nil, changed
		}
		if err := v.complete(r.Context(), s, encounter); err != nil {
			return nil, err
		}
		encounter["status"] = "finished"
		period := object(encounter["period"])
		if period == nil {
			period = map[string]any{}
			encounter["period"] = period
		}
		period["end"] = v.moment()
		// A start from a clock that runs ahead must not make the visit end before it began.
		if start, err := time.Parse(time.RFC3339, text(period, "start")); err == nil && start.After(v.now()) {
			period["end"] = period["start"]
		}
		if _, err := v.engine.Update(r.Context(), s.Token, encounter); err != nil {
			return nil, err
		}
	}
	return v.load(r.Context(), s, id)
}

// read returns the record of a visit, if it is one that the app shows.
func (v *visits) read(ctx context.Context, token, id string) (fhir.Record, error) {
	encounter, err := v.engine.Read(ctx, token, "Encounter", id)
	if err != nil {
		return nil, err
	}
	if !shown(encounter) {
		return nil, notFound
	}
	return encounter, nil
}

// moment is now, as FHIR writes it. The screens turn it into the time zone of whoever looks.
func (v *visits) moment() string { return v.now().UTC().Format(time.RFC3339) }

func isOpen(encounter fhir.Record) bool { return slices.Contains(open, text(encounter, "status")) }

func isFinished(encounter fhir.Record) bool { return text(encounter, "status") == "finished" }

func isUnclear(encounter fhir.Record) bool { return text(encounter, "status") == "unknown" }

func shown(encounter fhir.Record) bool {
	return isOpen(encounter) || slices.Contains(closed, text(encounter, "status"))
}

func started(encounter fhir.Record) string {
	if start := text(object(encounter["period"]), "start"); start != "" {
		return start
	}
	return text(object(encounter["meta"]), "lastUpdated")
}

func object(v any) map[string]any {
	o, _ := v.(map[string]any)
	return o
}

func text(o map[string]any, key string) string {
	s, _ := o[key].(string)
	return s
}

func reference(record fhir.Record, key string) string { return text(object(record[key]), "reference") }
