package patients

import (
	"encoding/json"
	"errors"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/openfmr/openfmr-apps/kit/fhir"
	"github.com/openfmr/openfmr-apps/kit/server"
)

func record(t *testing.T, text string) fhir.Record {
	t.Helper()
	var r fhir.Record
	if err := json.Unmarshal([]byte(text), &r); err != nil {
		t.Fatal(err)
	}
	return r
}

// all holds every field, as the usual form does.
func all(d Details) Fields {
	return Fields{&d.GivenName, &d.FamilyName, &d.BirthDate, &d.Gender, &d.Phone, &d.Address, nil}
}

// form is what the usual form sends after somebody changed what was read.
func form(read fhir.Record, typed Details) Form {
	r := reading(read)
	return Form{Version: fhir.Version(read), Fields: all(typed), Read: &r}
}

// change does to a record what the form asks for, without an engine.
func change(r fhir.Record, f Form) (bool, error) {
	if err := check(f); err != nil {
		return false, err
	}
	p := decide(r, f)
	if p.asks(f, fhir.Version(r) != f.Version) {
		return false, fhir.ErrChanged
	}
	p.apply(r)
	return p.acts(), nil
}

// The version makes change treat them as records that were saved before.
const saved = `"resourceType":"Patient","id":"p1","meta":{"versionId":"3"}`

