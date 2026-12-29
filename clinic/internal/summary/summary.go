// Package summary answers what somebody must know first about a patient: the last vital signs, the
// diagnoses and the last notes, whichever visit they come from.
package summary

import (
	"context"
	"errors"
	"maps"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/openfmr/openfmr-apps/clinic/internal/visits"
	"github.com/openfmr/openfmr-apps/clinic/internal/vitals"
	"github.com/openfmr/openfmr-apps/clinic/internal/words"
	"github.com/openfmr/openfmr-apps/kit/fhir"
	"github.com/openfmr/openfmr-apps/kit/server"
)

const (
	aPage      = 20  // records in one answer of the engine
	mostLooked = 100 // diagnoses that are looked at
	mostOdd    = 500 // records without the date that the engine sorts by
	mostNotes  = 3
	longest    = 500 // characters of a note
)

// Entry is something recorded, and the visit to open for more.
type Entry struct {
	visits.Part
	// Visit is empty if it was recorded without one, or in one that the app doesn't show.
	Visit string `json:"visit,omitempty"`
}

// Vital is the last value of a vital sign, and the one before.
type Vital struct {
	Last    Entry  `json:"last"`
	Before  *Entry `json:"before,omitempty"`
	Undated bool   `json:"undated,omitempty"` // there are others, and nobody knows when they were measured
}

// Diagnosis stands for all that have the same words. The newest one says how it is now.
type Diagnosis struct {
	Text     string `json:"text"`
	Recorded string `json:"recorded,omitempty"` // the last time
	Visit    string `json:"visit,omitempty"`    // of the last time
	Times    int    `json:"times"`
	Over     bool   `json:"over,omitempty"`   // the patient doesn't have it any more
	Unsure   bool   `json:"unsure,omitempty"` // it was never certain
}

// Note is the beginning of a note, or all of a short one.
type Note struct {
	Text     string            `json:"text"`
	Cut      bool              `json:"cut,omitempty"`
	Recorded string            `json:"recorded,omitempty"`
	Visit    string            `json:"visit,omitempty"`
	Step     map[string]string `json:"step,omitempty"` // what the clinic calls the step it was written in
}

// Summary has every part, but those that this person may not see are empty and named in Refused.
type Summary struct {
	Vitals        []Vital     `json:"vitals"`
	Diagnoses     []Diagnosis `json:"diagnoses"`
	MoreDiagnoses bool        `json:"moreDiagnoses,omitempty"` // there are older ones, which were not looked at
	Notes         []Note      `json:"notes"`
	MoreNotes     bool        `json:"moreNotes,omitempty"`
	Refused       []string    `json:"refused,omitempty"`
	Unread        []string    `json:"unread,omitempty"` // parts where something is recorded that has no words or value to show
}

// Register adds the address of the summary.
func Register(app *server.App, engine *fhir.Client) {
	app.Handle("GET /api/patients/{id}/summary", func(r *http.Request, s server.Session) (any, error) {
		return about(r.Context(), engine, s.Token, r.PathValue("id"))
	})
}

// about asks for everything at the same time. There is one question for each vital sign, because
// in one for all of them, those that are measured often would hide those that are measured seldom.
func about(ctx context.Context, engine *fhir.Client, token, patient string) (*Summary, error) {
	if !fhir.ValidID(patient) {
		return nil, &server.Problem{Status: http.StatusNotFound, Code: "not_found"}
	}
	ctx, stop := context.WithCancel(ctx)
	defer stop()
	ask := asking{ctx, engine, token, patient}
	answer := &Summary{Vitals: []Vital{}, Diagnoses: []Diagnosis{}, Notes: []Note{}}

	names := make([]string, 0, len(vitals.All))
	for name := range vitals.All {
		names = append(names, name)
	}
	slices.Sort(names)
	measured := make([]*Vital, len(names))
	var all sync.WaitGroup
	var one sync.Mutex
	var failure error
	do := func(part string, f func() (unread bool, err error)) {
		all.Go(func() {
			unread, err := f()
			one.Lock()
			defer one.Unlock()
			if unread && !slices.Contains(answer.Unread, part) {
				answer.Unread = append(answer.Unread, part)
			}
			switch {
			case err == nil || failure != nil:
			case !refused(err):
				failure = err // what failed must never look like nothing recorded
				stop()
			case !slices.Contains(answer.Refused, part):
				answer.Refused = append(answer.Refused, part)
			}
		})
	}
	do("diagnoses", func() (unread bool, err error) {
		answer.Diagnoses, answer.MoreDiagnoses, unread, err = ask.diagnoses()
		return
	})
	do("notes", func() (unread bool, err error) {
		answer.Notes, answer.MoreNotes, unread, err = ask.notes()
		return
	})
	for i, name := range names {
		do("vitals", func() (unread bool, err error) { measured[i], unread, err = ask.vital(name); return })
	}
	all.Wait()
	if failure != nil {
		return nil, failure
	}
	slices.Sort(answer.Refused)
	slices.Sort(answer.Unread)
	for _, v := range measured {
		if v != nil {
			answer.Vitals = append(answer.Vitals, *v)
		}
	}
	return answer, nil
}

