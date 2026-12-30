package patients

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/openfmr/openfmr-apps/kit/fhir"
)

// clinic is an engine with one patient, whom several people change.
type clinic struct {
	t      *testing.T
	client *fhir.Client
	stored fhir.Record
	saves  int
	before func() // runs once, right before the next save arrives
}

func newClinic(t *testing.T, start string) *clinic {
	c := &clinic{t: t}
	if start != "" {
		c.stored = record(t, start)
		c.stored["meta"] = map[string]any{"versionId": "0"}
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPut {
			body, _ := io.ReadAll(r.Body)
			if first := c.before; first != nil {
				c.before = nil
				first()
			}
			if match := r.Header.Get("If-Match"); match != "" && match != `W/"`+fhir.Version(c.stored)+`"` {
				w.WriteHeader(http.StatusPreconditionFailed)
				return
			}
			c.save(record(t, string(body)))
		}
		if c.stored == nil {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		_ = json.NewEncoder(w).Encode(c.stored)
	}))
	t.Cleanup(server.Close)
	var err error
	if c.client, err = fhir.New(server.URL); err != nil {
		t.Fatal(err)
	}
	return c
}

func (c *clinic) save(r fhir.Record) {
	c.saves++
	r["meta"] = map[string]any{"versionId": strconv.Itoa(c.saves)}
	c.stored = r
}

func (c *clinic) send(f Form) error {
	var err error
	if f.Version == "" {
		_, err = register(c.t.Context(), c.client, "", "p1", f, nothing)
	} else {
		_, err = update(c.t.Context(), c.client, "", "p1", f, nothing)
	}
	if err != nil && !errors.Is(err, fhir.ErrChanged) {
		c.t.Fatal(err)
	}
	return err
}

// A kind is one of the things that a record can hold several of.
type kind struct {
	entry func(value string) map[string]any
	key   string
	set   func(*Details, string)
	now   func(Reading) []string
}

var kinds = map[string]kind{
	"phone": {func(v string) map[string]any { return map[string]any{"system": "phone", "value": v} }, "telecom",
		func(d *Details, v string) { d.Phone = v }, func(r Reading) []string { return r.Phones }},
	"address": {func(v string) map[string]any { return map[string]any{"text": v} }, "address",
		func(d *Details, v string) { d.Address = v }, func(r Reading) []string { return r.Addresses }},
	"name": {func(v string) map[string]any { return map[string]any{"family": v} }, "name",
		func(d *Details, v string) { d.FamilyName = v }, func(r Reading) []string {
			var all []string
			for _, n := range r.Names {
				all = append(all, n[1])
			}
			return all
		}},
}

// Every meeting of two people at one entry. The form shows 100, and there is 200 as well.
//
// `lost` means that my first try arrived but its answer didn't, that the other person came after
// it, and that I press Save again. If the first try did not arrive either, the outcome is the
// one of `first`, unless `missed` says something else.
//
// An outcome is what is recorded after I press Save. "ask" stands before it if I am asked: then
// nothing was changed, the comparison shows `saved now > typed`, and the values after "then" are
// recorded if I press Save again without changing anything.
func TestEveryMeeting(t *testing.T) {
	const same = "same as first"
	for _, c := range []struct{ mine, theirs, first, lost, missed string }{
		{"unchanged", "nothing", "100 200", same, same},
		{"unchanged", "changed", "111 200", same, same},
		{"unchanged", "removed", "200", same, same},
		{"unchanged", "added", "100 200 300", same, same},

		{"changed", "nothing", "122 200", same, same},
		{"changed", "changed", "ask 111>122 then 122 200", same, same},
		{"changed", "removed", "ask >122 then 200 122", same, same},
		{"changed", "added", "ask 100>122 then 122 200 300", "122 200 300", same},

		// Once it is cleared, nobody can change or remove it any more.
		{"cleared", "nothing", "200", same, same},
		// If the clear may have arrived, saving again keeps what the other person wrote.
		{"cleared", "changed", "ask 111> then 200", "", "ask 111>111 then 111 200"},
		{"cleared", "removed", "200", "", same},
		{"cleared", "added", "ask 100> then 200 300", "ask 300>300 then 200 300", same},

		// Nothing was recorded, so others can change or remove it only once it is there.
		{"new", "nothing", "122", same, same},
		{"new", "changed", "", "ask 111>122 then 122", ""},
		{"new", "removed", "", "ask >122 then 122", ""},
		{"new", "added", "ask 300>122 then 122", "122 300", same},
	} {
		for name, k := range kinds {
			if name == "name" && (c.mine == "cleared" || c.mine == "new") {
				continue // a patient always has a name, and the server refuses to clear it
			}
			for try, want := range map[string]string{"first": c.first, "lost": c.lost, "missed": c.missed} {
				if want == same {
					want = c.first
				}
				if want != "" {
					meet(t, k, c.mine, c.theirs, try, want, strings.Join([]string{name, c.mine, c.theirs, try}, ", "))
				}
			}
		}
	}
}

