package staff

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/openfmr/openfmr-apps/kit/fhir"
	"github.com/openfmr/openfmr-apps/kit/server"
)

// Member is what an administrator sees and changes about somebody who works here.
type Member struct {
	Person
	Version  string `json:"version"` // of the record that was read; empty for a new one
	Work     string `json:"work"`    // what they do, in the clinic's own words. It gives no right
	Bookable bool   `json:"bookable"`
	Left     bool   `json:"left"`
	// Login is the person at the login server that the administrator uses too, or empty. Logins at
	// other servers are kept and not shown.
	Login string `json:"login"`
}

const (
	workAt     = "https://openfmr.com/fhir/clinic-work"
	bookableAt = "https://openfmr.com/fhir/clinic-bookable"
)

var (
	changed = &server.Problem{Status: http.StatusConflict, Code: "changed_by_someone_else"}
	taken   = &server.Problem{Status: http.StatusConflict, Code: "login_taken"}
)

func registerMembers(app *server.App, engine *fhir.Client) {
	app.Handle("GET /api/staff/all", func(r *http.Request, s server.Session) (any, error) {
		if !s.May("u", "Practitioner") {
			return nil, &server.Problem{Status: http.StatusForbidden, Code: "not_allowed"} // logins are for administrators
		}
		people := []Member{}
		err := each(r.Context(), engine, s.Token, func(record fhir.Record) { people = append(people, member(record, s.Person.Issuer)) })
		if err != nil {
			return nil, err
		}
		return map[string]any{"people": people}, nil
	})
	app.Handle("PUT /api/staff/{id}", func(r *http.Request, s server.Session) (any, error) {
		var form Member
		if err := server.Read(r, &form); err != nil {
			return nil, err
		}
		return keep(r.Context(), engine, s, r.PathValue("id"), form)
	})
}

// keep adds or changes a person. Sending the same again after a lost answer is harmless.
func keep(ctx context.Context, engine *fhir.Client, s server.Session, id string, form Member) (any, error) {
	form.ID = id
	form.Name, form.Work, form.Login = strings.TrimSpace(form.Name), strings.TrimSpace(form.Work), strings.TrimSpace(form.Login)
	wrong := &server.Problem{Status: http.StatusUnprocessableEntity, Code: "invalid"}
	for _, one := range []struct {
		name, text string
		needed     bool
	}{{"name", form.Name, true}, {"work", form.Work, false}, {"login", form.Login, false}} {
		if one.needed && one.text == "" || utf8.RuneCountInString(one.text) > 200 || strings.ContainsFunc(one.text, unicode.IsControl) {
			wrong.Fields = append(wrong.Fields, server.Field{Name: one.name, Code: "invalid"})
		}
	}
	if len(wrong.Fields) > 0 {
		return nil, wrong
	}
	issuer := s.Person.Issuer
	record, err := engine.Read(ctx, s.Token, "Practitioner", id)
	var refused *fhir.Refused
	isNew := errors.As(err, &refused) && refused.Status == http.StatusNotFound
	switch {
	case isNew && form.Version != "":
		return nil, err
	case isNew:
		record = fhir.Record{"resourceType": "Practitioner", "id": id}
	case err != nil:
		return nil, err
	case fhir.Version(record) != form.Version:
		now := member(record, issuer)
		if form.Version = now.Version; now == form {
			return now, nil // it was saved, and the answer got lost
		}
		return nil, changed
	}
	before := member(record, issuer)
	if before == form {
		return before, nil
	}
	if form.Login != "" && form.Login != before.Login {
		if err := free(ctx, engine, s.Token, server.Person{Issuer: issuer, Subject: form.Login}, id); err != nil {
			return nil, err
		}
	}
	form.write(record, before, issuer)
	if isNew {
		record, err = engine.CreateAs(ctx, s.Token, id, record)
	} else {
		record, err = engine.Update(ctx, s.Token, record)
	}
	if err != nil {
		return nil, server.Mistakes(err, map[string]string{"Practitioner.name": "name"})
	}
	return member(record, issuer), nil
}

// free makes sure that no two people have the same login. If two administrators give it away in the
// same moment, Who finds two and trusts neither.
func free(ctx context.Context, engine *fhir.Client, token string, login server.Person, id string) error {
	page, err := engine.Search(ctx, token, "Practitioner", url.Values{"identifier": {asked(login)}, "_count": {"50"}}, "")
	if err != nil {
		return err
	}
	for _, other := range page.Matches {
		if other["id"] != id && has(other, login) {
			return taken
		}
	}
	return nil
}

// write changes only what the form changed, and leaves everything that it doesn't know.
func (m Member) write(record fhir.Record, before Member, issuer string) {
	if m.Name != before.Name {
		record["name"] = []any{map[string]any{"text": m.Name}} // the older name stays in the older version
	}
	record["active"] = !m.Left
	if m.Work != before.Work {
		var value any
		if m.Work != "" {
			value = m.Work
		}
		extend(record, workAt, "valueString", value)
	}
	if m.Bookable != before.Bookable {
		extend(record, bookableAt, "valueBoolean", m.Bookable)
	}
	if m.Login != before.Login {
		var kept []any
		all, _ := record["identifier"].([]any)
		for _, one := range all {
			if id, _ := one.(map[string]any); id["system"] != issuer || id["use"] == "old" {
				kept = append(kept, one)
			}
		}
		if m.Login != "" {
			kept = append(kept, map[string]any{"system": issuer, "value": m.Login})
		}
		if delete(record, "identifier"); len(kept) > 0 {
			record["identifier"] = kept
		}
	}
}

func extend(record fhir.Record, address, kind string, value any) {
	var kept []any
	all, _ := record["extension"].([]any)
	for _, one := range all {
		if e, _ := one.(map[string]any); e["url"] != address {
			kept = append(kept, one)
		}
	}
	if value != nil {
		kept = append(kept, map[string]any{"url": address, kind: value})
	}
	if delete(record, "extension"); len(kept) > 0 {
		record["extension"] = kept
	}
}

func member(record fhir.Record, issuer string) Member {
	m := Member{Person: person(record), Version: fhir.Version(record), Left: !works(record)}
	all, _ := record["extension"].([]any)
	for _, one := range all {
		switch e, _ := one.(map[string]any); e["url"] {
		case workAt:
			m.Work, _ = e["valueString"].(string)
		case bookableAt:
			m.Bookable, _ = e["valueBoolean"].(bool)
		}
	}
	all, _ = record["identifier"].([]any)
	for _, one := range all {
		if id, _ := one.(map[string]any); m.Login == "" && id["system"] == issuer && id["use"] != "old" {
			m.Login, _ = id["value"].(string)
		}
	}
	return m
}