func refused(err error) bool {
	var r *fhir.Refused
	return errors.As(err, &r) && r.Status == http.StatusForbidden
}

type asking struct {
	ctx     context.Context
	engine  *fhir.Client
	token   string
	patient string
}

// found is an entry with the records that it was read from.
type found struct {
	Entry
	record, encounter fhir.Record
}

// collected are entries, the newest first. Those without a date come last.
type collected struct {
	entries []found
	more    bool // there are older ones, which were not looked at
	unread  bool // some count, but can't be put into words
}

// newest finds at least this many entries, if there are as many. Those that the engine can't sort,
// because they lack the date that it sorts by, may be the newest of all, so it asks for them too.
func (a asking) newest(kind, sort string, least, page int, conditions url.Values) (collected, error) {
	conditions.Set("patient", a.patient)
	conditions.Set("_count", strconv.Itoa(page))
	// Without the type the engine refuses whoever may not read all that it could be.
	conditions.Set("_include", kind+":encounter:Encounter")
	odd := maps.Clone(conditions)
	odd.Set(sort+":missing", "true")
	odd.Set("_count", strconv.Itoa(mostLooked))
	conditions.Set("_sort", "-"+sort)
	var all collected
	if err := a.collect(&all, kind, least, conditions); err != nil {
		return all, err
	}
	more := all.more
	if more { // otherwise they were among the others
		seen := map[string]bool{}
		for _, e := range all.entries {
			seen[e.ID] = true
		}
		var rest collected
		if err := a.collect(&rest, kind, mostOdd, odd); err != nil {
			return all, err
		}
		for _, e := range rest.entries {
			if !seen[e.ID] {
				all.entries = append(all.entries, e)
			}
		}
		all.unread = all.unread || rest.unread || rest.more // a newer one may be among those not looked at
	}
	// The engine also puts a period that has no end before everything else.
	slices.SortStableFunc(all.entries, func(a, b found) int { return moment(b.Recorded).Compare(moment(a.Recorded)) })
	return all, nil
}

// collect goes on to the next page while it has too few, because some are mistakes or can't be shown.
func (a asking) collect(all *collected, kind string, least int, conditions url.Values) error {
	for cursor := ""; ; {
		answer, err := a.engine.Search(a.ctx, a.token, kind, conditions, cursor)
		if err != nil {
			return err
		}
		encounters, err := a.encounters(answer)
		if err != nil {
			return err
		}
		for _, record := range answer.Matches {
			encounter := encounters[id(record, "encounter", "Encounter")]
			if id(record, "subject", "Patient") != a.patient || visits.Withdrawn(record) || visits.MadeByMistake(encounter) {
				continue
			}
			part, ok := visits.ReadPart(record)
			if !ok {
				all.unread = true
				continue
			}
			entry := Entry{Part: part}
			if visits.In(encounter, record) {
				entry.Visit = text(encounter, "id")
			}
			all.entries = append(all.entries, found{entry, record, encounter})
		}
		if cursor = answer.Cursor; cursor == "" || len(all.entries) >= least {
			all.more = cursor != ""
			return nil
		}
	}
}

