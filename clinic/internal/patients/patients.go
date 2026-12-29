// Package patients finds, registers and changes patients.
package patients

import (
	"net/http"
	"net/url"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/openfmr/openfmr-apps/kit/fhir"
	"github.com/openfmr/openfmr-apps/kit/server"
)

// Line is what a list shows about a patient.
type Line struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	BirthDate string `json:"birthDate,omitempty"`
	Gender    string `json:"gender,omitempty"`
	Inactive  bool   `json:"inactive,omitempty"`
	Deceased  bool   `json:"deceased,omitempty"`
}

// Register adds the addresses about patients.
func Register(app *server.App, engine *fhir.Client) {
	app.Handle("POST /api/patients/search", func(r *http.Request, s server.Session) (any, error) {
		var question struct{ Text, Cursor string }
		if err := server.Read(r, &question); err != nil {
			return nil, err
		}
		if utf8.RuneCountInString(question.Text) > 200 || len(words(question.Text)) > mostWords {
			return nil, &server.Problem{Status: http.StatusBadRequest, Code: "bad_request"}
		}
		page, err := engine.Search(r.Context(), s.Token, "Patient", conditions(question.Text), question.Cursor)
		if err != nil {
			return nil, err
		}
		answer := struct {
			Patients []Line `json:"patients"`
			Cursor   string `json:"cursor,omitempty"`
		}{[]Line{}, page.Cursor}
		for _, record := range page.Matches {
			answer.Patients = append(answer.Patients, line(record))
		}
		return answer, nil
	})
	app.Handle("POST /api/patients/duplicates", func(r *http.Request, s server.Session) (any, error) {
		var f Form
		if err := server.Read(r, &f); err != nil {
			return nil, err
		}
		found, err := duplicates(r.Context(), engine, s.Token, f.Fields)
		if err != nil {
			return nil, err
		}
		return map[string]any{"patients": found}, nil
	})
	app.Handle("GET /api/patients/{id}", func(r *http.Request, s server.Session) (any, error) {
		record, err := engine.Read(r.Context(), s.Token, "Patient", r.PathValue("id"))
		if err != nil {
			return nil, err
		}
		return patient(record), nil
	})
	app.Handle("POST /api/patients/{id}/compare", func(r *http.Request, s server.Session) (any, error) {
		var f Form
		if err := server.Read(r, &f); err != nil {
			return nil, err
		}
		record, err := engine.Read(r.Context(), s.Token, "Patient", r.PathValue("id"))
		if err != nil {
			return nil, err
		}
		return compare(record, f), nil
	})
	app.Handle("PUT /api/patients/{id}", func(r *http.Request, s server.Session) (any, error) {
		var f Form
		if err := server.Read(r, &f); err != nil {
			return nil, err
		}
		save := update
		if f.Version == "" {
			save = register
		}
		record, err := save(r.Context(), engine, s.Token, r.PathValue("id"), f)
		if err != nil {
			return nil, server.Mistakes(err, places)
		}
		return patient(record), nil
	})
}

// A comma means "or" in a FHIR search, and the others have meanings too.
var literally = strings.NewReplacer(`\`, `\\`, `,`, `\,`, `|`, `\|`, `$`, `\$`)

// The engine takes about 30 conditions. No name has as many words as this.
const mostWords = 20

// words cuts at control characters too. They are in no name, and the engine refuses them.
func words(s string) []string {
	return strings.FieldsFunc(s, func(r rune) bool { return unicode.IsSpace(r) || unicode.IsControl(r) })
}

func conditions(text string) url.Values {
	c := url.Values{"_count": {"20"}, "_sort": {"-_lastUpdated"}}
	for _, word := range words(text) {
		c.Add("name", literally.Replace(word))
	}
	return c
}

func line(record fhir.Record) Line {
	l := Line{Name: Name(record)}
	l.ID, _ = record["id"].(string)
	l.BirthDate, _ = record["birthDate"].(string)
	l.Gender, _ = record["gender"].(string)
	l.Inactive, l.Deceased = inactive(record), deceased(record)
	return l
}

// Name is the name to show.
func Name(record fhir.Record) string { return inWords(shownName(record)) }

// shownName chooses among the names: the official one, then the usual one, then the first that is in use.
func shownName(record fhir.Record) map[string]any {
	var best map[string]any
	bestRank := 0
	for _, n := range list(record, "name") {
		rank := map[string]int{"official": 4, "usual": 3, "": 2, "old": 0}
		r, known := rank[text(n, "use")]
		if !known {
			r = 1
		}
		if !current(n) {
			r = 0
		}
		if inWords(n) != "" && (best == nil || r > bestRank) {
			best, bestRank = n, r
		}
	}
	return best
}

// inWords prefers the whole name as it was written down, because the order of its parts differs.
func inWords(n map[string]any) string {
	if text, _ := n["text"].(string); strings.TrimSpace(text) != "" {
		return strings.TrimSpace(text)
	}
	var parts []string
	given, _ := n["given"].([]any)
	for _, g := range append(given[:len(given):len(given)], n["family"]) {
		if s, _ := g.(string); s != "" {
			parts = append(parts, s)
		}
	}
	return strings.Join(parts, " ")
}