func TestChangeKeepsTheRest(t *testing.T) {
	for what, c := range map[string]struct {
		was  string
		edit func(*Details)
		want string
	}{
		"nothing": {`"name":[{"text":"Only whole"}],"telecom":[{"system":"email","value":"a@example.org"}]`, func(*Details) {}, ""},
		"other names, contacts and unknown parts": {
			`"identifier":[{"value":"77"}],"extension":[{"url":"http://example.org/x","valueDecimal":37.0}],
			 "name":[{"use":"old","family":"Before"},{"use":"official","family":"Rai","given":["Asha","Maya"],"prefix":["Dr"]}],
			 "telecom":[{"system":"email","value":"a@example.org"},{"system":"phone","use":"old","value":"1"},{"system":"phone","use":"home","value":"2","rank":1},{"system":"phone","value":"3"}]`,
			func(d *Details) { d.FamilyName, d.Phone = "Rana", "22" },
			`"identifier":[{"value":"77"}],"extension":[{"url":"http://example.org/x","valueDecimal":37.0}],
			 "name":[{"use":"old","family":"Before"},{"use":"official","family":"Rana","given":["Asha","Maya"],"prefix":["Dr"]}],
			 "telecom":[{"system":"email","value":"a@example.org"},{"system":"phone","use":"old","value":"1"},{"system":"phone","use":"home","value":"22","rank":1},{"system":"phone","value":"3"}]`,
		},
		"the order of a whole name": {
			`"name":[{"text":"王秀英","family":"王","given":["秀英"]}]`, func(d *Details) { d.GivenName = "秀兰" },
			`"name":[{"text":"王秀兰","family":"王","given":["秀兰"]}]`,
		},
		"a name inside another word is not the name": {
			`"name":[{"text":"Mrs. Rani rs","family":"Rani","given":["rs"]}]`, func(d *Details) { d.GivenName = "Asha" },
			`"name":[{"text":"Mrs. Rani Asha","family":"Rani","given":["Asha"]}]`,
		},
		"a name only inside another word": {
			`"name":[{"text":"Mrs. Rani","family":"Rani","given":["rs"]}]`, func(d *Details) { d.GivenName = "Asha" },
			`"name":[{"family":"Rani","given":["Asha"]}]`,
		},
		"titles in a whole name": {
			`"name":[{"text":"Dr Asha Rai Jr","family":"Rai","given":["Asha"]}]`, func(d *Details) { d.GivenName = "Usha" },
			`"name":[{"text":"Dr Usha Rai Jr","family":"Rai","given":["Usha"]}]`,
		},
		"a whole name that can't be followed goes": {
			`"name":[{"text":"A. Rai","family":"Rai","given":["Asha"]}]`, func(d *Details) { d.GivenName = "Usha" },
			`"name":[{"family":"Rai","given":["Usha"]}]`,
		},
		"a name written only as a whole stays whole": {
			`"name":[{"text":"Maria da Silva"}]`, func(d *Details) { d.GivenName = "Maria de Silva" },
			`"name":[{"text":"Maria de Silva"}]`,
		},
		"an ended phone stays, and a new one has not ended": {
			`"telecom":[{"system":"phone","value":"100","period":{"end":"2010"}},{"system":"phone","value":"200"},
			 {"system":"phone","value":"300","use":"work","rank":1,"period":{"start":"2001"},"_value":{"id":"x"},"extension":[{"url":"http://example.org/area","valueString":"3"}]}]`,
			func(d *Details) { d.Phone = d.Phone + "9" },
			`"telecom":[{"system":"phone","value":"100","period":{"end":"2010"}},{"system":"phone","value":"200"},
			 {"system":"phone","value":"3009","use":"work","rank":1}]`,
		},
		"remarks about old values go, all others stay": {
			`"name":[{"use":"official","family":"Before","period":{"end":"2010"}},{"use":"usual","family":"van Berg","_family":{"id":"f"},"given":["A"],"_given":[{"id":"g"}]}],
			 "birthDate":"1990-04-05","_birthDate":{"id":"time"},"_gender":{"id":"unknown"},"address":[{"text":"Old","period":{"end":"2010-01-01"}},{"use":"home","line":["Road 1"],"_line":[{"id":"l"}],"extension":[{"url":"http://example.org/map","valueInteger":1}]}]`,
			func(d *Details) { d.FamilyName, d.BirthDate, d.Address = "Jansen", "1991", "Road 2" },
			`"name":[{"use":"official","family":"Before","period":{"end":"2010"}},{"use":"usual","family":"Jansen","given":["A"],"_given":[{"id":"g"}]}],
			 "birthDate":"1991","_gender":{"id":"unknown"},"address":[{"text":"Old","period":{"end":"2010-01-01"}},{"use":"home","text":"Road 2"}]`,
		},
		"a name written only as a whole gets a family name": {
			`"name":[{"text":"Asha"}]`, func(d *Details) { d.FamilyName = "Rai" },
			`"name":[{"family":"Rai","given":["Asha"]}]`,
		},
		"remarks stay with their given name": {
			`"name":[{"given":["Asha","Maya"],"_given":[null,{"id":"m"}]}]`, func(d *Details) { d.GivenName = "Maya Asha" },
			`"name":[{"given":["Maya","Asha"],"_given":[{"id":"m"},null]}]`,
		},
		"clearing": {
			`"name":[{"family":"Rai"}],"birthDate":"1990","gender":"other","telecom":[{"system":"phone","value":"1"},{"system":"phone","value":"2"}],"address":[{"city":"X"}]`,
			func(d *Details) { *d = Details{FamilyName: "Rai"} },
			`"name":[{"family":"Rai"}],"telecom":[{"system":"phone","value":"2"}]`,
		},
		"a new address replaces the parts of the old one": {
			`"address":[{"use":"home","line":["Road 1"],"city":"X"}]`, func(d *Details) { d.Address = "Road 2\nX" },
			`"address":[{"use":"home","text":"Road 2\nX"}]`,
		},
		"an odd old date does not stop another correction": {
			`"birthDate":"1700"`, func(d *Details) { d.Gender = "female" }, `"birthDate":"1700","gender":"female"`,
		},
	} {
		r := record(t, "{"+saved+","+c.was+"}")
		f := form(r, Details{})
		d := f.Read.Details
		c.edit(&d)
		f.Fields = all(d)
		changed, err := change(r, f)
		if err != nil {
			t.Errorf("%s: %v", what, err)
			continue
		}
		if changed != (c.want != "") {
			t.Errorf("%s: changed is %v", what, changed)
		}
		if c.want == "" {
			c.want = c.was
		}
		if want := record(t, "{"+saved+","+c.want+"}"); !reflect.DeepEqual(r, want) {
			got, _ := json.Marshal(r)
			t.Errorf("%s: got %s", what, got)
		}
		// Again, as after a lost answer.
		r["meta"] = map[string]any{"versionId": "4"}
		f.Tried = []Fields{f.Fields}
		if again, err := change(r, f); again || err != nil {
			t.Errorf("%s: the same form changed it again", what)
		}
	}
}

