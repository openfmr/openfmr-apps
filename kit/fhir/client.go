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
	"strings"
	"time"
)

// Record is one FHIR record. It is a map, not a struct, so that saving a record again
// never loses parts that this program does not know.
type Record = map[string]any

// ErrUnreachable means that the engine gave no usable answer. A save may or may not have happened.
var ErrUnreachable = errors.New("the engine can't be reached")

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
		return Page{}, errBadAddress
	}
	var bundle struct {
		Entry []struct {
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
	var page Page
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
		return nil, errBadAddress
	}
	var record Record
	err := c.do(ctx, token, http.MethodGet, kind+"/"+id, "", nil, "", &record)
	return record, err
}

// Create saves a new record and lets the engine choose its id. Repeating it saves a second one.
func (c *Client) Create(ctx context.Context, token string, record Record) (Record, error) {
	kind, _ := record["resourceType"].(string)
	if !validType(kind) {
		return nil, errBadAddress
	}
	return c.save(ctx, token, http.MethodPost, kind, record, "")
}

// CreateAs saves a new record under an id that the caller chose, a random UUID. If the
// record is already there, it returns that one unchanged, so a lost answer can be repeated.
//
// Two of these at the same moment can both save, because the engine has no "only if absent"
// yet. The id is known to one form only, so the second save holds the same content.
// Callers who are limited to some patients can't choose ids; use Create for them.
func (c *Client) CreateAs(ctx context.Context, token, id string, record Record) (Record, error) {
	kind, _ := record["resourceType"].(string)
	if !validType(kind) || !ValidID(id) {
		return nil, errBadAddress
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

// Update saves a changed record. The record must be one that was read, with its version,
// and the engine refuses it with ErrChanged if that is no longer the newest.
func (c *Client) Update(ctx context.Context, token string, record Record) (Record, error) {
	kind, _ := record["resourceType"].(string)
	id, _ := record["id"].(string)
	version := Version(record)
	if !validType(kind) || !ValidID(id) || !ValidID(version) {
		return nil, errBadAddress
	}
	return c.save(ctx, token, http.MethodPut, kind+"/"+id, record, `W/"`+version+`"`)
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
	err = c.do(ctx, token, method, path, "application/fhir+json", bytes.NewReader(body), ifMatch, &saved)
	return saved, err
}

const maxAnswer = 32 << 20

func (c *Client) do(ctx context.Context, token, method, path, contentType string, body io.Reader, ifMatch string, into any) error {
	r, err := http.NewRequestWithContext(ctx, method, c.base+"/"+path, body)
	if err != nil {
		return errBadAddress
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
	case res.StatusCode == http.StatusBadGateway, res.StatusCode == http.StatusServiceUnavailable, res.StatusCode == http.StatusGatewayTimeout:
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
	errBadAddress = errors.New("not a usable record type, id or version")
	typePattern   = regexp.MustCompile(`^[A-Z][A-Za-z]{1,63}$`)
	idPattern     = regexp.MustCompile(`^[A-Za-z0-9.-]{1,64}$`)
)

func validType(kind string) bool { return typePattern.MatchString(kind) }

// ValidID reports whether id has the form that FHIR allows. "." and ".." have it too, but
// would lead to another address, so they are refused.
func ValidID(id string) bool { return idPattern.MatchString(id) && id != "." && id != ".." }
