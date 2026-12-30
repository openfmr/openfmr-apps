package setup

import (
	"encoding/json"
	"fmt"
	"regexp"
	"time"
	_ "time/tzdata" // the computer that this runs on may know no time zones
	"unicode/utf8"

	"github.com/openfmr/openfmr-apps/kit/fhir"
	"github.com/openfmr/openfmr-apps/kit/server"
)

func init() {
	kinds["appointments"] = kind{recordType: "Basic", check: checkAppointments}
}

// Appointments says when people can be booked. It limits only which times are offered: whoever
// books can still type another one.
type Appointments struct {
	// Zone is the clinic's time zone, such as "Africa/Nairobi". While it is empty, nobody has chosen one.
	Zone string `json:"zone,omitempty"`
	Hours
	// People have what is different for them, by the id of their record.
	People map[string]Hours `json:"people,omitempty"`
}

// Hours of a person say only what differs from those of the clinic, but closed days are added.
type Hours struct {
	Minutes int      `json:"minutes,omitempty"` // how long an appointment takes
	Week    [][]Span `json:"week,omitempty"`    // seven days, Monday first; an empty one is closed
	Closed  []Closed `json:"closed,omitempty"`
}

// Span is a part of a day by the clock on the wall, such as 08:00 to 12:30. It can end at 24:00.
type Span struct {
	From string `json:"from"`
	To   string `json:"to"`
}

// Closed is a day, or several if it has a To, which is the last one.
type Closed struct {
	From string `json:"from"`
	To   string `json:"to,omitempty"`
	Name string `json:"name,omitempty"`
}

// UsualAppointments fit any country: every day is the same, and there are no holidays. The screens
// have the same in clinic/web/src/setup/appointments.ts, and a test compares them.
func UsualAppointments() Appointments {
	a := Appointments{Hours: Hours{Minutes: 15}}
	for range 7 {
		a.Week = append(a.Week, []Span{{"08:00", "17:00"}})
	}
	return a
}

const (
	maxSpans   = 6
	maxClosed  = 300
	maxPeople  = 500
	maxMinutes = 8 * 60
)

var clock = regexp.MustCompile(`^(([01][0-9]|2[0-3]):[0-5][0-9]|24:00)$`)

func checkAppointments(raw json.RawMessage) (any, []server.Field) {
	var a Appointments
	if !read(raw, &a) || len(a.People) > maxPeople || a.Week == nil || a.Minutes == 0 {
		return nil, []server.Field{{Name: "setup", Code: "invalid"}}
	}
	var wrong []server.Field
	if a.Zone != "" && Zone(a.Zone) == nil {
		wrong = append(wrong, server.Field{Name: "zone", Code: "invalid"})
	}
	wrong = append(wrong, a.Hours.check("")...)
	for id, hours := range a.People {
		if !fhir.ValidID(id) {
			return nil, []server.Field{{Name: "setup", Code: "invalid"}}
		}
		wrong = append(wrong, hours.check(id+".")...)
	}
	return a, wrong
}

// check names what is wrong, and for whom.
func (h Hours) check(whose string) (wrong []server.Field) {
	bad := func(name string) { wrong = append(wrong, server.Field{Name: whose + name, Code: "invalid"}) }
	if h.Minutes != 0 && (h.Minutes < 5 || h.Minutes > maxMinutes) {
		bad("minutes")
	}
	if h.Week != nil && len(h.Week) != 7 {
		bad("week")
		return wrong
	}
	for day, spans := range h.Week {
		last, fine := "", len(spans) <= maxSpans
		for _, s := range spans {
			// As text they have the same order as as times.
			fine = fine && clock.MatchString(s.From) && clock.MatchString(s.To) && s.From >= last && s.From < s.To
			last = s.To
		}
		if !fine {
			bad(fmt.Sprintf("week.%d", day))
		}
	}
	if len(h.Closed) > maxClosed {
		bad("closed")
		return wrong
	}
	for i, c := range h.Closed {
		if !validDay(c.From) || c.To != "" && (!validDay(c.To) || c.To < c.From) || utf8.RuneCountInString(c.Name) > 100 {
			bad(fmt.Sprintf("closed.%d", i))
		}
	}
	return wrong
}

func validDay(s string) bool {
	_, err := time.Parse(time.DateOnly, s)
	return err == nil
}

// Zone returns nil for a name that is not one of a time zone. "Local" would be that of the server.
func Zone(name string) *time.Location {
	if name == "" || name == "Local" {
		return nil
	}
	zone, err := time.LoadLocation(name)
	if err != nil {
		return nil
	}
	return zone
}

// For returns what counts for a person, or for the whole clinic if there is no id.
func (a Appointments) For(id string) Hours {
	h, own := a.Hours, a.People[id]
	if own.Minutes != 0 {
		h.Minutes = own.Minutes
	}
	if own.Week != nil {
		h.Week = own.Week
	}
	h.Closed = append(append([]Closed{}, h.Closed...), own.Closed...)
	return h
}

// On returns when it is open on a day, and the closed day if it is one of those.
func (h Hours) On(day time.Time) ([]Span, *Closed) {
	date := day.Format(time.DateOnly)
	for _, c := range h.Closed {
		if date == c.From || date > c.From && date <= c.To {
			return nil, &c
		}
	}
	return h.Week[(int(day.Weekday())+6)%7], nil
}
