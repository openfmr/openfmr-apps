// Package forms keeps the answers to the questions that a clinic added to its own forms.
//
// All answers in one visit are one QuestionnaireResponse. Its id follows from the visit, so that
// repeating a save never makes a second one. Those about a patient are in the patient: see
// patient.go. Each answer carries its question, so that it can be read after the clinic took the question out.
package forms

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"net/http"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/openfmr/openfmr-apps/clinic/internal/setup"
	"github.com/openfmr/openfmr-apps/clinic/internal/words"
	"github.com/openfmr/openfmr-apps/kit/fhir"
)

// About says whose answers they are. Without a visit they are those about the patient from before S3.
type About struct{ Patient, Visit string }

func (a About) recordID() string {
	of := "patient-form/" + a.Patient
	if a.Visit != "" {
		of = "visit-form/" + a.Visit
	}
	b := sha256.Sum256([]byte("https://openfmr.com/fhir/clinic-" + of))
	b[6], b[8] = b[6]&0x0f|0x80, b[8]&0x3f|0x80 // a UUID made from other data
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[:4], b[4:6], b[6:8], b[8:10], b[10:16])
}

// Values are the answers as the form shows them, by the id of the question: a number or date as
// it is written, "yes" or "no", or the id of a choice.
type Values map[string]string

// Answer is one answer with its question.
type Answer struct {
	ID       string      `json:"id"`   // of the question
	Kind     string      `json:"kind"` // text, number, date, yesNo or choice
	Question setup.Words `json:"question"`
	Value    string      `json:"value"`
	Choice   setup.Words `json:"choice,omitempty"` // the words of the choice
}

// Read returns the record with the answers, or nil if there are none yet.
func Read(ctx context.Context, engine *fhir.Client, token string, about About) (fhir.Record, error) {
	record, err := engine.Read(ctx, token, "QuestionnaireResponse", about.recordID())
	var refused *fhir.Refused
	switch {
	case errors.As(err, &refused) && (refused.Status == http.StatusNotFound || refused.Status == http.StatusGone):
		return nil, nil
	case err != nil:
		return nil, err
	}
	if reference(record, "subject") != "Patient/"+about.Patient || about.Visit != "" && reference(record, "encounter") != "Encounter/"+about.Visit {
		return nil, fhir.ErrUnreachable // never show the answers of somebody else
	}
	return record, nil
}

func reference(record fhir.Record, key string) string {
	to, _ := record[key].(map[string]any)
	s, _ := to["reference"].(string)
	return s
}

func items(record fhir.Record) []map[string]any {
	found := []map[string]any{}
	all, _ := record["item"].([]any)
	for _, one := range all {
		if item, ok := one.(map[string]any); ok {
			found = append(found, item)
		}
	}
	return found
}

// In returns the answers in a record, in the order in which they were given.
func In(record fhir.Record) []Answer {
	found := []Answer{}
	for _, item := range items(record) {
		a := Answer{Question: setup.WordsIn(item, "text")}
		a.ID, _ = item["linkId"].(string)
		answers, _ := item["answer"].([]any)
		if len(answers) == 0 {
			continue
		}
		value, _ := answers[0].(map[string]any)
		for key, v := range value {
			switch v := v.(type) {
			case string:
				if key == "valueString" {
					a.Kind, a.Value = "text", v
				} else if key == "valueDate" {
					a.Kind, a.Value = "date", v
				}
			case json.Number:
				a.Kind, a.Value = "number", v.String()
			case bool:
				a.Kind, a.Value = "yesNo", map[bool]string{true: "yes", false: "no"}[v]
			case map[string]any:
				if key == "valueCoding" {
					a.Kind, a.Choice = "choice", setup.WordsIn(v, "display")
					a.Value, _ = v["code"].(string)
				}
			}
		}
		if a.ID != "" && a.Value != "" {
			found = append(found, a)
		}
	}
	return found
}

// ValuesIn returns only the values.
func ValuesIn(record fhir.Record) Values {
	found := Values{}
	for _, a := range In(record) {
		found[a.ID] = a.Value
	}
	return found
}

// Sent is what a form sends. An absent answer stays as it is, and an empty one is removed.
type Sent struct {
	Read  Values   // what the form showed before anybody typed
	Typed Values   //
	Tried []Values // earlier tries whose answers got lost
}

// tidy prepares what was typed the way it is kept.
func (s *Sent) tidy(fields []setup.Field) {
	for _, values := range append([]Values{s.Typed}, s.Tried...) {
		for id, value := range values {
			switch kindOf(fields, id) {
			case "text":
				values[id] = words.Tidy(value)
			case "longText":
				values[id] = words.Lines(value)
			default:
				values[id] = strings.TrimSpace(value)
			}
		}
	}
}

func find(fields []setup.Field, id string) (setup.Field, bool) {
	i := slices.IndexFunc(fields, func(f setup.Field) bool { return f.ID == id && f.Own() })
	if i < 0 {
		return setup.Field{}, false
	}
	return fields[i], true
}

func kindOf(fields []setup.Field, id string) string {
	f, _ := find(fields, id)
	return f.Kind
}

// Touched reports whether the form changed this answer, also in an earlier try.
func (s Sent) Touched(id string) bool {
	was := s.Read[id]
	typed, sent := s.Typed[id]
	return sent && typed != was || slices.ContainsFunc(s.Tried, func(t Values) bool {
		tried, sent := t[id]
		return sent && tried != was
	})
}

