package visits

import (
	_ "embed"
	"encoding/json"
	"errors"
	"net/http"
	"regexp"
	"slices"
	"strings"
	"sync"
	"unicode"
	"unicode/utf8"

	"github.com/openfmr/openfmr-apps/kit/fhir"
	"github.com/openfmr/openfmr-apps/kit/server"
)

// Part is one vital sign, note or diagnosis.
type Part struct {
	ID         string `json:"id,omitempty"`
	Version    string `json:"version,omitempty"`
	Kind       string `json:"kind"`
	Text       string `json:"text,omitempty"`
	Vital      string `json:"vital,omitempty"`
	Value      string `json:"value,omitempty"`
	LowerValue string `json:"lowerValue,omitempty"`
	Unit       string `json:"unit,omitempty"`

	// Only in answers. Shown is a value as another program recorded it, with its unit, if the
	// screens have no such unit or can't express it. Then the value itself is left out, so that
	// nobody shows it with a wrong unit.
	Shown       string `json:"shown,omitempty"`
	UnitMissing bool   `json:"unitMissing,omitempty"`
	Recorded    string `json:"recorded,omitempty"`
}

// vitals.json holds the codes, units and possible values of every vital sign. The screens
// start from a copy that is built into them. Whatever a clinic changes there, this one decides.
//
//go:embed vitals.json
var vitalsFile []byte

// coded is a LOINC code. Display is LOINC's own name for it, if that differs from our words.
type coded struct{ Code, Display, Text string }

func (c coded) concept() map[string]any {
	display := c.Display
	if display == "" {
		display = c.Text
	}
	return map[string]any{"text": c.Text, "coding": []any{map[string]any{"system": loinc, "code": c.Code, "display": display}}}
}

type vital struct {
	coded
	Upper, Lower coded // only blood pressure has them
	Units        map[string]struct {
		Text                    string
		Possible, LowerPossible [2]float64
	}
}

var vitals = func() (v map[string]vital) {
	if err := json.Unmarshal(vitalsFile, &v); err != nil {
		panic("vitals.json: " + err.Error())
	}
	return v
}()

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
	id, partID := r.PathValue("id"), r.PathValue("part")
	var form Part
	if err := server.Read(r, &form); err != nil {
		return nil, err
	}
	if !uuid.MatchString(partID) || form.ID != "" && form.ID != partID {
		return nil, badRequest
	}
	form.ID, form.Shown, form.UnitMissing, form.Recorded = partID, "", false, ""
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
	if isNew && len(extensions(encounter, workflowPart)) > 0 {
		visit, err := v.load(r.Context(), s.Token, id)
		if err != nil {
			return nil, err
		}
		if visit.waits(form.Kind) {
			return nil, &server.Problem{Status: http.StatusUnprocessableEntity, Code: "invalid", Fields: []server.Field{{Name: "step", Code: "invalid"}}}
		}
	}

	var record fhir.Record
	var err error
	if isNew {
		record, err = v.engine.CreateAs(r.Context(), s.Token, partID, form.create(encounter, v.moment()))
	} else {
		form.fill(found)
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
	p.ID, p.Version, p.Recorded = other.ID, other.Version, other.Recorded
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
		sign, known := vitals[p.Vital]
		if !known || p.Text != "" {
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
	switch p.Kind {
	case "vital":
		sign := vitals[p.Vital]
		record["status"] = "final"
		record["category"] = []any{concept(hl7+"observation-category", "vital-signs")}
		record["code"] = sign.concept()
		record["effectiveDateTime"] = now
		if sign.Lower.Code != "" {
			record["component"] = []any{
				map[string]any{"code": sign.Upper.concept()},
				map[string]any{"code": sign.Lower.concept()},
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

// fill writes what the user typed into a record, and leaves everything else in it alone.
func (p Part) fill(record fhir.Record) {
	switch p.Kind {
	case "note":
		record["summary"] = p.Text
	case "diagnosis":
		// A code that was there described the old words, so it goes with them.
		record["code"] = map[string]any{"text": p.Text}
	case "vital":
		sign := vitals[p.Vital]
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
// visit or patient, was entered by mistake or ruled out, or is something that the screens can't show.
func partOf(encounter, record fhir.Record) (Part, bool) {
	p := Part{ID: text(record, "id"), Version: fhir.Version(record)}
	if reference(record, "encounter") != "Encounter/"+text(encounter, "id") ||
		reference(record, "subject") == "" || reference(record, "subject") != reference(encounter, "subject") {
		return p, false
	}
	for _, at := range []string{text(record, "effectiveDateTime"), text(object(record["effectivePeriod"]), "start"),
		text(record, "date"), text(record, "recordedDate"), text(record, "issued")} {
		if p.Recorded == "" {
			p.Recorded = at
		}
	}
	switch text(record, "resourceType") {
	case "ClinicalImpression":
		p.Kind, p.Text = "note", text(record, "summary")
		return p, p.Text != "" && text(record, "status") != "entered-in-error"
	case "Condition":
		p.Kind, p.Text = "diagnosis", words(record["code"])
		certain := record["verificationStatus"]
		return p, p.Text != "" && !has(certain, hl7+"condition-ver-status", "entered-in-error") && !has(certain, hl7+"condition-ver-status", "refuted")
	case "Observation":
		p.Kind = "vital"
		for name, sign := range vitals {
			if !has(record["code"], loinc, sign.Code) {
				continue
			}
			p.Vital = name
			status := text(record, "status")
			return p, p.read(sign, record) && status != "entered-in-error" && status != "cancelled"
		}
	}
	return p, false
}

// read takes the value out of a vital sign. It says no if there is none.
func (p *Part) read(sign vital, record fhir.Record) bool {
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
