package medicines

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/openfmr/openfmr-apps/clinic/internal/dates"
	"github.com/openfmr/openfmr-apps/clinic/internal/words"
	"github.com/openfmr/openfmr-apps/kit/fhir"
	"github.com/openfmr/openfmr-apps/kit/server"
)

const (
	despitePart = "https://openfmr.com/fhir/clinic-despite-allergy" // why it was prescribed although an allergy fits
	stoppedPart = "https://openfmr.com/fhir/clinic-stopped"         // who stopped it, and when
	unread      = "unread"                                          // in Form.Despite: the allergies could not be read
	ucum        = "http://unitsofmeasure.org"
)

// Form is a new prescription as somebody types it. A saved one never changes: it can only be
// stopped, because the patient may have it on paper already.
type Form struct {
	Medicine string `json:"medicine"`
	Code     string `json:"code"` // "system|code", if whoever calls knows it. The screens don't
	Amount   string `json:"amount"`
	Often    string `json:"often"`
	// Long is for how long, in words, and LongValue and LongUnit ("d", "wk" or "mo") say the same.
	Long      string `json:"long"`
	LongValue string `json:"longValue"`
	LongUnit  string `json:"longUnit"`
	Note      string `json:"note"` // for the patient
	Step      string `json:"step"` // of the visit
	// Despite holds the ids of the allergies that fit and that the doctor saw, or "unread", and
	// DespiteReason why it is right anyway.
	Despite       []string `json:"despite"`
	DespiteReason string   `json:"despiteReason"`
}

// Prescription is a medicine that somebody prescribed.
type Prescription struct {
	ID       string `json:"id"`
	Version  string `json:"version"`
	Medicine string `json:"medicine"`      // empty if another program recorded it without words
	How      string `json:"how,omitempty"` // how to take it, as the patient reads it
	// HowUnread means that more is recorded about how to take it, but not in words.
	HowUnread bool   `json:"howUnread,omitempty"`
	Note      string `json:"note,omitempty"`
	// State is "active", "stopped", "finished", "unclear", or "forbidden": the patient must not take it.
	State         string   `json:"state"`
	StopReason    string   `json:"stopReason,omitempty"`
	StoppedBy     string   `json:"stoppedBy,omitempty"`
	Stopped       string   `json:"stopped,omitempty"`
	Recorded      string   `json:"recorded,omitempty"`
	By            string   `json:"by,omitempty"`
	VisitID       string   `json:"visitId,omitempty"`
	Despite       []string `json:"despite,omitempty"` // the words of the allergies that the doctor saw
	DespiteUnread bool     `json:"despiteUnread,omitempty"`
	DespiteReason string   `json:"despiteReason,omitempty"`
	// Matches are the words of the allergies that fit it, and that whoever prescribed it did not know
	// of, such as one that a colleague recorded since. They are compared each time it is read.
	Matches []string `json:"matches,omitempty"`
	// Unchecked means that this could not be compared, because the allergies can't be read now.
	Unchecked bool `json:"unchecked,omitempty"`

	is   concept
	seen []string // the ids of the allergies in Despite
}

type prescriptions struct {
	Prescriptions []Prescription `json:"prescriptions"` // the newest first
	MaySave       bool           `json:"maySave,omitempty"`
	Partial       bool           `json:"partial,omitempty"` // there are too many to read all of them
}

