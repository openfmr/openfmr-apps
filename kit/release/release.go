// Package release knows which version of OpenFMR this is, and compares versions.
package release

import (
	"regexp"
	"strconv"
	"strings"
)

// Version is the version of the clinic app and of what it can be set up with. Raise it when a setup
// can hold something new, or something that was allowed is refused. A build can set another:
// -ldflags "-X github.com/openfmr/openfmr-apps/kit/release.Version=0.2.0"
var Version = "0.1.0"

var shape = regexp.MustCompile(`^(0|[1-9]\d{0,5})\.(0|[1-9]\d{0,5})\.(0|[1-9]\d{0,5})$`)

// Valid says whether this is a version, such as "1.4.0".
func Valid(version string) bool { return shape.MatchString(version) }

// Compare returns less than 0 if a is older than b, 0 if they are the same, and more if a is newer.
func Compare(a, b string) int {
	x, y := strings.Split(a, "."), strings.Split(b, ".")
	for i := range min(len(x), len(y)) {
		m, _ := strconv.Atoi(x[i])
		n, _ := strconv.Atoi(y[i])
		if m != n {
			return m - n
		}
	}
	return len(x) - len(y)
}

// Within says whether a version lies between two others, both included.
func Within(version, from, to string) bool {
	return Valid(version) && Compare(from, version) <= 0 && Compare(version, to) <= 0
}
