package setups

import (
	"encoding/json"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/openfmr/openfmr-apps/kit/server"
)

// Workflow is how a clinic's visits go. Every visit keeps the version that it started with.
type Workflow struct {
	Types []VisitType `json:"types"`
}

// VisitType is one kind of visit. A hidden one can't be started any more.
type VisitType struct {
	ID     string `json:"id"`
	Names  Words  `json:"names,omitempty"`
	Hidden bool   `json:"hidden,omitempty"`
	Steps  []Step `json:"steps"`
}

// Step is one step of a visit. It is done when something is recorded in each of its parts.
type Step struct {
	ID       string   `json:"id"`
	Names    Words    `json:"names,omitempty"` // without one it is called like its parts
	Parts    []string `json:"parts"`
	Role     string   `json:"role,omitempty"` // who normally does it; it gives and takes no right
	Hidden   bool     `json:"hidden,omitempty"`
	Required bool     `json:"required,omitempty"` // before the visit can be finished
	After    []string `json:"after,omitempty"`    // steps that must be done or skipped first
}

const (
	maxTypes = 20
	maxSteps = 20 // in one kind of visit
	maxName  = 100
)

var (
	visitParts = []string{"vitals", "notes", "diagnoses", "prescriptions"}
	roles      = []string{"staff", "nurse", "doctor", "administrator"} // like clinic/web/src/roles.ts
	stepID     = regexp.MustCompile(`^[a-z0-9-]{1,30}$`)               // two of them and a dot are an id in FHIR
)

func CheckWorkflow(raw json.RawMessage) (any, []server.Field) {
	var w Workflow
	wrong := map[string]bool{}
	if !Read(raw, &w) || len(w.Types) == 0 || len(w.Types) > maxTypes {
		return nil, []server.Field{{Name: "setup", Code: "invalid"}}
	}
	offered, unnamed := 0, 0
	ids := map[string]bool{}
	for i := range w.Types {
		t := &w.Types[i]
		if !stepID.MatchString(t.ID) || ids[t.ID] || !tidyNames(t.Names) {
			wrong["setup"] = true
		}
		ids[t.ID] = true
		if !t.Hidden {
			offered++
			if len(t.Names) == 0 {
				unnamed++
			}
		}
		t.check(wrong)
	}
	if offered == 0 {
		wrong["types"] = true // no visit could be started
	}
	if offered > 1 && unnamed > 0 {
		wrong["names"] = true // nobody could tell them apart
	}
	var fields []server.Field
	for name := range wrong {
		fields = append(fields, server.Field{Name: name, Code: "invalid"})
	}
	slices.SortFunc(fields, func(a, b server.Field) int { return strings.Compare(a.Name, b.Name) })
	return w, fields
}

func (t *VisitType) check(wrong map[string]bool) {
	usable, vitals := false, false
	earlier := map[string]bool{} // by step: whether it is shown
	if len(t.Steps) > maxSteps {
		wrong["setup"] = true
	}
	for i := range t.Steps {
		s := &t.Steps[i]
		_, twice := earlier[s.ID]
		if !stepID.MatchString(s.ID) || twice || !tidyNames(s.Names) || s.Role != "" && !slices.Contains(roles, s.Role) {
			wrong["setup"] = true
		}
		if len(s.Parts) == 0 {
			wrong["parts"] = true // nothing could ever be done in it
		}
		once := map[string]bool{}
		for _, p := range s.Parts {
			if !slices.Contains(visitParts, p) || once[p] || p == "vitals" && vitals {
				wrong["setup"] = true // a visit has one value of each vital sign, so they are in one step
			}
			once[p] = true
			vitals = vitals || p == "vitals"
		}
		if s.Hidden && s.Required {
			wrong["hiddenRequired"] = true
		}
		waits := map[string]bool{}
		for _, id := range s.After {
			// Only steps that come before it, so that no two wait for each other, and that people see.
			if !earlier[id] || waits[id] {
				wrong["after"] = true
			}
			waits[id] = true
		}
		earlier[s.ID] = !s.Hidden
		usable = usable || !s.Hidden
	}
	if !usable {
		wrong["steps"] = true // nothing could be recorded
	}
	if t.confusing() {
		wrong["stepNames"] = true
	}
}

// confusing says whether two steps that people see look alike in some language. Then nobody would
// know whose note they read.
func (t *VisitType) confusing() bool {
	languages := map[string]bool{"": true}
	for _, s := range t.Steps {
		for code := range s.Names {
			languages[code] = true
		}
	}
	for code := range languages {
		seen := map[string]bool{}
		for _, s := range t.Steps {
			called := "name " + strings.ToLower(s.Names.In(code))
			if len(s.Names) == 0 {
				parts := slices.Sorted(slices.Values(s.Parts))
				called = "parts " + strings.Join(parts, " ")
			}
			if !s.Hidden && seen[called] {
				return true
			}
			seen[called] = seen[called] || !s.Hidden
		}
	}
	return false
}

// tidyNames removes the empty ones. It says no if one can't be shown.
func tidyNames(names Words) bool {
	if !names.tidy() {
		return false
	}
	for _, name := range names {
		if utf8.RuneCountInString(name) > maxName {
			return false
		}
	}
	return true
}

// ReadVisitType reads the copy of a kind of visit that a visit keeps, as strictly as a setup.
func ReadVisitType(raw string) (*VisitType, bool) {
	understood, wrong := CheckWorkflow(json.RawMessage(`{"types":[` + raw + `]}`))
	w, _ := understood.(Workflow)
	if len(wrong) > 0 || len(w.Types) != 1 {
		return nil, false
	}
	return &w.Types[0], true
}
