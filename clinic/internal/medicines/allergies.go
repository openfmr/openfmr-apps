// Package medicines keeps a patient's allergies and what is prescribed, and warns when the two
// don't fit together. The engine gives no such advice, so all of it is here.
package medicines

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/openfmr/openfmr-apps/clinic/internal/dates"
	"github.com/openfmr/openfmr-apps/clinic/internal/words"
	"github.com/openfmr/openfmr-apps/kit/fhir"
	"github.com/openfmr/openfmr-apps/kit/server"
)

const (
	snomed   = "http://snomed.info/sct"
	noneCode = "716186003" // "No known allergy": somebody asked, and the patient knows of none
	hl7      = "http://terminology.hl7.org/CodeSystem/"
	maxName  = 200
	maxText  = 500
	mostRead = 1000 // records of one patient
)

var (
	badRequest = &server.Problem{Status: http.StatusBadRequest, Code: "bad_request"}
	notAllowed = &server.Problem{Status: http.StatusForbidden, Code: "not_allowed"}
	notFound   = &server.Problem{Status: http.StatusNotFound, Code: "not_found"}
	changed    = &server.Problem{Status: http.StatusConflict, Code: "changed_by_someone_else"}

	uuid = regexp.MustCompile(`^[0-9a-f]{8}(-[0-9a-f]{4}){3}-[0-9a-f]{12}$`)
)

// Allergy is something that the patient must not get.
type Allergy struct {
	ID      string `json:"id"`
	Version string `json:"version,omitempty"`
	// To is empty if another program recorded an allergy without words. It must still be shown.
	To       string `json:"to"`
	Code     string `json:"code,omitempty"`
	Reaction string `json:"reaction,omitempty"`
	Severity string `json:"severity,omitempty"` // how bad the next time could be: "low", "high" or "unknown"
	Certain  *bool  `json:"certain,omitempty"`  // nil if nobody said
	State    string `json:"state,omitempty"`    // "active", "over" or, only when it is sent, "mistake"
	Recorded string `json:"recorded,omitempty"`
	By       string `json:"by,omitempty"` // whoever saved it last

	is concept
}

// Asked is a record that somebody asked the patient, who knows of no allergy.
type Asked struct {
	ID       string `json:"id"`
	Version  string `json:"version"`
	Recorded string `json:"recorded,omitempty"`
	By       string `json:"by,omitempty"`
}

// Allergies says what is known. An empty list alone never says that there are none: State does.
type Allergies struct {
	State     string    `json:"state"` // "none", "not_asked" or "recorded"
	Asked     *Asked    `json:"asked,omitempty"`
	Allergies []Allergy `json:"allergies"` // those that the patient has first, then those that are over; the newest first
	MaySave   bool      `json:"maySave,omitempty"`
}

type medicines struct {
	engine *fhir.Client
	now    func() time.Time
}

// Register adds the addresses about allergies, and about what is prescribed for a patient. To
// prescribe is a part of a visit, so the package visits has the address for that.
func Register(app *server.App, engine *fhir.Client) {
	m := &medicines{engine, time.Now}
	app.Handle("GET /api/patients/{id}/allergies", m.showAllergies)
	app.Handle("PUT /api/patients/{id}/allergies/{allergy}", m.saveAllergy)
	app.Handle("PUT /api/patients/{id}/allergies/none/{record}", m.saveNone)
	app.Handle("GET /api/patients/{id}/prescriptions", m.showPrescriptions)
	app.Handle("POST /api/patients/{id}/prescriptions/{prescription}/stop", m.stop)
}

func (m *medicines) showAllergies(r *http.Request, s server.Session) (any, error) {
	return allergiesOf(r.Context(), m.engine, s, r.PathValue("id"))
}

// allergiesOf reads what is known about a patient. Whatever goes wrong is an error, and never an
// empty list.
func allergiesOf(ctx context.Context, engine *fhir.Client, s server.Session, patient string) (*Allergies, error) {
	if !fhir.ValidID(patient) {
		return nil, notFound
	}
	records, all, err := every(ctx, engine, s.Token, "AllergyIntolerance", patient)
	if err != nil {
		return nil, err
	}
	if !all {
		return nil, errors.New("too many allergies to read all of them")
	}
	known := understand(records)
	known.MaySave = s.May("cu", "AllergyIntolerance")
	return known, nil
}

