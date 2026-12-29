// Package enginetest is a small imitation of the engine for tests. The browser tests use the real one.
package enginetest

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"testing"

	"github.com/openfmr/openfmr-apps/kit/fhir"
)

// Engine keeps records in memory, with versions, and refuses to save over a newer one.
type Engine struct {
	mu      sync.Mutex
	Records map[string]fhir.Record // by "Type/id"
	Saves   []string               // the keys, in order
	// Before, if set, sees every request first. If it returns a status, that is the answer.
	Before func(method, key string) int
	// LoseAnswer saves the next record of this type, but answers as if the connection broke.
	LoseAnswer string
	*fhir.Client
}

// Start returns an empty engine that ends with the test.
func Start(t *testing.T) *Engine {
	e := &Engine{Records: map[string]fhir.Record{}}
	s := httptest.NewServer(e)
	t.Cleanup(s.Close)
	client, err := fhir.New(s.URL)
	if err != nil {
		t.Fatal(err)
	}
	e.Client = client
	return e
}

// Put is another program saving.
func (e *Engine) Put(record fhir.Record) {
	key := record["resourceType"].(string) + "/" + record["id"].(string)
	version, _ := strconv.Atoi(fhir.Version(e.Records[key]))
	record["meta"] = map[string]any{"versionId": strconv.Itoa(version + 1)}
	// Like from the real one, everything comes back as it is read from JSON.
	text, _ := json.Marshal(record)
	e.Records[key] = decode(strings.NewReader(string(text)))
}

func decode(from interface{ Read([]byte) (int, error) }) (record fhir.Record) {
	d := json.NewDecoder(from)
	d.UseNumber()
	_ = d.Decode(&record)
	return record
}

func (e *Engine) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	key := strings.TrimPrefix(r.URL.Path, "/")
	if e.Before != nil {
		if status := e.Before(r.Method, key); status != 0 {
			w.WriteHeader(status)
			return
		}
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	if key == "" {
		e.transaction(w, r)
		return
	}
	if kind, ok := strings.CutSuffix(key, "/_search"); ok {
		entries := []any{}
		for key, record := range e.Records {
			if strings.HasPrefix(key, kind+"/") {
				entries = append(entries, map[string]any{"resource": record})
			}
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"resourceType": "Bundle", "entry": entries})
		return
	}
	if r.Method == http.MethodPut {
		if want := r.Header.Get("If-Match"); want != "" && want != `W/"`+fhir.Version(e.Records[key])+`"` {
			w.WriteHeader(http.StatusPreconditionFailed)
			return
		}
		record := decode(r.Body)
		e.Put(record)
		e.Saves = append(e.Saves, key)
		if e.LoseAnswer != "" && strings.HasPrefix(key, e.LoseAnswer+"/") {
			e.LoseAnswer = ""
			w.WriteHeader(http.StatusBadGateway)
			return
		}
	}
	if e.Records[key] == nil {
		w.WriteHeader(http.StatusNotFound)
		return
	}
	_ = json.NewEncoder(w).Encode(e.Records[key])
}

// transaction saves everything or nothing.
func (e *Engine) transaction(w http.ResponseWriter, r *http.Request) {
	all, _ := decode(r.Body)["entry"].([]any)
	records := []fhir.Record{}
	for _, one := range all {
		request, record := one.(map[string]any)["request"].(map[string]any), one.(map[string]any)["resource"].(map[string]any)
		if want, _ := request["ifMatch"].(string); want != "" && want != `W/"`+fhir.Version(e.Records[request["url"].(string)])+`"` {
			w.WriteHeader(http.StatusPreconditionFailed)
			return
		}
		records = append(records, record)
	}
	saved, lost := []any{}, false
	for _, record := range records {
		key := record["resourceType"].(string) + "/" + record["id"].(string)
		e.Put(record)
		e.Saves = append(e.Saves, key)
		lost = lost || e.LoseAnswer != "" && record["resourceType"] == e.LoseAnswer
		saved = append(saved, map[string]any{"resource": e.Records[key]})
	}
	if lost {
		e.LoseAnswer = ""
		w.WriteHeader(http.StatusBadGateway)
		return
	}
	_ = json.NewEncoder(w).Encode(map[string]any{"resourceType": "Bundle", "entry": saved})
}

// Setup is a record that holds a clinic's setup, as the package setup keeps it.
func Setup(name, setup string) fhir.Record {
	return fhir.Record{"resourceType": "Questionnaire", "id": "clinic-" + name,
		"extension": []any{map[string]any{"url": "https://openfmr.com/fhir/clinic-setup", "valueString": setup}}}
}