// Changes reports whether the form changed any answer.
func (s Sent) Changes() bool {
	for id := range s.Typed {
		if s.Touched(id) {
			return true
		}
	}
	return false
}

// Conflict returns fhir.ErrChanged if somebody else changed an answer that this form changes too.
func (s Sent) Conflict(now Values) error {
	_, err := s.changes(now)
	return err
}

// changes says what is left to do.
func (s Sent) changes(now Values) (Values, error) {
	left := Values{}
	for id, typed := range s.Typed {
		if typed == now[id] || !s.Touched(id) {
			continue
		}
		mine := now[id] == s.Read[id] || slices.ContainsFunc(s.Tried, func(t Values) bool {
			tried, sent := t[id]
			return sent && tried == now[id]
		})
		if !mine {
			return nil, fhir.ErrChanged
		}
		left[id] = typed
	}
	return left, nil
}

// Check returns the ids of the questions whose answers can't be kept. An odd one that was there
// before may stay.
func Check(fields []setup.Field, now Values, s *Sent) []string {
	s.tidy(fields)
	var wrong []string
	for _, id := range slices.Sorted(maps.Keys(s.Typed)) {
		value := s.Typed[id]
		if value == now[id] || !s.Touched(id) {
			continue
		}
		if f, known := find(fields, id); !known || value != "" && !fits(f, value) {
			wrong = append(wrong, id)
		}
	}
	return wrong
}

// Unanswered returns the ids of required questions that would be left without an answer.
func Unanswered(fields []setup.Field, now, typed Values) []string {
	missing := []string{}
	for _, f := range fields {
		value, sent := typed[f.ID]
		if !sent {
			value = now[f.ID]
		}
		if f.Own() && f.Required && !f.Hidden && value == "" {
			missing = append(missing, f.ID)
		}
	}
	return missing
}

// JSON allows no zeros in front.
var number = regexp.MustCompile(`^-?(0|[1-9][0-9]*)([.][0-9]+)?$`)

func fits(f setup.Field, value string) bool {
	switch f.Kind {
	case "text":
		return utf8.RuneCountInString(value) <= 200
	case "longText":
		return utf8.RuneCountInString(value) <= 1000
	case "number":
		return len(value) <= 20 && number.MatchString(value)
	case "date":
		layout, ok := map[int]string{4: "2006", 7: "2006-01", 10: time.DateOnly}[len(value)]
		_, err := time.Parse(layout, value)
		return ok && err == nil && value >= "1850"
	case "yesNo":
		return value == "yes" || value == "no"
	case "choice":
		return slices.ContainsFunc(f.Options, func(o setup.Option) bool { return o.ID == value })
	}
	return false
}

// Save keeps what the form changed, and leaves all other answers as they are. If a colleague
// saves other answers in the same moment, both stay. Call Check first. Repeating it is harmless.
func Save(ctx context.Context, engine *fhir.Client, token string, about About, form setup.Form, sent Sent) (fhir.Record, error) {
	for try := 0; ; try++ {
		record, err := Read(ctx, engine, token, about)
		if err != nil {
			return nil, err
		}
		left, err := sent.changes(ValuesIn(record))
		if err != nil || len(left) == 0 {
			return record, err
		}
		first := record == nil
		if first {
			record = fhir.Record{"resourceType": "QuestionnaireResponse", "subject": map[string]any{"reference": "Patient/" + about.Patient}}
			if about.Visit != "" {
				record["encounter"] = map[string]any{"reference": "Encounter/" + about.Visit}
			}
		}
		record["questionnaire"], record["status"] = form.Address, "completed"
		record["authored"] = time.Now().UTC().Format(time.RFC3339)
		fill(record, form.Fields, left)
		if first {
			record, err = engine.CreateFixed(ctx, token, about.recordID(), record)
		} else {
			record, err = engine.Update(ctx, token, record)
		}
		if try == 4 || !errors.Is(err, fhir.ErrChanged) {
			return record, err
		}
	}
}

// fill writes the answers into the record, those to new questions last.
func fill(record fhir.Record, fields []setup.Field, left Values) {
	kept, there := []any{}, map[string]bool{}
	for _, item := range items(record) {
		id, _ := item["linkId"].(string)
		there[id] = true
		value, changes := left[id]
		if f, known := find(fields, id); known && changes && value != "" {
			kept = append(kept, answered(f, value))
		} else if !changes {
			kept = append(kept, item)
		}
	}
	for _, f := range fields {
		if value := left[f.ID]; value != "" && !there[f.ID] {
			kept = append(kept, answered(f, value))
		}
	}
	if record["item"] = kept; len(kept) == 0 {
		delete(record, "item")
	}
}

func answered(f setup.Field, value string) map[string]any {
	answer := map[string]any{}
	switch f.Kind {
	case "number":
		answer["valueDecimal"] = json.Number(value)
	case "date":
		answer["valueDate"] = value
	case "yesNo":
		answer["valueBoolean"] = value == "yes"
	case "choice":
		for _, o := range f.Options {
			if o.ID == value {
				answer["valueCoding"] = o.Coding()
			}
		}
	default:
		answer["valueString"] = value
	}
	item := map[string]any{"linkId": f.ID, "answer": []any{answer}}
	f.Label.Put(item, "text")
	return item
}
