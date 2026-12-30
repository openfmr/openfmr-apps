package medicines

import (
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/openfmr/openfmr-apps/clinic/internal/words"
	"golang.org/x/text/unicode/norm"
)

// concept is what a record says about a substance or a medicine: all its words, and its codes with
// their systems.
type concept struct{ names, codes []string }

func (c *concept) add(codeable any) {
	o := object(codeable)
	if t := text(o, "text"); t != "" {
		c.names = append(c.names, t)
	}
	for _, one := range list(o["coding"]) {
		if t := text(object(one), "display"); t != "" {
			c.names = append(c.names, t)
		}
		if code := text(object(one), "code"); code != "" {
			c.codes = append(c.codes, text(object(one), "system")+"|"+code)
		}
	}
}

// matching returns the allergies that the patient has now and that fit a medicine: with the same
// code, or with words that are alike. It knows no other names of a medicine and no groups of
// medicines, so it misses those, and the screen says so. An allergy without words fits everything,
// because nobody could compare it.
func matching(medicine concept, allergies []Allergy) []Allergy {
	var found []Allergy
	for _, a := range allergies {
		if a.State != "active" {
			continue
		}
		if len(a.is.names) == 0 ||
			slices.ContainsFunc(a.is.codes, func(code string) bool { return slices.Contains(medicine.codes, code) }) ||
			slices.ContainsFunc(a.is.names, func(name string) bool {
				return slices.ContainsFunc(medicine.names, func(other string) bool { return alike(name, other) })
			}) {
			found = append(found, a)
		}
	}
	return found
}

// alike compares two names. It would rather ask once too often: the same word in both is enough,
// also as a part of a longer word, or with one wrong letter.
func alike(a, b string) bool {
	one, other := plain(a), plain(b)
	if len(one) == 0 || len(other) == 0 {
		return false
	}
	if inside(strings.Join(one, " "), strings.Join(other, " ")) {
		return true
	}
	for _, x := range one {
		for _, y := range other {
			if x == y && utf8.RuneCountInString(x) >= 3 && strings.ContainsFunc(x, unicode.IsLetter) || x != y && inside(x, y) || nearly(x, y) {
				return true
			}
		}
	}
	return false
}

// plain cuts a name into words, without accents, capitals and signs.
func plain(name string) []string {
	bare := strings.Map(func(r rune) rune {
		if unicode.Is(unicode.Mn, r) || r == '\u0640' { // marks on letters, and the stroke that makes Arabic words longer
			return -1
		}
		return unicode.ToLower(r)
	}, norm.NFKD.String(name))
	return strings.FieldsFunc(bare, func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsNumber(r) && !unicode.Is(unicode.Mc, r) })
}

// inside reports whether the shorter one is the other, or a part of it that is long enough to mean something.
func inside(a, b string) bool {
	if a == b {
		return strings.ContainsFunc(a, unicode.IsLetter)
	}
	if len(a) > len(b) {
		a, b = b, a
	}
	least := 5
	if strings.ContainsFunc(a, func(r rune) bool {
		return unicode.In(r, unicode.Han, unicode.Hiragana, unicode.Katakana, unicode.Thai, unicode.Lao, unicode.Khmer, unicode.Myanmar)
	}) {
		least = 2 // written without spaces, and in few signs
	}
	return utf8.RuneCountInString(a) >= least && strings.ContainsFunc(a, unicode.IsLetter) && strings.Contains(b, a)
}

// nearly reports whether two long words differ in one letter: a wrong, a missing or an extra one.
func nearly(a, b string) bool {
	x, y := []rune(a), []rune(b)
	if len(x) > len(y) {
		x, y = y, x
	}
	if len(x) < 7 || len(y)-len(x) > 1 {
		return false
	}
	i := 0
	for i < len(x) && x[i] == y[i] {
		i++
	}
	if len(x) == len(y) {
		return slices.Equal(x[min(i+1, len(x)):], y[min(i+1, len(y)):])
	}
	return slices.Equal(x[i:], y[i+1:])
}

// name is what to call a concept: what a person wrote, or the words of a code. It can be empty.
func (c concept) name() string {
	for _, n := range c.names {
		if n = words.Tidy(n); n != "" {
			return n
		}
	}
	return ""
}
