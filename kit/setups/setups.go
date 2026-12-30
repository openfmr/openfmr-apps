// Package setups checks what a clinic can set up: its forms, visits, start pages and look. The
// clinic app checks what it saves with it, and the marketplace what people send in.
package setups

import (
	"bytes"
	"encoding/json"
	"io"

	"github.com/openfmr/openfmr-apps/kit/server"
	"github.com/openfmr/openfmr-apps/kit/theme"
)

// MaxSize is how long a setup may be.
const MaxSize = 200 << 10

// Read refuses parts that this version of the app doesn't know, because they could matter.
func Read(raw json.RawMessage, into any) bool {
	d := json.NewDecoder(bytes.NewReader(raw))
	d.DisallowUnknownFields()
	return d.Decode(into) == nil && d.Decode(new(json.RawMessage)) == io.EOF
}

// Write writes a checked setup. Not with json.Marshal, which writes "&" as six characters.
func Write(understood any) (json.RawMessage, error) {
	var text bytes.Buffer
	e := json.NewEncoder(&text)
	e.SetEscapeHTML(false)
	err := e.Encode(understood)
	return json.RawMessage(bytes.TrimSpace(text.Bytes())), err
}

// CheckTheme checks a look over the one that counts without it.
func CheckTheme(usual *theme.Look, raw json.RawMessage) (any, []server.Field) {
	s, err := theme.ReadSetup(raw)
	if err != nil {
		return nil, []server.Field{{Name: "setup", Code: "invalid"}}
	}
	_, parts := usual.With(s)
	var wrong []server.Field
	for _, name := range parts {
		wrong = append(wrong, server.Field{Name: name, Code: "invalid"})
	}
	return s, wrong
}

// Shared are the kinds of setup that one clinic can give to another. The opening hours are not,
// because they say who works there.
var Shared = []string{"theme", "patient-form", "visit-form", "workflow", "dashboard"}

// Share checks a setup that is meant for any clinic, and returns it as this program understood it.
// It must not hold what belongs to one clinic: its name, its logo or its notice.
func Share(kind string, raw json.RawMessage) (json.RawMessage, []server.Field) {
	check, known := map[string]func(json.RawMessage) (any, []server.Field){
		"theme":        func(raw json.RawMessage) (any, []server.Field) { return CheckTheme(theme.Default(), raw) },
		"patient-form": CheckPatientForm,
		"visit-form":   CheckVisitForm,
		"workflow":     CheckWorkflow,
		"dashboard":    CheckDashboard,
	}[kind]
	if !known || len(raw) > MaxSize {
		return nil, []server.Field{{Name: "setup", Code: "invalid"}}
	}
	understood, wrong := check(raw)
	if len(wrong) > 0 {
		return nil, wrong
	}
	var own struct {
		Name, Notice string
		Logo         []byte
	}
	_ = json.Unmarshal(raw, &own)
	if own.Name != "" || own.Notice != "" || len(own.Logo) > 0 {
		return nil, []server.Field{{Name: "own", Code: "invalid"}}
	}
	text, err := Write(understood)
	if err != nil || len(text) > MaxSize {
		return nil, []server.Field{{Name: "setup", Code: "invalid"}}
	}
	return text, nil
}
