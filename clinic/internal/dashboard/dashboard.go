// Package dashboard answers the blocks that people see after they log in. Each block has a request
// of its own, so that a slow or refused one doesn't hold up the others.
package dashboard

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"sync"
	"time"

	"github.com/openfmr/openfmr-apps/clinic/internal/patients"
	"github.com/openfmr/openfmr-apps/kit/fhir"
	"github.com/openfmr/openfmr-apps/kit/server"
)

const (
	most      = 10              // lines in a list
	looked    = "100"           // visits among which the newest are chosen
	timeLimit = 8 * time.Second // for one block
	unended   = "in-progress,arrived,triaged,onleave"
	// Planned and cancelled visits, and those entered by mistake, are not shown.
	shown = unended + ",finished,unknown"
)

type person struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	BirthDate string `json:"birthDate,omitempty"`
}

type visit struct {
	ID       string `json:"id"`
	Patient  person `json:"patient"`
	Started  string `json:"started"`
	Finished bool   `json:"finished"`
	Unclear  bool   `json:"unclear,omitempty"` // nobody recorded whether it is finished
}

type changedPatient struct {
	person
	Changed string `json:"changed"`
}

// list is a part of something longer if More is set. Total is absent if the engine didn't count.
type list[T any] struct {
	Lines []T  `json:"lines"`
	More  bool `json:"more"`
	Total *int `json:"total,omitempty"`
}

type number struct {
	ID    string `json:"id"`
	Count *int   `json:"count,omitempty"` // absent if the engine didn't count
}

type blocks struct{ engine *fhir.Client }

// Register adds the addresses of the blocks.
func Register(app *server.App, engine *fhir.Client) {
	b := &blocks{engine}
	for address, f := range map[string]func(*http.Request, server.Session) (any, error){
		"unfinished": b.unfinished, "today": b.today, "recent": b.recent, "numbers": b.numbers,
	} {
		app.Handle("POST /api/dashboard/"+address, limited(f))
	}
}

func limited(f func(*http.Request, server.Session) (any, error)) func(*http.Request, server.Session) (any, error) {
	return func(r *http.Request, who server.Session) (any, error) {
		ctx, cancel := context.WithTimeout(r.Context(), timeLimit)
		defer cancel()
		return f(r.WithContext(ctx), who)
	}
}

func (b *blocks) unfinished(r *http.Request, who server.Session) (any, error) {
	if err := server.Read(r, &struct{}{}); err != nil {
		return nil, err
	}
	return b.visits(r.Context(), who, url.Values{"status": {unended}})
}

func (b *blocks) today(r *http.Request, who server.Session) (any, error) {
	day, err := readDay(r)
	if err != nil {
		return nil, err
	}
	return b.visits(r.Context(), who, day.visits())
}

// visits returns the ones that started last. The engine sorts by the end of a visit, and those that
// are not finished have none, so the order is made here, among those that were saved last.
func (b *blocks) visits(ctx context.Context, who server.Session, conditions url.Values) (any, error) {
	conditions.Set("_sort", "-_lastUpdated")
	conditions.Set("_count", looked)
	conditions.Set("_total", "accurate")
	conditions.Set("_include", "Encounter:subject:Patient")
	page, err := b.engine.Search(ctx, who.Token, "Encounter", conditions, "")
	if err != nil {
		return nil, err
	}
	people := map[string]person{}
	for _, record := range page.Included {
		p := about(record)
		people["Patient/"+p.ID] = p
	}
	answer := list[visit]{Lines: []visit{}, More: page.Cursor != "", Total: page.Total}
	for _, record := range page.Matches {
		subject, _ := record["subject"].(map[string]any)
		period, _ := record["period"].(map[string]any)
		status := text(record, "status")
		line := visit{ID: text(record, "id"), Patient: people[text(subject, "reference")], Started: text(period, "start"),
			Finished: status == "finished", Unclear: status == "unknown"}
		if line.Started == "" {
			line.Started = changed(record)
		}
		answer.Lines = append(answer.Lines, line)
	}
	slices.SortStableFunc(answer.Lines, func(a, b visit) int { return moment(b.Started).Compare(moment(a.Started)) })
	if len(answer.Lines) > most {
		answer.Lines, answer.More = answer.Lines[:most], true
	}
	return answer, nil
}

