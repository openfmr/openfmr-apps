package theme

import (
	"strings"
	"testing"
	"testing/fstest"
)

func load(json string, files ...string) (*Look, error) {
	folder := fstest.MapFS{"theme.json": {Data: []byte(json)}, "secret.txt": {Data: []byte("x")}}
	for _, f := range files {
		folder[f] = &fstest.MapFile{Data: []byte("content of " + f)}
	}
	return Load(folder)
}

func TestTheDefaultIsReadable(t *testing.T) {
	if css := string(Default().CSS); !strings.Contains(css, "--accent: #0b5c66") || !strings.Contains(css, "--corner: 3px") {
		t.Errorf("got %s", css)
	}
}

func TestAThemeChangesWhatItNames(t *testing.T) {
	l, err := load(`{"name":"عيادة المدينة","logo":"logo.svg","fontFile":"f.woff2","styles":"own.css","mode":"dark","density":"compact",
		"navigation":"top","corner":0,"textSize":110,"light":{"accent":"#7A1FA2"}}`, "logo.svg", "f.woff2", "own.css")
	if err != nil {
		t.Fatal(err)
	}
	css := string(l.CSS)
	for _, want := range []string{"--accent: #7a1fa2", "--corner: 0px", "--text-size: 110%", "clinic-font, system-ui", "url(/theme/f.woff2)"} {
		if !strings.Contains(css, want) {
			t.Errorf("no %q in %s", want, css)
		}
	}
	if !strings.HasSuffix(css, "content of own.css") {
		t.Error("the clinic's own styles must come last, so that they win")
	}
	if f, ok := l.File("logo.svg"); !ok || f.Type != "image/svg+xml" {
		t.Error("no logo")
	}
	for _, name := range []string{"secret.txt", "theme.json", "own.css", "../logo.svg"} {
		if _, ok := l.File(name); ok {
			t.Errorf("%s is served", name)
		}
	}
}

func TestFontNamesAreQuoted(t *testing.T) {
	l, err := load(`{"font":"3Dfont, Noto Sans Devanagari, serif"}`)
	if err != nil || !strings.Contains(string(l.CSS), `--font: "3Dfont", "Noto Sans Devanagari", serif;`) {
		t.Errorf("got %v", err)
	}
}

func TestMistakesAreExplained(t *testing.T) {
	for json, want := range map[string]string{
		`{"light":{"accent":"#ffee00"}}`:       "accent (#ffee00) is hard to see",
		`{"dark":{"text":"#222222"}}`:          "in dark, text",
		`{"light":{"akcent":"#000000"}}`:       `no colour named "akcent"`,
		`{"light":{"accent":"red;} body{}"}}`:  "must look like",
		`{"font":"x; } body { display: none"}`: "font must be names",
		`{"font":"a,,b"}`:                      "font must be names",
		`{"light":{"selected":"#9db8bc"}}`:     "accent (#0b5c66) is hard to see on selected",
		`{"logo":"../../etc/passwd"}`:          "file in the same folder",
		`{"logo":"missing.png"}`:               "no missing.png",
		`{"density":"tiny"}`:                   "density must be one of",
		`{"corner":99}`:                        "corner must be",
		`{"textSize":10}`:                      "textSize must be",
		`{"colour":"x"}`:                       "unknown field",
		`{} {}`:                                "after the last",
	} {
		if _, err := load(json); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: got %v", json, err)
		}
	}
}
