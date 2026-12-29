package patients

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"math"
	"net/http"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/openfmr/openfmr-apps/clinic/internal/forms"
	"github.com/openfmr/openfmr-apps/clinic/internal/words"
	"github.com/openfmr/openfmr-apps/kit/fhir"
	"github.com/openfmr/openfmr-apps/kit/server"
)

// Details is what the form shows and changes. A record can hold much more.
type Details struct {
	GivenName  string `json:"givenName,omitempty"`
	FamilyName string `json:"familyName,omitempty"`
	BirthDate  string `json:"birthDate,omitempty"`
	Gender     string `json:"gender,omitempty"`
	Phone      string `json:"phone,omitempty"`
	Address    string `json:"address,omitempty"`
}

// Fields are the fields of the form. An absent one is nil.
type Fields struct {
	GivenName  *string `json:"givenName"`
	FamilyName *string `json:"familyName"`
	BirthDate  *string `json:"birthDate"`
	Gender     *string `json:"gender"`
	Phone      *string `json:"phone"`
	Address    *string `json:"address"`
	// Answers are those to the clinic's own questions. The package forms looks after them.
	Answers forms.Values `json:"answers"`
}

// over returns the details with the fields filled in over them.
func (f Fields) over(d Details) Details {
	for _, field := range []struct {
		to    *string
		from  *string
		clean func(string) string
	}{
		{&d.GivenName, f.GivenName, words.Tidy}, {&d.FamilyName, f.FamilyName, words.Tidy}, {&d.BirthDate, f.BirthDate, strings.TrimSpace},
		{&d.Gender, f.Gender, strings.TrimSpace}, {&d.Phone, f.Phone, words.Tidy}, {&d.Address, f.Address, words.Lines},
	} {
		if field.from != nil {
			*field.to = field.clean(*field.from)
		}
	}
	return d
}

// Reading is what the form knew before anybody typed: what it showed, and everything else of
// the same kinds. The form sends it back as it got it. Only with all of them the server can
// tell a phone that was corrected from another phone that was there all the time.
type Reading struct {
	Details
	Names     [][2]string `json:"names,omitempty"` // given and family name
	Phones    []string    `json:"phones,omitempty"`
	Addresses []string    `json:"addresses,omitempty"`

	Answers forms.Values `json:"answers,omitempty"`
}

// Form is what the screens send. A clinic can leave fields out of its form, so an absent
// one means "leave it as it is", and an empty one means "remove it".
type Form struct {
	Version string `json:"version"` // absent when registering, like Read
	Fields
	Read *Reading `json:"read"`
	// Tried are earlier tries of this form whose answers got lost, the oldest first.
	Tried []Fields `json:"tried"`
	// Form is the version of the clinic's form that the screen showed. Absent if it is not known.
	Form *string `json:"form"`
}

// Patient is one patient, for their own screen.
type Patient struct {
	ID       string `json:"id"`
	Version  string `json:"version"`
	Name     string `json:"name"`
	Inactive bool   `json:"inactive,omitempty"`
	Deceased bool   `json:"deceased,omitempty"`
	Details
	Read    Reading        `json:"read"`
	Answers []forms.Answer `json:"answers"`
}

// places leads from a problem that the engine found to a field of the form.
var places = map[string]string{
	"Patient.name":        "givenName",
	"Patient.name.family": "familyName",
	"Patient.birthDate":   "birthDate",
	"Patient.gender":      "gender",
	"Patient.telecom":     "phone",
	"Patient.address":     "address",
}

func patient(record fhir.Record, before earlier) Patient {
	answers := forms.Of(record, before.answers)
	r := reading(record)
	r.Answers = forms.ValuesIn(answers)
	p := Patient{Answers: forms.In(answers), Version: fhir.Version(record), Name: Name(record), Details: r.Details, Read: r}
	p.ID = text(record, "id")
	p.Inactive, p.Deceased = inactive(record), deceased(record)
	return p
}

func inactive(record fhir.Record) bool { return record["active"] == false }

func deceased(record fhir.Record) bool {
	return record["deceasedBoolean"] == true || text(record, "deceasedDateTime") != ""
}