func TestAbsentFieldsStay(t *testing.T) {
	full := `{` + saved + `,"name":[{"family":"Rai"}],"birthDate":"1990","gender":"other","telecom":[{"system":"phone","value":"1"}],"address":[{"text":"X"}]}`
	r, phone, none := record(t, full), "2", ""
	if changed, err := change(r, Form{Version: "3", Fields: Fields{Phone: &phone}, Read: &Reading{Details: Details{FamilyName: "Rai", Phone: "1"}}}); !changed || err != nil {
		t.Fatal(changed, err)
	}
	if want := record(t, strings.Replace(full, `"value":"1"`, `"value":"2"`, 1)); !reflect.DeepEqual(r, want) {
		t.Errorf("got %v", r)
	}
	if _, err := change(r, Form{Version: "3", Fields: Fields{FamilyName: &none}, Read: &Reading{Details: Details{FamilyName: "Rai"}}}); err == nil {
		t.Error("the only name could be removed")
	}
	if _, err := change(fhir.Record{}, Form{Fields: Fields{Phone: &phone}}); err == nil {
		t.Error("nobody can be registered without a name, even if the form has no field for it")
	}
}

func TestMistakes(t *testing.T) {
	for field, d := range map[string]Details{
		"givenName":  {GivenName: "\u200b\u200e\u3164 "},
		"familyName": {FamilyName: strings.Repeat("x", 201)},
		"birthDate":  {GivenName: "Asha", BirthDate: "1990-02-30"},
	} {
		_, err := change(fhir.Record{}, Form{Fields: all(d)})
		var problem *server.Problem
		if !errors.As(err, &problem) || len(problem.Fields) != 1 || problem.Fields[0].Name != field {
			t.Errorf("%s: got %v", field, err)
		}
	}
	now := time.Date(2026, 12, 31, 20, 0, 0, 0, time.UTC)
	for date, want := range map[string]bool{
		"1990": true, "1990-04": true, "2024-02-29": true, "2027-01-01": true, "2027": true,
		"2027-01-02": false, "2050": false, "1410": false, "1990-4": false, "90": false, "1990-13": false, "1990-04-12T00:00": false,
	} {
		if got := possibleBirth(date, now); got != want {
			t.Errorf("%s: got %v", date, got)
		}
	}
}

func TestLikeness(t *testing.T) {
	asha := Details{GivenName: "Asha Maya", FamilyName: "Rai", BirthDate: "1990-04-12", Phone: "+1 555"}
	for their, want := range map[string]bool{
		`"name":[{"family":"rai","given":["ASHA"]}]`:                                                true,
		`"name":[{"text":"Rai Asha"}]`:                                                              true,
		`"name":[{"family":"Rai","given":["Asha"]}],"birthDate":"1990"`:                             true,
		`"name":[{"family":"Rai","given":["Asha"]}],"birthDate":"1909-04-12"`:                       true,
		`"name":[{"family":"Rai","given":["Asha"]}],"birthDate":"1971-08-01"`:                       false,
		`"name":[{"family":"Rana","given":["Asha"]}],"birthDate":"1990-04-12"`:                      true,
		`"name":[{"family":"Rana","given":["Asha"]}],"birthDate":"1990"`:                            false,
		`"name":[{"family":"Rainer","given":["Ashanti"]}],"birthDate":"1990-04-12"`:                 false,
		`"name":[{"family":"राई","given":["आशा"]}],"telecom":[{"system":"phone","value":"+1 555"}]`: true,
	} {
		if got := likeness(asha, record(t, "{"+their+"}")) > 0; got != want {
			t.Errorf("%s: got %v", their, got)
		}
	}
	for _, c := range []struct {
		a, b string
		want bool
	}{{"José", "jose", true}, {"Jose\u0301", "José", true}, {"Li", "Linda", false}, {"王", "李", false}, {"王", "王", true}, {"a", "王", false}} {
		if alike(c.a, c.b) != c.want {
			t.Errorf("%s and %s", c.a, c.b)
		}
	}
}
