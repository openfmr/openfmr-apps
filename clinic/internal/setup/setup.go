// Package setup keeps what a clinic decided about its forms, dashboard and workflow.
//
// Each setup is one record in the engine with a fixed id, so that saving, permissions, the audit
// and older versions come from the engine. A draft is a second record, which nobody works with
// until an administrator switches it on.
package setup

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"sync"

	"github.com/openfmr/openfmr-apps/kit/fhir"
	"github.com/openfmr/openfmr-apps/kit/server"
)

const (
	part    = "https://openfmr.com/fhir/clinic-setup" // the extension that holds the setup
	maxSize = 200 << 10
)

type store struct{ engine *fhir.Client }

// Register adds the addresses for a clinic's setup.
func Register(app *server.App, engine *fhir.Client) {
	s := &store{engine}
	app.Handle("GET /api/setup", s.inUse)
	app.Handle("GET /api/setup/{name}", s.one)
	app.Handle("PUT /api/setup/{name}/draft", s.saveDraft)
	app.Handle("POST /api/setup/{name}/use", s.use)
	app.Handle("POST /api/setup/{name}/versions", s.versions)
}

// saved is a setup as the screens see it. Without a Setup, the usual one counts.
type saved struct {
	Setup   json.RawMessage `json:"setup,omitempty"`
	Version string          `json:"version,omitempty"` // of the record; empty if there is none yet
	Saved   string          `json:"saved,omitempty"`   // when
	// Problem says why the usual setup is used although the clinic has its own: "broken" or "not_allowed".
	Problem string `json:"problem,omitempty"`
}

var notFound = &server.Problem{Status: http.StatusNotFound, Code: "not_found"}

func recordID(name string, draft bool) string {
	if draft {
		return "clinic-" + name + "-draft"
	}
	return "clinic-" + name
}

// inUse answers with every setup that the clinic works with. A broken one, or one that this
// person may not read, never stops them from working. An engine that doesn't answer does: the
// usual setup would then hide in silence what the clinic requires.
func (s *store) inUse(r *http.Request, who server.Session) (any, error) {
	ctx, stop := context.WithCancel(r.Context())
	defer stop()
	answer := map[string]saved{}
	var mu sync.Mutex
	var wg sync.WaitGroup
	var failed error
	for name, k := range kinds {
		wg.Go(func() {
			record, err := s.read(ctx, who, k, recordID(name, false))
			var refused *fhir.Refused
			found := understand(k, record)
			if errors.As(err, &refused) && refused.Status == http.StatusForbidden {
				found, err = saved{Problem: "not_allowed"}, nil
			}
			mu.Lock()
			defer mu.Unlock()
			if err != nil {
				if failed == nil {
					failed = err
				}
				stop()
				return
			}
			answer[name] = found
		})
	}
	wg.Wait()
	return answer, failed
}

// one answers with the setup in use and the draft, for the screen that changes them.
func (s *store) one(r *http.Request, who server.Session) (any, error) {
	name := r.PathValue("name")
	k, known := kinds[name]
	if !known {
		return nil, notFound
	}
	current, err := s.read(r.Context(), who, k, recordID(name, false))
	if err != nil {
		return nil, err
	}
	draft, err := s.read(r.Context(), who, k, recordID(name, true))
	if err != nil {
		return nil, err
	}
	return map[string]saved{"current": understand(k, current), "draft": understand(k, draft)}, nil
}

// saveDraft keeps a draft. Without a setup it removes the draft; the empty record stays.
func (s *store) saveDraft(r *http.Request, who server.Session) (any, error) {
	name := r.PathValue("name")
	k, known := kinds[name]
	if !known {
		return nil, notFound
	}
	var sent struct {
		Setup   json.RawMessage `json:"setup"`
		Version string          `json:"version"`
	}
	if err := server.Read(r, &sent); err != nil {
		return nil, err
	}
	if string(sent.Setup) == "null" {
		sent.Setup = nil
	}
	if sent.Setup != nil {
		if err := checked(k, sent.Setup); err != nil {
			return nil, err
		}
	}
	return s.write(r.Context(), who, name, k, true, sent.Setup, sent.Version)
}

// use switches a draft on. The person names the versions that they looked at, so that nobody
// switches on something that a colleague changed meanwhile. Repeating it changes nothing.
func (s *store) use(r *http.Request, who server.Session) (any, error) {
	name := r.PathValue("name")
	k, known := kinds[name]
	if !known {
		return nil, notFound
	}
	var sent struct{ Draft, Current string }
	if err := server.Read(r, &sent); err != nil {
		return nil, err
	}
	record, err := s.read(r.Context(), who, k, recordID(name, true))
	if err != nil {
		return nil, err
	}
	setup := content(record)
	if setup == nil || fhir.Version(record) != sent.Draft {
		return nil, fhir.ErrChanged
	}
	if err := checked(k, setup); err != nil {
		return nil, err
	}
	return s.write(r.Context(), who, name, k, false, setup, sent.Current)
}

