package theme

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"maps"
	"slices"
	"strings"
	"unicode"
)

// Setup is what a clinic chose on screen. It goes over the look of the theme folder, and names
// only what differs from it. It can't bring styles or files of its own, except a logo.
type Setup struct {
	Name       string            `json:"name,omitempty"`
	Logo       []byte            `json:"logo,omitempty"` // the picture itself, in base64
	Mode       string            `json:"mode,omitempty"`
	Density    string            `json:"density,omitempty"`
	Navigation string            `json:"navigation,omitempty"`
	Font       string            `json:"font,omitempty"`
	TextSize   *int              `json:"textSize,omitempty"`
	Corner     *int              `json:"corner,omitempty"`
	Light      map[string]string `json:"light,omitempty"`
	Dark       map[string]string `json:"dark,omitempty"`
}

const longestName = 80

// ReadSetup refuses parts that this version doesn't know, such as styles.
func ReadSetup(raw []byte) (Setup, error) {
	d := json.NewDecoder(bytes.NewReader(raw))
	d.DisallowUnknownFields()
	var s Setup
	if d.Decode(&s) != nil || d.Decode(new(json.RawMessage)) != io.EOF {
		return Setup{}, errors.New("this is not the setup of a look")
	}
	return s, nil
}

// With returns the look with a clinic's setup over it, or else the names of what is wrong, such
// as "logo", "light.accent", or "light" if its colours are hard to read.
func (l *Look) With(s Setup) (*Look, []string) {
	t, wrong := l.over(s)
	next := &Look{files: maps.Clone(l.files), own: l.own}
	if len(s.Logo) > 0 {
		kind, err := picture(s.Logo)
		if err != nil {
			wrong = append(wrong, "logo")
		}
		// Browsers keep pictures for a while, so another picture gets another name.
		sum := sha256.Sum256(s.Logo)
		t.Logo = "logo-" + hex.EncodeToString(sum[:8])
		next.files[t.Logo] = File{kind, s.Logo}
	}
	if len(wrong) > 0 {
		return nil, wrong
	}
	next.finish(t)
	return next, nil
}

func (l *Look) over(s Setup) (Theme, []string) {
	t := l.Theme
	t.Name, t.Mode, t.Density, t.Navigation = or(s.Name, t.Name), or(s.Mode, t.Mode), or(s.Density, t.Density), or(s.Navigation, t.Navigation)
	if s.Font != "" {
		t.Font, t.FontFile = s.Font, "" // the folder's own font would come first
	}
	if s.Corner != nil {
		t.Corner = s.Corner
	}
	if s.TextSize != nil {
		t.TextSize = *s.TextSize
	}
	t.Light, t.Dark = s.Light, s.Dark
	t, found := complete(t, l.Light, l.Dark)
	var wrong []string
	if s.TextSize != nil && *s.TextSize == 0 { // which complete takes for "not chosen"
		wrong = append(wrong, "textSize")
	}
	if s.Name != "" && !showable(s.Name) {
		wrong = append(wrong, "name")
	}
	for _, m := range found {
		if !slices.Contains(wrong, m.field) {
			wrong = append(wrong, m.field)
		}
	}
	return t, wrong
}

// showable refuses names that nobody would see, or that could turn the text around them.
func showable(name string) bool {
	visible := func(r rune) bool {
		return (unicode.IsLetter(r) || unicode.IsNumber(r)) && !unicode.Is(unicode.Other_Default_Ignorable_Code_Point, r)
	}
	if len([]rune(name)) > longestName || !strings.ContainsFunc(name, visible) {
		return false
	}
	return !strings.ContainsFunc(name, func(r rune) bool {
		joins := r == '\u200c' || r == '\u200d' // several scripts need these
		return unicode.IsControl(r) || r == '\u2028' || r == '\u2029' || unicode.Is(unicode.Cf, r) && !joins
	})
}

