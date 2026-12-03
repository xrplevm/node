package types_test

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/xrplevm/node/v12/x/fastupgrade/types"
)

func TestParseVersion(t *testing.T) {
	tt := []struct {
		name             string
		input            string
		allowPrereleases bool
		expectedVersion  types.Version
		expectedOk       bool
	}{
		{
			name:            "should pass - major version",
			input:           "v12.0.0",
			expectedVersion: types.Version{Major: 12},
			expectedOk:      true,
		},
		{
			name:            "should pass - minor with two digits",
			input:           "v12.10.3",
			expectedVersion: types.Version{Major: 12, Minor: 10, Patch: 3},
			expectedOk:      true,
		},
		{
			name:       "should pass - all components zero",
			input:      "v0.0.0",
			expectedOk: true,
		},
		{
			name:            "should pass - largest uint64 component",
			input:           "v18446744073709551615.0.0",
			expectedVersion: types.Version{Major: 18446744073709551615},
			expectedOk:      true,
		},
		{
			name:  "should fail - component overflows uint64",
			input: "v18446744073709551616.0.0",
		},
		{
			name:  "should fail - no v prefix",
			input: "12.1.0",
		},
		{
			name:  "should fail - uppercase prefix",
			input: "V12.1.0",
		},
		{
			name:  "should fail - no dots",
			input: "v12",
		},
		{
			name:  "should fail - two components",
			input: "v12.1",
		},
		{
			name:  "should fail - four components",
			input: "v12.1.0.0",
		},
		{
			name:  "should fail - leading zero in minor",
			input: "v12.01.0",
		},
		{
			name:  "should fail - leading zero in major",
			input: "v012.1.0",
		},
		{
			name:  "should fail - leading zero in patch",
			input: "v12.1.00",
		},
		{
			name:  "should fail - suffix",
			input: "v12.1.0-rc1",
		},
		{
			name:  "should fail - signed component",
			input: "v12.+1.0",
		},
		{
			name:  "should fail - empty component",
			input: "v12..0",
		},
		{
			name:  "should fail - trailing space",
			input: "v12.1.0 ",
		},
		{
			name:  "should fail - empty name",
			input: "",
		},
		{
			name:             "should pass - stable version when prereleases allowed",
			input:            "v12.1.0",
			allowPrereleases: true,
			expectedVersion:  types.Version{Major: 12, Minor: 1},
			expectedOk:       true,
		},
		{
			name:             "should pass - prerelease rc when allowed",
			input:            "v12.1.0-rc.1",
			allowPrereleases: true,
			expectedVersion:  types.Version{Major: 12, Minor: 1, Prerelease: "rc.1"},
			expectedOk:       true,
		},
		{
			name:             "should pass - prerelease beta when allowed",
			input:            "v12.1.0-beta.2",
			allowPrereleases: true,
			expectedVersion:  types.Version{Major: 12, Minor: 1, Prerelease: "beta.2"},
			expectedOk:       true,
		},
		{
			name:             "should pass - alphanumeric prerelease identifier with leading zero",
			input:            "v12.1.0-rc.01a",
			allowPrereleases: true,
			expectedVersion:  types.Version{Major: 12, Minor: 1, Prerelease: "rc.01a"},
			expectedOk:       true,
		},
		{
			name:             "should pass - numeric zero prerelease identifier",
			input:            "v12.1.0-rc.0",
			allowPrereleases: true,
			expectedVersion:  types.Version{Major: 12, Minor: 1, Prerelease: "rc.0"},
			expectedOk:       true,
		},
		{
			name:             "should pass - uppercase and hyphen in prerelease tag",
			input:            "v12.1.0-RC-1",
			allowPrereleases: true,
			expectedVersion:  types.Version{Major: 12, Minor: 1, Prerelease: "RC-1"},
			expectedOk:       true,
		},
		{
			name:             "should fail - empty prerelease suffix",
			input:            "v12.1.0-",
			allowPrereleases: true,
		},
		{
			name:             "should fail - prerelease suffix with trailing space",
			input:            "v12.1.0-rc.1 ",
			allowPrereleases: true,
		},
		{
			name:             "should fail - numeric prerelease identifier with leading zero",
			input:            "v12.1.0-rc.01",
			allowPrereleases: true,
		},
		{
			name:             "should fail - empty prerelease identifier",
			input:            "v12.1.0-rc..1",
			allowPrereleases: true,
		},
		{
			name:             "should fail - prerelease identifier with invalid character",
			input:            "v12.1.0-rc_1",
			allowPrereleases: true,
		},
	}

	for _, tc := range tt {
		t.Run(tc.name, func(t *testing.T) {
			version, ok := types.ParseVersion(tc.input, tc.allowPrereleases)

			require.Equal(t, tc.expectedOk, ok)
			require.Equal(t, tc.expectedVersion, version)
		})
	}
}

