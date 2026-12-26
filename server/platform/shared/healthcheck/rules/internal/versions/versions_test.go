// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package versions

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestMajor(t *testing.T) {
	for version, want := range map[string]int{
		"8.15.0":               8,
		"15.4 (Debian 15.4-1)": 15,
		" 16":                  16,
		"2":                    2,
		"9-SNAPSHOT":           9,
	} {
		major, ok := Major(version)
		assert.True(t, ok, version)
		assert.Equal(t, want, major, version)
	}

	for _, version := range []string{"", "v8.1", "unknown"} {
		_, ok := Major(version)
		assert.False(t, ok, version)
	}
}

func TestParseLine(t *testing.T) {
	for version, want := range map[string]Line{
		"11.7.15":    {Major: 11, Minor: 7},
		"12.0":       {Major: 12, Minor: 0},
		"10.11.0-rc": {Major: 10, Minor: 11},
	} {
		got, ok := ParseLine(version)
		assert.True(t, ok, version)
		assert.Equal(t, want, got, version)
	}

	for _, version := range []string{"", "11", "v11.7", "abc.def", "11.x"} {
		_, ok := ParseLine(version)
		assert.False(t, ok, version)
	}
}

func TestLineCompare(t *testing.T) {
	assert.Negative(t, Line{Major: 10, Minor: 11}.Compare(Line{Major: 11, Minor: 0}))
	assert.Negative(t, Line{Major: 11, Minor: 6}.Compare(Line{Major: 11, Minor: 7}))
	assert.Zero(t, Line{Major: 11, Minor: 7}.Compare(Line{Major: 11, Minor: 7}))
	assert.Positive(t, Line{Major: 12, Minor: 0}.Compare(Line{Major: 11, Minor: 11}))
	assert.Equal(t, "11.7", Line{Major: 11, Minor: 7}.String())
}

func TestParseRelease(t *testing.T) {
	for version, want := range map[string]Release{
		"10.11.15":       {Line: Line{Major: 10, Minor: 11}, Patch: 15},
		"12.0":           {Line: Line{Major: 12, Minor: 0}},
		"11.7.0-rc1":     {Line: Line{Major: 11, Minor: 7}},
		"11.1.3.12345":   {Line: Line{Major: 11, Minor: 1}, Patch: 3},
		"10.11.14-cloud": {Line: Line{Major: 10, Minor: 11}, Patch: 14},
	} {
		got, ok := ParseRelease(version)
		assert.True(t, ok, version)
		assert.Equal(t, want, got, version)
	}

	for _, version := range []string{"", "11", "v11.7.1", "11.7.x", "11.7."} {
		_, ok := ParseRelease(version)
		assert.False(t, ok, version)
	}
}

func TestReleaseCompare(t *testing.T) {
	release := func(major, minor, patch int64) Release {
		return Release{Line: Line{Major: major, Minor: minor}, Patch: patch}
	}

	assert.Negative(t, release(10, 11, 14).Compare(release(10, 11, 15)))
	assert.Negative(t, release(10, 11, 15).Compare(release(11, 0, 0)))
	assert.Zero(t, release(11, 7, 2).Compare(release(11, 7, 2)))
	assert.Positive(t, release(12, 0, 0).Compare(release(11, 11, 9)))
	assert.Equal(t, "12.0", release(12, 0, 0).String())
	assert.Equal(t, "10.11.15", release(10, 11, 15).String())
}
