package patients

import (
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/openfmr/openfmr-apps/clinic/internal/forms"
	"github.com/openfmr/openfmr-apps/kit/fhir"
)

// A slot is one thing that the form changes, such as the phone. A record can hold several of
// a kind, and between reading and saving anybody may have changed any of them. So may an
// earlier try of the same form, if its answer got lost.
type slot struct {
	read   string   // what the form showed; "" if there was none
	before []string // all of this kind when the form read them, also the one that was shown
	now    []string // all that are there now, the one to show first
	typed  string
	tried  []string // what earlier tries sent, the newest last
	stale  bool     // the record was saved since the form read it
}

// A decision says what to do with a slot. It never guesses: if somebody else may have
// changed what the person at the form is changing, it asks them.
type decision struct {
	at, to string // change this one into that; without `at` add it, without `to` remove it
	acts   bool   // whether there is anything to do
	ask    bool
	known  bool // everything that is different now came from this form

	// How the form goes on after asking.
	read, typed string
	gone        bool // what the form had read is not there any more, and nothing replaced it
}

func (s slot) decide() decision {
	missing, extra := without(s.before, s.now), without(s.now, s.before)
	d := decision{read: s.read, typed: s.typed, to: s.typed}
	listed := s.read == "" || slices.Contains(s.before, s.read) // if not, the read lacks its lists
	d.known = listed && len(missing) == 0 && len(extra) == 0

	touched, mine, last := s.typed != s.read, "", ""
	for _, v := range s.tried {
		touched = touched || v != s.read
		if v != s.read && slices.Contains(extra, v) {
			mine = v
		}
		last = v
	}
	if !touched { // whatever is there now is right
		d.read = shownOf(s.now)
		d.typed = d.read
		return d
	}
	if !listed {
		return s.unsure()
	}
	there := s.read != "" && !slices.Contains(missing, s.read)
	if there {
		mine = "" // no try arrived, so somebody else wrote it
	}
	others := without(extra, []string{s.typed}) // what is new and not what was typed
	cleared := slices.Contains(s.tried, "")     // an earlier try may have removed what the form read
	// Then a new value replaces nothing, if fewer came than went: what came corrects other ones.
	alone := cleared && s.typed != "" && len(missing) > len(others)
	d.known = len(without(missing, []string{s.read})) == 0 && len(without(extra, []string{mine})) == 0
	switch {
	case there:
		d.at = s.read
	case mine != "":
		d.at, d.read = mine, mine
	case s.typed != "" && slices.Contains(s.now, s.typed) && (s.read == "" || len(others) == 0):
		d.read = s.typed // it is there already, and nothing else may be a correction
		return d
	case len(others) > 0 && !alone: // it may have been corrected, or removed and another one added
		d.read, d.ask = others[0], true
		if cleared && (s.typed == "" || slices.Contains(s.now, s.typed)) {
			// The form may have removed its own one already, and what was typed is there. Then
			// this is another one, and saving again must not take it as well. Whoever wants
			// that changes it again.
			d.typed = d.read
		}
		return d
	default:
		// It is gone, and so is what this form may have put there. Only if the form itself
		// removed it, a new value needs no question.
		d.read, d.gone = "", s.read != "" && !alone // otherwise the form probably removed it itself
		removed := last == "" && (len(s.tried) > 0 || s.read == "")
		d.ask = s.stale && s.typed != "" && !removed
	}
	d.acts = d.at != s.typed
	return d
}

// unsure is for a form that says what it showed but not what else was there. Nobody can tell
// then what was corrected, so it asks, and going on replaces only what the form itself names.
func (s slot) unsure() decision {
	d := decision{read: s.read, typed: s.typed, ask: true}
	switch {
	case slices.Contains(s.now, s.read):
	case s.typed != "" && slices.Contains(s.now, s.typed):
		d.read = s.typed
	default:
		d.read = ""
		for _, v := range s.tried { // the newest that arrived
			if v != "" && slices.Contains(s.now, v) {
				d.read = v
			}
		}
		d.gone = d.read == ""
	}
	return d
}

