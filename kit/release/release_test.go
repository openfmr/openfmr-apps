package release

import "testing"

func TestVersions(t *testing.T) {
	if !Valid(Version) || Valid("1.0") || Valid("v1.0.0") || Valid("01.0.0") || Valid("") {
		t.Error("a version has three numbers")
	}
	for _, c := range []struct {
		version, from, to string
		in                bool
	}{{"1.10.0", "1.9.0", "2.0.0", true}, {"1.9.0", "1.9.0", "1.9.0", true}, {"1.8.9", "1.9.0", "2.0.0", false}, {"2.0.1", "1.9.0", "2.0.0", false}, {"", "0.0.0", "9.0.0", false}} {
		if Within(c.version, c.from, c.to) != c.in {
			t.Error(c)
		}
	}
}
