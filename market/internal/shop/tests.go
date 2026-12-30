package shop

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"log/slog"
	"os"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/openfmr/openfmr-apps/kit/release"
)

const (
	mostTesting = 10               // of one contributor at a time
	longestWait = 30 * time.Minute // for a calmer computer. Then a test runs anyway
	lookAgain   = 10 * time.Second
)

// Tested says how a setup did with one version of OpenFMR.
type Tested struct {
	Version string   `json:"version"`
	Wrong   []string `json:"wrong"`
}

// between are the versions from one to another that there are. It is empty if one of the two is unknown,
// or if they are the wrong way round.
func (s *Shop) between(from, to string) []Release {
	known := func(v string) bool {
		return slices.ContainsFunc(s.Releases, func(r Release) bool { return r.Version == v })
	}
	if !known(from) || !known(to) {
		return nil
	}
	return slices.DeleteFunc(slices.Clone(s.Releases), func(r Release) bool { return !release.Within(r.Version, from, to) })
}

// queue puts a test at the end of the line. An earlier one of the same build that did not start is replaced.
func (s *Shop) queue(tx runner, item string, number int, from, to string) error {
	if _, err := tx.Exec(`DELETE FROM tests WHERE item = ? AND number = ? AND state = 'queued'`, item, number); err != nil {
		return err
	}
	_, err := tx.Exec(`INSERT INTO tests (item, number, works_from, works_to, made) VALUES (?, ?, ?, ?, ?)`, item, number, from, to, s.now())
	return err
}

// wake tells the worker that there is something to do.
func (s *Shop) wake() {
	select {
	case s.awake <- struct{}{}:
	default: // it knows already
	}
}

// Work runs the tests that wait and sends the emails, one at a time, until ctx ends. So whoever uses the
// marketplace never waits for a test, however many there are.
func (s *Shop) Work(ctx context.Context, log *slog.Logger) {
	for {
		for s.testNext(ctx, log) {
			s.mailAll(ctx, log)
		}
		s.mailAll(ctx, log)
		select {
		case <-ctx.Done():
			return
		case <-s.awake:
		case <-time.After(lookAgain):
		}
	}
}

// busy says whether the computer has better things to do. It can't tell everywhere, and then it is not.
func (s *Shop) busy() bool {
	if s.TestLoad <= 0 {
		return false
	}
	text, err := os.ReadFile("/proc/loadavg")
	if err != nil {
		return false
	}
	first, _, _ := strings.Cut(string(text), " ")
	load, err := strconv.ParseFloat(first, 64)
	return err == nil && load > s.TestLoad*float64(runtime.NumCPU())
}

type job struct {
	id, tries, number    int
	item, from, to, made string
	kind, state, setup   string
	label, contact       string
	contributor          int64
}

// testNext runs the test that waits longest. It returns false if there is nothing to do now.
func (s *Shop) testNext(ctx context.Context, log *slog.Logger) bool {
	found, err := all(s.db, func(rows *sql.Rows, j *job) error {
		return rows.Scan(&j.id, &j.tries, &j.item, &j.number, &j.from, &j.to, &j.made, &j.kind, &j.state, &j.setup, &j.label, &j.contact, &j.contributor)
	}, `SELECT t.id, t.tries, t.item, t.number, t.works_from, t.works_to, t.made, i.kind, v.state, v.setup, v.label, c.contact, c.id
		FROM tests t JOIN items i ON i.id = t.item JOIN versions v ON v.item = t.item AND v.number = t.number JOIN contributors c ON c.id = i.contributor
		WHERE t.state = 'queued' AND v.state IN ('testing', 'approved') AND t.after <= ? ORDER BY t.id LIMIT 1`, s.now())
	if err != nil {
		if ctx.Err() == nil {
			log.Error("the tests that wait could not be read")
		}
		return false
	}
	if len(found) == 0 {
		return false
	}
	j := found[0]
	made, _ := time.Parse(time.RFC3339, j.made)
	if s.busy() && s.Now().Sub(made) < longestWait {
		return false
	}
	results, asked := []Tested{}, s.between(j.from, j.to)
	for _, r := range asked { // one after the other, to leave room for everybody else
		wrong, err := r.Check(ctx, j.kind, json.RawMessage(j.setup))
		if err != nil {
			if ctx.Err() != nil {
				return false // this program stops. The test still waits when it starts again
			}
			// Not the contributor's fault, so nobody hears of a mistake. It is tried again, ever more rarely.
			log.Error("a test could not be run", "openfmr", r.Version, "tries", j.tries+1)
			wait := time.Duration(min((j.tries+1)*(j.tries+1), 60)) * time.Minute
			if _, err := s.db.Exec(`UPDATE tests SET tries = tries + 1, after = ? WHERE id = ?`, s.Now().Add(wait).UTC().Format(time.RFC3339), j.id); err != nil {
				log.Error("a test could not be put off")
				return false
			}
			return true
		}
		results = append(results, Tested{r.Version, wrong})
	}
	if err := s.tested(ctx, j, results); err != nil {
		log.Error("the result of a test could not be saved")
		return false
	}
	return true
}

func passed(results []Tested) bool {
	return len(results) > 0 && !slices.ContainsFunc(results, func(t Tested) bool { return len(t.Wrong) > 0 })
}

// tested saves the result, what follows from it, and the email about it, all or nothing.
func (s *Shop) tested(ctx context.Context, j job, results []Tested) error {
	text, err := json.Marshal(results)
	if err != nil {
		return err
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	state := "failed"
	if passed(results) {
		state = "passed"
	}
	// Replaced or taken back while it ran: then nobody needs the result.
	still, err := changed(tx.Exec(`UPDATE tests SET state = ?, results = ?, ended = ? WHERE id = ? AND state = 'queued'`, state, string(text), s.now(), j.id))
	if err != nil || !still {
		return err
	}
	if j.state == "testing" {
		next := map[string]string{"passed": "waiting", "failed": "failed"}[state]
		still, err = changed(tx.Exec(`UPDATE versions SET state = ? WHERE item = ? AND number = ? AND state = 'testing'`, next, j.item, j.number))
	} else if state == "passed" {
		still, err = changed(tx.Exec(`UPDATE versions SET works_from = ?, works_to = ? WHERE item = ? AND number = ? AND state = 'approved'`, j.from, j.to, j.item, j.number))
	}
	if err != nil {
		return err
	}
	if still {
		if err := s.tell(tx, j, state == "passed", results); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// lastTest is the newest test of a build, or nil.
func (s *Shop) lastTest(item string, number int) (*test, error) {
	var t test
	var results string
	err := s.db.QueryRow(`SELECT state, works_from, works_to, results FROM tests WHERE item = ? AND number = ? ORDER BY id DESC LIMIT 1`, item, number).Scan(&t.State, &t.From, &t.To, &results)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err == nil {
		err = json.Unmarshal([]byte(results), &t.Results)
	}
	return &t, err
}

type test struct {
	State   string   `json:"state"` // queued, passed or failed
	From    string   `json:"from"`
	To      string   `json:"to"`
	Results []Tested `json:"results"`
}

// covers says whether a test passed with exactly the versions that there are now.
func (s *Shop) covers(t *test, from, to string) bool {
	if t == nil || t.State != "passed" || t.From != from || t.To != to {
		return false
	}
	return slices.EqualFunc(t.Results, s.between(from, to), func(t Tested, r Release) bool { return t.Version == r.Version })
}