func (m *medicines) showPrescriptions(r *http.Request, s server.Session) (any, error) {
	patient := r.PathValue("id")
	if !fhir.ValidID(patient) {
		return nil, notFound
	}
	var records []fhir.Record
	var all bool
	var err error
	var known *Allergies
	var both sync.WaitGroup
	both.Go(func() { records, all, err = every(r.Context(), m.engine, s.Token, "MedicationRequest", patient) })
	both.Go(func() { known, _ = allergiesOf(r.Context(), m.engine, s, patient) })
	both.Wait()
	if err != nil {
		return nil, err
	}
	answer := prescriptions{Prescriptions: []Prescription{}, MaySave: s.May("cu", "MedicationRequest"), Partial: !all}
	for _, record := range records {
		if p, ok := m.read(record); ok {
			p.compare(known)
			answer.Prescriptions = append(answer.Prescriptions, p)
		}
	}
	slices.SortFunc(answer.Prescriptions, func(a, b Prescription) int {
		if order := dates.Moment(b.Recorded).Compare(dates.Moment(a.Recorded)); order != 0 {
			return order
		}
		return strings.Compare(a.ID, b.ID)
	})
	return answer, nil
}

// compare looks for allergies that fit and that the doctor did not know of. What nobody takes any
// more needs no warning.
func (p *Prescription) compare(known *Allergies) {
	if p.State != "active" && p.State != "unclear" {
		return
	}
	if p.Unchecked = known == nil; known == nil {
		return
	}
	for _, a := range matching(p.is, known.Allergies) {
		if !slices.Contains(p.seen, a.ID) {
			p.Matches = append(p.Matches, a.To)
		}
	}
}

// Medicine is the words for the medicine of a prescription, or "".
func Medicine(record fhir.Record) string { return medicineIn(record).name() }

func medicineIn(record fhir.Record) (is concept) {
	is.add(record["medicationCodeableConcept"])
	to := object(record["medicationReference"])
	if id, ok := strings.CutPrefix(text(to, "reference"), "#"); ok {
		for _, one := range list(record["contained"]) {
			if text(object(one), "id") == id {
				is.add(object(one)["code"])
			}
		}
	}
	if name := text(to, "display"); name != "" {
		is.names = append(is.names, name)
	}
	return is
}

// read says no to what was entered by mistake, and to a draft, which nobody has prescribed yet.
func (m *medicines) read(record fhir.Record) (Prescription, bool) {
	p := Prescription{ID: text(record, "id"), Version: fhir.Version(record), Recorded: text(record, "authoredOn"), By: By(record, "requester"), is: medicineIn(record)}
	p.Medicine = p.is.name()
	if to, ok := strings.CutPrefix(text(object(record["encounter"]), "reference"), "Encounter/"); ok {
		p.VisitID = to
	}
	var how, notes []string
	for _, one := range list(record["dosageInstruction"]) {
		dosage := object(one)
		if t := text(dosage, "text"); t != "" {
			how = append(how, t)
		} else if len(dosage) > 0 {
			p.HowUnread = true
		}
		if t := text(dosage, "patientInstruction"); t != "" {
			notes = append(notes, t)
		}
	}
	p.How, p.Note = strings.Join(how, "\n"), strings.Join(notes, "\n")

	switch status := text(record, "status"); {
	case status == "entered-in-error", status == "draft":
		return p, false
	case record["doNotPerform"] == true:
		p.State = "forbidden"
	case status == "stopped", status == "cancelled":
		p.State = "stopped"
	case status == "completed", status == "active" && m.isOver(record):
		p.State = "finished"
	case status == "active" && strings.HasSuffix(text(record, "intent"), "order"):
		p.State = "active"
	default:
		p.State = "unclear" // on hold, only planned, or nobody knows
	}
	if p.State == "stopped" {
		var why concept
		why.add(record["statusReason"])
		p.StopReason = why.name()
		for _, e := range extensions(record, stoppedPart) {
			p.StoppedBy, p.Stopped = part(e, "by", "valueString"), part(e, "at", "valueDateTime")
		}
	}
	for _, e := range extensions(record, despitePart) {
		p.DespiteReason = part(e, "reason", "valueString")
		for _, a := range extensions(e, "allergy") {
			p.seen = append(p.seen, part(a, "id", "valueId"))
			p.Despite = append(p.Despite, part(a, "words", "valueString"))
		}
		p.DespiteUnread = len(extensions(e, unread)) > 0
	}
	return p, true
}

