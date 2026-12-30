package appointments

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/openfmr/openfmr-apps/clinic/internal/enginetest"
	"github.com/openfmr/openfmr-apps/kit/fhir"
	"github.com/openfmr/openfmr-apps/kit/server"
)

const (
	a1 = "00000000-0000-4000-8000-0000000000a1"
	a2 = "00000000-0000-4000-8000-0000000000a2"
)

type obj = map[string]any

func open(t *testing.T) (*enginetest.Engine, *desk) {
	e := enginetest.Start(t)
	for _, id := range []string{"dana", "noor"} {
		e.Put(fhir.Record{"resourceType": "Practitioner", "id": id, "name": []any{obj{"text": id}},
			"extension": []any{obj{"url": "https://openfmr.com/fhir/clinic-bookable", "valueBoolean": true}}})
	}
	e.Put(fhir.Record{"resourceType": "Practitioner", "id": "desk", "name": []any{obj{"text": "desk"}}})
	for _, id := range []string{"p1", "p2"} {
		e.Put(fhir.Record{"resourceType": "Patient", "id": id, "name": []any{obj{"text": id}}})
	}
	record := enginetest.Setup("appointments", `{"zone":"Europe/Berlin","minutes":20,"week":[[],[],[],[],[],[],[]]}`)
	record["resourceType"] = "Basic"
	e.Put(record)
	return e, &desk{e.Client, time.Now}
}

func (d *desk) send(t *testing.T, f func(*http.Request, server.Session) (any, error), id string, body any) error {
	t.Helper()
	text, _ := json.Marshal(body)
	r := httptest.NewRequestWithContext(t.Context(), "PUT", "/", strings.NewReader(string(text)))
	r.SetPathValue("id", id)
	_, err := f(r, server.Session{})
	return err
}

func booking(more obj) obj {
	b := obj{"patientId": "p1", "staffId": "dana", "start": "2026-06-01T10:00", "minutes": 20}
	for k, v := range more {
		b[k] = v
	}
	return b
}

func problem(err error) string {
	var p *server.Problem
	if !errors.As(err, &p) {
		return fmt.Sprint(err)
	}
	for _, f := range p.Fields {
		p = &server.Problem{Code: p.Code + " " + f.Name + " " + f.Code}
	}
	return p.Code
}

func TestTwoBookTheSameTime(t *testing.T) {
	e, d := open(t)
	if err := d.send(t, d.save, a1, booking(nil)); err != nil && problem(err) != "not_found" {
		t.Fatal(err)
	}
	if got := e.Records["Appointment/"+a1]["start"]; got != "2026-06-01T10:00:00+02:00" {
		t.Errorf("got %v", got)
	}
	second := booking(obj{"patientId": "p2", "start": "2026-06-01T08:10:00Z"})
	if got := problem(d.send(t, d.save, a2, second)); got != "time_taken "+a1+" taken" {
		t.Errorf("got %s", got)
	}
	if e.Records["Appointment/"+a2] != nil {
		t.Error("it was saved")
	}
	second["despite"] = []string{a1}
	if err := d.send(t, d.save, a2, second); err != nil && problem(err) != "not_found" {
		t.Error(err)
	}
	if e.Records["Appointment/"+a2] == nil {
		t.Error("accepted, and not saved")
	}
}

func TestManyBookInTheSameMoment(t *testing.T) {
	e, d := open(t)
	var group sync.WaitGroup
	for i := range 8 {
		group.Go(func() {
			id := fmt.Sprintf("00000000-0000-4000-8000-%012d", i)
			_ = d.send(t, d.save, id, booking(nil))
		})
	}
	group.Wait()
	count := 0
	for key := range e.Records {
		if strings.HasPrefix(key, "Appointment/") {
			count++
		}
	}
	if count != 1 {
		t.Errorf("got %d appointments", count)
	}
}

// saved ends a request at the point where the record is in the engine. The small engine can't
// search by id, so what the screens get back is tested with the real one.
func saved(t *testing.T, err error) {
	t.Helper()
	if err != nil && problem(err) != "not_found" {
		t.Fatal(problem(err))
	}
}

