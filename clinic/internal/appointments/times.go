package appointments

import (
	"time"

	"github.com/openfmr/openfmr-apps/clinic/internal/setup"
)

const wall = "2006-01-02T15:04" // what the clock on the wall shows, without a zone

// moments returns when a clock in this zone shows a time: never, once or twice. When the clocks
// change, an hour is left out or comes a second time.
func moments(at time.Time, zone *time.Location) []time.Time {
	shown := at.Format(wall)
	naive := time.Date(at.Year(), at.Month(), at.Day(), at.Hour(), at.Minute(), 0, 0, time.UTC)
	var found []time.Time
	for _, near := range []time.Duration{-24 * time.Hour, 24 * time.Hour} {
		_, offset := naive.Add(near).In(zone).Zone()
		one := naive.Add(-time.Duration(offset) * time.Second).In(zone)
		if one.Format(wall) == shown && (len(found) == 0 || !found[0].Equal(one)) {
			found = append(found, one)
		}
	}
	return found
}

// first returns the first moment at which a clock in this zone shows this or later.
func first(at time.Time, zone *time.Location) time.Time {
	for {
		if found := moments(at, zone); len(found) > 0 {
			return found[0]
		}
		at = at.Add(time.Minute) // the clocks jump over it
	}
}

// bounds are the beginning of a day and of the next one. The day can have 23 or 25 hours.
func bounds(day time.Time, zone *time.Location) (from, to time.Time) {
	return first(day, zone), first(day.AddDate(0, 0, 1), zone)
}

// clock puts "08:30" on a day. "24:00" is the beginning of the next one.
func clock(day time.Time, text string) time.Time {
	hour, minute := int(text[0]-'0')*10+int(text[1]-'0'), int(text[3]-'0')*10+int(text[4]-'0')
	return time.Date(day.Year(), day.Month(), day.Day(), hour, minute, 0, 0, time.UTC)
}

type busy struct{ from, to time.Time }

// free returns when somebody can be booked: inside the opening hours, not in the past, and at no
// time that is taken.
func free(spans []setup.Span, day time.Time, zone *time.Location, step, length time.Duration, taken []busy, now time.Time) []time.Time {
	times := []time.Time{}
	for _, span := range spans {
		end := first(clock(day, span.To), zone)
		for at := first(clock(day, span.From), zone); !at.Add(length).After(end); at = at.Add(step) {
			if at.Before(now) {
				continue
			}
			clash := false
			for _, b := range taken {
				clash = clash || at.Before(b.to) && b.from.Before(at.Add(length))
			}
			if !clash {
				times = append(times, at)
			}
		}
	}
	return times
}
