package doctor

import (
	"regexp"
	"strconv"
	"strings"
)

// versionTriple matches the first MAJOR.MINOR.PATCH triple in a version
// string — the same `[0-9]+\.[0-9]+\.[0-9]+` the gates.json alma-pin
// fragment greps out of `alma --version`.
var versionTriple = regexp.MustCompile(`[0-9]+\.[0-9]+\.[0-9]+`)

// parseVersion returns the first MAJOR.MINOR.PATCH triple in s as three
// ints, or ok=false when s carries none (e.g. "dev-build").
func parseVersion(s string) (major, minor, patch int, ok bool) {
	m := versionTriple.FindString(s)
	if m == "" {
		return 0, 0, 0, false
	}
	parts := strings.Split(m, ".")
	nums := [3]int{}
	for i, p := range parts {
		n, err := strconv.Atoi(p)
		if err != nil {
			return 0, 0, 0, false
		}
		nums[i] = n
	}
	return nums[0], nums[1], nums[2], true
}

// firstVersion returns the first MAJOR.MINOR.PATCH triple in s ("" when
// none), so Detail never carries raw stdout beyond the parsed version.
func firstVersion(s string) string {
	return versionTriple.FindString(s)
}

// versionAtLeast reports whether found >= pin, comparing MAJOR, then
// MINOR, then PATCH numerically. Either side without a parseable triple
// is false: an unreadable version is never "new enough".
func versionAtLeast(found, pin string) bool {
	fm, fn, fp, ok := parseVersion(found)
	if !ok {
		return false
	}
	pm, pn, pp, ok := parseVersion(pin)
	if !ok {
		return false
	}
	switch {
	case fm != pm:
		return fm > pm
	case fn != pn:
		return fn > pn
	default:
		return fp >= pp
	}
}
