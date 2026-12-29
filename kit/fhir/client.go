// Package fhir talks to an OpenFMR engine over HTTP. It is the only place that does.
package fhir

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// Record is one FHIR record. It is a map, not a struct, so that saving a record again
// never loses parts that this program does not know.
type Record = map[string]any

// ErrUnreachable means that the engine gave no usable answer. A save may or may not have happened.
var ErrUnreachable = errors.New("the engine can't be reached")

// ErrLost means that a transaction was sent and its answer got lost, so all of it may be saved, or
// nothing. It is an ErrUnreachable too. After any other error nothing was saved.
var ErrLost = fmt.Errorf("%w, and nobody knows whether everything was saved", ErrUnreachable)

// errBusy is the engine's own word that it did nothing.
var errBusy = fmt.Errorf("%w for now", ErrUnreachable)

// ErrChanged means that someone else saved the record after it was read.
var ErrChanged = errors.New("the record was changed by someone else")

// Issue is one problem that the engine found in a record.
type Issue struct {
	Code        string   `json:"code"`
	Diagnostics string   `json:"diagnostics"`
	Expression  []string `json:"expression"`
}

// Refused is an answer other than success. Its text never holds what the engine wrote,
// because that could end up in a log. Look at Issues instead.
type Refused struct {
	Status int
	Issues []Issue
}

func (e *Refused) Error() string { return fmt.Sprintf("the engine answered %d", e.Status) }

// Page is one page of search results.
type Page struct {
	Matches  []Record
	Included []Record
	Cursor   string // for the next page; empty on the last one
	Total    *int   // of all pages, if the search asked for it with _total=accurate
}

// Client reaches one tenant of an engine. It is safe for many requests at once.
type Client struct {
	base string
	http *http.Client
}

// New returns a client for a FHIR address such as http://127.0.0.1:8090/demo/fhir.
func New(base string) (*Client, error) {
	u, err := url.Parse(base)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.User != nil || u.RawQuery != "" {
		return nil, errors.New("the FHIR address must look like https://fhir.example.org/clinic/fhir")
	}
	transport := http.DefaultTransport.(*http.Transport).Clone()
	transport.MaxIdleConnsPerHost = 64
	return &Client{
		base: strings.TrimRight(base, "/"),
		http: &http.Client{
			Timeout:   15 * time.Second,
			Transport: transport,
			// A redirect could carry the token to another server.
			CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
		},
	}, nil
}

// Search returns one page. Pass the same conditions and the last page's Cursor for the next.
// It uses POST, so that names and identifiers stay out of web addresses.
func (c *Client) Search(ctx context.Context, token, kind string, conditions url.Values, cursor string) (Page, error) {
	form := url.Values{}
	for k, v := range conditions {
		form[k] = v
	}
	if cursor != "" {
		form.Set("_cursor", cursor)
	}
	if !validType(kind) {
		return Page{}, ErrBadAddress
	}
	var bundle struct {
		ResourceType string
		Total        *int
		Entry        []struct {
			Resource Record
			Search   struct{ Mode string }
		}
		Link []struct{ Relation, URL string }
	}
	err := c.do(ctx, token, http.MethodPost, kind+"/_search", "application/x-www-form-urlencoded",
		strings.NewReader(form.Encode()), "", &bundle)
	if err != nil {
		return Page{}, err
	}
	if bundle.ResourceType != "Bundle" { // an odd answer must not look like "nothing found"
		return Page{}, ErrUnreachable
	}
	page := Page{Total: bundle.Total}
	for _, e := range bundle.Entry {
		if e.Search.Mode == "include" {
			page.Included = append(page.Included, e.Resource)
		} else {
			page.Matches = append(page.Matches, e.Resource)
		}
	}
	for _, l := range bundle.Link {
		if l.Relation != "next" {
			continue
		}
		u, err := url.Parse(l.URL)
		if err != nil || u.Query().Get("_cursor") == "" {
			// Saying nothing would make a cut-off list look complete.
			return Page{}, fmt.Errorf("%w: its link to the next page is not usable", ErrUnreachable)
		}
		page.Cursor = u.Query().Get("_cursor")
	}
	return page, nil
}