var units = map[string]func(time.Time, int) time.Time{
	"d":  func(from time.Time, n int) time.Time { return from.AddDate(0, 0, n) },
	"wk": func(from time.Time, n int) time.Time { return from.AddDate(0, 0, 7*n) },
	"mo": func(from time.Time, n int) time.Time { return from.AddDate(0, n, 0) },
}

// isOver reports whether the time for which it was prescribed has passed. Nobody says so in the
// record. It gives one day more, because people also begin a day later.
func (m *medicines) isOver(record fhir.Record) bool {
	all := list(record["dosageInstruction"])
	for _, one := range all {
		repeat := object(object(object(one)["timing"])["repeat"])
		end, known := dates.EndOf(text(object(repeat["boundsPeriod"]), "end"))
		if !known {
			duration := object(repeat["boundsDuration"])
			n, _ := duration["value"].(json.Number)
			count, err := n.Int64()
			after := units[text(duration, "code")]
			from := dates.Moment(text(record, "authoredOn"))
			if err != nil || after == nil || from.IsZero() || count < 0 || count > 10_000 {
				return false
			}
			end = after(from, int(count))
		}
		if !m.now().After(end.AddDate(0, 0, 1)) {
			return false
		}
	}
	return len(all) > 0
}

// Check tidies what was typed, and refuses what can't be a prescription. It knows nothing about
// medicines: a dose that is too high goes through, and the screens must not look as if it didn't.
func (f *Form) Check() error {
	var wrong []string
	for _, one := range []struct {
		name  string
		value *string
		most  int
	}{{"medicine", &f.Medicine, maxName}, {"code", &f.Code, maxName}, {"amount", &f.Amount, maxName}, {"often", &f.Often, maxName}, {"long", &f.Long, maxName}, {"despiteReason", &f.DespiteReason, maxText}} {
		if *one.value = words.Tidy(*one.value); utf8.RuneCountInString(*one.value) > one.most {
			wrong = append(wrong, one.name)
		}
	}
	f.Note = words.Lines(strings.ReplaceAll(f.Note, "\r\n", "\n"))
	if utf8.RuneCountInString(f.Note) > 2*maxText {
		wrong = append(wrong, "note")
	}
	if f.Medicine == "" {
		wrong = append(wrong, "medicine")
	}
	if system, code, ok := strings.Cut(f.Code, "|"); f.Code != "" && (!ok || system == "" || code == "" || strings.Contains(f.Code, " ")) {
		wrong = append(wrong, "code")
	}
	if given := f.Long != ""; given != (f.LongValue != "") || given != (f.LongUnit != "") || given && (!wholeNumber.MatchString(f.LongValue) || units[f.LongUnit] == nil) {
		wrong = append(wrong, "long")
	}
	if len(f.Despite) > 100 {
		return badRequest
	}
	return invalid(wrong)
}

var (
	wholeNumber = regexp.MustCompile(`^[1-9][0-9]{0,2}$`)
	// A number and one word, such as "500 mg". Anything else stays words only, so that nobody reads
	// "1 or 2 tablets" as one.
	quantity = regexp.MustCompile(`^((?:0|[1-9][0-9]{0,8})(?:\.[0-9]{1,6})?) ?([\p{L}\p{M}%][\p{L}\p{M}%/.]*)$`)
)

// how is what the patient reads.
func (f Form) how() string {
	parts := slices.DeleteFunc([]string{f.Amount, f.Often, f.Long}, func(p string) bool { return p == "" })
	return strings.Join(parts, ", ")
}

func (f Form) concept() (is concept) {
	is.names = []string{f.Medicine}
	if f.Code != "" {
		is.codes = []string{f.Code}
	}
	return is
}