func reading(record fhir.Record) Reading {
	r := Reading{Details: Details{BirthDate: text(record, "birthDate"), Gender: text(record, "gender")}}
	for _, n := range names(record) {
		given, family := nameParts(n)
		r.Names = append(r.Names, [2]string{given, family})
	}
	for _, p := range phones(record) {
		r.Phones = append(r.Phones, phoneNumber(p))
	}
	for _, a := range addresses(record) {
		r.Addresses = append(r.Addresses, addressText(a))
	}
	if len(r.Names) > 0 {
		r.GivenName, r.FamilyName = r.Names[0][0], r.Names[0][1]
	}
	r.Phone, r.Address = shownOf(r.Phones), shownOf(r.Addresses)
	return r
}

// register saves a new patient under the id that the form chose. If an earlier try arrived
// although its answer got lost, it goes on from there.
func register(ctx context.Context, engine *fhir.Client, token, id string, f Form, answer answering) (fhir.Record, error) {
	if err := check(f); err != nil {
		return nil, err
	}
	record := fhir.Record{"resourceType": "Patient"}
	p := decide(record, Form{Fields: f.Fields})
	p.apply(record)
	if _, err := answer(record); err != nil {
		return nil, err
	}
	wanted := reading(record).Details
	saved, err := engine.CreateAs(ctx, token, id, record)
	if err != nil {
		return nil, err
	}
	if len(f.Tried) == 0 && reading(saved).Details != wanted {
		return nil, fhir.ErrChanged // the id is taken, and the form knows nothing of that
	}
	return finish(ctx, engine, token, saved, f, answer)
}

// update changes the record that was read, and nothing in it that the form didn't change.
func update(ctx context.Context, engine *fhir.Client, token, id string, f Form, answer answering) (fhir.Record, error) {
	if err := check(f); err != nil {
		return nil, err
	}
	record, err := engine.Read(ctx, token, "Patient", id)
	if err != nil {
		return nil, err
	}
	return finish(ctx, engine, token, record, f, answer)
}

// answering writes the answers of the form into a patient that is still to be saved, and reports
// whether there was anything to write.
type answering func(fhir.Record) (bool, error)

// finish does what is left to do of a form. If an earlier try did it all, it saves nothing.
func finish(ctx context.Context, engine *fhir.Client, token string, record fhir.Record, f Form, answer answering) (fhir.Record, error) {
	for again := false; ; again = true {
		p := decide(record, f)
		if p.asks(f, fhir.Version(record) != f.Version) {
			return nil, fhir.ErrChanged
		}
		answered, err := answer(record)
		if err != nil {
			return nil, err
		}
		if !p.acts() && !answered {
			return record, nil
		}
		p.apply(record)
		saved, err := engine.Update(ctx, token, record)
		if again || !errors.Is(err, fhir.ErrChanged) {
			return saved, err
		}
		// Something was saved in this very moment, maybe an earlier try of this form.
		if record, err = engine.Read(ctx, token, "Patient", text(record, "id")); err != nil {
			return nil, err
		}
	}
}

// check looks only at what was changed, so that an odd old value never stops another correction.
func check(f Form) error {
	problem := &server.Problem{Status: http.StatusUnprocessableEntity, Code: "invalid"}
	if f.Version != "" && f.Read == nil {
		return &server.Problem{Status: http.StatusBadRequest, Code: "bad_request"}
	}
	var was Details
	if f.Read != nil {
		was = f.Read.Details
	}
	is := f.Fields.over(was)
	wrong := func(field string) {
		problem.Fields = append(problem.Fields, server.Field{Name: field, Code: "invalid"})
	}
	if is.wholeName() == "" && (f.Version == "" || was.wholeName() != "") {
		wrong("givenName")
	}
	if is.BirthDate != was.BirthDate && is.BirthDate != "" && !possibleBirth(is.BirthDate, time.Now()) {
		wrong("birthDate")
	}
	for _, field := range []struct {
		name, was, is string
		most          int
	}{
		{"givenName", was.GivenName, is.GivenName, 200},
		{"familyName", was.FamilyName, is.FamilyName, 200},
		{"phone", was.Phone, is.Phone, 200},
		{"address", was.Address, is.Address, 1000},
	} {
		if field.was != field.is && utf8.RuneCountInString(field.is) > field.most {
			wrong(field.name)
		}
	}
	if len(problem.Fields) > 0 {
		return problem
	}
	return nil
}

