package setup

import (
	"encoding/json"

	"github.com/openfmr/openfmr-apps/kit/server"
	"github.com/openfmr/openfmr-apps/kit/theme"
)

func init() {
	kinds["theme"] = kind{recordType: "Basic", check: checkTheme, brief: withoutLogo}
}

// The look of the theme folder. What can be read depends on it, because a setup goes over it.
var usualLook = theme.Default()

// ShowTheme lets the app show the clinic's look to everybody. Call it before Register.
func ShowTheme(app *server.App) {
	usualLook = app.UsualLook()
	OnUse("theme", func(u Used) { app.ShowLook(u.Setup) })
}

func checkTheme(raw json.RawMessage) (any, []server.Field) {
	s, err := theme.ReadSetup(raw)
	if err != nil {
		return nil, []server.Field{{Name: "setup", Code: "invalid"}}
	}
	_, parts := usualLook.With(s)
	var wrong []server.Field
	for _, name := range parts {
		wrong = append(wrong, server.Field{Name: name, Code: "invalid"})
	}
	return s, wrong
}

// withoutLogo says only that there is a logo. In use, it has an address of its own.
func withoutLogo(raw json.RawMessage) json.RawMessage {
	s, err := theme.ReadSetup(raw)
	if err != nil {
		return raw
	}
	short := struct {
		theme.Setup
		Logo *string `json:"logo,omitempty"`
	}{Setup: s}
	if len(s.Logo) > 0 {
		short.Logo = new(string)
	}
	b, err := json.Marshal(short)
	if err != nil {
		return raw
	}
	return b
}
