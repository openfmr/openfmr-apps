package fhir

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
)

func engine(t *testing.T, handle http.HandlerFunc) *Client {
	t.Helper()
	s := httptest.NewServer(handle)
	t.Cleanup(s.Close)
	c, err := New(s.URL + "/demo/fhir")
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func TestSearchKeepsNamesOutOfTheAddress(t *testing.T) {
	c := engine(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "POST" || strings.Contains(r.URL.String(), "Asha") {
			t.Errorf("got %s %s", r.Method, r.URL)
		}
		if r.PostFormValue("name") != "Asha" || r.PostFormValue("_cursor") != "abc" {
			t.Errorf("form is %v", r.PostForm)
		}
		io.WriteString(w, `{"resourceType":"Bundle","link":[{"relation":"next","url":"http://other.example/x?_cursor=def&name=Asha"}],
			"entry":[{"resource":{"id":"1"},"search":{"mode":"match"}},{"resource":{"id":"2"},"search":{"mode":"include"}}]}`)
	})
	page, err := c.Search(t.Context(), "t", "Patient", url.Values{"name": {"Asha"}}, "abc")
	if err != nil || page.Cursor != "def" || len(page.Matches) != 1 || len(page.Included) != 1 {
		t.Fatalf("got %+v, %v", page, err)
	}
}

func TestSearchRefusesANextPageItCannotFollow(t *testing.T) {
	c := engine(t, func(w http.ResponseWriter, _ *http.Request) {
		io.WriteString(w, `{"resourceType":"Bundle","link":[{"relation":"next","url":"http://x.example/?page=2"}]}`)
	})
	if _, err := c.Search(t.Context(), "t", "Patient", nil, ""); err == nil {
		t.Fatal("a cut-off list looked complete")
	}
}

func TestUpdateSendsTheVersionAndKeepsEverything(t *testing.T) {
	c := engine(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method == "GET" {
			io.WriteString(w, `{"resourceType":"Observation","id":"o","meta":{"versionId":"3"},"unknownPart":{"value":1.50}}`)
			return
		}
		body, _ := io.ReadAll(r.Body)
		if r.Header.Get("If-Match") != `W/"3"` || !strings.Contains(string(body), "1.50") {
			t.Errorf("If-Match %q, body %s", r.Header.Get("If-Match"), body)
		}
		w.WriteHeader(http.StatusPreconditionFailed)
	})
	record, err := c.Read(t.Context(), "t", "Observation", "o")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := c.Update(t.Context(), "t", record); !errors.Is(err, ErrChanged) {
		t.Fatalf("got %v", err)
	}
	delete(record, "meta")
	if _, err := c.Update(t.Context(), "t", record); err == nil {
		t.Fatal("updated without a version")
	}
}

func TestCreateAsCanBeRepeated(t *testing.T) {
	var saved []byte
	saves := 0
	c := engine(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method == "PUT" {
			saves++
			saved, _ = io.ReadAll(r.Body)
		} else if saved == nil {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		w.Write(saved)
	})
	for range 2 {
		got, err := c.CreateAs(t.Context(), "t", "abc", Record{"resourceType": "Patient"})
		if err != nil || got["id"] != "abc" {
			t.Fatalf("got %v, %v", got, err)
		}
	}
	if saves != 1 {
		t.Fatalf("saved %d times", saves)
	}
}

func TestErrorsHoldNoPatientData(t *testing.T) {
	c := engine(t, func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(422)
		json.NewEncoder(w).Encode(map[string]any{"issue": []Issue{{Code: "invalid", Diagnostics: "Secret name", Expression: []string{"Patient.gender"}}}})
	})
	_, err := c.Read(t.Context(), "t", "Patient", "p1")
	var refused *Refused
	if !errors.As(err, &refused) || refused.Issues[0].Expression[0] != "Patient.gender" || strings.Contains(err.Error(), "Secret") {
		t.Fatalf("got %v", err)
	}
	gone, _ := New("http://127.0.0.1:1/demo/fhir")
	if _, err := gone.Read(t.Context(), "t", "Patient", "p1"); err != ErrUnreachable {
		t.Fatalf("got %v", err)
	}
}

func TestBadIDsNeverReachTheEngine(t *testing.T) {
	c := engine(t, func(http.ResponseWriter, *http.Request) { t.Error("reached the engine") })
	for _, id := range []string{"", ".", "..", "a/b", "a?b", "a b", strings.Repeat("a", 65)} {
		if _, err := c.Read(t.Context(), "t", "Patient", id); err == nil {
			t.Errorf("%q was accepted", id)
		}
	}
}

func TestRedirectsAreNotFollowed(t *testing.T) {
	c := engine(t, func(w http.ResponseWriter, r *http.Request) {
		if strings.Contains(r.URL.Path, "stolen") {
			t.Error("followed a redirect with the token")
		}
		http.Redirect(w, r, "/stolen", http.StatusFound)
	})
	if _, err := c.Read(t.Context(), "t", "Patient", "p1"); err == nil {
		t.Fatal("no error")
	}
}

func TestOddAnswersAreNotNothingFound(t *testing.T) {
	for _, odd := range []string{`{}`, `null`, `[]`, `{"resourceType":"Observation","id":"p1"}`, `{"resourceType":"Patient","id":"p2"}`} {
		c := engine(t, func(w http.ResponseWriter, _ *http.Request) { io.WriteString(w, odd) })
		if _, err := c.Search(t.Context(), "t", "Patient", nil, ""); !errors.Is(err, ErrUnreachable) {
			t.Errorf("search, %s: got %v", odd, err)
		}
		if got, err := c.Read(t.Context(), "t", "Patient", "p1"); !errors.Is(err, ErrUnreachable) || got != nil {
			t.Errorf("read, %s: got %v, %v", odd, got, err)
		}
	}
}
