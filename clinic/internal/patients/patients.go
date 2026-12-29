// Package patients finds, registers and changes patients.
package patients

import (
	"net/http"
	"net/url"
	"strings"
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
}

// Register adds the addresses about patients.
func Register(app *server.App, engine *fhir.Client) {
	app.Handle("POST /api/patients/search", func(r *http.Request, s server.Session) (any, error) {
		var question struct{ Text, Cursor string }
		if err := server.Read(r, &question); err != nil {
			return nil, err
		}
		if utf8.RuneCountInString(question.Text) > 200 {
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
}

// A comma means "or" in a FHIR search, and the others have meanings too.
var literally = strings.NewReplacer(`\`, `\\`, `,`, `\,`, `|`, `\|`, `$`, `\$`)

func conditions(text string) url.Values {
	c := url.Values{"_count": {"20"}, "_sort": {"-_lastUpdated"}}
	for _, word := range strings.Fields(text) {
		c.Add("name", literally.Replace(word))
	}
	return c
}

func line(record fhir.Record) Line {
	l := Line{Name: name(record)}
	l.ID, _ = record["id"].(string)
	l.BirthDate, _ = record["birthDate"].(string)
	l.Gender, _ = record["gender"].(string)
	return l
}

// name chooses the name to show: the official one, then the usual one, then the first that is not old.
func name(record fhir.Record) string {
	names, _ := record["name"].([]any)
	best, bestRank := "", 0
	for _, n := range names {
		n, _ := n.(map[string]any)
		use, _ := n["use"].(string)
		rank := map[string]int{"official": 4, "usual": 3, "": 2, "old": 0}
		r, known := rank[use]
		if !known {
			r = 1
		}
		if text := inWords(n); text != "" && (best == "" || r > bestRank) {
			best, bestRank = text, r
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