func meet(t *testing.T, k kind, mine, theirs, try, want, what string) {
	t.Helper()
	start := fhir.Record{"resourceType": "Patient", "id": "p1", "name": []any{map[string]any{"family": "Rai"}}}
	if mine == "new" {
		delete(start, k.key)
	} else {
		start[k.key] = []any{k.entry("100"), k.entry("200")}
	}
	text, _ := json.Marshal(start)
	c := newClinic(t, string(text))
	r := reading(c.stored)
	typed := r.Details
	entry := "100"
	switch mine {
	case "changed", "new":
		k.set(&typed, "122")
	case "cleared":
		k.set(&typed, "")
	}
	f := Form{Version: "0", Fields: all(typed), Read: &r}
	switch try {
	case "lost":
		if err := c.send(f); err != nil {
			t.Fatalf("%s: the first try: %v", what, err)
		}
		if mine == "changed" || mine == "new" {
			entry = "122"
		}
		f.Tried = []Fields{f.Fields}
	case "missed":
		f.Tried = []Fields{f.Fields}
	}

	theirsNow := fhir.Record{}
	text, _ = json.Marshal(c.stored)
	_ = json.Unmarshal(text, &theirsNow)
	entries, _ := theirsNow[k.key].([]any)
	at := slices.IndexFunc(entries, func(e any) bool { return reflect.DeepEqual(e, any(k.entry(entry))) })
	switch theirs {
	case "changed":
		entries[at] = k.entry("111")
	case "removed":
		entries = slices.Delete(entries, at, at+1)
	case "added":
		entries = append(entries, k.entry("300"))
	}
	if theirs != "nothing" {
		theirsNow[k.key] = entries
		c.save(theirsNow)
	}
	stood, saves := k.now(reading(c.stored)), c.saves

	err := c.send(f)
	got := strings.Join(k.now(reading(c.stored)), " ")
	if err != nil {
		if now := k.now(reading(c.stored)); c.saves != saves || !slices.Equal(now, stood) {
			t.Errorf("%s: asked, but changed it to %v", what, now)
		}
		answer := compare(c.stored, nil, f)
		was, is := one(k, answer.Read.Details), one(k, answer.Typed.Details)
		f = Form{Version: answer.Version, Fields: all(answer.Typed.Details), Read: &answer.Read}
		if err := c.send(f); err != nil {
			t.Errorf("%s: asked twice", what)
		}
		got = "ask " + was + ">" + is + " then " + strings.Join(k.now(reading(c.stored)), " ")
	}
	if got != want {
		t.Errorf("%s: got %q, want %q", what, got, want)
	}
	// Pressing Save once more never does anything.
	saves = c.saves
	if err := c.send(f); err == nil && c.saves != saves {
		t.Errorf("%s: the same form saved twice", what)
	}
}

func one(k kind, d Details) string {
	mark := d
	for _, v := range []string{"100", "111", "122", "200", "300"} {
		if k.set(&mark, v); mark == d {
			return v
		}
	}
	return ""
}

