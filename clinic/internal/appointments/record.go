package appointments

import (
	"encoding/json"
	"strings"
	"time"

	"github.com/openfmr/openfmr-apps/clinic/internal/patients"
	"github.com/openfmr/openfmr-apps/clinic/internal/staff"
	"github.com/openfmr/openfmr-apps/kit/fhir"
)

// Appointment is what the screens see.
type Appointment struct {
	ID           string        `json:"id"`
	Version      string        `json:"version"`
	Patient      patients.Line `json:"patient"`
	Staff        *staff.Person `json:"staff,omitempty"`
	Start        string        `json:"start"` // with the offset of the clinic's time zone
	Minutes      int           `json:"minutes"`
	Reason       string        `json:"reason,omitempty"`
	State        string        `json:"state"`
	CancelReason string        `json:"cancelReason,omitempty"`
	VisitID      string        `json:"visitId,omitempty"`
	Arrived      string        `json:"arrived,omitempty"` // when the visit started
	Finished     bool          `json:"finished,omitempty"`
}

const (
	booked    = "booked"
	arrived   = "arrived"
	missed    = "missed"
	cancelled = "cancelled"
)

// states has no "entered-in-error" and no "waitlist", so those are not shown and hold no time.
var states = map[string]string{
	"proposed": booked, "pending": booked, "booked": booked,
	"arrived": arrived, "checked-in": arrived, "fulfilled": arrived,
	"noshow": missed, "cancelled": cancelled,
}

func stateOf(record fhir.Record) string { return states[text(record, "status")] }

// holds reports whether nobody else should get the time.
func holds(record fhir.Record) bool {
	state := stateOf(record)
	return state == booked || state == arrived
}

// when returns the time of an appointment. Without an end, other programs give its length, or none.
func when(record fhir.Record) (from, to time.Time, ok bool) {
	from, err := time.Parse(time.RFC3339, text(record, "start"))
	if err != nil {
		return from, to, false
	}
	if to, err = time.Parse(time.RFC3339, text(record, "end")); err != nil || !to.After(from) {
		minutes, _ := record["minutesDuration"].(json.Number)
		length, _ := minutes.Int64()
		if length < 1 || length > 24*60 {
			length = 1
		}
		to = from.Add(time.Duration(length) * time.Minute)
	}
	return from, to, true
}

// actor returns the first participant of a type, such as "Practitioner", as a reference and an id.
func actor(record fhir.Record, kind string) (id string) {
	all, _ := record["participant"].([]any)
	for _, one := range all {
		if found, ok := strings.CutPrefix(text(object(object(one)["actor"]), "reference"), kind+"/"); ok {
			return found
		}
	}
	return ""
}

func participant(kind, id string) map[string]any {
	return map[string]any{"actor": map[string]any{"reference": kind + "/" + id}, "status": "accepted"}
}

// setStaff puts somebody in the place of the one who had it, and leaves all others.
func setStaff(record fhir.Record, id string) {
	old := "Practitioner/" + actor(record, "Practitioner")
	kept, _ := record["participant"].([]any)
	for i, one := range kept {
		if text(object(object(one)["actor"]), "reference") == old {
			kept[i] = participant("Practitioner", id)
			return
		}
	}
	record["participant"] = append(kept, participant("Practitioner", id))
}

func reasonOf(record fhir.Record) string {
	var all []string
	reasons, _ := record["reasonCode"].([]any)
	for _, one := range reasons {
		if said := conceptWords(object(one)); said != "" {
			all = append(all, said)
		}
	}
	if len(all) == 0 {
		return text(record, "description")
	}
	return strings.Join(all, ", ")
}

func setReason(record fhir.Record, reason string) {
	delete(record, "reasonCode")
	delete(record, "description") // it would show the old one again
	if reason != "" {
		record["reasonCode"] = []any{map[string]any{"text": reason}}
	}
}

func cancelReasonOf(record fhir.Record) string {
	return conceptWords(object(record["cancelationReason"]))
}

// conceptWords says what a CodeableConcept means.
func conceptWords(concept map[string]any) string {
	if said := text(concept, "text"); said != "" {
		return said
	}
	codings, _ := concept["coding"].([]any)
	for _, one := range codings {
		if said := text(object(one), "display"); said != "" {
			return said
		}
	}
	return ""
}

func setTime(record fhir.Record, from time.Time, length time.Duration) {
	record["start"] = from.Format(time.RFC3339)
	record["end"] = from.Add(length).Format(time.RFC3339)
	record["minutesDuration"] = int(length / time.Minute)
}

// show turns a record into what the screens see. Others are the records that came with it.
func show(record fhir.Record, others []fhir.Record, zone *time.Location) Appointment {
	from, to, _ := when(record)
	if zone != nil {
		from = from.In(zone)
	}
	a := Appointment{ID: text(record, "id"), Version: fhir.Version(record), Patient: patients.Line{ID: actor(record, "Patient")},
		Start: from.Format(time.RFC3339), Minutes: int(to.Sub(from) / time.Minute), Reason: reasonOf(record), State: stateOf(record)}
	if a.State == cancelled {
		a.CancelReason = cancelReasonOf(record)
	}
	if id := actor(record, "Practitioner"); id != "" {
		a.Staff = &staff.Person{ID: id}
	}
	for _, other := range others {
		switch id := text(other, "id"); text(other, "resourceType") {
		case "Patient":
			if id == a.Patient.ID {
				a.Patient = patients.LineOf(other)
			}
		case "Practitioner":
			if a.Staff != nil && id == a.Staff.ID {
				a.Staff.Name = patients.Name(other)
			}
		case "Encounter":
			status := text(other, "status")
			if !startedFrom(other, a.ID) || status == "planned" || status == "cancelled" || status == "entered-in-error" {
				continue
			}
			a.VisitID, a.Arrived, a.Finished = id, text(object(other["period"]), "start"), status == "finished"
		}
	}
	return a
}

func startedFrom(encounter fhir.Record, id string) bool {
	all, _ := encounter["appointment"].([]any)
	for _, one := range all {
		if text(object(one), "reference") == "Appointment/"+id {
			return true
		}
	}
	return false
}

func object(v any) map[string]any {
	o, _ := v.(map[string]any)
	return o
}

func text(o map[string]any, key string) string {
	s, _ := o[key].(string)
	return s
}