func TestVersion_IsUpgradeOf(t *testing.T) {
	stable := types.Version{Major: 12, Minor: 3}
	rc := func(tag string) types.Version { return types.Version{Major: 12, Minor: 4, Prerelease: tag} }

	tt := []struct {
		name     string
		base     types.Version
		target   types.Version
		expected bool
	}{
		{name: "should pass - next minor", base: stable, target: types.Version{Major: 12, Minor: 4}, expected: true},
		{name: "should pass - higher minor beats higher base patch", base: types.Version{Major: 12, Minor: 3, Patch: 5}, target: types.Version{Major: 12, Minor: 4}, expected: true},
		{name: "should pass - later minor", base: stable, target: types.Version{Major: 12, Minor: 9}, expected: true},
		{name: "should pass - minor prerelease from stable", base: stable, target: rc("rc.1"), expected: true},
		{name: "should pass - later minor from prerelease", base: rc("rc.1"), target: types.Version{Major: 12, Minor: 5}, expected: true},
		{name: "should pass - next rc on same minor", base: rc("rc.1"), target: rc("rc.2"), expected: true},
		{name: "should pass - numeric identifiers compare by value", base: rc("rc.2"), target: rc("rc.10"), expected: true},
		{name: "should pass - numeric prerelease identifier before text", base: rc("1"), target: rc("0a"), expected: true},
		{name: "should pass - beta before rc", base: rc("beta.3"), target: rc("rc.1"), expected: true},
		{name: "should pass - shorter tag before longer", base: rc("rc"), target: rc("rc.1"), expected: true},
		{name: "should pass - final release after prerelease", base: rc("rc.2"), target: types.Version{Major: 12, Minor: 4}, expected: true},
		{name: "should pass - next patch", base: stable, target: types.Version{Major: 12, Minor: 3, Patch: 1}, expected: true},
		{name: "should pass - patch prerelease after the stable base", base: stable, target: types.Version{Major: 12, Minor: 3, Patch: 1, Prerelease: "rc.1"}, expected: true},
		{name: "should pass - higher patch final after a prerelease", base: types.Version{Major: 12, Minor: 3, Patch: 2, Prerelease: "rc.1"}, target: types.Version{Major: 12, Minor: 3, Patch: 2}, expected: true},
		{name: "should fail - lower patch than a prerelease base", base: types.Version{Major: 12, Minor: 3, Patch: 2, Prerelease: "rc.1"}, target: types.Version{Major: 12, Minor: 3, Patch: 1}},
		{name: "should fail - lower patch", base: types.Version{Major: 12, Minor: 3, Patch: 2}, target: types.Version{Major: 12, Minor: 3, Patch: 1}},
		{name: "should fail - same stable release", base: stable, target: stable},
		{name: "should fail - same prerelease", base: rc("rc.1"), target: rc("rc.1")},
		{name: "should fail - previous rc", base: rc("rc.2"), target: rc("rc.1")},
		{name: "should fail - rc.2 after rc.10", base: rc("rc.10"), target: rc("rc.2")},
		{name: "should fail - text prerelease identifier after numeric", base: rc("0a"), target: rc("1")},
		{name: "should fail - beta after rc", base: rc("rc.1"), target: rc("beta.3")},
		{name: "should fail - shorter tag after longer", base: rc("rc.1"), target: rc("rc")},
		{name: "should fail - prerelease after its final release", base: types.Version{Major: 12, Minor: 4}, target: rc("rc.1")},
		{name: "should fail - lower minor", base: stable, target: types.Version{Major: 12, Minor: 2}},
		{name: "should fail - lower minor with higher patch", base: stable, target: types.Version{Major: 12, Minor: 2, Patch: 9}},
		{name: "should fail - higher major", base: stable, target: types.Version{Major: 13, Minor: 4}},
		{name: "should fail - higher major prerelease", base: stable, target: types.Version{Major: 13, Prerelease: "rc.1"}},
		{name: "should fail - lower major", base: stable, target: types.Version{Major: 11, Minor: 4}},
	}

	for _, tc := range tt {
		t.Run(tc.name, func(t *testing.T) {
			require.Equal(t, tc.expected, tc.target.IsUpgradeOf(tc.base))
		})
	}
}