// Fields that hold a single value, such as the birth date: 1990 is recorded, or nothing.
func TestEveryMeetingAtABirthDate(t *testing.T) {
	for _, c := range []struct {
		read, tried, typed, now string // tried "-": no earlier try
		want                    string
	}{
		{"1990", "-", "1990", "1970", "1970"},
		{"1990", "-", "1985", "1990", "1985"},
		{"1990", "-", "1985", "1970", "ask 1970>1985"},
		{"1990", "-", "1985", "1985", "1985"},
		{"1990", "-", "1985", "", "ask >1985"},
		{"1990", "-", "", "1970", "ask 1970>"},
		{"1990", "-", "", "", ""},
		{"", "-", "1985", "1970", "ask 1970>1985"},
		{"", "-", "", "1970", "1970"},
		{"1990", "1985", "1985", "1985", "1985"},
		{"1990", "1985", "1986", "1985", "1986"},
		{"1990", "1985", "1990", "1985", "1990"},
		{"1990", "1985", "", "1985", ""},
		{"1990", "1985", "1986", "1970", "ask 1970>1986"},
		{"1990", "1985", "1990", "1970", "ask 1970>1990"},
		{"1990", "1985", "1985", "", "ask >1985"},
		{"1990", "", "1986", "", "1986"},
		{"1990", "", "1986", "1970", "ask 1970>1986"},
		{"1990", "", "", "1970", "ask 1970>1970"},
		{"", "1985", "", "1985", ""},
		{"", "1985", "", "1970", "ask 1970>"},
		{"", "1985", "1985", "", "ask >1985"},
		{"", "", "1985", "1970", "ask 1970>1985"}, // the lost try was about another field
	} {
		clinic := newClinic(t, `{"resourceType":"Patient","id":"p1","name":[{"family":"Rai"}],"birthDate":"`+c.now+`"}`)
		if c.now == "" {
			delete(clinic.stored, "birthDate")
		}
		clinic.stored["meta"] = map[string]any{"versionId": "7"}
		read := Reading{Details: Details{FamilyName: "Rai", BirthDate: c.read}, Names: [][2]string{{"", "Rai"}}}
		f := Form{Version: "6", Read: &read, Fields: all(Details{FamilyName: "Rai", BirthDate: c.typed})}
		if c.tried != "-" {
			f.Tried = []Fields{all(Details{FamilyName: "Rai", BirthDate: c.tried})}
		}
		if c.now == c.read && c.tried == "-" { // nobody else came
			clinic.stored["meta"] = map[string]any{"versionId": "6"}
		}
		got := ""
		if err := clinic.send(f); err != nil {
			answer := compare(clinic.stored, nil, f)
			got = "ask " + answer.Read.BirthDate + ">" + answer.Typed.BirthDate
		} else {
			got = text(clinic.stored, "birthDate")
		}
		if got != c.want {
			t.Errorf("%+v: got %q", c, got)
		}
	}
}

// Several tries in a row may be lost, and what was typed changes in between.
func TestAfterLostAnswers(t *testing.T) {
	for what, c := range map[string]struct {
		arrived, missed, typed []string // values of the phone, tried in this order
		want                   string
	}{
		"clear, then a new one":          {[]string{""}, nil, []string{"300"}, "300 200"},
		"change, then back":              {[]string{"999"}, nil, []string{"100"}, "100 200"},
		"two changes, then back":         {[]string{"999"}, []string{"888"}, []string{"100"}, "100 200"},
		"nothing arrived":                {nil, []string{"999", ""}, []string{"888"}, "888 200"},
		"change, then clear":             {[]string{"999"}, nil, []string{""}, "200"},
		"clear, change, clear, save, ok": {[]string{"", "999", ""}, nil, []string{""}, "200"},
	} {
		clinic := newClinic(t, `{"resourceType":"Patient","id":"p1","name":[{"family":"Rai"}],"telecom":[{"system":"phone","value":"100"},{"system":"phone","value":"200"}]}`)
		r := reading(clinic.stored)
		f := Form{Version: "0", Read: &r}
		phone := func(v string) Fields { d := r.Details; d.Phone = v; return all(d) }
		for _, v := range c.arrived {
			f.Fields = phone(v)
			if err := clinic.send(f); err != nil {
				t.Errorf("%s: %q: %v", what, v, err)
			}
			f.Tried = append(f.Tried, f.Fields)
		}
		for _, v := range c.missed {
			f.Tried = append(f.Tried, phone(v))
		}
		f.Fields = phone(c.typed[0])
		err := clinic.send(f)
		got := reading(clinic.stored).Phones
		want := strings.Fields(c.want)
		slices.Sort(got)
		slices.Sort(want)
		if err != nil || !slices.Equal(got, want) {
			t.Errorf("%s: got %v, %v", what, got, err)
		}
	}
}

