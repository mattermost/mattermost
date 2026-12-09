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
