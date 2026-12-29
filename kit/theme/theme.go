// Package theme gives an app the look that a clinic chose: name, logo, colours, fonts,
// sizes, corners and layout. A theme is a folder with a theme.json, so changing it needs no
// programming and no new build. What a clinic chose on screen, a Setup, goes over it.
package theme

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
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
	"unicode/utf8"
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

// Text and what it stands on must differ enough for people with weak sight (WCAG 2.2 AA), and
// so must the edges of fields and buttons, which stand on panels and on the page itself.
var readable = []struct {
	over, under string
	least       float64
}{
	{"text", "page", 4.5}, {"text", "surface", 4.5}, {"text", "selected", 4.5}, {"text", "practice", 4.5},
	{"muted", "page", 4.5}, {"muted", "surface", 4.5}, {"accent", "surface", 4.5}, {"accent", "page", 4.5},
	{"accent", "selected", 4.5}, {"muted", "selected", 4.5}, {"ok", "selected", 4.5}, {"warn", "selected", 4.5}, {"bad", "selected", 4.5},
	{"accentText", "accent", 4.5}, {"barText", "bar", 4.5},
	{"ok", "surface", 4.5}, {"warn", "surface", 4.5}, {"bad", "surface", 4.5}, {"edge", "surface", 3}, {"edge", "page", 3},
	{"ok", "page", 4.5}, {"warn", "page", 4.5}, {"bad", "page", 4.5},
}

// Look is a theme that was checked and is ready to serve.
type Look struct {
	Theme
	CSS   []byte
	ID    string // changes whenever CSS does
	files map[string]File
	own   []byte // the css of the theme folder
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
	t, wrong := complete(t, light, dark)
	if len(wrong) > 0 {
		return nil, errors.New("theme.json: " + wrong[0].text)
	}
	l := &Look{files: map[string]File{}}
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
			l.own = content
		} else {
			l.files[f.name] = File{types[ending], content}
		}
	}
	l.finish(t)
	return l, nil
}

// finish writes the styles for a theme that was checked.
func (l *Look) finish(t Theme) {
	l.Theme = t
	l.CSS = append(css(t), l.own...)
	sum := sha256.Sum256(l.CSS)
	l.ID = hex.EncodeToString(sum[:8])
}

// mistake is a part of a theme that can't be used, such as "corner" or "light.accent".
type mistake struct{ field, text string }

// complete fills in what a theme leaves open, and returns everything that is wrong with it.
// Colours that it doesn't name come from the two palettes.
func complete(t Theme, lightBase, darkBase map[string]string) (Theme, []mistake) {
	var wrong []mistake
	refuse := func(field, text string, values ...any) {
		wrong = append(wrong, mistake{field, fmt.Sprintf(text, values...)})
	}
	t.Mode, t.Density, t.Navigation = or(t.Mode, "light"), or(t.Density, "normal"), or(t.Navigation, "side")
	for _, c := range []struct {
		name, value string
		allowed     []string
	}{{"mode", t.Mode, []string{"light", "dark", "system"}}, {"density", t.Density, []string{"compact", "normal", "roomy"}}, {"navigation", t.Navigation, []string{"side", "top"}}} {
		if !slices.Contains(c.allowed, c.value) {
			refuse(c.name, "%s must be one of: %s", c.name, strings.Join(c.allowed, ", "))
		}
	}
	if t.TextSize == 0 {
		t.TextSize = 94
	}
	if t.TextSize < 80 || t.TextSize > 150 {
		refuse("textSize", "textSize must be from 80 to 150")
	}
	corner := 3
	if t.Corner != nil {
		corner = *t.Corner
	}
	if corner < 0 || corner > 24 {
		refuse("corner", "corner must be from 0 to 24")
	}
	t.Corner = &corner
	t.Font = or(t.Font, "system-ui, sans-serif")
	if _, ok := fontNames(t.Font); !ok {
		refuse("font", "font must be names of fonts with commas between them, without quotation marks, and at most 200 characters")
	}
	t.Light = colours("light", lightBase, t.Light, refuse)
	t.Dark = colours("dark", darkBase, t.Dark, refuse)
	return t, wrong
}

// Names that CSS knows must stand without quotation marks, and all others need them.
var generic = []string{"serif", "sans-serif", "monospace", "cursive", "fantasy", "system-ui", "ui-serif", "ui-sans-serif", "ui-monospace", "ui-rounded"}

const longestFonts = 200 // for the whole list, because everybody loads it

func fontNames(list string) (string, bool) {
	if utf8.RuneCountInString(list) > longestFonts {
		return "", false
	}
	names := strings.Split(list, ",")
	for i, name := range names {
		name = strings.TrimSpace(name)
		if name == "" || !fontList.MatchString(name) {
			return "", false
		}
		if !slices.Contains(generic, name) {
			name = strconv.Quote(name)
		}
		names[i] = name
	}
	return strings.Join(names, ", "), true
}

