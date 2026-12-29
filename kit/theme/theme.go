// Package theme gives an app the look that a clinic chose: name, logo, colours, fonts,
// sizes, corners and layout. A theme is a folder with a theme.json, so changing it needs no
// programming and no new build.
package theme

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"maps"
	"math"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// Theme is the content of theme.json. Everything is optional.
type Theme struct {
	Name       string            `json:"name,omitempty"`       // shown instead of the app's name
	Logo       string            `json:"logo,omitempty"`       // a picture in the folder
	Mode       string            `json:"mode,omitempty"`       // light, dark or system
	Density    string            `json:"density,omitempty"`    // compact, normal or roomy
	Navigation string            `json:"navigation,omitempty"` // side or top
	Font       string            `json:"font,omitempty"`       // names of fonts, in order
	Icon       string            `json:"icon,omitempty"`       // a square picture for the browser's tab
	FontFile   string            `json:"fontFile,omitempty"`   // a woff2 in the folder, used first
	TextSize   int               `json:"textSize,omitempty"`   // in percent of what the browser uses
	Corner     *int              `json:"corner,omitempty"`     // in pixels
	Light      map[string]string `json:"light,omitempty"`      // colours, such as "accent": "#0b5c66"
	Dark       map[string]string `json:"dark,omitempty"`
	Styles     string            `json:"styles,omitempty"` // a css file in the folder, for anything else
}

// The colours, and what each is for.
var light = map[string]string{
	"page": "#eef0f1", "surface": "#ffffff", "text": "#1c2225", "muted": "#525c61",
	"line": "#cbd1d4", "edge": "#7b868b", "accent": "#0b5c66", "accentText": "#ffffff",
	"bar": "#1f3338", "barText": "#ffffff", "selected": "#dcebed",
	"ok": "#1c6b3c", "warn": "#7a4d00", "bad": "#a3151a", "practice": "#fff0c2",
}
var dark = map[string]string{
	"page": "#14191b", "surface": "#1d2427", "text": "#e8ecee", "muted": "#a9b4b9",
	"line": "#3a4549", "edge": "#7f8c92", "accent": "#7cc4cd", "accentText": "#0c2024",
	"bar": "#0d1214", "barText": "#e8ecee", "selected": "#23393d",
	"ok": "#7fcf9c", "warn": "#e8bd6a", "bad": "#ff9d99", "practice": "#4a3a10",
}

// Text and what it stands on must differ enough for people with weak sight (WCAG 2.2 AA).
var readable = []struct {
	over, under string
	least       float64
}{
	{"text", "page", 4.5}, {"text", "surface", 4.5}, {"text", "selected", 4.5}, {"text", "practice", 4.5},
	{"muted", "page", 4.5}, {"muted", "surface", 4.5}, {"accent", "surface", 4.5}, {"accent", "page", 4.5},
	{"accent", "selected", 4.5}, {"muted", "selected", 4.5}, {"ok", "selected", 4.5}, {"warn", "selected", 4.5}, {"bad", "selected", 4.5},
	{"accentText", "accent", 4.5}, {"barText", "bar", 4.5},
	{"ok", "surface", 4.5}, {"warn", "surface", 4.5}, {"bad", "surface", 4.5}, {"edge", "surface", 3},
}

// Look is a theme that was checked and is ready to serve.
type Look struct {
	Theme
	CSS   []byte
	files map[string]File
}

// File is a picture or font of a theme.
type File struct {
	Type    string
	Content []byte
}

// File returns a file that the theme uses. Others in its folder are never served.
func (l *Look) File(name string) (File, bool) {
	f, ok := l.files[name]
	return f, ok
}

// Default is the look of an app without a theme.
func Default() *Look {
	l, err := build(Theme{}, nil)
	if err != nil {
		panic(err)
	}
	return l
}

// Load reads and checks a theme. Its errors say what to change, in plain words.
func Load(folder fs.FS) (*Look, error) {
	content, err := fs.ReadFile(folder, "theme.json")
	if err != nil {
		return nil, errors.New("the theme folder has no theme.json")
	}
	d := json.NewDecoder(bytes.NewReader(content))
	d.DisallowUnknownFields()
	var t Theme
	if err := d.Decode(&t); err != nil {
		return nil, fmt.Errorf("theme.json: %w", err)
	}
	if _, err := d.Token(); err != io.EOF {
		return nil, errors.New("theme.json: there is something after the last }")
	}
	return build(t, folder)
}