// Read returns one record.
func (c *Client) Read(ctx context.Context, token, kind, id string) (Record, error) {
	if !validType(kind) || !ValidID(id) {
		return nil, ErrBadAddress
	}
	var record Record
	if err := c.do(ctx, token, http.MethodGet, kind+"/"+id, "", nil, "", &record); err != nil {
		return nil, err
	}
	if record["resourceType"] != kind || record["id"] != id {
		return nil, ErrUnreachable
	}
	return record, nil
}

// ReadVersion returns a record as it was in an earlier version.
func (c *Client) ReadVersion(ctx context.Context, token, kind, id, version string) (Record, error) {
	n, err := strconv.ParseUint(version, 10, 62)
	if err != nil {
		return nil, ErrBadAddress
	}
	page, err := c.History(ctx, token, kind, id, strconv.FormatUint(n+1, 10))
	if err != nil {
		return nil, err
	}
	if len(page.Matches) == 0 || Version(page.Matches[0]) != version {
		return nil, &Refused{Status: http.StatusNotFound}
	}
	return page.Matches[0], nil
}

type history struct {
	ResourceType string
	Entry        []struct {
		Resource Record
		Response struct{ Etag string }
	}
	Link []struct{ Relation, URL string }
}

// History returns older versions of a record too, the newest first, up to 20 on a page.
func (c *Client) History(ctx context.Context, token, kind, id, cursor string) (Page, error) {
	if !validType(kind) || !ValidID(id) || cursor != "" && !ValidID(cursor) {
		return Page{}, ErrBadAddress
	}
	path := kind + "/" + id + "/_history"
	if cursor != "" {
		path += "?_before=" + url.QueryEscape(cursor)
	}
	var bundle history
	if err := c.do(ctx, token, http.MethodGet, path, "", nil, "", &bundle); err != nil {
		return Page{}, err
	}
	if bundle.ResourceType != "Bundle" {
		return Page{}, ErrUnreachable
	}
	var page Page
	for _, e := range bundle.Entry {
		if e.Resource != nil { // a deletion has none
			page.Matches = append(page.Matches, e.Resource)
		}
	}
	for _, l := range bundle.Link {
		if l.Relation != "next" {
			continue
		}
		u, err := url.Parse(l.URL)
		if err != nil || u.Query().Get("_before") == "" {
			return Page{}, fmt.Errorf("%w: its link to older versions is not usable", ErrUnreachable)
		}
		page.Cursor = u.Query().Get("_before")
	}
	return page, nil
}

// Create saves a new record and lets the engine choose its id. Repeating it saves a second one.
func (c *Client) Create(ctx context.Context, token string, record Record) (Record, error) {
	kind, _ := record["resourceType"].(string)
	if !validType(kind) {
		return nil, ErrBadAddress
	}
	return c.save(ctx, token, http.MethodPost, kind, record, "")
}

// CreateAs saves a new record under an id that the caller chose, a random UUID. If the
// record is already there, it returns that one unchanged, so a lost answer can be repeated.
// Always compare what comes back with what you sent: someone may have corrected their form
// before trying again, or the id may belong to another record.
//
// A first save that is held up somewhere and arrives after a second one overwrites it, because
// the engine ignores If-None-Match on PUT. See docs/engine-requests.md.
// Callers who are limited to some patients can't choose ids; use Create for them.
func (c *Client) CreateAs(ctx context.Context, token, id string, record Record) (Record, error) {
	kind, _ := record["resourceType"].(string)
	if !validType(kind) || !ValidID(id) {
		return nil, ErrBadAddress
	}
	found, err := c.Read(ctx, token, kind, id)
	if err == nil {
		return found, nil
	}
	var refused *Refused
	if !errors.As(err, &refused) || refused.Status != http.StatusNotFound {
		return nil, err
	}
	record["id"] = id
	return c.save(ctx, token, http.MethodPut, kind+"/"+id, record, "")
}

