package theme

import (
	"bytes"
	"encoding/json"
	"fmt"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"maps"
	"math/rand/v2"
	"slices"
	"strings"
	"testing"
)

func pngOf(width, height int) []byte {
	var b bytes.Buffer
	_ = png.Encode(&b, image.NewPaletted(image.Rect(0, 0, width, height), color.Palette{color.White}))
	return b.Bytes()
}

func choose(t *testing.T, raw string) (*Look, []string) {
	t.Helper()
	s, err := ReadSetup([]byte(raw))
	if err != nil {
		t.Fatalf("%s: %v", raw, err)
	}
	return Default().With(s)
}

func TestASetupGoesOverTheFolder(t *testing.T) {
	folder, err := load(`{"name":"Folder","logo":"logo.svg","icon":"icon.svg","fontFile":"f.woff2","styles":"own.css","corner":9,"light":{"accent":"#7a1f3d"}}`, "logo.svg", "icon.svg", "f.woff2", "own.css")
	if err != nil {
		t.Fatal(err)
	}
	logo := pngOf(30, 20)
	l, wrong := folder.With(Setup{Name: "Screen", Logo: logo, Font: "Georgia, serif", Light: map[string]string{"bar": "#123456"}})
	if wrong != nil {
		t.Fatal(wrong)
	}
	css := string(l.CSS)
	for _, want := range []string{"--bar: #123456", "--accent: #7a1f3d", "--corner: 9px", `--font: "Georgia", serif`, "content of own.css"} {
		if !strings.Contains(css, want) {
			t.Errorf("no %q in %s", want, css)
		}
	}
	if f, ok := l.File(l.Logo); !ok || f.Type != "image/png" || !bytes.Equal(f.Content, logo) || l.Name != "Screen" || l.Icon != "icon.svg" {
		t.Errorf("logo %q, name %q", l.Logo, l.Name)
	}
	if folder.Name != "Folder" || folder.Logo != "logo.svg" || l.ID == folder.ID {
		t.Error("the folder's look changed")
	}
	if same, _ := folder.With(Setup{}); same.ID != folder.ID || same.Logo != "logo.svg" {
		t.Error("an empty setup must be the look of the folder")
	}
}

func TestNothingElseGetsIn(t *testing.T) {
	for raw, want := range map[string]string{
		`{"name":"` + strings.Repeat("ع", 81) + `"}`: "name",
		`{"name":"   "}`:                                       "name",
		`{"name":"a\u202eb"}`:                                  "name", // turns the text after it
		`{"name":"a\nb"}`:                                      "name",
		`{"font":"x; } body { display: none"}`:                 "font",
		`{"font":"a\"; } * { color: red"}`:                     "font",
		`{"font":"url(https://example.org/f)"}`:                "font",
		`{"font":"` + strings.Repeat("a, ", 70) + `serif"}`:    "font", // everybody would load it
		`{"font":"` + strings.Repeat("a", 201) + `"}`:          "font",
		`{"name":"\u2800\u2800"}`:                              "name", // Braille without dots
		`{"name":"\u3164"}`:                                    "name", // a letter that nobody sees
		`{"name":"\ufe0f\u034f"}`:                              "name",
		`{"name":"-"}`:                                         "name",
		`{"font":"a/*"}`:                                       "font",
		`{"light":{"accent":"red; } body { display: none }"}}`: "light.accent",
		`{"light":{"accent":"#0b5c66 "}}`:                      "light.accent",
		`{"light":{"accent":"#0b5c66\n"}}`:                     "light.accent",
		`{"light":{"accent":"#fff"}}`:                          "light.accent",
		`{"dark":{"accent":null}}`:                             "dark.accent",
		`{"light":{"x; } * { color: red":"#000000"}}`:          "light",
		`{"light":{"accent":"#ffee00"}}`:                       "light",
		`{"mode":"night"}`:                                     "mode",
		`{"density":"x; }"}`:                                   "density",
		`{"navigation":"bottom"}`:                              "navigation",
		`{"textSize":0}`:                                       "textSize",
		`{"textSize":1000}`:                                    "textSize",
		`{"corner":-1}`:                                        "corner",
	} {
		if l, wrong := choose(t, raw); l != nil || !slices.Contains(wrong, want) {
			t.Errorf("%s: got %v", raw, wrong)
		}
		s, _ := ReadSetup([]byte(raw))
		if a := Default().Advise(s); len(a.Wrong)+len(a.Unreadable) == 0 || strings.ContainsAny(a.Font, ";{}") {
			t.Errorf("%s: advice %v", raw, a)
		}
	}
	for _, raw := range []string{`{"styles":"own.css"}`, `{"icon":"x.svg"}`, `{"fontFile":"f.woff2"}`, `{"logo":"logo.svg"}`, `{"logo":"../../etc/passwd"}`, `{} {}`, `[]`, `"x"`, ``, `{"corner":1.5}`} {
		if _, err := ReadSetup([]byte(raw)); err == nil {
			t.Errorf("%s was taken", raw)
		}
	}
	if _, wrong := choose(t, `{"name":"می‌خواهم क्‍ष"}`); wrong != nil {
		t.Error("a name in Persian or Hindi was refused")
	}
}

