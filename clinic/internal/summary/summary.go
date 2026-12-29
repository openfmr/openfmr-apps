// Package summary answers what somebody must know first about a patient: the last vital signs, the
// diagnoses and the last notes, whichever visit they come from.
package summary

import (
	"context"
	"errors"
	"net/http"
	"net/url"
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
	Last   Entry  `json:"last"`
	Before *Entry `json:"before,omitempty"`
}

// Diagnosis stands for all that have the same words and the same state.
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
	do := func(part string, f func() error) {
		all.Go(func() {
			err := f()
			one.Lock()
			defer one.Unlock()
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
	do("diagnoses", func() (err error) { answer.Diagnoses, answer.MoreDiagnoses, err = ask.diagnoses(); return })
	do("notes", func() (err error) { answer.Notes, answer.MoreNotes, err = ask.notes(); return })
	for i, name := range names {
		do("vitals", func() (err error) { measured[i], err = ask.vital(name); return })
	}
	all.Wait()
	if failure != nil {
		return nil, failure
	}
	slices.Sort(answer.Refused)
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

// newest returns at least this many entries if there are as many, the newest first. It goes on to the
// next page if a page has too few, because some are mistakes or can't be shown. More says that older
// ones were not looked at.
func (a asking) newest(kind, sort string, least, page int, conditions url.Values) (entries []found, more bool, err error) {
	conditions.Set("patient", a.patient)
	conditions.Set("_sort", "-"+sort)
	conditions.Set("_count", strconv.Itoa(page))
	conditions.Set("_include", kind+":encounter:Encounter") // without the type the engine refuses whoever may not read all that it could be
	for cursor := ""; ; {
		answer, err := a.engine.Search(a.ctx, a.token, kind, conditions, cursor)
		if err != nil {
			return nil, false, err
		}
		encounters := map[string]fhir.Record{}
		for _, record := range answer.Included {
			encounters["Encounter/"+text(record, "id")] = record
		}
		for _, record := range answer.Matches {
			encounter := encounters[reference(record, "encounter")]
			part, ok := visits.ReadPart(record)
			if !ok || reference(record, "subject") != "Patient/"+a.patient || visits.MadeByMistake(encounter) {
				continue
			}
			entry := Entry{Part: part}
			if visits.Shown(encounter) {
				entry.Visit = text(encounter, "id")
			}
			entries = append(entries, found{entry, record, encounter})
		}
		if cursor = answer.Cursor; cursor == "" || len(entries) >= least {
			more = cursor != ""
			break
		}
	}
	// The engine puts a period that has no end before everything else.
	slices.SortStableFunc(entries, func(a, b found) int { return moment(b.Recorded).Compare(moment(a.Recorded)) })
	return entries, more, nil
}

func (a asking) vital(name string) (*Vital, error) {
	entries, _, err := a.newest("Observation", "date", 2, aPage, url.Values{"code": {"http://loinc.org|" + vitals.All[name].Code}})
	if err != nil || len(entries) == 0 {
		return nil, err
	}
	v := &Vital{Last: entries[0].Entry}
	if len(entries) > 1 {
		v.Before = &entries[1].Entry
	}
	return v, nil
}

func (a asking) notes() ([]Note, bool, error) {
	entries, more, err := a.newest("ClinicalImpression", "date", mostNotes+1, aPage, url.Values{})
	notes := []Note{}
	for i, e := range entries {
		if i == mostNotes {
			more = true
			break
		}
		note := Note{Text: e.Text, Recorded: e.Recorded, Visit: e.Visit, Step: visits.StepNames(e.encounter, e.Step)}
		if letters := []rune(e.Text); len(letters) > longest {
			note.Text, note.Cut = strings.TrimSpace(string(letters[:longest])), true
		}
		notes = append(notes, note)
	}
	return notes, more, err
}

func (a asking) diagnoses() ([]Diagnosis, bool, error) {
	entries, more, err := a.newest("Condition", "recorded-date", 1, mostLooked, url.Values{})
	diagnoses := []Diagnosis{}
	type same struct {
		text         string
		over, unsure bool
	}
	place := map[same]int{}
	for _, e := range entries {
		over := is(e.record["clinicalStatus"], "inactive", "remission", "resolved")
		unsure := is(e.record["verificationStatus"], "unconfirmed", "provisional", "differential")
		key := same{strings.ToLower(words.Tidy(e.Text)), over, unsure}
		if i, known := place[key]; known {
			diagnoses[i].Times++
			continue
		}
		place[key] = len(diagnoses)
		diagnoses = append(diagnoses, Diagnosis{Text: e.Text, Recorded: e.Recorded, Visit: e.Visit, Times: 1, Over: over, Unsure: unsure})
	}
	return diagnoses, more, err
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

func reference(record fhir.Record, key string) string {
	o, _ := record[key].(map[string]any)
	return text(o, "reference")
}
