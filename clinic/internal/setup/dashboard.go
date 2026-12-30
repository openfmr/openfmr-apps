package setup

import (
	"encoding/json"
	"slices"
	"unicode/utf8"

	"github.com/openfmr/openfmr-apps/kit/server"
)

func init() {
	kinds["dashboard"] = kind{recordType: "Basic", check: checkDashboard}
}

// The names are those of the contract, and the roles those of clinic/web/src/roles.ts.
var (
	dashboardBlocks = []string{"notice", "find", "unfinished", "today", "appointments", "recent", "numbers", "shortcuts"}
	dashboardRoles  = []string{"staff", "nurse", "doctor", "administrator"}
)

const longestNotice = 1000

type dashboardBlock struct {
	ID       string `json:"id"`
	Required bool   `json:"required,omitempty"`
}

// checkDashboard accepts a setup that leaves out a role; the usual blocks count for that one.
func checkDashboard(raw json.RawMessage) (any, []server.Field) {
	var dashboard struct {
		Roles  map[string][]dashboardBlock `json:"roles"`
		Notice string                      `json:"notice,omitempty"`
	}
	if !read(raw, &dashboard) || len(dashboard.Roles) == 0 {
		return nil, []server.Field{{Name: "setup", Code: "invalid"}}
	}
	var wrong []server.Field
	if utf8.RuneCountInString(dashboard.Notice) > longestNotice {
		wrong = append(wrong, server.Field{Name: "notice", Code: "invalid"})
	}
	for role, blocks := range dashboard.Roles {
		if !slices.Contains(dashboardRoles, role) {
			wrong = append(wrong, server.Field{Name: "setup", Code: "invalid"})
		}
		seen := map[string]bool{}
		for _, b := range blocks {
			if !slices.Contains(dashboardBlocks, b.ID) || seen[b.ID] {
				wrong = append(wrong, server.Field{Name: "setup", Code: "invalid"})
			}
			seen[b.ID] = true
		}
		if !seen["find"] {
			// There is no other list of patients, so this role could open nobody.
			wrong = append(wrong, server.Field{Name: "find", Code: "invalid"})
		}
	}
	return dashboard, wrong
}