func or(value, otherwise string) string {
	if value == "" {
		return otherwise
	}
	return value
}

func colours(mode string, base, chosen map[string]string, refuse func(field, text string, values ...any)) map[string]string {
	all := maps.Clone(base)
	if len(chosen) > len(base) {
		refuse(mode, "%s has more colours than there are", mode)
		return all
	}
	for _, name := range slices.Sorted(maps.Keys(chosen)) {
		if _, known := base[name]; !known {
			refuse(mode, "%s has no colour named %q; the names are: %s", mode, name, strings.Join(slices.Sorted(maps.Keys(base)), ", "))
		} else if !colour.MatchString(chosen[name]) {
			refuse(mode+"."+name, "%s in %s must look like #0b5c66", name, mode)
		} else {
			all[name] = strings.ToLower(chosen[name])
		}
	}
	for _, r := range readable {
		if got := contrast(all[r.over], all[r.under]); got < r.least {
			refuse(mode, "in %s, %s (%s) is hard to see on %s (%s): the contrast is %.1f and must be at least %.1f",
				mode, r.over, all[r.over], r.under, all[r.under], floor(got), r.least)
		}
	}
	return all
}

// floor cuts after one digit, so that 4.46 never looks like enough.
func floor(contrast float64) float64 { return math.Floor(contrast*10) / 10 }

// contrast is the ratio that WCAG defines, from 1 to 21.
func contrast(a, b string) float64 {
	x, y := luminance(a), luminance(b)
	return (max(x, y) + 0.05) / (min(x, y) + 0.05)
}

// How much light each of the 256 steps of red, green or blue gives.
var brightness = func() (all [256]float64) {
	for i := range all {
		v := float64(i) / 255
		if v <= 0.04045 {
			all[i] = v / 12.92
		} else {
			all[i] = math.Pow((v+0.055)/1.055, 2.4)
		}
	}
	return all
}()

func luminance(c string) float64 {
	n, _ := strconv.ParseUint(c[1:], 16, 32)
	return 0.2126*brightness[n>>16&255] + 0.7152*brightness[n>>8&255] + 0.0722*brightness[n&255]
}

// mix goes from a colour towards black (0) or white (255), in 255 steps.
func mix(c string, end, step int) string {
	n, _ := strconv.ParseInt(c[1:], 16, 32)
	part := func(shift int) int {
		v := int(n >> shift & 255)
		return v + (end-v)*step/255
	}
	return fmt.Sprintf("#%02x%02x%02x", part(16), part(8), part(0))
}

// The sides of table cells also shrink with the window, or large text would not fit a phone.
var densities = map[string]string{
	"compact": "--control: 1.875rem; --gap: .5rem; --cell: .25rem .625rem; --pad: .75rem",
	"normal":  "--control: 2.25rem; --gap: .75rem; --cell: .4375rem min(.75rem, 3vw); --pad: 1rem",
	"roomy":   "--control: 2.75rem; --gap: 1rem; --cell: .6875rem min(.875rem, 3vw); --pad: 1.375rem",
}

// css writes the variables that kit.css uses. The data- attributes are what one user chose
// for their own screen; they win over the clinic's choice.
func css(t Theme) []byte {
	var b bytes.Buffer
	font, _ := fontNames(t.Font)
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
	fmt.Fprintf(&b, ":root { --font: %s; --text-size: %d%%; --corner: %dpx; --small: .875rem; --title: 1.25rem; --menu: 13rem; --logo: 1.75rem; %s; %s }\n", font, t.TextSize, *t.Corner, densities[t.Density], lightSet)
	switch t.Mode {
	case "dark":
		fmt.Fprintf(&b, ":root { %s }\n", darkSet)
	case "system":
		fmt.Fprintf(&b, "@media (prefers-color-scheme: dark) { :root { %s } }\n", darkSet)
	}
	fmt.Fprintf(&b, ":root[data-mode=light] { %s }\n:root[data-mode=dark] { %s }\n", lightSet, darkSet)
	fmt.Fprintf(&b, ":root[data-mode=system] { %s }\n@media (prefers-color-scheme: dark) { :root[data-mode=system] { %s } }\n", lightSet, darkSet)
	for _, d := range slices.Sorted(maps.Keys(densities)) {
		fmt.Fprintf(&b, ":root[data-density=%s], .look-preview[data-density=%s] { %s }\n", d, d, densities[d])
	}
	// The screen that changes the look stays readable with a font that has only signs.
	b.WriteString(":root[data-usual-font] { --font: system-ui, sans-serif }\n")
	// Fingers need more room than a mouse, whatever the spacing is.
	b.WriteString("@media (pointer: coarse) { :root:root { --control: 2.75rem } }\n")
	return b.Bytes()
}