// every reads all records of one type about a patient, or says that there are too many.
func every(ctx context.Context, engine *fhir.Client, token, kind, patient string) (records []fhir.Record, all bool, err error) {
	for cursor := ""; ; {
		page, err := engine.Search(ctx, token, kind, url.Values{"patient": {patient}, "_count": {"200"}}, cursor)
		if err != nil {
			return nil, false, err
		}
		records = append(records, page.Matches...)
		if cursor = page.Cursor; cursor == "" {
			return records, true, nil
		}
		if len(records) >= mostRead || len(page.Matches) == 0 {
			return records, false, nil
		}
	}
}

// understand decides which of three things is true: there are allergies, somebody asked and none
// are known, or nobody asked. If another program saved an allergy and "none known", the allergy
// counts. One that is over leaves "none known" standing only if somebody asked after it was recorded.
func understand(records []fhir.Record) *Allergies {
	known := &Allergies{State: "not_asked", Allergies: []Allergy{}}
	var asked *Asked
	for _, record := range records {
		if isNone(record) {
			if at := text(record, "recordedDate"); stateIn(record) == "active" && (asked == nil || dates.Moment(at).After(dates.Moment(asked.Recorded))) {
				asked = &Asked{text(record, "id"), fhir.Version(record), at, By(record, "recorder")}
			}
		} else if a, ok := readAllergy(record); ok {
			known.Allergies = append(known.Allergies, a)
		}
	}
	slices.SortFunc(known.Allergies, func(a, b Allergy) int {
		if a.State != b.State {
			return strings.Compare(a.State, b.State) // "active" comes before "over"
		}
		if order := dates.Moment(b.Recorded).Compare(dates.Moment(a.Recorded)); order != 0 {
			return order
		}
		return strings.Compare(a.ID, b.ID)
	})
	if len(known.Allergies) > 0 {
		known.State = "recorded"
	}
	if asked != nil && !slices.ContainsFunc(known.Allergies, func(a Allergy) bool {
		return a.State == "active" || !dates.Moment(asked.Recorded).After(dates.Moment(a.Recorded))
	}) {
		known.State, known.Asked = "none", asked
	}
	return known
}

func isNone(record fhir.Record) bool {
	return slices.ContainsFunc(list(object(record["code"])["coding"]), func(one any) bool {
		return text(object(one), "system") == snomed && text(object(one), "code") == noneCode
	})
}

// stateIn is "mistake", "over" or "active". What doesn't say so counts as active.
func stateIn(record fhir.Record) string {
	switch {
	case has(record["verificationStatus"], "entered-in-error"):
		return "mistake"
	case has(record["verificationStatus"], "refuted"), has(record["clinicalStatus"], "inactive"), has(record["clinicalStatus"], "resolved"):
		return "over"
	}
	return "active"
}

// readAllergy says no if it was entered by mistake.
func readAllergy(record fhir.Record) (Allergy, bool) {
	a := Allergy{ID: text(record, "id"), Version: fhir.Version(record), State: stateIn(record),
		Recorded: text(record, "recordedDate"), By: By(record, "recorder")}
	a.is.add(record["code"])
	var happens []string
	for _, one := range list(record["reaction"]) {
		a.is.add(object(one)["substance"])
		for _, m := range list(object(one)["manifestation"]) {
			var is concept
			if is.add(m); is.name() != "" && !slices.Contains(happens, is.name()) {
				happens = append(happens, is.name())
			}
		}
	}
	a.To, a.Reaction = a.is.name(), strings.Join(happens, ", ")
	if len(a.is.codes) > 0 {
		_, a.Code, _ = strings.Cut(a.is.codes[0], "|")
	}
	a.Severity = map[string]string{"low": "low", "high": "high", "unable-to-assess": "unknown"}[text(record, "criticality")]
	if status := list(object(record["verificationStatus"])["coding"]); len(status) > 0 {
		certain := has(record["verificationStatus"], "confirmed")
		a.Certain = &certain
	}
	return a, a.State != "mistake"
}

func (a Allergy) same(other Allergy) bool {
	sure := func(a Allergy) string {
		if a.Certain == nil {
			return ""
		}
		return map[bool]string{true: "yes", false: "no"}[*a.Certain]
	}
	return a.To == other.To && a.Reaction == other.Reaction && a.Severity == other.Severity && a.State == other.State && sure(a) == sure(other)
}

