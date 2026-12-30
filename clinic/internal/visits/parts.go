package visits

import (
	"encoding/json"
	"errors"
	"net/http"
	"regexp"
	"slices"
	"strings"
	"sync"
	"unicode"
	"unicode/utf8"

	"github.com/openfmr/openfmr-apps/clinic/internal/dates"
	"github.com/openfmr/openfmr-apps/clinic/internal/medicines"
	"github.com/openfmr/openfmr-apps/clinic/internal/vitals"
	"github.com/openfmr/openfmr-apps/kit/fhir"
	"github.com/openfmr/openfmr-apps/kit/server"
)

// Part is one vital sign, note, diagnosis or prescription. Of a prescription it holds only the name
// of the medicine; the package medicines knows the rest, and saves it.
type Part struct {
	ID         string `json:"id,omitempty"`
	Version    string `json:"version,omitempty"`
	Kind       string `json:"kind"`
	Text       string `json:"text,omitempty"`
	Vital      string `json:"vital,omitempty"`
	Value      string `json:"value,omitempty"`
	LowerValue string `json:"lowerValue,omitempty"`
	Unit       string `json:"unit,omitempty"`
	// Step is the one that a note or diagnosis was written in. It never changes. An empty one means
	// that nobody recorded it: see place.
	Step string `json:"step,omitempty"`

	// Only in answers. Shown is a value as another program recorded it, with its unit, if the
	// screens have no such unit or can't express it. Then the value itself is left out, so that
	// nobody shows it with a wrong unit.
	Shown       string `json:"shown,omitempty"`
	UnitMissing bool   `json:"unitMissing,omitempty"`
	Recorded    string `json:"recorded,omitempty"`
	By          string `json:"by,omitempty"` // who saved a note or diagnosis last, or prescribed
}

// A note is a ClinicalImpression: what a clinician thinks during a visit, as plain text that
// can still change. A DocumentReference is for finished files, and would hide the text in base64.
var types = map[string]string{"vital": "Observation", "note": "ClinicalImpression", "diagnosis": "Condition"}

const (
	loinc      = "http://loinc.org"
	ucum       = "http://unitsofmeasure.org"
	hl7        = "http://terminology.hl7.org/CodeSystem/"
	maxText    = 500
	maxNote    = 100_000
	maxNumbers = 10 // characters in a value
)

func (v *visits) savePart(r *http.Request, s server.Session) (any, error) {
	if err := s.Named(); err != nil {
		return nil, err
	}
	id, partID := r.PathValue("id"), r.PathValue("part")
	var form Part
	if err := server.Read(r, &form); err != nil {
		return nil, err
	}
	if !uuid.MatchString(partID) || form.ID != "" && form.ID != partID {
		return nil, badRequest
	}
	form.ID, form.Shown, form.UnitMissing, form.Recorded, form.By = partID, "", false, "", ""
	if err := form.check(); err != nil {
		return nil, err
	}

	var encounter, found fhir.Record
	var encounterErr, foundErr error
	var both sync.WaitGroup
	both.Go(func() { encounter, encounterErr = v.read(r.Context(), s.Token, id) })
	both.Go(func() { found, foundErr = v.engine.Read(r.Context(), s.Token, types[form.Kind], partID) })
	both.Wait()
	if encounterErr != nil {
		return nil, encounterErr
	}
	isNew := absent(foundErr)
	if foundErr != nil && !isNew {
		return nil, foundErr
	}

	if !isNew {
		saved, ok := partOf(encounter, found)
		if !ok || saved.Kind != form.Kind || saved.Vital != form.Vital {
			return nil, notFound // it belongs to another visit or patient, or is something else
		}
		if saved.same(form) {
			return saved, nil // the last answer was lost
		}
		if saved.Version != form.Version || saved.Shown != "" {
			return nil, changed // or it is a value that the screens can't express, so they can't correct it
		}
	} else if form.Version != "" {
		return nil, notFound
	}
	if !isOpen(encounter) {
		return nil, changed // someone finished the visit
	}
	if isNew {
		if err := v.begin(r.Context(), s, encounter, &form); err != nil {
			return nil, err
		}
	}

	var record fhir.Record
	var err error
	if isNew {
		record = form.create(encounter, v.moment())
		form.sign(record, s)
		record, err = v.engine.CreateAs(r.Context(), s.Token, partID, record)
	} else {
		form.fill(found)
		form.sign(found, s)
		record, err = v.engine.Update(r.Context(), s.Token, found)
	}
	if err != nil {
		return nil, server.Mistakes(err, map[string]string{
			"Observation.valueQuantity": "value", "Observation.component": "value",
			"Condition.code": "text", "ClinicalImpression.summary": "text",
		})
	}
	saved, ok := partOf(encounter, record)
	if !ok {
		return nil, notFound
	}
	if !saved.same(form) {
		return nil, changed // two saves at the same moment, and this one lost
	}
	return saved, nil
}