// CreateFixed saves the first version of a record whose id everybody knows, such as a setting.
// If somebody else saved one, also in the same moment, theirs stays and it returns ErrChanged.
// Unlike CreateAs it also saves over a deletion.
func (c *Client) CreateFixed(ctx context.Context, token, id string, record Record) (Record, error) {
	kind, _ := record["resourceType"].(string)
	if !validType(kind) || !ValidID(id) {
		return nil, ErrBadAddress
	}
	record["id"] = id
	path := kind + "/" + id
	_, err := c.Read(ctx, token, kind, id)
	var refused *Refused
	switch {
	case err == nil:
		return nil, ErrChanged
	case errors.As(err, &refused) && refused.Status == http.StatusGone:
		var past history
		if err := c.do(ctx, token, http.MethodGet, path+"/_history", "", nil, "", &past); err != nil {
			return nil, err
		}
		if len(past.Entry) == 0 || past.Entry[0].Response.Etag == "" {
			return nil, ErrUnreachable
		}
		if past.Entry[0].Resource != nil {
			return nil, ErrChanged // it is back already
		}
		return c.save(ctx, token, http.MethodPut, path, record, past.Entry[0].Response.Etag)
	case !errors.As(err, &refused) || refused.Status != http.StatusNotFound:
		return nil, err
	}
	saved, err := c.save(ctx, token, http.MethodPut, path, record, "")
	if err != nil || Version(saved) == "1" {
		return saved, err
	}
	// The engine can't refuse a second first save, so this one went over somebody else's. Put
	// theirs back, unless it was changed again since.
	var past history
	if err := c.do(ctx, token, http.MethodGet, path+"/_history", "", nil, "", &past); err != nil {
		return nil, err
	}
	if len(past.Entry) > 1 && Version(past.Entry[0].Resource) == Version(saved) && past.Entry[1].Resource != nil {
		theirs := past.Entry[1].Resource
		if _, err := c.save(ctx, token, http.MethodPut, path, theirs, `W/"`+Version(saved)+`"`); err != nil {
			return nil, err
		}
	}
	return nil, ErrChanged
}

// Update saves a changed record. The record must be one that was read, with its version,
// and the engine refuses it with ErrChanged if that is no longer the newest.
func (c *Client) Update(ctx context.Context, token string, record Record) (Record, error) {
	kind, _ := record["resourceType"].(string)
	id, _ := record["id"].(string)
	version := Version(record)
	if !validType(kind) || !ValidID(id) || !ValidID(version) {
		return nil, ErrBadAddress
	}
	return c.save(ctx, token, http.MethodPut, kind+"/"+id, record, `W/"`+version+`"`)
}

// Transaction saves several records together, or none of them, and returns them in the same order.
// One that was read is saved with its version, like Update: if any of them is no longer the newest,
// the answer is ErrChanged. One without a version is new, and needs an id that the caller chose, a
// random UUID.
//
// After ErrLost, read one of the new records: if it is there, all of them were saved. Don't just send
// it again, because the engine saves a new record over one with the same id. If at least one record
// has a version, sending it again is safe: it gives ErrChanged if the first one arrived.
func (c *Client) Transaction(ctx context.Context, token string, records ...Record) ([]Record, error) {
	type request struct {
		Method  string `json:"method"`
		URL     string `json:"url"`
		IfMatch string `json:"ifMatch,omitempty"`
	}
	type entry struct {
		Request  request `json:"request"`
		Resource Record  `json:"resource"`
	}
	entries := []entry{}
	for _, record := range records {
		kind, _ := record["resourceType"].(string)
		id, _ := record["id"].(string)
		if !validType(kind) || !ValidID(id) {
			return nil, ErrBadAddress
		}
		one := request{Method: http.MethodPut, URL: kind + "/" + id}
		if version := Version(record); version != "" {
			if !ValidID(version) {
				return nil, ErrBadAddress
			}
			one.IfMatch = `W/"` + version + `"`
		}
		entries = append(entries, entry{one, record})
	}
	if len(entries) == 0 {
		return nil, nil
	}
	body, err := json.Marshal(map[string]any{"resourceType": "Bundle", "type": "transaction", "entry": entries})
	if err != nil {
		return nil, errors.New("the records can't be written as JSON")
	}
	var answer struct {
		ResourceType string
		Entry        []struct{ Resource Record }
	}
	err = c.do(ctx, token, http.MethodPost, "", "application/fhir+json", bytes.NewReader(body), "", &answer)
	var refused *Refused
	switch {
	case errors.Is(err, errBusy), errors.Is(err, ErrChanged), errors.Is(err, ErrBadAddress), errors.As(err, &refused) && refused.Status < 500:
		return nil, err
	case err != nil:
		return nil, ErrLost // also if the caller stopped waiting
	case answer.ResourceType != "Bundle" || len(answer.Entry) != len(records):
		return nil, ErrLost
	}
	saved := make([]Record, len(records))
	for i, one := range answer.Entry {
		if one.Resource["resourceType"] != records[i]["resourceType"] || one.Resource["id"] != records[i]["id"] {
			return nil, ErrLost
		}
		saved[i] = one.Resource
	}
	return saved, nil
}

