package staff

import (
	"slices"
	"strings"
)

// Roles are what people do in a clinic, like clinic/web/src/roles.ts.
var Roles = []string{"staff", "nurse", "doctor", "administrator"}

const (
	look = "rs"
	save = "crus" // saving under a chosen id needs both c and u. Nobody may delete.
)

// table is what each role may do with each type of record: the table in docs/tasks/S3-0.md. The
// engine enforces it, so nothing else in the app may decide it again.
var table = []struct {
	kinds                               string
	staff, nurse, doctor, administrator string
}{
	{"Patient", save, save, save, save}, // with the answers to the clinic's own questions about the patient
	{"Appointment Schedule", save, save, save, save},
	{"Encounter", save, save, save, save}, // the engine can't tell starting a visit from changing it
	{"Observation ClinicalImpression Condition QuestionnaireResponse", "", save, save, look},
	{"AllergyIntolerance", look, save, save, look},
	{"MedicationRequest", "", look, save, look},
	{"Practitioner Questionnaire PlanDefinition Basic", look, look, look, save},
}

// Rights returns the scopes of somebody with these roles. They add up. The prefix is "system", or
// "user" for people who log in at a login server. Nobody gets anything for an unknown role.
func Rights(prefix string, roles ...string) string {
	var scopes []string
	for _, row := range table {
		best := ""
		for i, may := range []string{row.staff, row.nurse, row.doctor, row.administrator} {
			if slices.Contains(roles, Roles[i]) && len(may) > len(best) {
				best = may
			}
		}
		for _, kind := range strings.Fields(row.kinds) {
			if best != "" {
				scopes = append(scopes, prefix+"/"+kind+"."+best)
			}
		}
	}
	return strings.Join(scopes, " ")
}
