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

	"github.com/openfmr/openfmr-apps/kit/fhir"
	"github.com/openfmr/openfmr-apps/kit/server"
)

// Line is what a list shows about a visit.
type Line struct {
	ID        string   `json:"id"`
	Started   string   `json:"started"`
	Finished  bool     `json:"finished"`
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
	Parts    []Part `json:"parts"`
}

// Visits that are only planned, were cancelled or were entered by mistake are not shown.
var (
	open  = []string{"in-progress", "arrived", "triaged", "onleave"}
	ended = []string{"finished", "unknown"}
)

var (
	badRequest = &server.Problem{Status: http.StatusBadRequest, Code: "bad_request"}
	notFound   = &server.Problem{Status: http.StatusNotFound, Code: "not_found"}
	changed    = &server.Problem{Status: http.StatusConflict, Code: "changed_by_someone_else"}
)

type visits struct {
	engine *fhir.Client
	now    func() time.Time
}

// Register adds the addresses about visits.
func Register(app *server.App, engine *fhir.Client) {
	v := &visits{engine, time.Now}
	app.Handle("GET /api/patients/{id}/visits", v.list)
	app.Handle("GET /api/visits/{id}", v.show)
	app.Handle("PUT /api/visits/{id}", v.start)
	app.Handle("PUT /api/visits/{id}/parts/{part}", v.savePart)
	app.Handle("POST /api/visits/{id}/finish", v.finish)
}

func (v *visits) list(r *http.Request, s server.Session) (any, error) {
	patient := r.PathValue("id")
	if !fhir.ValidID(patient) {
		return nil, notFound
	}
	page, err := v.engine.Search(r.Context(), s.Token, "Encounter", url.Values{
		"patient":     {patient},
		"status":      {strings.Join(append(slices.Clone(open), ended...), ",")},
		"_sort":       {"-date"},
		"_count":      {"20"},
		"_revinclude": {"Condition:encounter"},
	}, r.URL.Query().Get("cursor"))
	if err != nil {
		return nil, err
	}
	answer := struct {
		Visits []Line `json:"visits"`
		Cursor string `json:"cursor,omitempty"`
	}{[]Line{}, page.Cursor}
	for _, encounter := range page.Matches {
		line := Line{ID: text(encounter, "id"), Started: started(encounter), Finished: !isOpen(encounter)}
		for _, part := range partsOf(encounter, page.Included) {
			line.Diagnoses = append(line.Diagnoses, part.Text)
		}
		answer.Visits = append(answer.Visits, line)
	}
	return answer, nil
}

func (v *visits) show(r *http.Request, s server.Session) (any, error) {
	return v.load(r.Context(), s.Token, r.PathValue("id"))
}

func (v *visits) load(ctx context.Context, token, id string) (*Visit, error) {
	if !fhir.ValidID(id) {
		return nil, notFound
	}
	// The engine refuses to include more than 1,000 records, so this list is never cut off in silence.
	page, err := v.engine.Search(ctx, token, "Encounter", url.Values{
		"_id":         {id},
		"_include":    {"Encounter:subject:Patient"},
		"_revinclude": {"Observation:encounter", "Condition:encounter", "ClinicalImpression:encounter"},
	}, "")
	if err != nil {
		return nil, err
	}
	if len(page.Matches) != 1 || !shown(page.Matches[0]) {
		return nil, notFound
	}
	encounter := page.Matches[0]
	visit := &Visit{ID: id, Version: fhir.Version(encounter), Started: started(encounter),
		Finished: !isOpen(encounter), Parts: partsOf(encounter, page.Included)}
	if visit.Finished {
		visit.Ended = text(object(encounter["period"]), "end")
	}
	for _, record := range page.Included {
		if text(record, "resourceType") == "Patient" && reference(encounter, "subject") == "Patient/"+text(record, "id") {
			visit.Patient = Person{text(record, "id"), name(record), text(record, "birthDate"), text(record, "gender")}
		}
	}
	if visit.Patient.ID == "" {
		return nil, notFound // recording something without knowing about whom is not safe
	}
	return visit, nil
}

var uuid = regexp.MustCompile(`^[0-9a-f]{8}(-[0-9a-f]{4}){3}-[0-9a-f]{12}$`)

func (v *visits) start(r *http.Request, s server.Session) (any, error) {
	id := r.PathValue("id")
	var form struct {
		PatientID string `json:"patientId"`
	}
	if err := server.Read(r, &form); err != nil {
		return nil, err
	}
	if !uuid.MatchString(id) || !fhir.ValidID(form.PatientID) {
		return nil, badRequest
	}
	// The engine would refuse an unknown patient too, but with an answer that looks like a mistake in a form.
	if _, err := v.engine.Read(r.Context(), s.Token, "Patient", form.PatientID); err != nil {
		return nil, err
	}
	encounter, err := v.engine.CreateAs(r.Context(), s.Token, id, fhir.Record{
		"resourceType": "Encounter",
		"status":       "in-progress",
		"class": map[string]any{"system": "http://terminology.hl7.org/CodeSystem/v3-ActCode",
			"code": "AMB", "display": "ambulatory"},
		"subject": map[string]any{"reference": "Patient/" + form.PatientID},
		"period":  map[string]any{"start": v.moment()},
	})
	if err != nil {
		return nil, err
	}
	if reference(encounter, "subject") != "Patient/"+form.PatientID {
		return nil, notFound // the id belongs to a visit of another patient
	}
	return v.load(r.Context(), s.Token, id)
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
	// Already finished: the last answer was lost, or a colleague was faster. Both are fine.
	if isOpen(encounter) {
		if fhir.Version(encounter) != form.Version {
			return nil, changed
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
	return v.load(r.Context(), s.Token, id)
}

// read returns the record of a visit, if it is one that the app shows.
func (v *visits) read(ctx context.Context, token, id string) (fhir.Record, error) {
	if !fhir.ValidID(id) {
		return nil, notFound
	}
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

func shown(encounter fhir.Record) bool {
	return isOpen(encounter) || slices.Contains(ended, text(encounter, "status"))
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

// name does the same as in the patients package, which does not share it yet.
func name(record fhir.Record) string {
	names, _ := record["name"].([]any)
	best, bestRank := "", -1
	for _, n := range names {
		n := object(n)
		rank, known := map[string]int{"official": 4, "usual": 3, "": 2, "old": 0}[text(n, "use")]
		if !known {
			rank = 1
		}
		words := strings.TrimSpace(text(n, "text"))
		if words == "" {
			var parts []string
			given, _ := n["given"].([]any)
			for _, g := range append(slices.Clone(given), n["family"]) {
				if g, _ := g.(string); g != "" {
					parts = append(parts, g)
				}
			}
			words = strings.Join(parts, " ")
		}
		if words != "" && rank > bestRank {
			best, bestRank = words, rank
		}
	}
	return best
}
