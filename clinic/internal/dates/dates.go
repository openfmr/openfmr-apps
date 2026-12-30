// Package dates compares FHIR dates, which can be a moment, a day, a month or a year.
package dates

import "time"

// Moment is when a date begins, which can be a year or a month alone. It is zero for anything else.
func Moment(date string) time.Time {
	from, _ := span(date)
	return from
}

// EndOf is when a date is over, or no if it is none.
func EndOf(date string) (time.Time, bool) {
	from, to := span(date)
	return to, !from.IsZero()
}

func span(date string) (from, to time.Time) {
	if at, err := time.Parse(time.RFC3339, date); err == nil {
		return at, at
	}
	for _, form := range []struct {
		layout              string
		years, months, days int
	}{{time.DateOnly, 0, 0, 1}, {"2006-01", 0, 1, 0}, {"2006", 1, 0, 0}} {
		if at, err := time.Parse(form.layout, date); err == nil {
			return at, at.AddDate(form.years, form.months, form.days)
		}
	}
	return
}
