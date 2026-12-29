package setup

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestCheckDashboard(t *testing.T) {
	good := []string{
		`{"roles":{"staff":[{"id":"find"}]}}`,
		`{"roles":{"nurse":[{"id":"notice","required":true},{"id":"find"},{"id":"unfinished"}],"doctor":[{"id":"numbers"},{"id":"find"}]},"notice":"Closed on Friday"}`,
		`{"roles":{"staff":[{"id":"find"}]},"notice":"` + strings.Repeat("é", longestNotice) + `"}`,
	}
	for _, setup := range good {
		understood, wrong := checkDashboard(json.RawMessage(setup))
		if len(wrong) > 0 {
			t.Errorf("%.90s: refused with %v", setup, wrong)
			continue
		}
		if kept, _ := json.Marshal(understood); !same(kept, reordered(t, setup)) {
			t.Errorf("%.90s: kept as %.90s", setup, kept)
		}
	}
	bad := map[string]string{
		`{`:            "setup",
		`null`:         "setup",
		`{}`:           "setup",
		`{"roles":{}}`: "setup",
		`{"roles":[]}`: "setup",
		`{"roles":{"staff":[{"id":"find"}]},"colour":"red"}`:                                          "setup",
		`{"roles":{"cook":[{"id":"find"}]}}`:                                                          "setup",
		`{"roles":{"staff":[{"id":"find"},{"id":"weather"}]}}`:                                        "setup",
		`{"roles":{"staff":[{"id":"find"},{"id":"find"}]}}`:                                           "setup",
		`{"roles":{"staff":[{"id":"find","patient":"p1"}]}}`:                                          "setup",
		`{"roles":{"staff":[]}}`:                                                                      "find",
		`{"roles":{"staff":null}}`:                                                                    "find",
		`{"roles":{"staff":[{"id":"find"}],"nurse":[{"id":"today"}]}}`:                                "find",
		`{"roles":{"staff":[{"id":"find"}]},"notice":"` + strings.Repeat("x", longestNotice+1) + `"}`: "notice",
	}
	for setup, want := range bad {
		if _, wrong := checkDashboard(json.RawMessage(setup)); len(wrong) == 0 || wrong[0].Name != want {
			t.Errorf("%.90s: got %v, want %s", setup, wrong, want)
		}
	}
}

// reordered writes the roles in the order in which Go writes them.
func reordered(t *testing.T, setup string) json.RawMessage {
	var parts struct {
		Roles  map[string]json.RawMessage `json:"roles"`
		Notice string                     `json:"notice,omitempty"`
	}
	if err := json.Unmarshal([]byte(setup), &parts); err != nil {
		t.Fatal(err)
	}
	text, _ := json.Marshal(parts)
	return text
}