func absent(err error) bool {
	var refused *fhir.Refused
	return errors.As(err, &refused) && refused.Status == http.StatusNotFound
}

func (p Part) same(other Part) bool {
	p.ID, p.Version, p.Recorded, p.Step, p.By = other.ID, other.Version, other.Recorded, other.Step, other.By
	return p == other
}

// The contract's numbers, without extra zeros in front, which JSON does not allow.
var number = regexp.MustCompile(`^(0|[1-9][0-9]*)([.][0-9]+)?$`)

// check refuses what no record can hold. Values that are only unusual are questioned on the screen.
func (p *Part) check() error {
	wrong := func(field string) error {
		return &server.Problem{Status: http.StatusUnprocessableEntity, Code: "invalid", Fields: []server.Field{{Name: field, Code: "invalid"}}}
	}
	switch p.Kind {
	case "note", "diagnosis":
		if p.Vital+p.Value+p.LowerValue+p.Unit != "" {
			return badRequest
		}
		limit := maxText
		if p.Kind == "note" {
			limit = maxNote
		}
		p.Text = strings.TrimSpace(strings.ReplaceAll(p.Text, "\r\n", "\n"))
		if p.Text == "" || utf8.RuneCountInString(p.Text) > limit || strings.ContainsFunc(p.Text, func(c rune) bool {
			return unicode.IsControl(c) && c != '\n' && c != '\t'
		}) {
			return wrong("text")
		}
	case "vital":
		sign, known := vitals.All[p.Vital]
		if !known || p.Text+p.Step != "" {
			return badRequest
		}
		unit, known := sign.Units[p.Unit]
		if !known {
			return wrong("unit")
		}
		value, ok := within(p.Value, unit.Possible)
		if !ok {
			return wrong("value")
		}
		if sign.Lower.Code == "" {
			if p.LowerValue != "" {
				return badRequest
			}
		} else if lower, ok := within(p.LowerValue, unit.LowerPossible); !ok || lower >= value {
			return wrong("lowerValue")
		}
	default:
		return badRequest
	}
	return nil
}

func within(value string, limits [2]float64) (float64, bool) {
	if len(value) > maxNumbers || !number.MatchString(value) {
		return 0, false
	}
	n, err := json.Number(value).Float64()
	return n, err == nil && n >= limits[0] && n <= limits[1]
}

// create makes the record of a new part.
func (p Part) create(encounter fhir.Record, now string) fhir.Record {
	record := fhir.Record{
		"resourceType": types[p.Kind],
		"subject":      map[string]any{"reference": reference(encounter, "subject")},
		"encounter":    map[string]any{"reference": "Encounter/" + text(encounter, "id")},
	}
	if p.Step != "" {
		record["extension"] = []any{value(stepPart, "valueCode", p.Step)}
	}
	switch p.Kind {
	case "vital":
		sign := vitals.All[p.Vital]
		record["status"] = "final"
		record["category"] = []any{concept(hl7+"observation-category", "vital-signs")}
		record["code"] = sign.Concept()
		record["effectiveDateTime"] = now
		if sign.Lower.Code != "" {
			record["component"] = []any{
				map[string]any{"code": sign.Upper.Concept()},
				map[string]any{"code": sign.Lower.Concept()},
			}
		}
	case "note":
		record["status"] = "completed"
		record["date"] = now
	case "diagnosis":
		record["clinicalStatus"] = concept(hl7+"condition-clinical", "active")
		record["category"] = []any{concept(hl7+"condition-category", "encounter-diagnosis")}
		record["recordedDate"] = now
	}
	p.fill(record)
	return record
}