// Advice is what a screen shows while somebody changes the look.
type Advice struct {
	Usual      Theme        `json:"usual"` // what counts for whatever the setup leaves open
	Font       string       `json:"font"`  // the chosen fonts as styles need them, or the usual ones
	Wrong      []string     `json:"wrong"` // names of parts that can't be used
	Unreadable []Unreadable `json:"unreadable"`
	// Better has colours near the chosen ones. With all of them, everything can be read.
	Better map[string]map[string]string `json:"better"`
}

// Unreadable is a colour that is hard to see on another one.
type Unreadable struct {
	Mode     string  `json:"mode"`
	Over     string  `json:"over"`
	Under    string  `json:"under"`
	Contrast float64 `json:"contrast"`
	Least    float64 `json:"least"`
}

// Advise says what is wrong with a setup, and what would be better.
func (l *Look) Advise(s Setup) Advice {
	t, wrong := l.over(s)
	a := Advice{Usual: l.Theme, Wrong: []string{}, Unreadable: []Unreadable{}, Better: map[string]map[string]string{}}
	a.Usual.Icon, a.Usual.FontFile, a.Usual.Styles = "", "", ""
	for _, name := range wrong {
		if name != "light" && name != "dark" { // their colours are in Unreadable
			a.Wrong = append(a.Wrong, name)
		}
	}
	var ok bool
	if a.Font, ok = fontNames(t.Font); !ok {
		a.Font, _ = fontNames(l.Font)
	}
	for _, m := range []struct {
		mode                 string
		base, chosen, result map[string]string
	}{{"light", l.Light, s.Light, t.Light}, {"dark", l.Dark, s.Dark, t.Dark}} {
		for name := range m.chosen {
			if _, known := m.base[name]; !known {
				a.Wrong = append(a.Wrong, m.mode)
				break
			}
		}
		for _, r := range readable {
			if got := contrast(m.result[r.over], m.result[r.under]); got < r.least {
				a.Unreadable = append(a.Unreadable, Unreadable{m.mode, r.over, r.under, floor(got), r.least})
			}
		}
		if better := repair(m.base, m.result); len(better) > 0 {
			a.Better[m.mode] = better
		}
	}
	return a
}

// repair returns the colours to change, and to what, so that everything can be read. The base is
// readable already, and only colours that differ from it are changed.
func repair(base, chosen map[string]string) map[string]string {
	var names []string
	for _, name := range slices.Sorted(maps.Keys(base)) {
		if base[name] != chosen[name] {
			names = append(names, name)
		}
	}
	// First change as few as possible, each time the one that needs the least.
	now := maps.Clone(chosen)
	for {
		best, to, least := "", "", 256
		for _, name := range names {
			if fits(now, name, now[name]) {
				continue
			}
			if c, steps := near(now, name, now[name]); steps < least {
				best, to, least = name, c, steps
			}
		}
		if best == "" {
			break
		}
		now[best] = to
	}
	if !slices.ContainsFunc(names, func(name string) bool { return !fits(now, name, now[name]) }) {
		return changes(chosen, now)
	}
	// The chosen colours don't go together. So start from the usual ones and take over one
	// after the other, as near as it can be. That always ends well.
	now = maps.Clone(base)
	for _, name := range names {
		if c, steps := near(now, name, chosen[name]); steps < 256 {
			now[name] = c
		}
	}
	return changes(chosen, now)
}

func changes(from, to map[string]string) map[string]string {
	changed := map[string]string{}
	for name, c := range to {
		if from[name] != c {
			changed[name] = c
		}
	}
	return changed
}

// near finds the closest darker or lighter colour that can be read, and how far away it is, or 256.
func near(palette map[string]string, name, from string) (string, int) {
	for step := range 256 {
		for _, end := range []int{0, 255} {
			if c := mix(from, end, step); fits(palette, name, c) {
				return c, step
			}
		}
	}
	return from, 256
}

// fits says whether everything can be read if one colour is c.
func fits(palette map[string]string, name, c string) bool {
	for _, r := range readable {
		over, under := palette[r.over], palette[r.under]
		if r.over == name {
			over = c
		}
		if r.under == name {
			under = c
		}
		if (r.over == name || r.under == name) && contrast(over, under) < r.least {
			return false
		}
	}
	return true
}
