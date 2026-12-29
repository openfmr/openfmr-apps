package server

import (
	"errors"
	"reflect"
	"testing"

	"github.com/openfmr/openfmr-apps/kit/fhir"
)

func TestMistakes(t *testing.T) {
	fields := map[string]string{"Patient.birthDate": "birthDate", "Patient.name": "name", "Patient.name.family": "familyName", "Patient.telecom[1]": "phone"}
	for place, want := range map[string]string{
		"Patient.birthDate":         "birthDate",
		"Patient.name[0].family":    "familyName",
		"Patient.name[0].given[1]":  "name",
		"Patient.telecom[1].system": "phone",
		"Patient.telecom[0].system": "",
		"Patient":                   "",
	} {
		err := Mistakes(&fhir.Refused{Status: 422, Issues: []fhir.Issue{{Diagnostics: "Asha", Expression: []string{place}}}}, fields)
		var problem *Problem
		if !errors.As(err, &problem) || problem.Code != "invalid" || !reflect.DeepEqual(problem.Fields, []Field{{want, "invalid"}}) {
			t.Errorf("%s: got %+v", place, err)
		}
	}
	for _, other := range []error{nil, fhir.ErrChanged, &fhir.Refused{Status: 403}} {
		if got := Mistakes(other, fields); got != other {
			t.Errorf("%v became %v", other, got)
		}
	}
}