// Nothing is worked out for colours that can't all be meant.
func TestTooManyColours(t *testing.T) {
	many := map[string]string{"one too many": "x"}
	for name := range light {
		many[name] = "x"
	}
	if _, wrong := Default().With(Setup{Light: many}); !slices.Equal(wrong, []string{"light"}) {
		t.Errorf("got %v", wrong)
	}
	if a := Default().Advise(Setup{Dark: many}); !slices.Equal(a.Wrong, []string{"dark"}) || len(a.Unreadable)+len(a.Better) != 0 {
		t.Errorf("got %+v", a)
	}
}

func TestOnlyRealPictures(t *testing.T) {
	var jpg bytes.Buffer
	_ = jpeg.Encode(&jpg, image.NewGray(image.Rect(0, 0, 8, 8)), nil)
	webp := func(kind, rest string) []byte {
		return append([]byte("RIFF\x40\x00\x00\x00WEBP"+kind+"\x00\x00\x00\x00"+rest), make([]byte, 20)...)
	}
	small := webp("VP8L", "\x2f\x07\xc0\x01\x00") // 8 by 8
	for name, c := range map[string]struct {
		content []byte
		kind    string
	}{
		"png":            {pngOf(8, 8), "image/png"},
		"jpeg":           {jpg.Bytes(), "image/jpeg"},
		"webp":           {small, "image/webp"},
		"webp, simple":   {webp("VP8 ", "\x00\x00\x00\x9d\x01\x2a\x08\x00\x08\x00"), "image/webp"},
		"webp, extended": {webp("VP8X", "\x00\x00\x00\x00\x07\x00\x00\x07\x00\x00"), "image/webp"},
		"huge webp":      {webp("VP8X", "\x00\x00\x00\x00\xff\xff\xff\xff\xff\xff"), ""},
		"broken webp":    {webp("VP8L", "\x00\x00"), ""},
		"short webp":     {small[:18], ""},
		"huge png":       {pngOf(5000, 1), ""},
		"large file":     {append(pngOf(8, 8), make([]byte, LargestLogo)...), ""},
		"svg":            {[]byte(`<svg xmlns="http://www.w3.org/2000/svg"><script>alert(1)</script></svg>`), ""},
		"html":           {[]byte(`<!doctype html><script>alert(1)</script>`), ""},
		"gif":            {[]byte("GIF89a\x08\x00\x08\x00\x00\x00\x00"), ""},
		"only a name":    {[]byte("\x89PNG\r\n\x1a\n<script>alert(1)</script>"), ""},
		"text":           {[]byte("logo"), ""},
	} {
		kind, err := picture(c.content)
		if kind != c.kind || (err == nil) != (c.kind != "") {
			t.Errorf("%s: got %q, %v", name, kind, err)
		}
		if _, wrong := Default().With(Setup{Logo: c.content}); slices.Contains(wrong, "logo") != (c.kind == "") {
			t.Errorf("%s: as a logo: %v", name, wrong)
		}
	}
}

func TestANearColourIsSuggested(t *testing.T) {
	a := Default().Advise(Setup{Light: map[string]string{"accent": "#ffee00"}})
	if len(a.Unreadable) == 0 || a.Unreadable[0].Mode != "light" || len(a.Better["light"]) != 1 || len(a.Better["dark"]) != 0 {
		t.Fatalf("got %+v", a)
	}
	c := a.Better["light"]["accent"]
	if c[5:] != "00" || c[1:3] < "50" { // still a yellow, and no darker than it must be
		t.Errorf("not near: %s", c)
	}
	if _, wrong := Default().With(Setup{Light: a.Better["light"]}); wrong != nil {
		t.Errorf("%s does not work: %v", c, wrong)
	}
	if fine := Default().Advise(Setup{Light: map[string]string{"accent": "#7A1FA2"}}); len(fine.Better)+len(fine.Unreadable)+len(fine.Wrong) != 0 {
		t.Errorf("got %+v", fine)
	}
	if text, _ := json.Marshal(Default().Advise(Setup{})); !strings.Contains(string(text), `"wrong":[],"unreadable":[],"better":{}`) {
		t.Errorf("got %s", text)
	}
}

func TestEdgesAreSeenOnThePageToo(t *testing.T) {
	a := Default().Advise(Setup{Light: map[string]string{"edge": "#8a959a", "page": "#e0e4e6"}})
	if len(a.Unreadable) != 1 || a.Unreadable[0].Over != "edge" || a.Unreadable[0].Under != "page" || len(a.Better["light"]) == 0 {
		t.Errorf("got %+v", a)
	}
}

// Whatever somebody chooses, the suggestions together can be read.
func TestSuggestionsAlwaysWork(t *testing.T) {
	names := slices.Sorted(maps.Keys(light))
	random := rand.New(rand.NewPCG(1, 2))
	for range 100 {
		chosen := map[string]string{}
		for range 1 + random.IntN(len(names)) {
			chosen[names[random.IntN(len(names))]] = fmt.Sprintf("#%06x", random.IntN(1<<24))
		}
		for mode, s := range map[string]Setup{"light": {Light: chosen}, "dark": {Dark: chosen}} {
			better := maps.Clone(chosen)
			maps.Copy(better, Default().Advise(s).Better[mode])
			s = Setup{Light: better}
			if mode == "dark" {
				s = Setup{Dark: better}
			}
			if _, wrong := Default().With(s); wrong != nil {
				t.Fatalf("%s %v became %v, still wrong: %v", mode, chosen, better, wrong)
			}
		}
	}
}
