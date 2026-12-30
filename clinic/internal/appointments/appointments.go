// Package appointments books patients, and shows who comes on a day.
//
// The engine accepts two appointments at the same time. So each person who can be booked has one
// Schedule record, and every booking saves it again, unchanged, together with the appointment. Of two
// bookings at the same moment the second is refused, looks again, and finds the first.
package appointments

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"slices"
	"time"

	"github.com/openfmr/openfmr-apps/clinic/internal/setup"
	"github.com/openfmr/openfmr-apps/kit/fhir"
	"github.com/openfmr/openfmr-apps/kit/server"
)

type desk struct {
	engine *fhir.Client
	now    func() time.Time
}

var (
	badRequest = &server.Problem{Status: http.StatusBadRequest, Code: "bad_request"}
	notFound   = &server.Problem{Status: http.StatusNotFound, Code: "not_found"}
	changed    = &server.Problem{Status: http.StatusConflict, Code: "changed_by_someone_else"}
)

func invalid(name, code string) error {
	return &server.Problem{Status: http.StatusUnprocessableEntity, Code: "invalid", Fields: []server.Field{{Name: name, Code: code}}}
}

// Register adds the addresses about appointments.
func Register(app *server.App, engine *fhir.Client) {
	d := &desk{engine, time.Now}
	app.Handle("POST /api/appointments/search", d.day)
	app.Handle("POST /api/appointments/free", d.free)
	app.Handle("GET /api/appointments/{id}", d.one)
	app.Handle("PUT /api/appointments/{id}", d.save)
	app.Handle("POST /api/appointments/{id}/state", d.state)
	app.Handle("GET /api/patients/{id}/appointments", d.next)
}

// rules returns the clinic's setup. A damaged one never stops the clinic: the usual one counts then,
// and the screens say so.
func (d *desk) rules(ctx context.Context, token string) (setup.Appointments, *time.Location, error) {
	used, err := setup.InUse(ctx, d.engine, token, "appointments")
	if err != nil {
		return setup.Appointments{}, nil, err
	}
	rules := setup.UsualAppointments()
	if used.Setup != nil {
		var own setup.Appointments
		if json.Unmarshal(used.Setup, &own) == nil {
			rules = own
		}
	}
	return rules, setup.Zone(rules.Zone), nil
}

// where is the day that somebody asks for. Zone is that of their computer. It counts only while
// the clinic has not chosen one.
type where struct {
	Day     string `json:"day"` // empty means today
	Zone    string `json:"zone"`
	StaffID string `json:"staffId"`
}

// find returns the day at midnight UTC, only as a date, and the zone that counts.
func (d *desk) find(w where, zone *time.Location) (time.Time, *time.Location, error) {
	if w.StaffID != "" && !fhir.ValidID(w.StaffID) {
		return time.Time{}, nil, badRequest
	}
	if zone == nil {
		if zone = setup.Zone(w.Zone); zone == nil {
			return time.Time{}, nil, badRequest
		}
	}
	if w.Day == "" {
		w.Day = d.now().In(zone).Format(time.DateOnly)
	}
	day, err := time.Parse(time.DateOnly, w.Day)
	if err != nil || day.Year() < 1900 || day.Year() > 2200 {
		return time.Time{}, nil, badRequest
	}
	return day, zone, nil
}

// day answers with everything that touches a day, also what was cancelled.
func (d *desk) day(r *http.Request, s server.Session) (any, error) {
	var asked where
	if err := server.Read(r, &asked); err != nil {
		return nil, err
	}
	rules, chosen, err := d.rules(r.Context(), s.Token)
	if err != nil {
		return nil, err
	}
	day, zone, err := d.find(asked, chosen)
	if err != nil {
		return nil, err
	}
	from, to := bounds(day, zone)
	answer := struct {
		Appointments []Appointment `json:"appointments"`
		Day          string        `json:"day"`
		Today        string        `json:"today"`
		Zone         string        `json:"zone,omitempty"` // absent if the clinic has not chosen one
		Closed       *setup.Closed `json:"closed,omitempty"`
		Read         string        `json:"read"`
	}{[]Appointment{}, day.Format(time.DateOnly), d.now().In(zone).Format(time.DateOnly), rules.Zone, nil, d.now().UTC().Format(time.RFC3339)}
	_, answer.Closed = rules.For(asked.StaffID).On(day)
	include := url.Values{"_include": {"Appointment:patient", "Appointment:practitioner"}}
	if s.May("rs", "Encounter") {
		include.Set("_revinclude", "Encounter:appointment")
	}
	records, others, err := d.touching(r.Context(), s.Token, asked.StaffID, from, to, include)
	if err != nil {
		return nil, err
	}
	for _, record := range records {
		if stateOf(record) != "" {
			answer.Appointments = append(answer.Appointments, show(record, others, zone))
		}
	}
	return answer, nil
}