// Version is the version of a record that was read, or "".
func Version(record Record) string {
	meta, _ := record["meta"].(map[string]any)
	version, _ := meta["versionId"].(string)
	return version
}

func (c *Client) save(ctx context.Context, token, method, path string, record Record, ifMatch string) (Record, error) {
	body, err := json.Marshal(record)
	if err != nil {
		return nil, errors.New("the record can't be written as JSON")
	}
	var saved Record
	if err := c.do(ctx, token, method, path, "application/fhir+json", bytes.NewReader(body), ifMatch, &saved); err != nil {
		return nil, err
	}
	if id, _ := saved["id"].(string); saved["resourceType"] != record["resourceType"] || !ValidID(id) {
		return nil, ErrUnreachable
	}
	return saved, nil
}

const maxAnswer = 32 << 20

func (c *Client) do(ctx context.Context, token, method, path, contentType string, body io.Reader, ifMatch string, into any) error {
	r, err := http.NewRequestWithContext(ctx, method, strings.TrimSuffix(c.base+"/"+path, "/"), body)
	if err != nil {
		return ErrBadAddress
	}
	r.Header.Set("Authorization", "Bearer "+token)
	r.Header.Set("Accept", "application/fhir+json")
	if contentType != "" {
		r.Header.Set("Content-Type", contentType)
	}
	if ifMatch != "" {
		r.Header.Set("If-Match", ifMatch)
	}
	res, err := c.http.Do(r)
	if err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		// The original error holds the address, and so the id of a record.
		return ErrUnreachable
	}
	defer res.Body.Close()
	answer := json.NewDecoder(io.LimitReader(res.Body, maxAnswer))
	answer.UseNumber() // 1.50 must not become 1.5
	switch {
	case res.StatusCode >= 200 && res.StatusCode < 300:
		if err := answer.Decode(into); err != nil {
			return ErrUnreachable
		}
		return nil
	case res.StatusCode == http.StatusPreconditionFailed:
		return ErrChanged
	case res.StatusCode == http.StatusServiceUnavailable:
		return errBusy
	case res.StatusCode == http.StatusBadGateway, res.StatusCode == http.StatusGatewayTimeout:
		return ErrUnreachable
	}
	refused := &Refused{Status: res.StatusCode}
	var outcome struct{ Issue []Issue }
	if answer.Decode(&outcome) == nil {
		refused.Issues = outcome.Issue
	}
	return refused
}

var (
	// ErrBadAddress means that a type, id or version can't exist, so the engine was not asked.
	ErrBadAddress = errors.New("not a usable record type, id or version")
	typePattern   = regexp.MustCompile(`^[A-Z][A-Za-z]{1,63}$`)
	idPattern     = regexp.MustCompile(`^[A-Za-z0-9.-]{1,64}$`)
)

func validType(kind string) bool { return typePattern.MatchString(kind) }

// ValidID reports whether id has the form that FHIR allows. "." and ".." have it too, but
// would lead to another address, so they are refused.
func ValidID(id string) bool { return idPattern.MatchString(id) && id != "." && id != ".." }
