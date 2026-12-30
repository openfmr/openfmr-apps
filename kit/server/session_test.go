package server

import "testing"

func TestMay(t *testing.T) {
	for _, one := range []struct {
		rights, what, kind string
		want               bool
	}{
		{"", "cu", "Patient", true}, // not known
		{"system/Patient.rs", "rs", "Patient", true},
		{"system/Patient.rs", "u", "Patient", false},
		{"user/Patient.rs", "r", "Condition", false},
		{"system/Patient.rs user/Patient.cu", "cru", "Patient", true}, // they add up
		{"system/*.rs", "s", "Condition", true},
		{"system/*.cruds", "cu", "Condition", true},
		{"system/Patient.*", "cu", "Patient", true},
		{"system/Patient.read", "rs", "Patient", true},
		{"system/Patient.read", "c", "Patient", false},
		{"system/Observation.rs?category=laboratory", "r", "Observation", false},
		{"patient/Patient.rs", "r", "Patient", false},
		{"openid profile", "r", "Patient", false},
	} {
		if got := (Session{Rights: one.rights}).May(one.what, one.kind); got != one.want {
			t.Errorf("%q: may %q %s is %v", one.rights, one.what, one.kind, got)
		}
	}
}

func TestThePersonsKeyIsTheirOwn(t *testing.T) {
	seen := map[string]Person{"": {}}
	for _, p := range []Person{{"https://a.example", "1"}, {"https://a.example", "2"}, {"https://b.example", "1"}, {"https://a.example1", ""}, {"", "https://a.example1"}} {
		if other, twice := seen[p.Key()]; twice {
			t.Errorf("%v and %v have the same key", p, other)
		}
		seen[p.Key()] = p
	}
	if (Person{}).Key() != "" {
		t.Error("nobody has a key")
	}
}