// check compares with what was there before, because another program can have saved what we would not.
func (a *Allergy) check(before *Allergy) error {
	var wrong []string
	a.To, a.Reaction = words.Tidy(a.To), words.Tidy(a.Reaction)
	if before == nil {
		before = &Allergy{To: "?"} // a new one needs words
	}
	if a.To != before.To && (a.To == "" || utf8.RuneCountInString(a.To) > maxName) {
		wrong = append(wrong, "to")
	}
	if a.Reaction != before.Reaction && utf8.RuneCountInString(a.Reaction) > maxText {
		wrong = append(wrong, "reaction")
	}
	if !slices.Contains([]string{"", "low", "high", "unknown"}, a.Severity) {
		wrong = append(wrong, "severity")
	}
	if a.State == "" {
		a.State = "active"
	}
	if !slices.Contains([]string{"active", "over", "mistake"}, a.State) {
		wrong = append(wrong, "state")
	}
	return invalid(wrong)
}

func (m *medicines) saveAllergy(r *http.Request, s server.Session) (any, error) {
	if err := s.Named(); err != nil {
		return nil, err
	}
	patient, id := r.PathValue("id"), r.PathValue("allergy")
	var form Allergy
	if err := server.Read(r, &form); err != nil {
		return nil, err
	}
	if !uuid.MatchString(id) && form.Version == "" || !fhir.ValidID(id) || form.ID != "" && form.ID != id {
		return nil, badRequest
	}
	found, err := m.engine.Read(r.Context(), s.Token, "AllergyIntolerance", id)
	isNew := absent(err)
	if err != nil && !isNew {
		return nil, err
	}
	var before *Allergy
	if !isNew {
		if !isAbout(found, "patient", patient) || isNone(found) {
			return nil, notFound
		}
		saved, _ := readAllergy(found)
		before = &saved
		if form.State == "mistake" && before.State == "mistake" {
			return allergiesOf(r.Context(), m.engine, s, patient) // the last answer was lost
		}
		if form.State == "mistake" {
			form.To, form.Reaction = before.To, before.Reaction // nobody must find words for what doesn't count
		}
	}
	if err := form.check(before); err != nil {
		return nil, err
	}
	switch {
	case isNew && (form.Version != "" || form.State != "active"):
		return nil, notFound
	case isNew:
		if _, err := m.engine.Read(r.Context(), s.Token, "Patient", patient); err != nil {
			return nil, err
		}
		record := fhir.Record{"resourceType": "AllergyIntolerance", "patient": refer("Patient/" + patient), "recordedDate": m.moment()}
		form.fill(record, Allergy{}, s)
		saved, err := m.engine.CreateAs(r.Context(), s.Token, id, record)
		if err != nil {
			return nil, mistakesIn(err)
		}
		if now, ok := readAllergy(saved); !ok || !now.same(form) || !isAbout(saved, "patient", patient) {
			return nil, changed
		}
	case before.same(form): // the last answer was lost
	case before.Version != form.Version || before.State == "mistake":
		return nil, changed
	default:
		form.fill(found, *before, s)
		if _, err := m.engine.Update(r.Context(), s.Token, found); err != nil {
			return nil, mistakesIn(err)
		}
	}
	return allergiesOf(r.Context(), m.engine, s, patient)
}

func mistakesIn(err error) error {
	return server.Mistakes(err, map[string]string{"AllergyIntolerance.code": "to", "AllergyIntolerance.reaction": "reaction", "AllergyIntolerance.criticality": "severity"})
}

// fill writes into a record what is different, and leaves everything else in it alone.
func (a Allergy) fill(record fhir.Record, before Allergy, s server.Session) {
	if a.To != before.To {
		// A code that was there described the old words, so it goes with them.
		record["code"] = map[string]any{"text": a.To}
	}
	if a.Reaction != before.Reaction {
		first := map[string]any{}
		if all := list(record["reaction"]); len(all) > 0 {
			first = object(all[0])
		}
		if delete(record, "reaction"); a.Reaction != "" {
			first["manifestation"] = []any{map[string]any{"text": a.Reaction}}
			record["reaction"] = []any{first}
		}
	}
	if a.Severity != before.Severity {
		if delete(record, "criticality"); a.Severity != "" {
			record["criticality"] = map[string]string{"low": "low", "high": "high", "unknown": "unable-to-assess"}[a.Severity]
		}
	}
	if a.Certain != nil && (before.Certain == nil || *a.Certain != *before.Certain) {
		record["verificationStatus"] = coded("allergyintolerance-verification", map[bool]string{true: "confirmed", false: "unconfirmed"}[*a.Certain])
	}
	if a.State != before.State {
		if has(record["verificationStatus"], "refuted") {
			delete(record, "verificationStatus") // it comes back
		}
		putState(record, a.State)
	}
	Sign(record, "recorder", s)
}