func (b *blocks) recent(r *http.Request, who server.Session) (any, error) {
	if err := server.Read(r, &struct{}{}); err != nil {
		return nil, err
	}
	page, err := b.engine.Search(r.Context(), who.Token, "Patient",
		url.Values{"_sort": {"-_lastUpdated"}, "_count": {strconv.Itoa(most)}}, "")
	if err != nil {
		return nil, err
	}
	answer := list[changedPatient]{Lines: []changedPatient{}, More: page.Cursor != ""}
	for _, record := range page.Matches {
		answer.Lines = append(answer.Lines, changedPatient{about(record), changed(record)})
	}
	return answer, nil
}

// numbers counts at the same time, and leaves out what this person may not see.
func (b *blocks) numbers(r *http.Request, who server.Session) (any, error) {
	day, err := readDay(r)
	if err != nil {
		return nil, err
	}
	questions := []struct {
		id, kind   string
		conditions url.Values
	}{
		{"visitsToday", "Encounter", day.visits()},
		{"unfinished", "Encounter", url.Values{"status": {unended}}},
		{"patientsToday", "Patient", url.Values{"_lastUpdated": {"ge" + day.From, "lt" + day.To}}},
	}
	found := make([]*number, len(questions))
	failed := make([]error, len(questions))
	var wg sync.WaitGroup
	for i, q := range questions {
		wg.Go(func() {
			q.conditions.Set("_count", "0")
			q.conditions.Set("_total", "accurate")
			page, err := b.engine.Search(r.Context(), who.Token, q.kind, q.conditions, "")
			if failed[i] = err; err == nil {
				found[i] = &number{q.id, page.Total}
			}
		})
	}
	wg.Wait()
	numbers := []number{}
	var refusal error
	for i, n := range found {
		var refused *fhir.Refused
		switch {
		case n != nil:
			numbers = append(numbers, *n)
		case errors.As(failed[i], &refused) && refused.Status == http.StatusForbidden:
			refusal = failed[i]
		default:
			return nil, failed[i]
		}
	}
	if len(numbers) == 0 {
		return nil, refusal
	}
	return map[string]any{"numbers": numbers}, nil
}

// day is today where the browser is. The server may be in another time zone.
type day struct {
	From string `json:"from"`
	To   string `json:"to"`
	from time.Time
}

func readDay(r *http.Request) (day, error) {
	bad := &server.Problem{Status: http.StatusBadRequest, Code: "bad_request"}
	var d day
	if err := server.Read(r, &d); err != nil {
		return d, err
	}
	from, err := time.Parse(time.RFC3339, d.From)
	if err != nil {
		return d, bad
	}
	to, err := time.Parse(time.RFC3339, d.To)
	// A day can have 25 hours when the clocks change.
	if err != nil || !to.After(from) || to.Sub(from) > 26*time.Hour {
		return d, bad
	}
	d.from = from
	return d, nil
}

// visits asks for those that started on this day. "ge" would also find every older one that is not
// finished, because it goes on today. "sa" means later than a moment, so it gets the last one before the day.
func (d day) visits() url.Values {
	before := d.from.Add(-time.Millisecond).Format("2006-01-02T15:04:05.000Z07:00")
	return url.Values{"status": {shown}, "date": {"sa" + before, "lt" + d.To}}
}

func about(record fhir.Record) person {
	return person{text(record, "id"), patients.Name(record), text(record, "birthDate")}
}

// moment also reads a date without a time, which the engine allows.
func moment(s string) time.Time {
	at, err := time.Parse(time.RFC3339, s)
	if err != nil {
		at, _ = time.Parse(time.DateOnly, s)
	}
	return at
}

func changed(record fhir.Record) string {
	meta, _ := record["meta"].(map[string]any)
	return text(meta, "lastUpdated")
}

func text(o map[string]any, key string) string {
	s, _ := o[key].(string)
	return s
}