// record makes the record. What is a number stays one, next to the words, so that no program has to
// guess it later.
func (f Form) record(now string) fhir.Record {
	medicine := map[string]any{"text": f.Medicine}
	if system, code, ok := strings.Cut(f.Code, "|"); ok {
		medicine["coding"] = []any{map[string]any{"system": system, "code": code}}
	}
	record := fhir.Record{"resourceType": "MedicationRequest", "status": "active", "intent": "order",
		"medicationCodeableConcept": medicine, "authoredOn": now}
	dosage := map[string]any{}
	if how := f.how(); how != "" {
		dosage["text"] = how
	}
	if f.Note != "" {
		dosage["patientInstruction"] = f.Note
	}
	if q := quantity.FindStringSubmatch(f.Amount); q != nil {
		dosage["doseAndRate"] = []any{map[string]any{"doseQuantity": map[string]any{"value": json.Number(q[1]), "unit": q[2]}}}
	}
	timing := map[string]any{}
	if f.Often != "" {
		timing["code"] = map[string]any{"text": f.Often}
	}
	if f.LongValue != "" {
		timing["repeat"] = map[string]any{"boundsDuration": map[string]any{"value": json.Number(f.LongValue), "system": ucum, "code": f.LongUnit}}
	}
	if len(timing) > 0 {
		dosage["timing"] = timing
	}
	if len(dosage) > 0 {
		record["dosageInstruction"] = []any{dosage}
	}
	return record
}

// same compares what somebody typed with what is saved under the same id.
func (f Form) same(p Prescription) bool {
	return f.Medicine == p.Medicine && f.how() == p.How && f.Note == p.Note
}

// refuses says no if an allergy fits that the doctor has not seen, or gave no reason for. The fields
// are the ids of the allergies, or "unread".
func (f *Form) refuses(found []Allergy, readable bool) error {
	problem := &server.Problem{Status: http.StatusConflict, Code: "allergy_matches"}
	warn := func(id string) {
		if f.DespiteReason == "" || !slices.Contains(f.Despite, id) {
			problem.Fields = append(problem.Fields, server.Field{Name: id, Code: "invalid"})
		}
	}
	if !readable {
		warn(unread)
	}
	for _, a := range found {
		warn(a.ID)
	}
	if len(problem.Fields) > 0 {
		return problem
	}
	return nil
}

// despite keeps in the record what was overlooked on purpose, and why.
func (f Form) despite(found []Allergy, readable bool) map[string]any {
	parts := []any{map[string]any{"url": "reason", "valueString": f.DespiteReason}}
	if !readable {
		parts = append(parts, map[string]any{"url": unread, "valueBoolean": true})
	}
	for _, a := range found {
		inside := []any{map[string]any{"url": "id", "valueId": a.ID}}
		if a.To != "" {
			inside = append(inside, map[string]any{"url": "words", "valueString": a.To})
		}
		parts = append(parts, map[string]any{"url": "allergy", "extension": inside})
	}
	return map[string]any{"url": despitePart, "extension": parts}
}