// apply carries out a plan. Remarks about an old value, such as when it ended, go with it.
func (p *plan) apply(record fhir.Record) {
	if p.name.acts {
		n := find(names(record), func(n map[string]any) string { return key(pair(nameParts(n))) }, p.name.at)
		if n == nil {
			n = add(record, "name", map[string]any{})
		}
		given, family := halves(p.name.to)
		changeName(n, given, family)
	}
	for field, d := range map[string]decision{"birthDate": p.birthDate, "gender": p.gender} {
		if d.acts {
			drop(record, field)
			put(record, field, d.to)
		}
	}
	if p.phone.acts {
		one := find(phones(record), phoneNumber, p.phone.at)
		switch {
		case p.phone.to == "":
			remove(record, "telecom", one)
		case one == nil:
			add(record, "telecom", map[string]any{"system": "phone", "value": p.phone.to})
		default:
			for _, about := range []string{"value", "period", "extension"} {
				drop(one, about)
			}
			one["value"] = p.phone.to
		}
	}
	if p.address.acts {
		one := find(addresses(record), addressText, p.address.at)
		switch {
		case p.address.to == "":
			remove(record, "address", one)
		case one == nil:
			add(record, "address", map[string]any{"text": p.address.to})
		default:
			// The old street, city or place on a map would contradict the new text.
			for _, about := range append([]string{"text", "period", "extension"}, addressParts...) {
				drop(one, about)
			}
			one["text"] = p.address.to
		}
	}
}

func pair(a, b string) [2]string { return [2]string{a, b} }

// find returns the first one whose words are these.
func find(among []map[string]any, words func(map[string]any) string, wanted string) map[string]any {
	for _, one := range among {
		if wanted != "" && words(one) == wanted {
			return one
		}
	}
	return nil
}

// possibleBirth accepts a year, a month or a day that exists. A year far in the past or in
// the future usually comes from another calendar, and would be a wrong age for ever.
func possibleBirth(date string, now time.Time) bool {
	layout, ok := map[int]string{4: "2006", 7: "2006-01", 10: time.DateOnly}[len(date)]
	if !ok {
		return false
	}
	if _, err := time.Parse(layout, date); err != nil {
		return false
	}
	// It may already be tomorrow where the clinic is.
	return date >= "1850" && date <= now.UTC().AddDate(0, 0, 1).Format(layout)
}

// nameParts returns the two halves of a name. One that was only written down as a whole
// counts as the given name, because nobody but its owner knows where to cut it.
func nameParts(n map[string]any) (given, family string) {
	given, family = words.Tidy(strings.Join(texts(n, "given"), " ")), words.Tidy(text(n, "family"))
	if given == "" && family == "" {
		given = words.Tidy(text(n, "text"))
	}
	return given, family
}

func changeName(n map[string]any, given, family string) {
	oldGiven, oldFamily := nameParts(n)
	drop(n, "period")
	if family == "" && text(n, "family") == "" && len(texts(n, "given")) == 0 && text(n, "text") != "" {
		drop(n, "text")
		n["text"] = given // still nobody knows where to cut it
		return
	}
	whole := rewritten(words.Tidy(text(n, "text")), oldGiven, oldFamily, given, family)
	drop(n, "text") // if it can't be corrected, it would go on showing the old name
	put(n, "text", whole)
	if oldFamily != family {
		drop(n, "family")
		put(n, "family", family)
	}
	if oldGiven == given && len(texts(n, "given")) > 0 {
		return
	}
	// Remarks about the single given names are in a list of their own, in the same order.
	words, remarks := []any{}, []any{}
	old, _ := n["given"].([]any)
	oldRemarks, _ := n["_given"].([]any)
	kept := false
	for _, word := range strings.Fields(given) {
		var remark any
		if i := slices.Index(old, any(word)); i >= 0 && i < len(oldRemarks) {
			remark = oldRemarks[i]
		}
		words, remarks = append(words, word), append(remarks, remark)
		kept = kept || remark != nil
	}
	drop(n, "given")
	if len(words) > 0 {
		n["given"] = words
	}
	if kept {
		n["_given"] = remarks
	}
}