// versions answers with every setup that was ever in use, the newest first.
func (s *store) versions(r *http.Request, who server.Session) (any, error) {
	name := r.PathValue("name")
	k, known := kinds[name]
	if !known {
		return nil, notFound
	}
	var question struct{ Cursor string }
	if err := server.Read(r, &question); err != nil {
		return nil, err
	}
	page, err := s.engine.History(r.Context(), who.Token, k.recordType, recordID(name, false), question.Cursor)
	if missing(err) {
		err = nil
	}
	if err != nil {
		return nil, err
	}
	list := []saved{}
	for _, record := range page.Matches {
		list = append(list, understand(k, record))
	}
	return map[string]any{"versions": list, "cursor": page.Cursor}, nil
}

// write saves a setup over the version that was read, or as the first one if that is "".
func (s *store) write(ctx context.Context, who server.Session, name string, k kind, draft bool, setup json.RawMessage, version string) (any, error) {
	id := recordID(name, draft)
	record, err := s.read(ctx, who, k, id)
	if err != nil {
		return nil, err
	}
	// The answer to an earlier try got lost, or a colleague did exactly the same.
	if record != nil && same(content(record), setup) {
		return understand(k, record), nil
	}
	if fhir.Version(record) != version {
		return nil, fhir.ErrChanged
	}
	first := record == nil
	if first {
		record = fhir.Record{"resourceType": k.recordType}
	}
	fill(record, name, k, draft, setup)
	if first {
		record, err = s.engine.CreateAs(ctx, who.Token, id, record)
		if deleted(err) { // with another program; the clinic must still be able to save its setup
			again := fhir.Record{"resourceType": k.recordType}
			fill(again, name, k, draft, setup)
			record, err = s.engine.Restore(ctx, who.Token, id, again)
		}
		if err == nil && !same(content(record), setup) {
			err = fhir.ErrChanged // two people saved the first one together
		}
	} else {
		record, err = s.engine.Update(ctx, who.Token, record)
	}
	if err != nil {
		return nil, err
	}
	return understand(k, record), nil
}

func fill(record fhir.Record, name string, k kind, draft bool, setup json.RawMessage) {
	others := []any{}
	extensions, _ := record["extension"].([]any)
	for _, e := range extensions {
		if m, _ := e.(map[string]any); m["url"] != part {
			others = append(others, e)
		}
	}
	if setup != nil {
		others = append(others, map[string]any{"url": part, "valueString": string(setup)})
	}
	record["extension"] = others
	if len(others) == 0 {
		delete(record, "extension")
	}
	if k.recordType == "Basic" { // it has no status, and must have a code
		record["code"] = map[string]any{"text": name}
	} else {
		record["status"] = "active"
		if draft {
			record["status"] = "draft"
		}
		record["url"] = "https://openfmr.com/fhir/" + recordID(name, draft)
	}
	if k.describe != nil && setup != nil {
		k.describe(record, setup)
	}
}

// read returns nil without an error if there is no such record yet.
func (s *store) read(ctx context.Context, who server.Session, k kind, id string) (fhir.Record, error) {
	record, err := s.engine.Read(ctx, who.Token, k.recordType, id)
	if missing(err) {
		return nil, nil
	}
	return record, err
}

func missing(err error) bool {
	var refused *fhir.Refused
	return deleted(err) || errors.As(err, &refused) && refused.Status == http.StatusNotFound
}

func deleted(err error) bool {
	var refused *fhir.Refused
	return errors.As(err, &refused) && refused.Status == http.StatusGone
}

// content is the setup in a record, or nil.
func content(record fhir.Record) json.RawMessage {
	extensions, _ := record["extension"].([]any)
	for _, e := range extensions {
		if m, _ := e.(map[string]any); m["url"] == part {
			text, _ := m["valueString"].(string)
			return json.RawMessage(text)
		}
	}
	return nil
}

func understand(k kind, record fhir.Record) saved {
	if record == nil {
		return saved{}
	}
	meta, _ := record["meta"].(map[string]any)
	when, _ := meta["lastUpdated"].(string)
	answer := saved{Setup: content(record), Version: fhir.Version(record), Saved: when}
	if answer.Setup != nil && checked(k, answer.Setup) != nil {
		answer.Setup, answer.Problem = nil, "broken"
	}
	return answer
}

func checked(k kind, setup json.RawMessage) error {
	if len(setup) > maxSize {
		return &server.Problem{Status: http.StatusRequestEntityTooLarge, Code: "too_large"}
	}
	if wrong := k.check(setup); len(wrong) > 0 {
		return &server.Problem{Status: http.StatusUnprocessableEntity, Code: "invalid", Fields: wrong}
	}
	return nil
}

// same compares two setups, whatever their spaces are.
func same(a, b json.RawMessage) bool {
	if a == nil || b == nil {
		return a == nil && b == nil
	}
	var x, y bytes.Buffer
	return json.Compact(&x, a) == nil && json.Compact(&y, b) == nil && bytes.Equal(x.Bytes(), y.Bytes())
}