// signedIn is where a record names who saved it.
var signedIn = map[string]string{"ClinicalImpression": "assessor", "Condition": "recorder", "MedicationRequest": "requester"}

func (p Part) sign(record fhir.Record, s server.Session) {
	if key := signedIn[types[p.Kind]]; key != "" {
		medicines.Sign(record, key, s)
	}
}

// fill writes what the user typed into a record, and leaves everything else in it alone.
func (p Part) fill(record fhir.Record) {
	switch p.Kind {
	case "note":
		record["summary"] = p.Text
	case "diagnosis":
		// A code that was there described the old words, so it goes with them.
		record["code"] = map[string]any{"text": p.Text}
	case "vital":
		sign := vitals.All[p.Vital]
		quantity := func(value string) map[string]any {
			return map[string]any{"value": json.Number(value), "unit": sign.Units[p.Unit].Text, "system": ucum, "code": p.Unit}
		}
		if sign.Lower.Code == "" {
			record["valueQuantity"] = quantity(p.Value)
			return
		}
		if c := component(record, sign.Upper.Code); c != nil {
			c["valueQuantity"] = quantity(p.Value)
		}
		if c := component(record, sign.Lower.Code); c != nil {
			c["valueQuantity"] = quantity(p.LowerValue)
		}
	}
}

func concept(system, code string) map[string]any {
	return map[string]any{"coding": []any{map[string]any{"system": system, "code": code}}}
}

func has(concept any, system, code string) bool {
	codings, _ := object(concept)["coding"].([]any)
	return slices.ContainsFunc(codings, func(c any) bool {
		return text(object(c), "system") == system && text(object(c), "code") == code
	})
}

func component(record fhir.Record, code string) map[string]any {
	components, _ := record["component"].([]any)
	for _, c := range components {
		if has(object(c)["code"], loinc, code) {
			return object(c)
		}
	}
	return nil
}

// partsOf returns the parts of a visit, oldest first.
func partsOf(encounter fhir.Record, records []fhir.Record) []Part {
	parts := []Part{}
	for _, record := range records {
		if p, ok := partOf(encounter, record); ok {
			parts = append(parts, p)
		}
	}
	slices.SortFunc(parts, func(a, b Part) int { return strings.Compare(a.Recorded+a.ID, b.Recorded+b.ID) })
	return parts
}

// partOf reads a record as a part of this visit. It says no if the record belongs to another
// visit or patient, or if ReadPart does.
func partOf(encounter, record fhir.Record) (Part, bool) {
	if reference(record, "encounter") != "Encounter/"+text(encounter, "id") ||
		reference(record, "subject") == "" || reference(record, "subject") != reference(encounter, "subject") {
		return Part{}, false
	}
	return ReadPart(record)
}

