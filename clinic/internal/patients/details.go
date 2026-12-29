package patients

import (
	"cmp"
	"context"
	"fmt"
	"math"
	"net/http"
	"reflect"
	"slices"
	"strconv"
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

// Fields are the fields of the form. An absent one is nil.
type Fields struct {
	GivenName  *string `json:"givenName"`
	FamilyName *string `json:"familyName"`
	BirthDate  *string `json:"birthDate"`
	Gender     *string `json:"gender"`
	Phone      *string `json:"phone"`
	Address    *string `json:"address"`
}

// Form is what the screens send. A clinic can leave fields out of its form, so an absent
// one means "leave it as it is", and an empty one means "remove it".
type Form struct {
	Version string `json:"version"` // absent when registering
	Fields
	// Read is what the form showed before anybody typed. A record can hold several phones,
	// so this says which one was meant. Without it, a change only ever adds.
	Read Fields `json:"read"`
}

// changed compares a field with what was read, and says what it was and what it shall be.
func changed(read, typed *string, clean func(string) string) (from, to string, differs bool) {
	if read != nil {
		from = clean(*read)
	}
	if typed == nil {
		return from, from, false
	}
	to = clean(*typed)
	return from, to, from != to
}

func value(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

// Patient is one patient, for their own screen.
type Patient struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Inactive bool   `json:"inactive,omitempty"`
	Deceased bool   `json:"deceased,omitempty"`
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
	p := Patient{Name: Name(record), Details: details(record)}
	p.ID = text(record, "id")
	p.Inactive, p.Deceased = inactive(record), deceased(record)
	return p
}

func inactive(record fhir.Record) bool { return record["active"] == false }

func deceased(record fhir.Record) bool {
	return record["deceasedBoolean"] == true || text(record, "deceasedDateTime") != ""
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
		Address:    lines(addressInWords(shownAddress(record))),
	}
}

// register saves a new patient under the id that the form chose. If an earlier try was saved
// although its answer got lost, that one comes back. If anything in it differs from the form,
// it answers ErrChanged, because saying "saved" would lose what was typed since.
func register(ctx context.Context, engine *fhir.Client, token, id string, f Form) (fhir.Record, error) {
	record := fhir.Record{"resourceType": "Patient"}
	f.Read = Fields{}
	if _, err := change(record, f); err != nil {
		return nil, err
	}
	wanted := details(record)
	saved, err := engine.CreateAs(ctx, token, id, record)
	if err != nil {
		return nil, err
	}
	got := details(saved)
	got.Version = ""
	if got != wanted {
		return nil, fhir.ErrChanged
	}
	return saved, nil
}

// update changes the record that was read, and nothing in it that the form didn't change.
//
// A save whose answer got lost can be sent again with the same version: if everything in it
// is done already, the newest record comes back and nothing is saved. That says nothing about
// other forms, so a form that was changed in between must first find out what was saved.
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
		return record, nil
	}
	return engine.Update(ctx, token, record)
}

