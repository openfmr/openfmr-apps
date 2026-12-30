package setup

import (
	"encoding/json"
	"os"
	"reflect"
	"regexp"
	"testing"
	"time"
)

const everyDay = `"week":[[{"from":"08:00","to":"12:00"},{"from":"13:00","to":"24:00"}],[],[],[],[],[],[]]`

func TestCheckAppointments(t *testing.T) {
	good := `{"zone":"Asia/Kathmandu","minutes":20,` + everyDay + `,"closed":[{"from":"2027-01-01"},{"from":"2027-04-01","to":"2027-04-03","name":"Spring"}],"people":{"p1":{"minutes":40,"closed":[{"from":"2027-05-01"}]}}}`
	understood, wrong := checkAppointments(json.RawMessage(good))
	if kept, _ := json.Marshal(understood); len(wrong) > 0 || !same(reordered(t, string(kept)), reordered(t, good)) {
		t.Errorf("got %s, %v", kept, wrong)
	}
	for text, field := range map[string]string{
		`{}`: "setup",
		`{"minutes":15,` + everyDay + `,"holiday":1}`:                                        "setup",
		`{"zone":"Local","minutes":15,` + everyDay + `}`:                                     "zone",
		`{"zone":"Mars/Base","minutes":15,` + everyDay + `}`:                                 "zone",
		`{"minutes":4,` + everyDay + `}`:                                                     "minutes",
		`{"minutes":15,"week":[[]]}`:                                                         "week",
		`{"minutes":15,"week":[[{"from":"9:00","to":"12:00"}],[],[],[],[],[],[]]}`:           "week.0",
		`{"minutes":15,"week":[[],[{"from":"12:00","to":"12:00"}],[],[],[],[],[]]}`:          "week.1",
		`{"minutes":15,` + everyDay + `,"closed":[{"from":"2027-02-30"}]}`:                   "closed.0",
		`{"minutes":15,` + everyDay + `,"closed":[{"from":"2027-02-03","to":"2027-02-01"}]}`: "closed.0",
		`{"minutes":15,` + everyDay + `,"people":{"p1":{"minutes":999}}}`:                    "p1.minutes",
	} {
		if _, wrong := checkAppointments(json.RawMessage(text)); len(wrong) != 1 || wrong[0].Name != field {
			t.Errorf("%s: got %v", text, wrong)
		}
	}
}

func TestHoursOfAPerson(t *testing.T) {
	understood, _ := checkAppointments(json.RawMessage(`{"minutes":20,` + everyDay + `,"closed":[{"from":"2027-01-04","to":"2027-01-10","name":"All"}],"people":{"p1":{"minutes":40,"closed":[{"from":"2027-01-11"}]}}}`))
	a := understood.(Appointments)
	on := func(id, day string) ([]Span, *Closed) {
		at, _ := time.Parse(time.DateOnly, day)
		return a.For(id).On(at)
	}
	if spans, closed := on("p1", "2027-01-18"); len(spans) != 2 || closed != nil { // a Monday
		t.Errorf("got %v, %v", spans, closed)
	}
	for _, day := range []string{"2027-01-04", "2027-01-10", "2027-01-11"} {
		if spans, closed := on("p1", day); spans != nil || closed == nil {
			t.Errorf("%s: got %v", day, spans)
		}
	}
	if spans, _ := on("p2", "2027-01-11"); len(spans) != 2 || a.For("p1").Minutes != 40 || a.For("p2").Minutes != 20 {
		t.Errorf("got %v", spans)
	}
}

func TestTheScreensHaveTheSameUsualHours(t *testing.T) {
	text, err := os.ReadFile("../../web/src/setup/appointments.ts")
	if err != nil {
		t.Fatal(err)
	}
	found := regexp.MustCompile(`const day = (\[.*\]) // as JSON`).FindSubmatch(text)
	minutes := regexp.MustCompile(`minutes: 15,`).Match(text)
	var day []Span
	if found == nil || !minutes || json.Unmarshal(found[1], &day) != nil {
		t.Fatal("the usual hours can't be read")
	}
	for _, usual := range UsualAppointments().Week {
		if !reflect.DeepEqual(usual, day) {
			t.Errorf("got %v and %v", usual, day)
		}
	}
}