var types = map[string]string{".svg": "image/svg+xml", ".png": "image/png", ".webp": "image/webp", ".jpg": "image/jpeg", ".woff2": "font/woff2"}

var (
	colour   = regexp.MustCompile(`^#[0-9a-fA-F]{6}$`)
	fontList = regexp.MustCompile(`^[\p{L}\p{N} _-]{1,200}$`)
	fileName = regexp.MustCompile(`^[A-Za-z0-9_-][A-Za-z0-9._-]*$`)
)

func build(t Theme, folder fs.FS) (*Look, error) {
	l := &Look{files: map[string]File{}}
	t.Mode, t.Density, t.Navigation = or(t.Mode, "light"), or(t.Density, "normal"), or(t.Navigation, "side")
	for _, c := range []struct {
		name, value string
		allowed     []string
	}{{"mode", t.Mode, []string{"light", "dark", "system"}}, {"density", t.Density, []string{"compact", "normal", "roomy"}}, {"navigation", t.Navigation, []string{"side", "top"}}} {
		if !slices.Contains(c.allowed, c.value) {
			return nil, fmt.Errorf("theme.json: %s must be one of: %s", c.name, strings.Join(c.allowed, ", "))
		}
	}
	if t.TextSize == 0 {
		t.TextSize = 94
	}
	if t.TextSize < 80 || t.TextSize > 150 {
		return nil, errors.New("theme.json: textSize must be from 80 to 150")
	}
	corner := 3
	if t.Corner != nil {
		corner = *t.Corner
	}
	if corner < 0 || corner > 24 {
		return nil, errors.New("theme.json: corner must be from 0 to 24")
	}
	t.Corner = &corner
	t.Font = or(t.Font, "system-ui, sans-serif")
	fonts, fontErr := fontNames(t.Font)
	if fontErr != nil {
		return nil, fontErr
	}
	var err error
	if t.Light, err = colours("light", light, t.Light); err != nil {
		return nil, err
	}
	if t.Dark, err = colours("dark", dark, t.Dark); err != nil {
		return nil, err
	}

	var own []byte
	for _, f := range []struct {
		field, name string
		endings     []string
		max         int
	}{{"logo", t.Logo, []string{".svg", ".png", ".webp", ".jpg"}, 200 << 10}, {"icon", t.Icon, []string{".svg", ".png"}, 100 << 10}, {"fontFile", t.FontFile, []string{".woff2"}, 1 << 20}, {"styles", t.Styles, []string{".css"}, 200 << 10}} {
		if f.name == "" {
			continue
		}
		ending := path.Ext(f.name)
		if !fileName.MatchString(f.name) || !slices.Contains(f.endings, ending) {
			return nil, fmt.Errorf("theme.json: %s must be the name of a file in the same folder, ending in %s", f.field, strings.Join(f.endings, " or "))
		}
		if folder == nil {
			return nil, fmt.Errorf("theme.json: %s needs a folder", f.field)
		}
		content, err := fs.ReadFile(folder, f.name)
		if err != nil {
			return nil, fmt.Errorf("the theme folder has no %s", f.name)
		}
		if len(content) > f.max {
			return nil, fmt.Errorf("%s is too large: at most %d KB", f.name, f.max>>10)
		}
		if f.field == "styles" {
			own = content
		} else {
			l.files[f.name] = File{types[ending], content}
		}
	}
	l.Theme = t
	l.CSS = append(css(t, fonts, corner), own...)
	return l, nil
}

// Names that CSS knows must stand without quotation marks, and all others need them.
var generic = []string{"serif", "sans-serif", "monospace", "cursive", "fantasy", "system-ui", "ui-serif", "ui-sans-serif", "ui-monospace", "ui-rounded"}

func fontNames(list string) (string, error) {
	names := strings.Split(list, ",")
	for i, name := range names {
		name = strings.TrimSpace(name)
		if name == "" || !fontList.MatchString(name) {
			return "", errors.New("theme.json: font must be names of fonts with commas between them, without quotation marks")
		}
		if !slices.Contains(generic, name) {
			name = strconv.Quote(name)
		}
		names[i] = name
	}
	return strings.Join(names, ", "), nil
}

