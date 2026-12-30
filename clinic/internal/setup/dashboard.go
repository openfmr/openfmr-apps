package setup

func init() {
	kinds["dashboard"] = kind{recordType: "Basic", check: checkDashboard, own: []string{"notice"}}
}
