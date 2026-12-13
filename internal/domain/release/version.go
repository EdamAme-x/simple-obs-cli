package release

import (
	"strings"

	"golang.org/x/mod/module"
	"golang.org/x/mod/semver"
)

// Canonical adds the leading "v" when missing.
func Canonical(v string) string {
	if v != "" && !strings.HasPrefix(v, "v") {
		return "v" + v
	}
	return v
}

// IsVersion reports whether v is a full semantic version (vX.Y.Z[-pre], "v" optional).
func IsVersion(v string) bool {
	c := Canonical(v)
	return semver.IsValid(c) && semver.Canonical(c) == c
}

// IsRelease reports whether v is a release build (not "dev", not a pseudo-version).
func IsRelease(v string) bool {
	c := Canonical(v)
	return semver.IsValid(c) && !module.IsPseudoVersion(c) && semver.Build(c) == ""
}

// Newer reports whether latest is newer than current; invalid versions never are.
func Newer(current, latest string) bool {
	c, l := Canonical(current), Canonical(latest)
	return semver.IsValid(c) && semver.IsValid(l) && semver.Compare(l, c) > 0
}
