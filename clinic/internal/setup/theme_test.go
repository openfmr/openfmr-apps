package setup

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"image"
	"image/color"
	"image/png"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/openfmr/openfmr-apps/kit/fhir"
	"github.com/openfmr/openfmr-apps/kit/server"
	"github.com/openfmr/openfmr-apps/kit/theme"
)

func TestOnlyAReadableLookIsKept(t *testing.T) {
	k := kinds["theme"]
	for raw, part := range map[string]string{
		`{"light":{"accent":"#ffee00"}}`:             "light",
		`{"light":{"accent":"red;} *{display:none"}`: "setup",
		`{"dark":{"text":"x"}}`:                      "dark.text",
		`{"font":"x; } body { display: none"}`:       "font",
		`{"name":"\u202e"}`:                          "name",
		`{"logo":"PHN2Zz48L3N2Zz4="}`:                "logo", // an SVG
		`{"logo":"logo.svg"}`:                        "setup",
		`{"styles":"own.css"}`:                       "setup",
		`{"icon":"x.png"}`:                           "setup",
		`[]`:                                         "setup",
	} {
		_, wrong := k.check([]byte(raw))
		if len(wrong) == 0 || wrong[0].Name != part {
			t.Errorf("%s: got %v", raw, wrong)
		}
	}
	got, err := checked(k, []byte(`{"NAME":"City","Light":{"accent":"#7A1FA2"},"logo":"","corner":0}`))
	if err != nil || string(got) != `{"name":"City","corner":0,"light":{"accent":"#7A1FA2"}}` {
		t.Errorf("kept %s, %v", got, err)
	}
}

func TestTheLargestLogoFits(t *testing.T) {
	var picture bytes.Buffer
	_ = png.Encode(&picture, image.NewPaletted(image.Rect(0, 0, 9, 9), color.Palette{color.White}))
	logo := append(picture.Bytes(), make([]byte, theme.LargestLogo-picture.Len())...)
	raw := `{"name":"City","logo":"` + base64.StdEncoding.EncodeToString(logo) + `"}`
	if _, err := checked(kinds["theme"], []byte(raw)); err != nil {
		t.Error(err)
	}
	if got := string(withoutLogo([]byte(raw))); got != `{"name":"City","logo":""}` {
		t.Errorf("in lists: %.100s", got)
	}
	if got := string(withoutLogo([]byte(`{"name":"City"}`))); strings.Contains(got, "logo") {
		t.Errorf("without a logo: %s", got)
	}
}

// What was right over one theme folder can be hard to read over the next one.
func TestTheThemeFolderCounts(t *testing.T) {
	before := usualLook
	defer func() { usualLook = before }()
	raw := []byte(`{"light":{"accent":"#7a1fa2"}}`)
	usualLook, _ = theme.Default().With(theme.Setup{Light: map[string]string{"accent": "#ffffff", "accentText": "#000000", "surface": "#000000", "page": "#000000", "selected": "#222222", "text": "#ffffff", "muted": "#ffffff", "practice": "#000000", "ok": "#ffffff", "warn": "#ffffff", "bad": "#ffffff"}})
	if usualLook == nil {
		t.Fatal("the folder's look is not usable")
	}
	if _, wrong := checkTheme(raw); len(wrong) == 0 {
		t.Error("a dark violet on black was taken")
	}
}

// Everybody loads the setups in use, and an administrator twenty versions at once.
func TestTheLogoStaysOutOfTheLists(t *testing.T) {
	theme := kinds["theme"]
	s := start(t)
	kinds["theme"] = theme // start took the others away, and puts all back
	delete(kinds, "patient-form")
	var picture bytes.Buffer
	_ = png.Encode(&picture, image.NewPaletted(image.Rect(0, 0, 9, 9), color.Palette{color.White}))
	logo := base64.StdEncoding.EncodeToString(picture.Bytes())
	s.put("Basic/clinic-theme", fhir.Record{"resourceType": "Basic", "id": "clinic-theme",
		"extension": []any{map[string]any{"url": part, "valueString": `{"name":"City","logo":"` + logo + `"}`}}})
	ask := func(f func(*http.Request, server.Session) (any, error)) string {
		r := httptest.NewRequestWithContext(t.Context(), "POST", "/", strings.NewReader("{}"))
		r.SetPathValue("name", "theme")
		answer, err := f(r, server.Session{})
		if err != nil {
			t.Fatal(err)
		}
		text, _ := json.Marshal(answer)
		return string(text)
	}
	for name, f := range map[string]func(*http.Request, server.Session) (any, error){"in use": s.store.inUse, "versions": s.store.versions} {
		if got := ask(f); strings.Contains(got, logo) || !strings.Contains(got, `"name":"City","logo":""`) {
			t.Errorf("%s: %s", name, got)
		}
	}
	if got := ask(s.store.one); !strings.Contains(got, logo) {
		t.Errorf("the editor has no logo: %s", got)
	}
}
