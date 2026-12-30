package appointments

import (
	"strings"
	"testing"
	"time"

	"github.com/openfmr/openfmr-apps/clinic/internal/setup"
)

func date(s string) time.Time {
	t, err := time.Parse(time.DateOnly, s)
	if err != nil {
		panic(err)
	}
	return t
}

func at(times []time.Time) string {
	var all []string
	for _, t := range times {
		all = append(all, t.Format("15:04Z07:00"))
	}
	return strings.Join(all, " ")
}

func TestWhenTheClocksChange(t *testing.T) {
	for _, c := range []struct{ zone, time, want string }{
		{"Europe/Berlin", "2026-03-29T01:59", "01:59+01:00"},
		{"Europe/Berlin", "2026-03-29T02:30", ""}, // left out
		{"Europe/Berlin", "2026-03-29T03:00", "03:00+02:00"},
		{"Europe/Berlin", "2026-10-25T02:30", "02:30+02:00 02:30+01:00"},
		{"Europe/Berlin", "2026-10-25T03:00", "03:00+01:00"},
		{"Asia/Kathmandu", "2026-10-25T02:30", "02:30+05:45"},
		{"Australia/Lord_Howe", "2026-04-05T01:45", "01:45+11:00 01:45+10:30"}, // only half an hour
	} {
		day, err := time.Parse(wall, c.time)
		if err != nil {
			t.Fatal(err)
		}
		if got := at(moments(day, setup.Zone(c.zone))); got != c.want {
			t.Errorf("%s %s: got %q, want %q", c.zone, c.time, got, c.want)
		}
	}
	for day, hours := range map[string]float64{"2026-03-29": 23, "2026-10-25": 25, "2026-06-01": 24} {
		from, to := bounds(date(day), setup.Zone("Europe/Berlin"))
		if to.Sub(from).Hours() != hours {
			t.Errorf("%s: got %s", day, to.Sub(from))
		}
	}
	// There, midnight itself is left out.
	if from, _ := bounds(date("2026-04-24"), setup.Zone("Africa/Cairo")); from.Format("15:04") != "01:00" {
		t.Errorf("got %s", from)
	}
}

func TestFreeTimes(t *testing.T) {
	berlin := setup.Zone("Europe/Berlin")
	early := date("2020-01-01")
	spans := []setup.Span{{From: "08:00", To: "09:00"}, {From: "13:00", To: "13:40"}}
	times := func(day string, step, length int, taken []busy, now time.Time, spans ...setup.Span) string {
		return at(free(spans, date(day), berlin, time.Duration(step)*time.Minute, time.Duration(length)*time.Minute, taken, now))
	}
	if got := times("2026-06-01", 20, 20, nil, early, spans...); got != "08:00+02:00 08:20+02:00 08:40+02:00 13:00+02:00 13:20+02:00" {
		t.Errorf("a usual day: got %s", got)
	}
	// Somebody from 08:10 to 08:20, by a computer in another zone. One that only touches is no clash.
	other := time.Date(2026, 6, 1, 6, 10, 0, 0, time.UTC)
	if got := times("2026-06-01", 20, 20, []busy{{other, other.Add(10 * time.Minute)}}, early, spans...); got != "08:20+02:00 08:40+02:00 13:00+02:00 13:20+02:00" {
		t.Errorf("one is taken: got %s", got)
	}
	if got := times("2026-06-01", 20, 40, nil, early, spans...); got != "08:00+02:00 08:20+02:00 13:00+02:00" {
		t.Errorf("a long one: got %s", got)
	}
	if got := times("2026-06-01", 20, 20, nil, other.Add(time.Hour), spans...); got != "13:00+02:00 13:20+02:00" {
		t.Errorf("the past: got %s", got)
	}
	night := setup.Span{From: "01:00", To: "04:00"}
	if got := times("2026-03-29", 60, 60, nil, early, night); got != "01:00+01:00 03:00+02:00" {
		t.Errorf("an hour is left out: got %s", got)
	}
	if got := times("2026-10-25", 60, 60, nil, early, night); got != "01:00+02:00 02:00+02:00 02:00+01:00 03:00+01:00" {
		t.Errorf("an hour comes twice: got %s", got)
	}
	if got := times("2026-06-01", 30, 30, nil, early, setup.Span{From: "23:00", To: "24:00"}); got != "23:00+02:00 23:30+02:00" {
		t.Errorf("until midnight: got %s", got)
	}
}