// encounters returns the visits of these records. The engine leaves some out, such as those that a
// record names with their whole address, and one of them may have been entered by mistake.
func (a asking) encounters(answer fhir.Page) (map[string]fhir.Record, error) {
	byID := map[string]fhir.Record{}
	for _, record := range answer.Included {
		byID[text(record, "id")] = record
	}
	var absent []string
	for _, record := range answer.Matches {
		if visit := id(record, "encounter", "Encounter"); visit != "" && byID[visit] == nil && !slices.Contains(absent, visit) {
			absent = append(absent, visit)
		}
	}
	for some := range slices.Chunk(absent, 50) {
		page, err := a.engine.Search(a.ctx, a.token, "Encounter", url.Values{"_id": {strings.Join(some, ",")}, "_count": {"50"}}, "")
		if err != nil {
			return nil, err
		}
		for _, record := range page.Matches {
			byID[text(record, "id")] = record
		}
	}
	return byID, nil
}

func (a asking) vital(name string) (*Vital, bool, error) {
	all, err := a.newest("Observation", "date", 2, aPage, url.Values{"code": {"http://loinc.org|" + vitals.All[name].Code}})
	if err != nil || len(all.entries) == 0 {
		return nil, all.unread, err
	}
	v := &Vital{Last: all.entries[0].Entry}
	// Nobody knows whether a value without a date came before another.
	dated := func(e found) bool { return !moment(e.Recorded).IsZero() }
	if len(all.entries) > 1 {
		if dated(all.entries[1]) {
			v.Before = &all.entries[1].Entry
		}
		v.Undated = !dated(all.entries[len(all.entries)-1])
	}
	return v, all.unread, nil
}

func (a asking) notes() ([]Note, bool, bool, error) {
	all, err := a.newest("ClinicalImpression", "date", mostNotes, aPage, url.Values{})
	notes := []Note{}
	for _, e := range all.entries[:min(mostNotes, len(all.entries))] {
		note := Note{Text: e.Text, Recorded: e.Recorded, Visit: e.Visit, Step: visits.StepNames(e.encounter, e.Step)}
		// One that no visit shows can be read nowhere else.
		if letters := []rune(e.Text); len(letters) > longest && e.Visit != "" {
			note.Text, note.Cut = strings.TrimSpace(string(letters[:longest])), true
		}
		notes = append(notes, note)
	}
	return notes, all.more || len(all.entries) > mostNotes, all.unread, err
}

func (a asking) diagnoses() ([]Diagnosis, bool, bool, error) {
	all, err := a.newest("Condition", "recorded-date", 1, mostLooked, url.Values{})
	diagnoses := []Diagnosis{}
	place := map[string]int{}
	for _, e := range all.entries {
		key := strings.ToLower(words.Tidy(e.Text))
		if i, known := place[key]; known {
			diagnoses[i].Times++ // the newest one says how it is now
			continue
		}
		place[key] = len(diagnoses)
		diagnoses = append(diagnoses, Diagnosis{Text: e.Text, Recorded: e.Recorded, Visit: e.Visit, Times: 1,
			Over:   is(e.record["clinicalStatus"], "inactive", "remission", "resolved"),
			Unsure: is(e.record["verificationStatus"], "unconfirmed", "provisional", "differential")})
	}
	return diagnoses, all.more, all.unread, err
}

// is reports whether a state has one of these codes.
func is(concept any, codes ...string) bool {
	c, _ := concept.(map[string]any)
	codings, _ := c["coding"].([]any)
	return slices.ContainsFunc(codings, func(one any) bool {
		coding, _ := one.(map[string]any)
		return slices.Contains(codes, text(coding, "code"))
	})
}

// moment also reads a day, a month or a year. What has no date is the oldest.
func moment(s string) time.Time {
	for _, form := range []string{time.RFC3339, time.DateOnly, "2006-01", "2006"} {
		if at, err := time.Parse(form, s); err == nil {
			return at
		}
	}
	return time.Time{}
}

func text(o map[string]any, key string) string {
	s, _ := o[key].(string)
	return s
}

// A reference can also have the whole address in front, and a version behind.
var referred = regexp.MustCompile(`^(?:https?://.+/)?([A-Za-z]+)/([A-Za-z0-9.-]{1,64})(?:/_history/[^/]+)?$`)

// id is the id that a reference to this type holds, in whatever form it was written.
func id(record fhir.Record, key, kind string) string {
	o, _ := record[key].(map[string]any)
	if m := referred.FindStringSubmatch(text(o, "reference")); m != nil && m[1] == kind {
		return m[2]
	}
	return ""
}