// change carries over what was typed and says whether that changed anything in the record.
// It changes only the name, phone and address that were read, found by their value. If that
// one is gone, removing it is already done, and something new gets an entry of its own.
// Remarks about an old value, such as when it ended, go with it.
func change(record fhir.Record, f Form) (bool, error) {
	problem := &server.Problem{Status: http.StatusUnprocessableEntity, Code: "invalid"}
	wrong := func(field string) {
		problem.Fields = append(problem.Fields, server.Field{Name: field, Code: "invalid"})
	}
	oldGiven, given, givenDiffers := changed(f.Read.GivenName, f.GivenName, tidy)
	oldFamily, family, familyDiffers := changed(f.Read.FamilyName, f.FamilyName, tidy)
	_, birth, birthDiffers := changed(f.Read.BirthDate, f.BirthDate, strings.TrimSpace)
	_, gender, genderDiffers := changed(f.Read.Gender, f.Gender, strings.TrimSpace)
	oldPhone, phone, phoneDiffers := changed(f.Read.Phone, f.Phone, tidy)
	oldAddress, address, addressDiffers := changed(f.Read.Address, f.Address, lines)

	nameDiffers := givenDiffers || familyDiffers
	var n map[string]any
	if nameDiffers {
		n = findName(record, func(g, fam string) bool {
			// A half that the form neither showed nor sent can be anything.
			return (g == oldGiven || f.Read.GivenName == nil && f.GivenName == nil) &&
				(fam == oldFamily || f.Read.FamilyName == nil && f.FamilyName == nil)
		})
		theirGiven, theirFamily := nameParts(n)
		if f.GivenName == nil && n != nil {
			given = theirGiven
		}
		if f.FamilyName == nil && n != nil {
			family = theirFamily
		}
	}
	// Only what was changed is checked, so that an odd old value never stops another correction.
	if given == "" && family == "" && (nameDiffers || f.Version == "") {
		wrong("givenName")
	}
	if birthDiffers && birth != "" && !possibleBirth(birth, time.Now()) {
		wrong("birthDate")
	}
	for _, field := range []struct {
		name, value string
		differs     bool
		most        int
	}{
		{"givenName", given, givenDiffers, 200},
		{"familyName", family, familyDiffers, 200},
		{"phone", phone, phoneDiffers, 200},
		{"address", address, addressDiffers, 1000},
	} {
		if field.differs && utf8.RuneCountInString(field.value) > field.most {
			wrong(field.name)
		}
	}
	if len(problem.Fields) > 0 {
		return false, problem
	}

	done := false // whether anything changed
	if nameDiffers {
		same := func(g, fam string) bool { return g == given && fam == family }
		switch {
		case n != nil:
			changeName(n, given, family)
			done = true
		case findName(record, same) == nil:
			changeName(add(record, "name", map[string]any{}), given, family)
			done = true
		}
	}
	for _, one := range []struct {
		key, value string
		differs    bool
	}{{"birthDate", birth, birthDiffers}, {"gender", gender, genderDiffers}} {
		if one.differs && text(record, one.key) != one.value {
			drop(record, one.key)
			put(record, one.key, one.value)
			done = true
		}
	}
	if phoneDiffers {
		p := find(phones(record), phoneNumber, oldPhone)
		switch {
		case p != nil && phone == "":
			remove(record, "telecom", p)
			done = true
		case p != nil:
			for _, about := range []string{"value", "period", "extension"} {
				drop(p, about)
			}
			p["value"] = phone
			done = true
		case phone != "" && find(phones(record), phoneNumber, phone) == nil:
			add(record, "telecom", map[string]any{"system": "phone", "value": phone})
			done = true
		}
	}
	if addressDiffers {
		words := func(a map[string]any) string { return lines(addressInWords(a)) }
		a := find(addresses(record), words, oldAddress)
		switch {
		case a != nil && address == "":
			remove(record, "address", a)
			done = true
		case a != nil:
			// The old street, city or place on a map would contradict the new text.
			for _, about := range append([]string{"text", "period", "extension"}, addressParts...) {
				drop(a, about)
			}
			a["text"] = address
			done = true
		case address != "" && find(addresses(record), words, address) == nil:
			add(record, "address", map[string]any{"text": address})
			done = true
		}
	}
	return done, nil
}

// find returns the first one whose words are these.
func find(among []map[string]any, words func(map[string]any) string, wanted string) map[string]any {
	for _, one := range among {
		if wanted != "" && words(one) == wanted {
			return one
		}
	}
	return nil
}

// findName looks at the name that is shown first.
func findName(record fhir.Record, fits func(given, family string) bool) map[string]any {
	for _, n := range append([]map[string]any{shownName(record)}, list(record, "name")...) {
		if given, family := nameParts(n); n != nil && given+family != "" && fits(given, family) {
			return n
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

func tidy(s string) string { return visible(strings.Join(words(s), " ")) }

// lines tidies a longer text, and keeps its lines.
func lines(s string) string { return visible(strings.TrimSpace(plain(s))) }

// visible returns "" for a text that nobody could see. Some characters that count as
// letters or symbols are blank as well.
func visible(s string) string {
	for _, r := range s {
		if unicode.In(r, unicode.L, unicode.N, unicode.P, unicode.S) && !strings.ContainsRune("\u115f\u1160\u2800\u3164\uffa0", r) {
			return s
		}
	}
	return ""
}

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
	drop(n, "period")
	if family == "" && text(n, "family") == "" && len(texts(n, "given")) == 0 && text(n, "text") != "" {
		drop(n, "text")
		n["text"] = given // still nobody knows where to cut it
		return
	}
	whole := rewritten(tidy(text(n, "text")), oldGiven, oldFamily, given, family)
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

// rewritten corrects a whole name and keeps its order and titles, such as "Dr" or the family
// name first. It returns "" if it can't tell where the changed part is.
func rewritten(whole, oldGiven, oldFamily, given, family string) string {
	for _, part := range [][2]string{{oldGiven, given}, {oldFamily, family}} {
		if part[0] == part[1] {
			continue
		}
		if part[0] == "" || part[1] == "" || strings.Count(whole, part[0]) != 1 {
			return ""
		}
		whole = strings.Replace(whole, part[0], part[1], 1)
	}
	return whole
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

func phoneNumber(t map[string]any) string { return tidy(text(t, "value")) }

func addresses(record fhir.Record) []map[string]any {
	var found []map[string]any
	for _, a := range list(record, "address") {
		if addressInWords(a) != "" && current(a) {
			found = append(found, a)
		}
	}
	return found
}

func shownPhone(record fhir.Record) map[string]any { return first(phones(record)) }

func shownAddress(record fhir.Record) map[string]any { return first(addresses(record)) }

func first(all []map[string]any) map[string]any {
	if len(all) == 0 {
		return nil
	}
	return all[0]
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
