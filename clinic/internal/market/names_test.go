package market

import (
	"os"
	"regexp"
	"testing"
)

// The marketplace tells people which screen to open, so it must call them what this app does.
func TestTheMarketplaceNamesOurScreens(t *testing.T) {
	read := func(name string) string {
		text, err := os.ReadFile("../../../" + name)
		if err != nil {
			t.Fatal(err)
		}
		return string(text)
	}
	words := func(text, key string) string {
		found := regexp.MustCompile(`'` + regexp.QuoteMeta(key) + `': '([^']*)'`).FindStringSubmatch(text) // the first is English
		if found == nil {
			t.Fatalf("no words for %s", key)
		}
		return found[1]
	}
	there := read("market/web/src/text.ts")
	for kind, here := range map[string][2]string{
		"theme":        {"theme/text.ts", "theme.title"},
		"patient-form": {"setup/text.ts", "setup.patientForm"},
		"visit-form":   {"forms/text.ts", "setup.visitForm"},
		"workflow":     {"visits/text.ts", "setup.workflow"},
		"dashboard":    {"dashboard/text.ts", "dashboard.setup"},
	} {
		if a, b := words(there, "place."+kind), words(read("clinic/web/src/"+here[0]), here[1]); a != b {
			t.Errorf("%s is %q there and %q here", kind, a, b)
		}
	}
}