func TestMovingKeepsTheRest(t *testing.T) {
	e, d := open(t)
	e.Put(fhir.Record{"resourceType": "Appointment", "id": "old", "status": "booked", "start": "2026-06-01T08:00:00Z", "end": "2026-06-01T08:20:00Z",
		"priority": 3, "comment": "Keep me", "participant": []any{
			obj{"actor": obj{"reference": "Location/room"}, "status": "accepted"},
			obj{"actor": obj{"reference": "Practitioner/dana"}, "status": "tentative"},
			obj{"actor": obj{"reference": "Patient/p1"}, "status": "accepted"}}})
	move := booking(obj{"staffId": "noor", "start": "2026-06-02T09:00", "reason": "Cough", "version": "1"})
	saved(t, d.send(t, d.save, "old", move))
	got := e.Records["Appointment/old"]
	if got["comment"] != "Keep me" || got["start"] != "2026-06-02T09:00:00+02:00" || got["end"] != "2026-06-02T09:20:00+02:00" || reasonOf(got) != "Cough" {
		t.Errorf("got %v", got)
	}
	if actor(got, "Location") != "room" || actor(got, "Practitioner") != "noor" || len(got["participant"].([]any)) != 3 {
		t.Errorf("got %v", got["participant"])
	}
	// The same once more, after a lost answer, and then with the old version but something else.
	saved(t, d.send(t, d.save, "old", move))
	if fhir.Version(e.Records["Appointment/old"]) != "2" {
		t.Error("saved twice")
	}
	move["minutes"] = 40
	if got := problem(d.send(t, d.save, "old", move)); got != "changed_by_someone_else" {
		t.Errorf("got %s", got)
	}
}

func TestTheAnswerToABookingIsLost(t *testing.T) {
	e, d := open(t)
	e.LoseAnswer = "Appointment"
	saved(t, d.send(t, d.save, a1, booking(nil)))
	if len(e.Saves) == 0 || fhir.Version(e.Records["Appointment/"+a1]) != "1" {
		t.Errorf("got %v", e.Saves)
	}
	e, d = open(t)
	e.Before = func(method, key string) int {
		if method == http.MethodPost && key == "" {
			return http.StatusBadGateway
		}
		return 0
	}
	if err := d.send(t, d.save, a1, booking(nil)); !errors.Is(err, fhir.ErrUnreachable) {
		t.Errorf("got %v", err)
	}
}

func TestStates(t *testing.T) {
	e, d := open(t)
	saved(t, d.send(t, d.save, a1, booking(nil)))
	if got := problem(d.send(t, d.state, a1, obj{"state": "cancelled", "version": "1"})); got != "invalid reason invalid" {
		t.Errorf("without a reason: got %s", got)
	}
	saved(t, d.send(t, d.state, a1, obj{"state": "cancelled", "reason": "Called", "version": "1"}))
	if got := cancelReasonOf(e.Records["Appointment/"+a1]); got != "Called" {
		t.Errorf("got %q", got)
	}
	// The time is free again, so somebody else gets it, and putting back asks.
	saved(t, d.send(t, d.save, a2, booking(obj{"patientId": "p2"})))
	back := obj{"state": "booked", "version": "2"}
	if got := problem(d.send(t, d.state, a1, back)); got != "time_taken "+a2+" taken" {
		t.Errorf("got %s", got)
	}
	back["despite"] = []string{a2}
	saved(t, d.send(t, d.state, a1, back))
	if got := e.Records["Appointment/"+a1]; got["status"] != "booked" || got["cancelationReason"] != nil {
		t.Errorf("got %v", got)
	}
	record := e.Records["Appointment/"+a1]
	record["status"] = "arrived"
	e.Put(record)
	if got := problem(d.send(t, d.state, a1, obj{"state": "missed", "version": "4"})); got != "changed_by_someone_else" {
		t.Errorf("somebody who is here did not come: got %s", got)
	}
}

func TestMistakesInABooking(t *testing.T) {
	_, d := open(t)
	for want, more := range map[string]obj{
		"invalid staffId invalid": {"staffId": "desk"}, // works here, but can't be booked
		"invalid start left_out":  {"start": "2026-03-29T02:30"},
		"invalid start twice":     {"start": "2026-10-25T02:30"},
		"invalid start invalid":   {"start": "tomorrow"},
		"invalid minutes invalid": {"minutes": -1},
		"invalid reason invalid":  {"reason": strings.Repeat("x", 501)},
	} {
		if got := problem(d.send(t, d.save, a1, booking(more))); got != want {
			t.Errorf("got %s, want %s", got, want)
		}
	}
}

func TestATimeThatComesTwice(t *testing.T) {
	e, d := open(t)
	saved(t, d.send(t, d.save, a1, booking(obj{"start": "2026-10-25T02:30", "second": true})))
	if got := e.Records["Appointment/"+a1]["start"]; got != "2026-10-25T02:30:00+01:00" {
		t.Errorf("got %v", got)
	}
}
