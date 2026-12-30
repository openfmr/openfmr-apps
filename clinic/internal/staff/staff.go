// Package staff knows who works in the clinic. Each person is a Practitioner record. Someone who
// left is switched off and never deleted, because old records name them.
package staff

import (
	"context"
	"net/http"
	"net/url"
	"strings"

	"github.com/openfmr/openfmr-apps/clinic/internal/patients"
	"github.com/openfmr/openfmr-apps/kit/fhir"
	"github.com/openfmr/openfmr-apps/kit/server"
)

// Person is somebody who works here.
type Person struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// Register adds the addresses about people who work here.
func Register(app *server.App, engine *fhir.Client) {
	registerMembers(app, engine)
	app.Handle("GET /api/staff", func(r *http.Request, s server.Session) (any, error) {
		people, err := all(r.Context(), engine, s.Token)
		if err != nil {
			return nil, err
		}
		return map[string]any{"people": people}, nil
	})
}

func asked(login server.Person) string {
	return literally.Replace(login.Issuer) + "|" + literally.Replace(login.Subject)
}

// A comma means "or" in a FHIR search, and the others have meanings too.
var literally = strings.NewReplacer(`\`, `\\`, `,`, `\,`, `|`, `\|`, `$`, `\$`)

// Who finds the record of a login: a Practitioner with an identifier whose system is the login
// server and whose value is the person there. If two records claim the same login, nobody knows
// which one is right, so it returns none.
func Who(engine *fhir.Client) func(context.Context, server.Session) (id, name string, err error) {
	return func(ctx context.Context, s server.Session) (string, string, error) {
		login := s.Person
		if login.Issuer == "" || login.Subject == "" || !s.May("s", "Practitioner") {
			return "", "", nil
		}
		page, err := engine.Search(ctx, s.Token, "Practitioner", url.Values{
			"identifier": {asked(login)}, "_count": {"50"},
		}, "")
		if err != nil {
			return "", "", err
		}
		var found []Person
		for _, record := range page.Matches {
			if works(record) && has(record, login) {
				found = append(found, person(record))
			}
		}
		if len(found) != 1 || page.Cursor != "" {
			return "", "", nil
		}
		return found[0].ID, found[0].Name, nil
	}
}

type line struct {
	Person
	Bookable bool `json:"bookable,omitempty"`
}

// Bookable reports whether patients can get an appointment with this person.
func Bookable(record fhir.Record) bool { return works(record) && member(record, "").Bookable }

// all returns everybody who can be chosen.
func all(ctx context.Context, engine *fhir.Client, token string) ([]line, error) {
	people := []line{}
	err := each(ctx, engine, token, func(record fhir.Record) {
		if works(record) {
			people = append(people, line{person(record), Bookable(record)})
		}
	})
	return people, err
}

func each(ctx context.Context, engine *fhir.Client, token string, f func(fhir.Record)) error {
	for cursor := ""; ; {
		page, err := engine.Search(ctx, token, "Practitioner", url.Values{"_count": {"100"}}, cursor)
		if err != nil {
			return err
		}
		for _, record := range page.Matches {
			f(record)
		}
		if cursor = page.Cursor; cursor == "" {
			return nil
		}
	}
}

// works reports whether the person still works here. Most programs don't say so, only if not.
func works(record fhir.Record) bool { return record["active"] != false }

// has compares exactly. The engine's search might not.
func has(record fhir.Record, login server.Person) bool {
	all, _ := record["identifier"].([]any)
	for _, one := range all {
		if id, _ := one.(map[string]any); id["system"] == login.Issuer && id["value"] == login.Subject && id["use"] != "old" {
			return true
		}
	}
	return false
}

func person(record fhir.Record) Person {
	id, _ := record["id"].(string)
	return Person{id, patients.Name(record)} // people have the same kind of name, whatever they do
}
