package setup

import (
	"encoding/json"
	"strings"

	"github.com/openfmr/openfmr-apps/kit/fhir"
)

func init() {
	kinds["workflow"] = kind{recordType: "PlanDefinition", check: checkWorkflow, describe: describeWorkflow}
}

// describeWorkflow tells other programs about the steps, as the actions of a plan.
func describeWorkflow(record fhir.Record, setup json.RawMessage) {
	var w Workflow
	if json.Unmarshal(setup, &w) != nil {
		return
	}
	types := []any{}
	for _, t := range w.Types {
		if t.Hidden {
			continue
		}
		steps := []any{}
		for _, s := range t.Steps {
			if s.Hidden {
				continue
			}
			step := titled(s.Names, strings.Join(s.Parts, ", "))
			step["id"], step["requiredBehavior"] = t.ID+"."+s.ID, "could"
			if s.Required {
				step["requiredBehavior"] = "must-unless-documented"
			}
			waits := []any{}
			for _, id := range s.After {
				waits = append(waits, map[string]any{"actionId": t.ID + "." + id, "relationship": "after-end"})
			}
			if len(waits) > 0 {
				step["relatedAction"] = waits
			}
			steps = append(steps, step)
		}
		kind := titled(t.Names, t.ID)
		kind["id"], kind["action"] = t.ID, steps
		types = append(types, kind)
	}
	record["title"] = "Visits"
	record["action"] = types
}

func titled(names Words, otherwise string) map[string]any {
	titled := map[string]any{"title": otherwise}
	if len(names) > 0 {
		names.Put(titled, "title")
	}
	return titled
}