// Somebody else corrects one half of the name while I correct the other.
func TestBothHalvesOfAName(t *testing.T) {
	clinic := newClinic(t, `{"resourceType":"Patient","id":"p1","name":[{"family":"Vnine","given":["Bo"]}]}`)
	r := reading(clinic.stored)
	f := Form{Version: "0", Read: &r, Fields: all(Details{GivenName: "Boo", FamilyName: "Vnine"})}
	clinic.save(record(t, `{"resourceType":"Patient","id":"p1","name":[{"family":"Vten","given":["Bo"]}]}`))
	if clinic.send(f) == nil {
		t.Fatal("did not ask")
	}
	if got := compare(clinic.stored, nil, f).Typed; got.GivenName != "Boo" || got.FamilyName != "Vten" {
		t.Errorf("got %+v", got)
	}
	// Taking a change back is a change as well.
	f.Tried = []Fields{all(Details{GivenName: "Zoe", FamilyName: "Vnine"})}
	f.Fields = all(r.Details)
	clinic.save(record(t, `{"resourceType":"Patient","id":"p1","name":[{"family":"Vten","given":["Zoe"]}]}`))
	if got := compare(clinic.stored, nil, f).Typed; got.GivenName != "Bo" || got.FamilyName != "Vten" {
		t.Errorf("taken back: got %+v", got)
	}
}

func TestRegistering(t *testing.T) {
	c := newClinic(t, "")
	asha := Form{Fields: all(Details{GivenName: "Asha", Phone: "5"})}
	for range 2 { // a double click sends the very same
		if err := c.send(asha); err != nil || c.saves != 1 {
			t.Fatalf("got %v after %d saves", err, c.saves)
		}
	}
	again := Form{Fields: all(Details{GivenName: "Asha", FamilyName: "Rai"}), Tried: []Fields{asha.Fields}}
	if err := c.send(again); err != nil || Name(c.stored) != "Asha Rai" || len(reading(c.stored).Phones) != 0 {
		t.Errorf("after a lost answer: got %v, %v", c.stored, err)
	}
	if err := c.send(asha); !errors.Is(err, fhir.ErrChanged) {
		t.Errorf("another form with this id: got %v", err)
	}
	c.stored["birthDate"] = "1970"
	c.save(c.stored)
	saves := c.saves
	again.Tried = append(again.Tried, again.Fields)
	again.Fields = all(Details{GivenName: "Asha", FamilyName: "Rai", BirthDate: "1985"})
	if err := c.send(again); !errors.Is(err, fhir.ErrChanged) || c.saves != saves {
		t.Errorf("somebody else added a birth date: got %v", err)
	}
}

// Between reading the record and saving it, somebody else can still be faster.
func TestSavedAtTheSameMoment(t *testing.T) {
	c := newClinic(t, `{"resourceType":"Patient","id":"p1","name":[{"family":"Rai"}],"telecom":[{"system":"phone","value":"100"}]}`)
	r := reading(c.stored)
	typed := r.Details
	typed.Phone = "122"
	c.before = func() {
		c.save(record(t, `{"resourceType":"Patient","id":"p1","name":[{"family":"Rai"}],"telecom":[{"system":"phone","value":"111"}]}`))
	}
	if err := c.send(Form{Version: "0", Read: &r, Fields: all(typed)}); !errors.Is(err, fhir.ErrChanged) || reading(c.stored).Phone != "111" {
		t.Errorf("got %v, %v", err, c.stored)
	}
}

