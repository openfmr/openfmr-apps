package setups

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestShare(t *testing.T) {
	for _, c := range []struct{ kind, setup, wrong string }{
		{"theme", `{"mode":"dark","textSize":115}`, ""},
		{"theme", `{"name":"One clinic"}`, "own"},
		{"theme", `{"NAME":"One clinic"}`, "own"},
		{"theme", `{"light":{"text":"#ffffff"}}`, "*"},
		{"theme", `{"css":"body{}"}`, "*"},
		{"theme", `{} {}`, "*"},
		{"theme", ``, "*"},
		{"theme", `{"font":"` + strings.Repeat("x", MaxSize) + `"}`, "*"},
		{"patient-form", `{"fields":[{"id":"givenName"},{"id":"familyName"},{"id":"phone"},{"id":"birthDate"},{"id":"gender"},{"id":"address"}]}`, ""},
		{"patient-form", `{"fields":[{"id":"givenName","hidden":true},{"id":"familyName","hidden":true}]}`, "*"},
		{"workflow", `{"types":[{"id":"visit","steps":[{"id":"all","parts":["notes"]}]}]}`, ""},
		{"workflow", `{"types":[]}`, "*"},
		{"appointments", `{}`, "*"},
		{"", `{}`, "*"},
	} {
		got, wrong := Share(c.kind, json.RawMessage(c.setup))
		switch {
		case c.wrong == "" && (len(wrong) > 0 || !json.Valid(got)):
			t.Errorf("%s %s is refused: %v", c.kind, c.setup, wrong)
		case c.wrong != "" && (len(wrong) == 0 || got != nil || c.wrong != "*" && wrong[0].Name != c.wrong):
			t.Errorf("%s %.60s: %s %v, not %s", c.kind, c.setup, got, wrong, c.wrong)
		}
	}
}