// touching returns the appointments of a person, or of everybody, that go on at some moment
// between two others, the first one first. The engine looks only at the start, so the search
// begins a day earlier: nothing is longer than that.
func (d *desk) touching(ctx context.Context, token, staffID string, from, to time.Time, more url.Values) (found, others []fhir.Record, err error) {
	conditions := url.Values{"_count": {"100"}, "date": {"ge" + stamp(from.Add(-24*time.Hour)), "lt" + stamp(to)}}
	if staffID != "" {
		conditions.Set("practitioner", "Practitioner/"+staffID)
	}
	for key, values := range more {
		conditions[key] = values
	}
	for cursor := ""; ; {
		page, err := d.engine.Search(ctx, token, "Appointment", conditions, cursor)
		if err != nil {
			return nil, nil, err
		}
		for _, record := range page.Matches {
			if a, b, ok := when(record); ok && a.Before(to) && b.After(from) {
				found = append(found, record)
			}
		}
		others = append(others, page.Included...)
		if cursor = page.Cursor; cursor == "" {
			break
		}
	}
	slices.SortStableFunc(found, func(a, b fhir.Record) int {
		x, _, _ := when(a)
		y, _, _ := when(b)
		return x.Compare(y)
	})
	return found, others, nil
}

func stamp(t time.Time) string { return t.UTC().Format(time.RFC3339) }

// free answers with the times of a day at which somebody can still be booked.
func (d *desk) free(r *http.Request, s server.Session) (any, error) {
	var asked struct {
		where
		Minutes int    `json:"minutes"` // zero means as long as usual
		Except  string `json:"except"`  // the appointment that is being moved
	}
	if err := server.Read(r, &asked); err != nil {
		return nil, err
	}
	if asked.StaffID == "" || asked.Minutes < 0 || asked.Minutes > longest {
		return nil, badRequest
	}
	rules, chosen, err := d.rules(r.Context(), s.Token)
	if err != nil {
		return nil, err
	}
	day, zone, err := d.find(asked.where, chosen)
	if err != nil {
		return nil, err
	}
	hours := rules.For(asked.StaffID)
	spans, closed := hours.On(day)
	if asked.Minutes == 0 {
		asked.Minutes = hours.Minutes
	}
	from, to := bounds(day, zone)
	records, _, err := d.touching(r.Context(), s.Token, asked.StaffID, from, to, nil)
	if err != nil {
		return nil, err
	}
	taken := []busy{}
	for _, record := range records {
		if a, b, _ := when(record); holds(record) && text(record, "id") != asked.Except {
			taken = append(taken, busy{a, b})
		}
	}
	times := []string{}
	for _, at := range free(spans, day, zone, time.Duration(hours.Minutes)*time.Minute, time.Duration(asked.Minutes)*time.Minute, taken, d.now()) {
		times = append(times, at.Format(time.RFC3339))
	}
	if spans == nil {
		spans = []setup.Span{}
	}
	return struct {
		Times   []string      `json:"times"`
		Minutes int           `json:"minutes"`
		Open    []setup.Span  `json:"open"`
		Closed  *setup.Closed `json:"closed,omitempty"`
		Day     string        `json:"day"`
		Zone    string        `json:"zone,omitempty"`
	}{times, asked.Minutes, spans, closed, day.Format(time.DateOnly), rules.Zone}, nil
}

func (d *desk) one(r *http.Request, s server.Session) (any, error) {
	_, zone, err := d.rules(r.Context(), s.Token)
	if err != nil {
		return nil, err
	}
	return d.load(r.Context(), s, r.PathValue("id"), zone)
}

func (d *desk) load(ctx context.Context, s server.Session, id string, zone *time.Location) (any, error) {
	if !fhir.ValidID(id) {
		return nil, notFound
	}
	conditions := url.Values{"_id": {id}, "_include": {"Appointment:patient", "Appointment:practitioner"}}
	if s.May("rs", "Encounter") {
		conditions.Set("_revinclude", "Encounter:appointment")
	}
	page, err := d.engine.Search(ctx, s.Token, "Appointment", conditions, "")
	if err != nil {
		return nil, err
	}
	if len(page.Matches) != 1 || stateOf(page.Matches[0]) == "" {
		return nil, notFound
	}
	a := show(page.Matches[0], page.Included, zone)
	if a.Patient.ID == "" {
		return nil, notFound
	}
	return struct {
		Appointment
		Zone string `json:"zone,omitempty"`
	}{a, name(zone)}, nil
}

func name(zone *time.Location) string {
	if zone == nil {
		return ""
	}
	return zone.String()
}

// next answers with what a patient still has before them, beginning a day ago, because the
// appointment of this morning matters while they stand at the desk.
func (d *desk) next(r *http.Request, s server.Session) (any, error) {
	patient := r.PathValue("id")
	if !fhir.ValidID(patient) {
		return nil, notFound
	}
	_, zone, err := d.rules(r.Context(), s.Token)
	if err != nil {
		return nil, err
	}
	conditions := url.Values{"patient": {"Patient/" + patient}, "date": {"ge" + stamp(d.now().Add(-24*time.Hour))},
		"status": {"proposed,pending,booked,arrived,checked-in"}, "_sort": {"date"}, "_count": {"20"}, "_include": {"Appointment:practitioner", "Appointment:patient"}}
	if s.May("rs", "Encounter") {
		conditions.Set("_revinclude", "Encounter:appointment")
	}
	page, err := d.engine.Search(r.Context(), s.Token, "Appointment", conditions, "")
	if err != nil {
		return nil, err
	}
	list := []Appointment{}
	for _, record := range page.Matches {
		if a := show(record, page.Included, zone); !a.Finished {
			list = append(list, a)
		}
	}
	return map[string]any{"appointments": list, "more": page.Cursor != "", "zone": name(zone)}, nil
}