func shownOf(all []string) string {
	if len(all) == 0 {
		return ""
	}
	return all[0]
}

// without leaves out each of the others once, because the same phone can be there twice.
func without(all, others []string) []string {
	rest := slices.Clone(all)
	for _, o := range others {
		if i := slices.Index(rest, o); i >= 0 {
			rest = slices.Delete(rest, i, i+1)
		}
	}
	return rest
}

// A plan is what one form does to a record.
type plan struct {
	name, birthDate, gender, phone, address decision
}

func (p *plan) all() []*decision {
	return []*decision{&p.name, &p.birthDate, &p.gender, &p.phone, &p.address}
}

func (p *plan) acts() bool {
	return slices.ContainsFunc(p.all(), func(d *decision) bool { return d.acts })
}

// asks reports whether the person must look first. `stale` means that the record was saved
// since the form read it. Only if all of that came from this form, it goes on without asking.
func (p *plan) asks(f Form, stale bool) bool {
	unknown := slices.ContainsFunc(p.all(), func(d *decision) bool { return !d.known })
	return slices.ContainsFunc(p.all(), func(d *decision) bool { return d.ask }) ||
		stale && p.acts() && (len(f.Tried) == 0 || unknown)
}

func decide(record fhir.Record, f Form) plan {
	now, before := reading(record), Reading{}
	if f.Read != nil {
		before = *f.Read
	}
	stale := fhir.Version(record) != f.Version
	if !stale { // nobody saved anything, so the record itself says what was there
		before.Names, before.Phones, before.Addresses = now.Names, now.Phones, now.Addresses
	}
	typed, tried := f.Fields.over(before.Details), []Details{}
	for _, t := range f.Tried {
		tried = append(tried, t.over(before.Details))
	}
	one := func(of func(Details) string, before, now []string, read Details) decision {
		s := slot{read: of(read), before: before, now: now, typed: of(typed), stale: stale}
		for _, t := range tried {
			s.tried = append(s.tried, of(t))
		}
		return s.decide()
	}
	single := func(of func(Details) string) decision {
		return one(of, some(of(before.Details)), some(of(now.Details)), before.Details)
	}
	return plan{
		name:      one(Details.wholeName, keys(before.Names), keys(now.Names), before.Details),
		birthDate: single(func(d Details) string { return d.BirthDate }),
		gender:    single(func(d Details) string { return d.Gender }),
		phone:     one(func(d Details) string { return d.Phone }, before.Phones, now.Phones, before.Details),
		address:   one(func(d Details) string { return d.Address }, before.Addresses, now.Addresses, before.Details),
	}
}

func some(s string) []string {
	if s == "" {
		return nil
	}
	return []string{s}
}

// The two halves of a name change together. No name holds this character.
const between = "\x00"

func (d Details) wholeName() string { return key([2]string{d.GivenName, d.FamilyName}) }

func key(name [2]string) string {
	if name == [2]string{} {
		return ""
	}
	return name[0] + between + name[1]
}

func halves(key string) (given, family string) {
	given, family, _ = strings.Cut(key, between)
	return given, family
}

func keys(names [][2]string) []string {
	var all []string
	for _, n := range names {
		if k := key(n); k != "" {
			all = append(all, k)
		}
	}
	return all
}

// Comparison lets the form go on after somebody else changed the patient: what is saved now
// counts as read, and what was typed stays typed.
type Comparison struct {
	Version string  `json:"version"`
	Read    Reading `json:"read"`
	Typed   Typed   `json:"typed"`
	// Answers are those to the clinic's own questions that are saved now.
	Answers []forms.Answer `json:"answers"`
	// Gone are the fields whose value is not there any more, although others of its kind may be.
	Gone []string `json:"gone"`
}

// Typed is what the form goes on with.
type Typed struct {
	Details
	Answers forms.Values `json:"answers"`
}

