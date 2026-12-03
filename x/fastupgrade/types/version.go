package types

import (
	"strconv"
	"strings"
)

// Version is a vMAJOR.MINOR.PATCH upgrade name, with an optional -<prerelease>
// tag when allowPrereleases is true.
type Version struct {
	Major, Minor, Patch uint64
	// Prerelease is the text after the first "-", empty for a final release.
	Prerelease string
}

// ParseVersion parses a strict vMAJOR.MINOR.PATCH name: three decimal
// components without signs or leading zeros. When allowPrereleases is true, a
// -<prerelease> tag (such as -rc.1 or -beta.1) is also accepted: dot-separated
// identifiers of [0-9A-Za-z-], where a numeric identifier has no leading zero.
func ParseVersion(name string, allowPrereleases bool) (Version, bool) {
	core := name
	prerelease := ""
	if allowPrereleases {
		if base, suffix, ok := strings.Cut(name, "-"); ok {
			if !validPrerelease(suffix) {
				return Version{}, false
			}
			core = base
			prerelease = suffix
		}
	}
	rest, ok := strings.CutPrefix(core, "v")
	if !ok {
		return Version{}, false
	}
	majorStr, rest, ok := strings.Cut(rest, ".")
	if !ok {
		return Version{}, false
	}
	minorStr, patchStr, ok := strings.Cut(rest, ".")
	if !ok {
		return Version{}, false
	}
	major, ok := parseComponent(majorStr)
	if !ok {
		return Version{}, false
	}
	minor, ok := parseComponent(minorStr)
	if !ok {
		return Version{}, false
	}
	patch, ok := parseComponent(patchStr)
	if !ok {
		return Version{}, false
	}
	return Version{Major: major, Minor: minor, Patch: patch, Prerelease: prerelease}, true
}

func parseComponent(s string) (uint64, bool) {
	if s == "" || (len(s) > 1 && s[0] == '0') {
		return 0, false
	}
	n, err := strconv.ParseUint(s, 10, 64)
	return n, err == nil
}

func validPrerelease(s string) bool {
	for _, id := range strings.Split(s, ".") {
		if id == "" {
			return false
		}
		numeric := true
		for _, c := range id {
			switch {
			case c >= '0' && c <= '9':
			case c >= 'a' && c <= 'z', c >= 'A' && c <= 'Z', c == '-':
				numeric = false
			default:
				return false
			}
		}
		if numeric && len(id) > 1 && id[0] == '0' {
			return false
		}
	}
	return true
}

// IsUpgradeOf reports whether v has the same major as base and comes later in
// release order, as in semver: a higher minor or patch, or the same
// MAJOR.MINOR.PATCH with a later prerelease state. A prerelease comes before
// its final release, and prerelease tags compare as in semver (rc.2 before
// rc.10, alpha before beta).
func (v Version) IsUpgradeOf(base Version) bool {
	if v.Major != base.Major {
		return false
	}
	if v.Minor != base.Minor {
		return v.Minor > base.Minor
	}
	if v.Patch != base.Patch {
		return v.Patch > base.Patch
	}
	switch {
	case v.Prerelease == "":
		return base.Prerelease != ""
	case base.Prerelease == "":
		return false
	}
	return comparePrerelease(v.Prerelease, base.Prerelease) > 0
}

// comparePrerelease orders two valid prerelease tags as semver does: numeric
// identifiers by value and before text ones, text by byte order, and a tag
// that is a prefix of the other before it.
func comparePrerelease(a, b string) int {
	as, bs := strings.Split(a, "."), strings.Split(b, ".")
	for i := 0; i < len(as) && i < len(bs); i++ {
		if c := compareIdentifier(as[i], bs[i]); c != 0 {
			return c
		}
	}
	return len(as) - len(bs)
}

func compareIdentifier(a, b string) int {
	aNum, bNum := isNumeric(a), isNumeric(b)
	switch {
	case aNum && bNum:
		// No leading zeros, so a longer number is a larger one.
		if len(a) != len(b) {
			return len(a) - len(b)
		}
		return strings.Compare(a, b)
	case aNum:
		return -1
	case bNum:
		return 1
	}
	return strings.Compare(a, b)
}

func isNumeric(s string) bool {
	for _, c := range s {
		if c < '0' || c > '9' {
			return false
		}
	}
	return true
}
