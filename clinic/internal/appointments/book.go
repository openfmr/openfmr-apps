package appointments

import (
	"context"
	"errors"
	"math/rand/v2"
	"net/http"
	"regexp"
	"slices"
	"time"
	"unicode/utf8"

	"github.com/openfmr/openfmr-apps/clinic/internal/setup"
	"github.com/openfmr/openfmr-apps/clinic/internal/staff"
	"github.com/openfmr/openfmr-apps/clinic/internal/words"
	"github.com/openfmr/openfmr-apps/kit/fhir"
	"github.com/openfmr/openfmr-apps/kit/server"
)

const (
	longest = 8 * 60 // minutes, like in the setup
	tries   = 12     // if others keep booking the same person in the same moment
)

var uuid = regexp.MustCompile(`^[0-9a-f]{8}(-[0-9a-f]{4}){3}-[0-9a-f]{12}$`)

// form books a patient, or moves an appointment if it has the version that was read.
type form struct {
	PatientID string `json:"patientId"`
	StaffID   string `json:"staffId"`
	// Start is a moment with an offset, or what the clock on the wall of the clinic shows, without one.
	Start string `json:"start"`
	// Second is for a time that comes twice, when the clocks are set back.
	Second  *bool    `json:"second"`
	Zone    string   `json:"zone"`    // of the computer, like in where
	Minutes int      `json:"minutes"` // zero means as long as usual
	Reason  string   `json:"reason"`
	Version string   `json:"version"`
	Despite []string `json:"despite"`
}

// starts finds the moment. If nobody can know which one is meant, it asks.
func (f form) starts(zone *time.Location) (time.Time, error) {
	if zone == nil {
		if zone = setup.Zone(f.Zone); zone == nil {
			return time.Time{}, badRequest
		}
	}
	if at, err := time.Parse(time.RFC3339, f.Start); err == nil {
		return at.In(zone), nil
	}
	at, err := time.Parse(wall, f.Start)
	if err != nil {
		return at, invalid("start", "invalid")
	}
	switch found := moments(at, zone); {
	case len(found) == 0:
		return at, invalid("start", "left_out")
	case len(found) == 1:
		return found[0], nil
	case f.Second == nil:
		return at, invalid("start", "twice")
	case *f.Second:
		return found[1], nil
	default:
		return found[0], nil
	}
}

func (d *desk) save(r *http.Request, s server.Session) (any, error) {
	id := r.PathValue("id")
	var f form
	if err := server.Read(r, &f); err != nil {
		return nil, err
	}
	if !fhir.ValidID(id) || f.Version == "" && !uuid.MatchString(id) || !fhir.ValidID(f.PatientID) {
		return nil, badRequest
	}
	f.Reason = words.Lines(f.Reason)
	rules, zone, err := d.rules(r.Context(), s.Token)
	if err != nil {
		return nil, err
	}
	if f.Minutes == 0 {
		f.Minutes = rules.For(f.StaffID).Minutes
	}
	from, err := f.starts(zone)
	if err != nil {
		return nil, err
	}
	switch {
	case !fhir.ValidID(f.StaffID):
		return nil, invalid("staffId", "invalid")
	case f.Minutes < 1 || f.Minutes > longest:
		return nil, invalid("minutes", "invalid")
	case utf8.RuneCountInString(f.Reason) > 500:
		return nil, invalid("reason", "invalid")
	case from.Year() < 1900 || from.Year() > 2200:
		return nil, invalid("start", "invalid")
	}
	length := time.Duration(f.Minutes) * time.Minute
	fits := func(record fhir.Record) bool {
		a, b, ok := when(record)
		return ok && a.Equal(from) && b.Equal(from.Add(length)) && actor(record, "Practitioner") == f.StaffID &&
			actor(record, "Patient") == f.PatientID && reasonOf(record) == f.Reason && stateOf(record) == booked
	}
	err = d.atomic(r.Context(), s, id, f.Despite, fits, func(record fhir.Record) (fhir.Record, bool, error) {
		if record == nil {
			if f.Version != "" {
				return nil, false, notFound
			}
			if err := d.known(r.Context(), s.Token, f.PatientID); err != nil {
				return nil, false, err
			}
			record = fhir.Record{"resourceType": "Appointment", "id": id, "status": "booked",
				"participant": []any{participant("Patient", f.PatientID)}}
		} else if fhir.Version(record) != f.Version || stateOf(record) != booked || actor(record, "Patient") != f.PatientID {
			return nil, false, changed
		}
		a, b, ok := when(record)
		moves := !ok || !a.Equal(from) || !b.Equal(from.Add(length))
		if actor(record, "Practitioner") != f.StaffID {
			if err := d.bookable(r.Context(), s.Token, f.StaffID); err != nil {
				return nil, false, err
			}
			setStaff(record, f.StaffID)
			moves = true
		}
		if moves {
			setTime(record, from, length)
		}
		if reasonOf(record) != f.Reason {
			setReason(record, f.Reason)
		}
		return record, moves, nil
	})
	if err != nil {
		return nil, server.Mistakes(err, map[string]string{"Appointment.start": "start", "Appointment.end": "start", "Appointment.reasonCode": "reason"})
	}
	return d.load(r.Context(), s, id, zone)
}

