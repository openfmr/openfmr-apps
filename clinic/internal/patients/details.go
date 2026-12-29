package patients

import (
	"context"
	"net/http"
	"reflect"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/openfmr/openfmr-apps/kit/fhir"
	"github.com/openfmr/openfmr-apps/kit/server"
)

// Details is what the form shows and changes. A record can hold much more.
type Details struct {
	Version    string `json:"version,omitempty"`
	GivenName  string `json:"givenName,omitempty"`
	FamilyName string `json:"familyName,omitempty"`
	BirthDate  string `json:"birthDate,omitempty"`
	Gender     string `json:"gender,omitempty"`
	Phone      string `json:"phone,omitempty"`
	Address    string `json:"address,omitempty"`
}

// Form is what the screens send. A clinic can leave fields out of its form, so an absent
// one means "leave it as it is", and an empty one means "remove it".
type Form struct {
	Version    string  `json:"version"`
	GivenName  *string `json:"givenName"`
	FamilyName *string `json:"familyName"`
	BirthDate  *string `json:"birthDate"`
	Gender     *string `json:"gender"`
	Phone      *string `json:"phone"`
	Address    *string `json:"address"`
}

// over returns the details with the form filled in over them.
func (f Form) over(d Details) Details {
	for _, field := range []struct{ to, from *string }{
		{&d.GivenName, f.GivenName}, {&d.FamilyName, f.FamilyName}, {&d.BirthDate, f.BirthDate},
		{&d.Gender, f.Gender}, {&d.Phone, f.Phone}, {&d.Address, f.Address},
	} {
		if field.from != nil {
			*field.to = strings.TrimSpace(plain(*field.from))
		}
	}
	d.GivenName, d.FamilyName, d.Phone = tidy(d.GivenName), tidy(d.FamilyName), tidy(d.Phone)
	return d
}

// Patient is one patient, for their own screen.
type Patient struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Details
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

func patient(record fhir.Record) Patient {
	p := Patient{Name: name(record), Details: details(record)}
	p.ID = text(record, "id")
	return p
}

func details(record fhir.Record) Details {
	given, family := nameParts(shownName(record))
	return Details{
		Version:    fhir.Version(record),
		GivenName:  given,
		FamilyName: family,
		BirthDate:  text(record, "birthDate"),
		Gender:     text(record, "gender"),
		Phone:      tidy(text(shownPhone(record), "value")),
		Address:    addressInWords(shownAddress(record)),
	}
}

// register saves a new patient under the id that the form chose. If an earlier try was saved
// although its answer got lost, that one comes back. If the form was changed in between,
// it answers ErrChanged, because saying "saved" would lose what was typed since.
func register(ctx context.Context, engine *fhir.Client, token, id string, f Form) (fhir.Record, error) {
	record := fhir.Record{"resourceType": "Patient"}
	if _, err := change(record, f); err != nil {
		return nil, err
	}
	saved, err := engine.CreateAs(ctx, token, id, record)
	if err != nil {
		return nil, err
	}
	if differs, err := change(saved, f); differs || err != nil {
		return nil, fhir.ErrChanged
	}
	return saved, nil
}

// update changes the record that was read, and nothing in it that the form doesn't show.
func update(ctx context.Context, engine *fhir.Client, token, id string, f Form) (fhir.Record, error) {
	record, err := engine.Read(ctx, token, "Patient", id)
	if err != nil {
		return nil, err
	}
	stale := fhir.Version(record) != f.Version
	changed, err := change(record, f)
	switch {
	case stale && (changed || err != nil):
		return nil, fhir.ErrChanged
	case err != nil:
		return nil, err
	case !changed:
		// Everything is as typed. This also makes it harmless to repeat a save whose answer got lost.
		return record, nil
	}
	return engine.Update(ctx, token, record)
}