// Prescribe saves a new prescription under an id that the caller chose. It compares the medicine
// with the allergies before it saves, and again after that, because a colleague can record one in
// between. Then the answer names it. Of the visit it needs the record. Begin is asked before
// something new is saved, and returns extensions for its record.
func Prescribe(ctx context.Context, engine *fhir.Client, s server.Session, visit fhir.Record, id string, form Form, now func() time.Time, begin func() ([]any, error)) (*Prescription, error) {
	m := &medicines{engine, now}
	subject := text(object(visit["subject"]), "reference")
	patient := subject[strings.LastIndex(subject, "/")+1:]
	if !uuid.MatchString(id) || patient == "" {
		return nil, badRequest
	}
	if err := form.Check(); err != nil {
		return nil, err
	}
	if !s.May("cu", "MedicationRequest") {
		return nil, notAllowed // before it says anything about allergies
	}
	saved, err := engine.Read(ctx, s.Token, "MedicationRequest", id)
	if err != nil && !absent(err) {
		return nil, err
	}
	if err != nil {
		extensions, err := begin()
		if err != nil {
			return nil, err
		}
		known, readable, err := m.known(ctx, s, patient)
		if err != nil {
			return nil, err
		}
		found := matching(form.concept(), known.Allergies)
		if err := form.refuses(found, readable); err != nil {
			return nil, err
		}
		record := form.record(m.moment())
		record["subject"], record["encounter"] = refer(subject), refer("Encounter/"+text(visit, "id"))
		if len(found) > 0 || !readable {
			extensions = append(extensions, form.despite(found, readable))
		}
		if len(extensions) > 0 {
			record["extension"] = extensions
		}
		Sign(record, "requester", s)
		if saved, err = engine.CreateAs(ctx, s.Token, id, record); err != nil {
			return nil, server.Mistakes(err, map[string]string{"MedicationRequest.medicationCodeableConcept": "medicine", "MedicationRequest.dosageInstruction": "amount"})
		}
	}
	p, ok := m.read(saved)
	if !ok || !isAbout(saved, "subject", patient) || p.VisitID != text(visit, "id") {
		return nil, notFound
	}
	if !form.same(p) {
		return nil, changed // the id has another prescription already
	}
	known, readable, err := m.known(ctx, s, patient)
	if err != nil || !readable {
		known = nil // it is saved, so this must not look like a failure
	}
	p.compare(known)
	return &p, nil
}

// known reads the allergies. If that fails, readable is false, but the end of a login is an error.
func (m *medicines) known(ctx context.Context, s server.Session, patient string) (known *Allergies, readable bool, err error) {
	known, err = allergiesOf(ctx, m.engine, s, patient)
	var refused *fhir.Refused
	switch {
	case err == nil:
		return known, true, nil
	case ctx.Err() != nil, errors.As(err, &refused) && refused.Status == http.StatusUnauthorized:
		return nil, false, err
	}
	return &Allergies{}, false, nil
}

// stop ends a prescription, also long after its visit, and one that another program made.
func (m *medicines) stop(r *http.Request, s server.Session) (any, error) {
	if err := s.Named(); err != nil {
		return nil, err
	}
	patient, id := r.PathValue("id"), r.PathValue("prescription")
	var form struct{ Reason, Version string }
	if err := server.Read(r, &form); err != nil {
		return nil, err
	}
	if form.Reason = words.Tidy(form.Reason); form.Reason == "" || utf8.RuneCountInString(form.Reason) > maxText {
		return nil, invalid([]string{"reason"})
	}
	record, err := m.engine.Read(r.Context(), s.Token, "MedicationRequest", id)
	if err != nil {
		return nil, err
	}
	p, ok := m.read(record)
	if !ok || !isAbout(record, "subject", patient) {
		return nil, notFound
	}
	if p.State == "stopped" && p.StopReason == form.Reason {
		return p, nil // the last answer was lost
	}
	if p.State == "stopped" || p.State == "forbidden" || text(record, "status") == "completed" || p.Version != form.Version {
		return nil, changed
	}
	record["status"], record["statusReason"] = "stopped", map[string]any{"text": form.Reason}
	about := []any{map[string]any{"url": "at", "valueDateTime": m.moment()}}
	if s.UserName != "" {
		about = append(about, map[string]any{"url": "by", "valueString": s.UserName})
	}
	record["extension"] = append(list(record["extension"]), map[string]any{"url": stoppedPart, "extension": about})
	if record, err = m.engine.Update(r.Context(), s.Token, record); err != nil {
		return nil, err
	}
	p, _ = m.read(record)
	return p, nil
}

func extensions(of map[string]any, url string) []map[string]any {
	var found []map[string]any
	for _, e := range list(of["extension"]) {
		if text(object(e), "url") == url {
			found = append(found, object(e))
		}
	}
	return found
}

func part(of map[string]any, url, kind string) string {
	for _, e := range extensions(of, url) {
		return text(e, kind)
	}
	return ""
}