// ReadPart reads a record without looking at its visit. Whoever uses it must check whom the record
// is about. It says no if the record was entered by mistake or ruled out, or can't be shown.
func ReadPart(record fhir.Record) (Part, bool) {
	p := Part{ID: text(record, "id"), Version: fhir.Version(record)}
	for _, at := range []string{text(record, "effectiveDateTime"), text(object(record["effectivePeriod"]), "start"), text(object(record["effectivePeriod"]), "end"),
		text(record, "effectiveInstant"), LastEvent(object(record["effectiveTiming"])),
		text(record, "date"), text(record, "recordedDate"), text(record, "authoredOn"), text(record, "issued")} {
		if p.Recorded == "" {
			p.Recorded = at
		}
	}
	if text(record, "resourceType") != "Observation" {
		p.Step = inside(record, stepPart, "valueCode")
		p.By = medicines.By(record, signedIn[text(record, "resourceType")])
	}
	switch text(record, "resourceType") {
	case "ClinicalImpression":
		p.Kind, p.Text = "note", text(record, "summary")
		return p, p.Text != "" && !Withdrawn(record)
	case "Condition":
		p.Kind, p.Text = "diagnosis", words(record["code"])
		return p, p.Text != "" && !Withdrawn(record)
	case "MedicationRequest":
		// It counts also if it was stopped, or if another program recorded no words for the medicine.
		status := text(record, "status")
		p.Kind, p.Text = "prescription", medicines.Medicine(record)
		return p, status != "entered-in-error" && status != "draft"
	case "Observation":
		p.Kind = "vital"
		for name, sign := range vitals.All {
			if !has(record["code"], loinc, sign.Code) {
				continue
			}
			p.Vital = name
			return p, p.read(sign, record) && !Withdrawn(record)
		}
	}
	return p, false
}

// Withdrawn reports whether a record was entered by mistake, cancelled or ruled out.
func Withdrawn(record fhir.Record) bool {
	status, certain := text(record, "status"), record["verificationStatus"]
	return status == "entered-in-error" || status == "cancelled" ||
		has(certain, hl7+"condition-ver-status", "entered-in-error") || has(certain, hl7+"condition-ver-status", "refuted")
}

// In is whether the screen of this visit shows what the record says, so that a link to it helps.
func In(encounter, record fhir.Record) bool {
	_, ok := partOf(encounter, record)
	return ok && shown(encounter)
}

// LastEvent is the newest moment that a timing names, wherever it stands in the list.
func LastEvent(timing map[string]any) string {
	events, _ := timing["event"].([]any)
	last := ""
	for _, e := range events {
		if at, _ := e.(string); last == "" || dates.Moment(at).After(dates.Moment(last)) {
			last = at
		}
	}
	return last
}

// read takes the value out of a vital sign. It says no if there is none.
func (p *Part) read(sign vitals.Vital, record fhir.Record) bool {
	quantities := []map[string]any{object(record["valueQuantity"])}
	if sign.Lower.Code != "" {
		quantities = []map[string]any{
			object(component(record, sign.Upper.Code)["valueQuantity"]),
			object(component(record, sign.Lower.Code)["valueQuantity"]),
		}
	}
	ours, recorded := true, false
	for _, q := range quantities {
		_, known := sign.Units[text(q, "code")]
		ours = ours && known && text(q, "system") == ucum && text(q, "comparator") == "" &&
			text(q, "code") == text(quantities[0], "code") && numberIn(q) != ""
		recorded = recorded || numberIn(q) != ""
	}
	if ours {
		p.Value, p.Unit = numberIn(quantities[0]), text(quantities[0], "code")
		if len(quantities) == 2 {
			p.LowerValue = numberIn(quantities[1])
		}
		return true
	}
	var shown []string
	for i, q := range quantities {
		value := numberIn(q)
		if value == "" {
			shown = append(shown, "–")
			continue
		}
		unit := unitIn(q)
		p.UnitMissing = p.UnitMissing || unit == ""
		if i+1 < len(quantities) && unitIn(quantities[i+1]) == unit {
			unit = "" // once is enough
		}
		shown = append(shown, strings.TrimSpace(text(q, "comparator")+value+" "+unit))
	}
	p.Shown = strings.Join(shown, " / ")
	return recorded
}

func unitIn(quantity map[string]any) string {
	if unit := text(quantity, "unit"); unit != "" {
		return unit
	}
	return text(quantity, "code")
}

func numberIn(quantity any) string {
	n, _ := object(quantity)["value"].(json.Number)
	return n.String()
}

// words prefers what a person wrote over the words of a code.
func words(concept any) string {
	if t := text(object(concept), "text"); t != "" {
		return t
	}
	codings, _ := object(concept)["coding"].([]any)
	for _, c := range codings {
		if t := text(object(c), "display"); t != "" {
			return t
		}
	}
	return ""
}