// change puts the form into the record and says whether that changed anything. It touches
// only the name, phone and address that the form showed, and keeps all others.
func change(record fhir.Record, f Form) (bool, error) {
	was := details(record)
	is := f.over(was)
	if err := check(was, is); err != nil {
		return false, err
	}
	if was == is {
		return false, nil
	}
	if was.GivenName != is.GivenName || was.FamilyName != is.FamilyName {
		n := shownName(record)
		if n == nil {
			n = add(record, "name", map[string]any{})
		}
		changeName(n, is.GivenName, is.FamilyName)
	}
	put(record, "birthDate", is.BirthDate)
	put(record, "gender", is.Gender)
	if was.Phone != is.Phone {
		p := shownPhone(record)
		switch {
		case is.Phone == "":
			remove(record, "telecom", p)
		case p == nil:
			add(record, "telecom", map[string]any{"system": "phone", "value": is.Phone})
		default:
			p["value"] = is.Phone
		}
	}
	if was.Address != is.Address {
		a := shownAddress(record)
		switch {
		case is.Address == "":
			remove(record, "address", a)
		case a == nil:
			add(record, "address", map[string]any{"text": is.Address})
		default:
			// The old street and city would contradict the new text.
			for _, part := range addressParts {
				drop(a, part)
			}
			a["text"] = is.Address
		}
	}
	return true, nil
}

// check looks only at what was changed, so that an odd old value never stops another correction.
func check(was, is Details) error {
	problem := &server.Problem{Status: http.StatusUnprocessableEntity, Code: "invalid"}
	wrong := func(field string) {
		problem.Fields = append(problem.Fields, server.Field{Name: field, Code: "invalid"})
	}
	noName := is.GivenName == "" && is.FamilyName == ""
	if noName && (was.Version == "" || was.GivenName != "" || was.FamilyName != "") {
		wrong("givenName")
	}
	if is.BirthDate != was.BirthDate && is.BirthDate != "" && !possibleBirth(is.BirthDate, time.Now()) {
		wrong("birthDate")
	}
	for _, f := range []struct {
		name, was, is string
		most          int
	}{
		{"givenName", was.GivenName, is.GivenName, 200},
		{"familyName", was.FamilyName, is.FamilyName, 200},
		{"phone", was.Phone, is.Phone, 200},
		{"address", was.Address, is.Address, 1000},
	} {
		if f.was != f.is && utf8.RuneCountInString(f.is) > f.most {
			wrong(f.name)
		}
	}
	if len(problem.Fields) > 0 {
		return problem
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

func tidy(s string) string { return strings.Join(words(s), " ") }

// plain removes control characters, which a record can't hold, but keeps the lines.
func plain(s string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsControl(r) && r != '\n' && r != '\r' && r != '\t' {
			return -1
		}
		return r
	}, s)
}

// nameParts returns the two halves of a name. One that was only written down as a whole
// counts as the given name, because nobody but its owner knows where to cut it.
func nameParts(n map[string]any) (given, family string) {
	given, family = tidy(strings.Join(texts(n, "given"), " ")), tidy(text(n, "family"))
	if given == "" && family == "" {
		given = tidy(text(n, "text"))
	}
	return given, family
}

func changeName(n map[string]any, given, family string) {
	oldGiven, oldFamily := nameParts(n)
	if whole := rewritten(tidy(text(n, "text")), oldGiven, oldFamily, given, family); whole != "" {
		n["text"] = whole
	} else {
		drop(n, "text") // it would go on showing the old name
	}
	if oldFamily != family {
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

// rewritten writes a whole name anew in the order it had, such as the family name first.
// It returns "" if the order can't be seen.
func rewritten(whole, oldGiven, oldFamily, given, family string) string {
	if oldGiven == "" || oldFamily == "" || given == "" || family == "" {
		return ""
	}
	for _, between := range []string{" ", ""} {
		switch whole {
		case oldGiven + between + oldFamily:
			return given + between + family
		case oldFamily + between + oldGiven:
			return family + between + given
		}
	}
	return ""
}

func shownPhone(record fhir.Record) map[string]any {
	for _, t := range list(record, "telecom") {
		if text(t, "system") == "phone" && text(t, "use") != "old" && text(t, "value") != "" {
			return t
		}
	}
	return nil
}

func shownAddress(record fhir.Record) map[string]any {
	for _, a := range list(record, "address") {
		if text(a, "use") != "old" && addressInWords(a) != "" {
			return a
		}
	}
	return nil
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