// current reports whether a name, phone or address is in use today.
func current(m map[string]any) bool {
	period, _ := m["period"].(map[string]any)
	// Dates can be only a year or a month, so compare as much as is known.
	today := func(date string) string { return time.Now().Format(time.DateOnly)[:min(len(date), 10)] }
	start, end := text(period, "start"), text(period, "end")
	ended := end != "" && end[:min(len(end), 10)] < today(end)
	begun := start == "" || start[:min(len(start), 10)] <= today(start)
	return text(m, "use") != "old" && begun && !ended
}

// phones returns the phones in use, the preferred one first.
func phones(record fhir.Record) []map[string]any {
	var found []map[string]any
	for _, t := range list(record, "telecom") {
		if text(t, "system") == "phone" && phoneNumber(t) != "" && current(t) {
			found = append(found, t)
		}
	}
	rank := func(t map[string]any) int {
		if n, err := strconv.Atoi(fmt.Sprint(t["rank"])); err == nil {
			return n
		}
		return math.MaxInt
	}
	slices.SortStableFunc(found, func(a, b map[string]any) int { return cmp.Compare(rank(a), rank(b)) })
	return found
}

func phoneNumber(t map[string]any) string { return words.Tidy(text(t, "value")) }

func addresses(record fhir.Record) []map[string]any {
	var found []map[string]any
	for _, a := range list(record, "address") {
		if addressText(a) != "" && current(a) {
			found = append(found, a)
		}
	}
	return found
}

func addressText(a map[string]any) string { return words.Lines(addressInWords(a)) }

// names returns the names in use, the one to show first. If all are old, it returns those.
func names(record fhir.Record) []map[string]any {
	shown := shownName(record)
	if shown == nil {
		return nil
	}
	found := []map[string]any{shown}
	for _, n := range list(record, "name") {
		if reflect.ValueOf(n).Pointer() != reflect.ValueOf(shown).Pointer() && inWords(n) != "" && current(n) == current(shown) {
			found = append(found, n)
		}
	}
	return found
}

var addressParts = []string{"line", "city", "district", "state", "postalCode", "country"}

func addressInWords(a map[string]any) string {
	if whole := text(a, "text"); whole != "" {
		return whole
	}
	var parts []string
	for _, key := range addressParts {
		if key == "line" {
			parts = append(parts, texts(a, key)...)
		} else if s := text(a, key); s != "" {
			parts = append(parts, s)
		}
	}
	return strings.Join(parts, "\n")
}

// The rest reads and changes records without losing what this program doesn't know.

func text(m map[string]any, key string) string {
	s, _ := m[key].(string)
	return strings.TrimSpace(s)
}

func texts(m map[string]any, key string) []string {
	var found []string
	all, _ := m[key].([]any)
	for _, one := range all {
		if s, _ := one.(string); strings.TrimSpace(s) != "" {
			found = append(found, strings.TrimSpace(s))
		}
	}
	return found
}

func list(m map[string]any, key string) []map[string]any {
	var found []map[string]any
	all, _ := m[key].([]any)
	for _, one := range all {
		if one, ok := one.(map[string]any); ok {
			found = append(found, one)
		}
	}
	return found
}

// put sets a text, or removes it if it is empty.
func put(m map[string]any, key, value string) {
	if value == "" {
		delete(m, key)
	} else {
		m[key] = value
	}
}

// drop removes a part together with FHIR's remarks about it.
func drop(m map[string]any, key string) {
	delete(m, key)
	delete(m, "_"+key)
}

func add(record fhir.Record, key string, one map[string]any) map[string]any {
	all, _ := record[key].([]any)
	record[key] = append(all, one)
	return one
}

func remove(record fhir.Record, key string, one map[string]any) {
	var rest []any
	all, _ := record[key].([]any)
	for _, other := range all { // the engine only lets objects into these lists
		if reflect.ValueOf(other).Pointer() != reflect.ValueOf(one).Pointer() {
			rest = append(rest, other)
		}
	}
	delete(record, key)
	if len(rest) > 0 {
		record[key] = rest
	}
}