// putState follows a rule of FHIR: whatever was entered by mistake has no clinical status, and
// everything else needs one.
func putState(record fhir.Record, state string) {
	switch state {
	case "mistake":
		delete(record, "clinicalStatus")
		record["verificationStatus"] = coded("allergyintolerance-verification", "entered-in-error")
	case "over":
		record["clinicalStatus"] = coded("allergyintolerance-clinical", "inactive")
	default:
		record["clinicalStatus"] = coded("allergyintolerance-clinical", "active")
	}
}

// saveNone records that somebody asked and that the patient knows of no allergy, or takes that back.
func (m *medicines) saveNone(r *http.Request, s server.Session) (any, error) {
	if err := s.Named(); err != nil {
		return nil, err
	}
	patient, id := r.PathValue("id"), r.PathValue("record")
	var form struct {
		Mistake bool
		Version string
	}
	if err := server.Read(r, &form); err != nil {
		return nil, err
	}
	if !fhir.ValidID(id) || form.Mistake != (form.Version != "") {
		return nil, badRequest
	}
	if form.Mistake {
		found, err := m.engine.Read(r.Context(), s.Token, "AllergyIntolerance", id)
		if err != nil {
			return nil, err
		}
		if !isAbout(found, "patient", patient) || !isNone(found) {
			return nil, notFound
		}
		if stateIn(found) != "mistake" {
			if fhir.Version(found) != form.Version {
				return nil, changed
			}
			putState(found, "mistake")
			Sign(found, "recorder", s)
			if _, err := m.engine.Update(r.Context(), s.Token, found); err != nil {
				return nil, err
			}
		}
		return allergiesOf(r.Context(), m.engine, s, patient)
	}
	if !uuid.MatchString(id) {
		return nil, badRequest
	}
	if _, err := m.engine.Read(r.Context(), s.Token, "Patient", patient); err != nil {
		return nil, err
	}
	known, err := allergiesOf(r.Context(), m.engine, s, patient)
	if err != nil {
		return nil, err
	}
	if slices.ContainsFunc(known.Allergies, func(a Allergy) bool { return a.State == "active" }) {
		return nil, changed // somebody recorded one meanwhile
	}
	record := fhir.Record{"resourceType": "AllergyIntolerance", "patient": refer("Patient/" + patient), "recordedDate": m.moment(),
		"code":               map[string]any{"coding": []any{map[string]any{"system": snomed, "code": noneCode, "display": "No known allergy"}}},
		"verificationStatus": coded("allergyintolerance-verification", "confirmed")}
	putState(record, "active")
	Sign(record, "recorder", s)
	saved, err := m.engine.CreateAs(r.Context(), s.Token, id, record)
	if err != nil {
		return nil, err
	}
	if !isNone(saved) || !isAbout(saved, "patient", patient) {
		return nil, changed
	}
	return allergiesOf(r.Context(), m.engine, s, patient)
}

// moment is precise, because the order of what is recorded within a second can matter here.
func (m *medicines) moment() string { return m.now().UTC().Format("2006-01-02T15:04:05.000Z07:00") }

func invalid(names []string) error {
	if len(names) == 0 {
		return nil
	}
	problem := &server.Problem{Status: http.StatusUnprocessableEntity, Code: "invalid"}
	for _, name := range names {
		problem.Fields = append(problem.Fields, server.Field{Name: name, Code: "invalid"})
	}
	return problem
}

func absent(err error) bool {
	var refused *fhir.Refused
	return errors.As(err, &refused) && refused.Status == http.StatusNotFound
}

func refer(to string) map[string]any { return map[string]any{"reference": to} }

func coded(system, code string) map[string]any {
	return map[string]any{"coding": []any{map[string]any{"system": hl7 + system, "code": code}}}
}

// has looks for the code of a status.
func has(status any, code string) bool {
	return slices.ContainsFunc(list(object(status)["coding"]), func(one any) bool { return text(object(one), "code") == code })
}

// isAbout reports whether a record belongs to this patient. A reference can also hold a whole address.
func isAbout(record fhir.Record, key, patient string) bool {
	to := "/" + text(object(record[key]), "reference")
	return strings.HasSuffix(to, "/Patient/"+patient) || strings.Contains(to, "/Patient/"+patient+"/_history/")
}

func object(v any) map[string]any {
	o, _ := v.(map[string]any)
	return o
}

func list(v any) []any {
	l, _ := v.([]any)
	return l
}

func text(o map[string]any, key string) string {
	s, _ := o[key].(string)
	return s
}