func or(value, otherwise string) string {
	if value == "" {
		return otherwise
	}
	return value
}

func colours(mode string, base, chosen map[string]string) (map[string]string, error) {
	all := maps.Clone(base)
	for _, name := range slices.Sorted(maps.Keys(chosen)) {
		if _, known := base[name]; !known {
			return nil, fmt.Errorf("theme.json: %s has no colour named %q; the names are: %s", mode, name, strings.Join(slices.Sorted(maps.Keys(base)), ", "))
		}
		if !colour.MatchString(chosen[name]) {
			return nil, fmt.Errorf("theme.json: %s in %s must look like #0b5c66", name, mode)
		}
		all[name] = strings.ToLower(chosen[name])
	}
	for _, r := range readable {
		if got := contrast(all[r.over], all[r.under]); got < r.least {
			return nil, fmt.Errorf("theme.json: in %s, %s (%s) is hard to see on %s (%s): the contrast is %.1f and must be at least %.1f",
				mode, r.over, all[r.over], r.under, all[r.under], math.Floor(got*10)/10, r.least)
		}
	}
	return all, nil
}

// contrast is the ratio that WCAG defines, from 1 to 21.
func contrast(a, b string) float64 {
	x, y := luminance(a), luminance(b)
	return (max(x, y) + 0.05) / (min(x, y) + 0.05)
}

func luminance(c string) float64 {
	part := func(i int) float64 {
		n, _ := strconv.ParseUint(c[i:i+2], 16, 8)
		v := float64(n) / 255
		if v <= 0.04045 {
			return v / 12.92
		}
		return math.Pow((v+0.055)/1.055, 2.4)
	}
	return 0.2126*part(1) + 0.7152*part(3) + 0.0722*part(5)
}

var densities = map[string]string{
	"compact": "--control: 1.875rem; --gap: .5rem; --cell: .25rem .625rem; --pad: .75rem",
	"normal":  "--control: 2.25rem; --gap: .75rem; --cell: .4375rem .75rem; --pad: 1rem",
	"roomy":   "--control: 2.75rem; --gap: 1rem; --cell: .6875rem .875rem; --pad: 1.375rem",
}

// css writes the variables that kit.css uses. The data- attributes are what one user chose
// for their own screen; they win over the clinic's choice.
func css(t Theme, font string, corner int) []byte {
	var b bytes.Buffer
	palette := func(scheme string, c map[string]string) string {
		s := "color-scheme: " + scheme
		for _, name := range slices.Sorted(maps.Keys(c)) {
			s += "; --" + name + ": " + c[name]
		}
		return s
	}
	lightSet, darkSet := palette("light", t.Light), palette("dark", t.Dark)
	if t.FontFile != "" {
		fmt.Fprintf(&b, "@font-face { font-family: clinic-font; src: url(/theme/%s) format(\"woff2\"); font-weight: 100 900; font-display: swap }\n", t.FontFile)
		font = "clinic-font, " + font
	}
	fmt.Fprintf(&b, ":root { --font: %s; --text-size: %d%%; --corner: %dpx; --small: .875rem; --title: 1.25rem; --menu: 13rem; --logo: 1.75rem; %s; %s }\n", font, t.TextSize, corner, densities[t.Density], lightSet)
	switch t.Mode {
	case "dark":
		fmt.Fprintf(&b, ":root { %s }\n", darkSet)
	case "system":
		fmt.Fprintf(&b, "@media (prefers-color-scheme: dark) { :root { %s } }\n", darkSet)
	}
	fmt.Fprintf(&b, ":root[data-mode=light] { %s }\n:root[data-mode=dark] { %s }\n", lightSet, darkSet)
	fmt.Fprintf(&b, ":root[data-mode=system] { %s }\n@media (prefers-color-scheme: dark) { :root[data-mode=system] { %s } }\n", lightSet, darkSet)
	for _, d := range slices.Sorted(maps.Keys(densities)) {
		fmt.Fprintf(&b, ":root[data-density=%s] { %s }\n", d, densities[d])
	}
	// Fingers need more room than a mouse, whatever the spacing is.
	b.WriteString("@media (pointer: coarse) { :root:root { --control: 2.75rem } }\n")
	return b.Bytes()
}