// atomic reads an appointment, changes it, and saves it so that nobody can take the same time in
// between. Work gets nil if there is none yet, and says whether the time must be free. Done
// recognises what an earlier try saved whose answer was lost.
func (d *desk) atomic(ctx context.Context, s server.Session, id string, despite []string, done func(fhir.Record) bool, work func(fhir.Record) (record fhir.Record, takes bool, err error)) error {
	lost := error(nil)
	for try := range tries {
		if try > 0 {
			select { // so that those who met don't meet again
			case <-ctx.Done():
				return ctx.Err()
			case <-time.After(time.Duration(rand.IntN(20*try)) * time.Millisecond):
			}
		}
		record, err := d.engine.Read(ctx, s.Token, "Appointment", id)
		switch {
		case status(err) == http.StatusNotFound:
			record = nil
		case err != nil:
			return errors.Join(lost, err)
		case done(record):
			return nil
		case lost != nil:
			return lost // nothing arrived, and whoever sent it must decide
		}
		if lost != nil {
			return lost
		}
		before := actor(record, "Practitioner")
		record, takes, err := work(record)
		if err != nil {
			return err
		}
		all := []fhir.Record{record}
		if takes {
			with := actor(record, "Practitioner")
			// The schedule first: whoever books after this read raises its version.
			for _, person := range slices.Compact([]string{with, before}) {
				if person == "" {
					continue
				}
				schedule, err := d.schedule(ctx, s.Token, person)
				if err != nil {
					return err
				}
				all = append(all, schedule)
			}
			if err := d.clash(ctx, s.Token, record, with, despite); err != nil {
				return err
			}
		}
		_, err = d.engine.Transaction(ctx, s.Token, all...)
		switch {
		case err == nil:
			return nil
		case errors.Is(err, fhir.ErrLost):
			lost = err
		case !errors.Is(err, fhir.ErrChanged):
			return err
		}
	}
	if lost != nil {
		return lost
	}
	return fhir.ErrUnreachable // too many at once; trying again helps
}

// schedule returns the one record of a person through which every booking goes. It has the same id
// as they, so that two computers can't make two.
func (d *desk) schedule(ctx context.Context, token, staffID string) (fhir.Record, error) {
	found, err := d.engine.Read(ctx, token, "Schedule", staffID)
	if status(err) != http.StatusNotFound {
		return found, err
	}
	// If two save it for the first time, the later one raises the version, which is all that counts.
	return d.engine.CreateAs(ctx, token, staffID, fhir.Record{"resourceType": "Schedule", "active": true,
		"actor": []any{map[string]any{"reference": "Practitioner/" + staffID}}})
}

// clash refuses a time at which the person has something else that nobody has accepted yet. The
// fields are the ids, so that the screen can show who has it.
func (d *desk) clash(ctx context.Context, token string, record fhir.Record, staffID string, despite []string) error {
	from, to, ok := when(record)
	if !ok {
		return invalid("start", "invalid")
	}
	others, _, err := d.touching(ctx, token, staffID, from, to, nil)
	if err != nil {
		return err
	}
	taken := &server.Problem{Status: http.StatusConflict, Code: "time_taken"}
	for _, other := range others {
		if id := text(other, "id"); id != text(record, "id") && holds(other) && !slices.Contains(despite, id) {
			taken.Fields = append(taken.Fields, server.Field{Name: id, Code: "taken"})
		}
	}
	if len(taken.Fields) > 0 {
		return taken
	}
	return nil
}

// known makes sure that the patient is there. The engine would refuse too, but as if it was a mistake in the form.
func (d *desk) known(ctx context.Context, token, patient string) error {
	_, err := d.engine.Read(ctx, token, "Patient", patient)
	return err
}

// state cancels, says that the patient did not come, or puts back. Only a visit sets arrived.
func (d *desk) state(r *http.Request, s server.Session) (any, error) {
	id := r.PathValue("id")
	var sent struct {
		State   string   `json:"state"`
		Reason  string   `json:"reason"`
		Version string   `json:"version"`
		Despite []string `json:"despite"`
	}
	if err := server.Read(r, &sent); err != nil {
		return nil, err
	}
	statuses := map[string]string{booked: "booked", missed: "noshow", cancelled: "cancelled"}
	if statuses[sent.State] == "" || sent.Version == "" || !fhir.ValidID(id) {
		return nil, badRequest
	}
	sent.Reason = words.Lines(sent.Reason)
	if sent.State != cancelled {
		sent.Reason = ""
	} else if sent.Reason == "" || utf8.RuneCountInString(sent.Reason) > 500 {
		return nil, invalid("reason", "invalid")
	}
	_, zone, err := d.rules(r.Context(), s.Token)
	if err != nil {
		return nil, err
	}
	fits := func(record fhir.Record) bool {
		return stateOf(record) == sent.State && cancelReasonOf(record) == sent.Reason
	}
	err = d.atomic(r.Context(), s, id, sent.Despite, fits, func(record fhir.Record) (fhir.Record, bool, error) {
		if record == nil {
			return nil, false, notFound
		}
		if state := stateOf(record); fhir.Version(record) != sent.Version || state == "" || state == arrived {
			return nil, false, changed
		}
		record["status"] = statuses[sent.State]
		delete(record, "cancelationReason")
		if sent.State == cancelled {
			record["cancelationReason"] = map[string]any{"text": sent.Reason}
		}
		return record, sent.State == booked, nil // somebody else may have got the time meanwhile
	})
	if err != nil {
		return nil, err
	}
	return d.load(r.Context(), s, id, zone)
}

func status(err error) int {
	var refused *fhir.Refused
	if errors.As(err, &refused) {
		return refused.Status
	}
	return 0
}

// bookable makes sure that a person still works here and can be booked.
func (d *desk) bookable(ctx context.Context, token, id string) error {
	record, err := d.engine.Read(ctx, token, "Practitioner", id)
	if status(err) == http.StatusNotFound || err == nil && !staff.Bookable(record) {
		return invalid("staffId", "invalid")
	}
	return err
}
