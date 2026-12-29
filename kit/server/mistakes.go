package server

import (
	"errors"
	"net/http"
	"regexp"
	"strings"

	"github.com/openfmr/openfmr-apps/kit/fhir"
)

// Mistakes turns the engine's list of problems in a record into problems next to the fields
// of a form. The map leads from a place in the record to the name of a field:
//
//	return nil, server.Mistakes(err, map[string]string{"Patient.birthDate": "birthDate"})
//
// A place also covers everything inside it. "Patient.name" covers "Patient.name[0].family",
// unless that has a line of its own. A problem that fits no field gets an empty name, so that
// it is never hidden. Any other error comes back unchanged.
func Mistakes(err error, fields map[string]string) error {
	var refused *fhir.Refused
	if !errors.As(err, &refused) || refused.Status != http.StatusUnprocessableEntity {
		return err
	}
	problem := &Problem{Status: http.StatusUnprocessableEntity, Code: "invalid"}
	seen := map[string]bool{}
	for _, issue := range refused.Issues {
		places := issue.Expression
		if len(places) == 0 {
			places = []string{""}
		}
		for _, place := range places {
			name := fieldFor(place, fields)
			if !seen[name] {
				seen[name] = true
				problem.Fields = append(problem.Fields, Field{Name: name, Code: "invalid"})
			}
		}
	}
	return problem
}

var index = regexp.MustCompile(`\[\d+\]`)

func fieldFor(place string, fields map[string]string) string {
	for place != "" {
		if name, ok := fields[place]; ok {
			return name
		}
		if name, ok := fields[index.ReplaceAllString(place, "")]; ok {
			return name
		}
		end := strings.LastIndexByte(place, '.')
		if end < 0 {
			break
		}
		place = place[:end]
	}
	return ""
}
