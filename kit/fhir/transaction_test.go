package fhir

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"
)

func two() (Record, Record) {
	return Record{"resourceType": "Schedule", "id": "s", "meta": map[string]any{"versionId": "3"}}, Record{"resourceType": "Appointment", "id": "a"}
}

func TestATransactionSendsTheVersionsThatWereRead(t *testing.T) {
	c := engine(t, func(w http.ResponseWriter, r *http.Request) {
		var sent struct {
			Type  string
			Entry []struct {
				Request  map[string]string
				Resource json.RawMessage
			}
		}
		if err := json.NewDecoder(r.Body).Decode(&sent); err != nil || r.Method != "POST" || r.URL.Path != "/demo/fhir" || sent.Type != "transaction" || len(sent.Entry) != 2 {
			t.Fatalf("%s %s: %+v, %v", r.Method, r.URL, sent, err)
		}
		if old, fresh := sent.Entry[0].Request, sent.Entry[1].Request; old["ifMatch"] != `W/"3"` || old["url"] != "Schedule/s" || fresh["method"] != "PUT" || fresh["ifMatch"] != "" {
			t.Errorf("got %v and %v", old, fresh)
		}
		io.WriteString(w, `{"resourceType":"Bundle","entry":[{"resource":`+string(sent.Entry[0].Resource)+`},{"resource":`+string(sent.Entry[1].Resource)+`}]}`)
	})
	schedule, appointment := two()
	saved, err := c.Transaction(t.Context(), "t", schedule, appointment)
	if err != nil || len(saved) != 2 || saved[1]["id"] != "a" {
		t.Fatalf("got %v, %v", saved, err)
	}
}

func TestATransactionSaysWhetherAnythingMayBeSaved(t *testing.T) {
	for _, one := range []struct {
		status int
		body   string
		lost   bool
		is     error
	}{
		{http.StatusPreconditionFailed, `{}`, false, ErrChanged},
		{http.StatusServiceUnavailable, `{}`, false, ErrUnreachable},
		{http.StatusUnprocessableEntity, `{"issue":[{"code":"invalid"}]}`, false, nil},
		{http.StatusForbidden, `{}`, false, nil},
		{http.StatusBadGateway, ``, true, ErrUnreachable},
		{http.StatusGatewayTimeout, ``, true, ErrUnreachable},
		{http.StatusInternalServerError, `{}`, true, ErrUnreachable},
		{http.StatusOK, `{"resourceType":"Bundle","entry":[{"resource":{"reso`, true, ErrUnreachable},
		{http.StatusOK, `{"resourceType":"Bundle","entry":[]}`, true, ErrUnreachable},
	} {
		c := engine(t, func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(one.status)
			io.WriteString(w, one.body)
		})
		schedule, appointment := two()
		_, err := c.Transaction(t.Context(), "t", schedule, appointment)
		if err == nil || errors.Is(err, ErrLost) != one.lost || one.is != nil && !errors.Is(err, one.is) {
			t.Errorf("%d %s: got %v", one.status, one.body, err)
		}
	}
	gone, _ := New("http://127.0.0.1:1/demo/fhir")
	schedule, appointment := two()
	if _, err := gone.Transaction(t.Context(), "t", schedule, appointment); !errors.Is(err, ErrLost) {
		t.Errorf("no connection: got %v", err)
	}
	stopped, stop := context.WithCancel(t.Context())
	stop()
	if _, err := gone.Transaction(stopped, "t", schedule, appointment); !errors.Is(err, ErrLost) {
		t.Errorf("stopped waiting: got %v", err)
	}
}

func TestATransactionChecksEveryAddressFirst(t *testing.T) {
	c := engine(t, func(http.ResponseWriter, *http.Request) { t.Error("reached the engine") })
	schedule, _ := two()
	for _, bad := range []Record{{"resourceType": "Appointment"}, {"resourceType": "Appointment", "id": "../x"}, {"id": "a"}, {"resourceType": "Appointment", "id": strings.Repeat("a", 65)}} {
		if _, err := c.Transaction(t.Context(), "t", schedule, bad); !errors.Is(err, ErrBadAddress) {
			t.Errorf("%v: got %v", bad, err)
		}
	}
}
