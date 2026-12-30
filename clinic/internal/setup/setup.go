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
	"github.com/openfmr/openfmr-apps/kit/setups"
)

const (
	part    = "https://openfmr.com/fhir/clinic-setup" // the extension that holds the setup
	maxSize = setups.MaxSize
)

// firstSave lets one first save through at a time, because the engine can't refuse a second one.
// Between several copies of this program, CreateFixed repairs what it can.
var firstSave sync.Mutex

type store struct {
	engine *fhir.Client
}

// Used is a setup that other parts of the server work with.
type Used struct {
	Setup   json.RawMessage // nil if the usual one counts
	Version string
	Problem string // why the usual one counts although the clinic has its own: "broken" or "not_allowed"
}

// InUse reads the setup in use. After an error nobody knows what the clinic requires.
func InUse(ctx context.Context, engine *fhir.Client, token, name string) (Used, error) {
	s := &store{engine: engine}
	found, err := s.current(ctx, server.Session{Token: token}, kinds[name], name)
	if status(err) == http.StatusForbidden {
		return Used{Problem: "not_allowed"}, nil
	}
	return found.used(), err
}

// At reads a setup as it was in an earlier version.
func At(ctx context.Context, engine *fhir.Client, token, name, version string) (Used, error) {
	k := kinds[name]
	record, err := engine.ReadVersion(ctx, token, k.recordType, recordID(name, false), version)
	if err != nil {
		return Used{}, err
	}
	return understand(k, record).used(), nil
}

func (s saved) used() Used { return Used{s.Setup, s.Version, s.Problem} }

var watchers = map[string][]func(Used){}

// OnUse calls f whenever the setup in use was read with somebody's login, or switched on. It must
// be quick, safe for several requests at once, and not read a setup itself. Call OnUse before Register.
func OnUse(name string, f func(Used)) { watchers[name] = append(watchers[name], f) }

// switches counts how often each setup was switched on. A read that began before the last time
// may be of the old one, so nobody is told about it.
var switches = struct {
	sync.Mutex
	count map[string]int
}{count: map[string]int{}}

func switchesOf(name string) int {
	switches.Lock()
	defer switches.Unlock()
	return switches.count[name]
}

func tellRead(name string, began int, now saved) {
	switches.Lock()
	defer switches.Unlock()
	if switches.count[name] == began {
		tell(name, now)
	}
}

func tellSwitched(name string, now saved) {
	switches.Lock()
	defer switches.Unlock()
	switches.count[name]++
	tell(name, now)
}

func tell(name string, now saved) {
	for _, f := range watchers[name] {
		f(now.used())
	}
}

// Register adds the addresses for a clinic's setup.
func Register(app *server.App, engine *fhir.Client) {
	s := &store{engine: engine}
	app.Handle("GET /api/setup", s.inUse)
	app.Handle("GET /api/setup/{name}", s.one)
	app.Handle("PUT /api/setup/{name}/draft", s.saveDraft)
	app.Handle("POST /api/setup/{name}/use", s.use)
	app.Handle("POST /api/setup/{name}/versions", s.versions)
	app.Handle("POST /api/setup/{name}/versions/{version}", s.version)
}