// leaves reports whether the form never changed this field, also not in an earlier try.
func (f Form) leaves(of func(Details) string) bool {
	return !slices.ContainsFunc(append([]Fields{f.Fields}, f.Tried...), func(one Fields) bool {
		return of(one.over(f.Read.Details)) != of(f.Read.Details)
	})
}

func compare(record, answers fhir.Record, f Form) Comparison {
	p := decide(record, f)
	c := Comparison{Version: fhir.Version(record), Read: reading(record), Gone: []string{}, Answers: forms.In(answers)}
	given, family := halves(p.name.read)
	typedGiven, typedFamily := halves(p.name.typed)
	if p.name.ask && !p.name.gone && f.Read != nil {
		// Somebody else corrected the name. The half that was left alone follows them.
		givenName := func(d Details) string { return d.GivenName }
		familyName := func(d Details) string { return d.FamilyName }
		if f.leaves(givenName) {
			typedGiven = given
		}
		if f.leaves(familyName) {
			typedFamily = family
		}
	}
	c.Read.Details = Details{given, family, p.birthDate.read, p.gender.read, p.phone.read, p.address.read}
	c.Typed.Details = Details{typedGiven, typedFamily, p.birthDate.typed, p.gender.typed, p.phone.typed, p.address.typed}
	c.Read.Answers, c.Typed.Answers = forms.ValuesIn(answers), forms.ValuesIn(answers)
	sent := f.sent()
	for id, typed := range sent.Typed {
		if !sent.Touched(id) {
			continue
		}
		c.Typed.Answers[id] = typed
		if sent.Read[id] != "" && c.Read.Answers[id] == "" {
			c.Gone = append(c.Gone, id)
		}
	}
	for _, g := range []struct {
		decision
		fields []string
	}{
		{p.name, []string{"givenName", "familyName"}}, {p.birthDate, []string{"birthDate"}},
		{p.gender, []string{"gender"}}, {p.phone, []string{"phone"}}, {p.address, []string{"address"}},
	} {
		if g.gone {
			c.Gone = append(c.Gone, g.fields...)
		}
	}
	return c
}

// rewritten corrects a whole name and keeps its order and titles, such as "Dr" or the family
// name first. It returns "" if it can't tell where the changed part is.
func rewritten(whole, oldGiven, oldFamily, given, family string) string {
	for _, part := range [][2]string{{oldGiven, given}, {oldFamily, family}} {
		if part[0] == part[1] {
			continue
		}
		at := wholeWords(whole, part[0])
		if part[1] == "" || len(at) != 1 {
			return ""
		}
		whole = whole[:at[0]] + part[1] + whole[at[0]+len(part[0]):]
	}
	return whole
}

// wholeWords returns where part stands in text, not counting places inside a longer word.
func wholeWords(text, part string) []int {
	var found []int
	for from := 0; part != ""; {
		i := strings.Index(text[from:], part)
		if i < 0 {
			break
		}
		start := from + i
		end := start + len(part)
		before, _ := utf8.DecodeLastRuneInString(text[:start])
		first, _ := utf8.DecodeRuneInString(part)
		last, _ := utf8.DecodeLastRuneInString(part)
		after, _ := utf8.DecodeRuneInString(text[end:])
		if !(start > 0 && joined(before, first)) && !(end < len(text) && joined(last, after)) {
			found = append(found, start)
		}
		_, size := utf8.DecodeRuneInString(text[start:])
		from = start + size
	}
	return found
}

// joined reports whether two neighbours belong to one word. Some scripts don't put spaces
// between words, so there nobody can tell, and a name that stands there once is taken as found.
func joined(a, b rune) bool {
	inWord := func(r rune) bool {
		return unicode.In(r, unicode.L, unicode.M, unicode.N) || strings.ContainsRune("'’ʼ-‐‑\u200c\u200d", r)
	}
	unspaced := func(r rune) bool {
		return unicode.In(r, unicode.Han, unicode.Hiragana, unicode.Katakana, unicode.Hangul, unicode.Thai, unicode.Lao, unicode.Khmer, unicode.Myanmar)
	}
	return inWord(a) && inWord(b) && !(unspaced(a) && unspaced(b))
}