// Two phones are recorded, and the form shows 100. Somebody else leaves the record with `now`.
// An outcome reads like those of TestEveryMeeting.
func TestNeverLosesWhatAColleagueDid(t *testing.T) {
	const noLists = "no lists"
	for what, c := range map[string]struct {
		tried []string
		typed string
		now   string
		lists string
		want  string
	}{
		// My clear arrived, so 100 is gone already. Saving again must not take another one.
		"clear lost, the other phone corrected":          {[]string{""}, "", "201", "", "ask 201>201 then 201"},
		"clear lost, corrected and one added":            {[]string{""}, "", "201 300", "", "ask 201>201 then 201 300"},
		"change and clear lost, the other one corrected": {[]string{"122", ""}, "", "201", "", "ask 201>201 then 201"},
		"clear lost, another one typed, other corrected": {[]string{""}, "122", "201", "", "ask >122 then 201 122"},
		"clear lost, nothing else happened":              {[]string{""}, "", "200", "", "200"},

		"clear lost, the other phone typed, one added": {[]string{""}, "200", "200 300", "", "ask 300>300 then 200 300"},

		// 200 was there all the time, so finding it says nothing about 100.
		"typed the other phone, 100 corrected":           {nil, "200", "111 200", "", "ask 111>200 then 200 200"},
		"typed the other phone, 100 corrected, now last": {nil, "200", "200 111", "", "ask 111>200 then 200 200"},
		"typed the other phone, 100 removed":             {nil, "200", "200", "", "200"},
		"typed the same as a colleague":                  {nil, "300", "300 200", "", "300 200"},
		"typed the same as a colleague, and another one": {nil, "300", "111 200 300", "", "ask 111>300 then 300 200 300"},
		"typed the other phone and lost, then corrected": {[]string{"200"}, "200", "111 200", "", "ask 111>200 then 200 200"},

		// Without the lists nobody knows what else was there, so nothing recorded is replaced.
		"no lists, 100 removed":                {[]string{"122"}, "122", "", noLists, "ask >122 then 122"},
		"no lists, 100 removed, 200 stays":     {nil, "122", "200", noLists, "ask >122 then 200 122"},
		"no lists, clear lost":                 {[]string{""}, "", "200", noLists, "ask > then 200"},
		"no lists, 100 still there":            {[]string{"122"}, "122", "100 200", noLists, "ask 100>122 then 122 200"},
		"no lists, mine arrived, then another": {[]string{"122"}, "133", "122 200", noLists, "ask 122>133 then 133 200"},
		"no lists, mine arrived":               {[]string{"122"}, "122", "122 200", noLists, "ask 122>122 then 122 200"},
	} {
		clinic := newClinic(t, `{"resourceType":"Patient","id":"p1","name":[{"family":"Rai"}],"telecom":[{"system":"phone","value":"100"},{"system":"phone","value":"200"}]}`)
		r := reading(clinic.stored)
		if c.lists == noLists {
			r.Names, r.Phones, r.Addresses = nil, nil, nil
		}
		phone := func(v string) Fields { d := r.Details; d.Phone = v; return all(d) }
		f := Form{Version: "0", Read: &r, Fields: phone(c.typed)}
		for _, v := range c.tried {
			f.Tried = append(f.Tried, phone(v))
		}
		var phones []any
		for _, v := range strings.Fields(c.now) {
			phones = append(phones, kinds["phone"].entry(v))
		}
		theirs := fhir.Record{"resourceType": "Patient", "id": "p1", "name": []any{map[string]any{"family": "Rai"}}}
		if len(phones) > 0 {
			theirs["telecom"] = phones
		}
		clinic.save(theirs)

		got := ""
		if clinic.send(f) != nil {
			if now := strings.Join(reading(clinic.stored).Phones, " "); now != c.now {
				t.Errorf("%s: asked, but changed it to %s", what, now)
			}
			answer := compare(clinic.stored, nil, f)
			if what == "clear lost, another one typed, other corrected" && len(answer.Gone) != 0 {
				t.Errorf("%s: says that somebody else removed it", what)
			}
			got = "ask " + answer.Read.Phone + ">" + answer.Typed.Phone + " then "
			if err := clinic.send(Form{Version: answer.Version, Fields: all(answer.Typed.Details), Read: &answer.Read}); err != nil {
				t.Errorf("%s: asked twice", what)
			}
		}
		if got += strings.Join(reading(clinic.stored).Phones, " "); got != c.want {
			t.Errorf("%s: got %q, want %q", what, got, c.want)
		}
	}
}

// A form that changes only the birth date must notice as well that its read lacks the lists.
func TestAsksIfTheListsAreMissing(t *testing.T) {
	clinic := newClinic(t, `{"resourceType":"Patient","id":"p1","name":[{"family":"Rai"}],"telecom":[{"system":"phone","value":"100"}]}`)
	r := reading(clinic.stored)
	r.Phones = nil
	typed := r.Details
	typed.BirthDate = "1985"
	f := Form{Version: "0", Read: &r, Fields: all(typed), Tried: []Fields{all(typed)}}
	clinic.save(record(t, `{"resourceType":"Patient","id":"p1","name":[{"family":"Rai"}]}`))
	if err := clinic.send(f); !errors.Is(err, fhir.ErrChanged) {
		t.Errorf("got %v, %v", err, clinic.stored)
	}
}

// nothing is a form without answers to the clinic's own questions.
func nothing(fhir.Record) (bool, error) { return false, nil }