// saved is a setup as the screens see it. Without a Setup, the usual one counts.
type saved struct {
	Setup   json.RawMessage `json:"setup,omitempty"`
	Version string          `json:"version,omitempty"` // of the record; empty if there is none yet
	Saved   string          `json:"saved,omitempty"`   // when
	// Problem says why the usual setup is used although the clinic has its own: "broken" or
	// "not_allowed". With "unreachable" nobody knows what the clinic requires.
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
// person may not read, never stops them from working. One that can't be read just now stops only
// the screens that need it: the usual one would hide in silence what the clinic requires.
func (s *store) inUse(r *http.Request, who server.Session) (any, error) {
	answer := map[string]saved{}
	var mu sync.Mutex
	var wg sync.WaitGroup
	var ended error
	for name, k := range kinds {
		wg.Go(func() {
			found, err := s.current(r.Context(), who, k, name)
			mu.Lock()
			defer mu.Unlock()
			switch {
			case err == nil:
			case status(err) == http.StatusUnauthorized:
				ended = err
			case status(err) == http.StatusForbidden:
				found = saved{Problem: "not_allowed"}
			default:
				found = saved{Problem: "unreachable"}
			}
			answer[name] = k.short(found)
		})
	}
	wg.Wait()
	return answer, ended
}

// current reads the setup in use. This app never deletes or empties it, so if it once was there
// and is not any more, it is broken, and people must be told.
func (s *store) current(ctx context.Context, who server.Session, k kind, name string) (saved, error) {
	began := switchesOf(name)
	record, err := s.engine.Read(ctx, who.Token, k.recordType, recordID(name, false))
	switch {
	case status(err) == http.StatusGone:
		tellRead(name, began, saved{Problem: "broken"})
		return saved{Problem: "broken"}, nil
	case status(err) == http.StatusNotFound:
		tellRead(name, began, saved{})
		return saved{}, nil
	case err != nil:
		return saved{}, err
	}
	found := understand(k, record)
	if found.Setup == nil {
		found.Problem = "broken"
	}
	tellRead(name, began, found)
	return found, nil
}

// one answers with the setup in use and the draft, for the screen that changes them.
func (s *store) one(r *http.Request, who server.Session) (any, error) {
	name := r.PathValue("name")
	k, known := kinds[name]
	if !known {
		return nil, notFound
	}
	current, err := s.current(r.Context(), who, k, name)
	if err != nil {
		return nil, err
	}
	draft, err := s.read(r.Context(), who, k, recordID(name, true))
	if err != nil {
		return nil, err
	}
	return map[string]saved{"current": current, "draft": understand(k, draft)}, nil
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
		var err error
		if sent.Setup, err = checked(k, sent.Setup); err != nil {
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
	if setup, err = checked(k, setup); err != nil {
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
	if err != nil && !missing(err) {
		return nil, err
	}
	list := []saved{}
	for _, record := range page.Matches {
		list = append(list, k.short(understand(k, record)))
	}
	return map[string]any{"versions": list, "cursor": page.Cursor}, nil
}

// version answers with the whole of one earlier setup.
func (s *store) version(r *http.Request, who server.Session) (any, error) {
	name := r.PathValue("name")
	k, known := kinds[name]
	if !known {
		return nil, notFound
	}
	record, err := s.engine.ReadVersion(r.Context(), who.Token, k.recordType, recordID(name, false), r.PathValue("version"))
	if errors.Is(err, fhir.ErrBadAddress) {
		return nil, notFound
	}
	if err != nil {
		return nil, err
	}
	return understand(k, record), nil
}

// Check returns a setup from elsewhere, such as the marketplace, as this app understands it.
func Check(name string, setup json.RawMessage) (json.RawMessage, error) {
	k, known := kinds[name]
	if !known {
		return nil, notFound
	}
	return checked(k, setup)
}

// Install switches on a setup from elsewhere. What belongs to this clinic alone stays, such as its name
// and logo. A draft that somebody saved stays too, and so do all earlier versions.
func Install(ctx context.Context, engine *fhir.Client, who server.Session, name string, setup json.RawMessage) error {
	k, known := kinds[name]
	if !known {
		return notFound
	}
	s := &store{engine: engine}
	now, err := s.current(ctx, who, k, name)
	if err != nil {
		return err
	}
	if setup, err = keepOwn(k, now.Setup, setup); err != nil {
		return err
	}
	if setup, err = checked(k, setup); err != nil {
		return err
	}
	// What was switched on by hand is still there as a draft. It would look like a change that waits,
	// and switching it on would undo this. A draft that says something else belongs to somebody.
	draft, err := s.read(ctx, who, k, recordID(name, true))
	if err != nil {
		return err
	}
	if left := understand(k, draft).Setup; now.Setup != nil && left != nil && same(left, now.Setup) {
		if _, err := s.write(ctx, who, name, k, true, nil, fhir.Version(draft)); err != nil {
			return err
		}
	}
	_, err = s.write(ctx, who, name, k, false, setup, now.Version)
	return err
}

func keepOwn(k kind, now, next json.RawMessage) (json.RawMessage, error) {
	if len(k.own) == 0 || now == nil {
		return next, nil
	}
	var from, to map[string]json.RawMessage
	if json.Unmarshal(now, &from) != nil || json.Unmarshal(next, &to) != nil {
		return nil, &server.Problem{Status: http.StatusUnprocessableEntity, Code: "invalid"}
	}
	for _, name := range k.own {
		if value, has := from[name]; has {
			to[name] = value
		}
	}
	return setups.Write(to)
}

// MayChange says whether this person may change this part of the clinic. The engine decides anyway.
func MayChange(who server.Session, name string) bool {
	k, known := kinds[name]
	return known && who.May("u", k.recordType)
}

// short leaves out the large parts that only the editor needs.
func (k kind) short(s saved) saved {
	if k.brief != nil && s.Setup != nil {
		s.Setup = k.brief(s.Setup)
	}
	return s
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
		now := understand(k, record)
		if !draft {
			tellSwitched(name, now) // the earlier try could not
		}
		return now, nil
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
		firstSave.Lock()
		record, err = s.engine.CreateFixed(ctx, who.Token, id, record)
		firstSave.Unlock()
	} else {
		record, err = s.engine.Update(ctx, who.Token, record)
	}
	if err != nil {
		return nil, err
	}
	now := understand(k, record)
	if !draft {
		tellSwitched(name, now)
	}
	return now, nil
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
	return status(err) == http.StatusNotFound || status(err) == http.StatusGone
}

// status is what the engine answered if it refused something, or 0.
func status(err error) int {
	var refused *fhir.Refused
	if errors.As(err, &refused) {
		return refused.Status
	}
	return 0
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
	if answer.Setup != nil {
		var err error
		if answer.Setup, err = checked(k, answer.Setup); err != nil {
			answer.Setup, answer.Problem = nil, "broken"
		}
	}
	return answer
}

// checked returns the setup as this program understood it, and that alone is saved and sent to
// the screens. JSON can be read in two ways, such as with "Fields" for "fields".
func checked(k kind, setup json.RawMessage) (json.RawMessage, error) {
	if len(setup) > maxSize {
		return nil, &server.Problem{Status: http.StatusRequestEntityTooLarge, Code: "too_large"}
	}
	understood, wrong := k.check(setup)
	if len(wrong) > 0 {
		return nil, &server.Problem{Status: http.StatusUnprocessableEntity, Code: "invalid", Fields: wrong}
	}
	text, err := setups.Write(understood)
	if err != nil {
		return nil, err
	}
	if len(text) > maxSize {
		return nil, &server.Problem{Status: http.StatusRequestEntityTooLarge, Code: "too_large"}
	}
	return text, nil
}

// same compares two setups, whatever their spaces are.
func same(a, b json.RawMessage) bool {
	if a == nil || b == nil {
		return a == nil && b == nil
	}
	var x, y bytes.Buffer
	return json.Compact(&x, a) == nil && json.Compact(&y, b) == nil && bytes.Equal(x.Bytes(), y.Bytes())
}
