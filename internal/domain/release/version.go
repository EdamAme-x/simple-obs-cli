package release

import (
	"strings"

	"golang.org/x/mod/module"
	"golang.org/x/mod/semver"

	"github.com/EdamAme-x/simple-obs-cli/internal/domain/valid"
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
	return valid.IsSemver(v)
}

// IsRelease reports whether v is a release build (not "dev", not a pseudo-version).
func IsRelease(v string) bool {
	return IsVersion(v) && !module.IsPseudoVersion(Canonical(v))
}

// Newer reports whether latest is newer than current. Both must be full versions
// (shorthand like v1 is rejected so a malformed manifest never triggers a notice).
func Newer(current, latest string) bool {
	return IsVersion(current) && IsVersion(latest) && semver.Compare(Canonical(latest), Canonical(current)) > 0
}
