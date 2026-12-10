// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package model

import (
	"fmt"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestReleaseLifecycles(t *testing.T) {
	lifecycles := ReleaseLifecycles()
	require.NotEmpty(t, lifecycles)
	floor := lifecycles[len(lifecycles)-1]
	require.True(t, floor.ESR, "the oldest entry must be an ESR")

	t.Run("every version at or above the floor has an entry", func(t *testing.T) {
		entries := map[string]bool{}
		for _, lifecycle := range lifecycles {
			entries[lifecycle.MajorMinor] = true
		}

		for _, version := range versions {
			major, minor, _ := SplitVersion(version)
			majorMinor := fmt.Sprintf("%d.%d", major, minor)
			if compareMajorMinor(majorMinor, floor.MajorMinor) < 0 {
				continue
			}
			assert.True(t, entries[majorMinor], "%s has no release lifecycle entry", majorMinor)
		}
	})

	t.Run("entries are newest first", func(t *testing.T) {
		for i := 1; i < len(lifecycles); i++ {
			assert.Positive(t, compareMajorMinor(lifecycles[i-1].MajorMinor, lifecycles[i].MajorMinor),
				"%s must come before %s", lifecycles[i-1].MajorMinor, lifecycles[i].MajorMinor)
		}
	})

	t.Run("every entry has an EOL date", func(t *testing.T) {
		for _, lifecycle := range lifecycles {
			assert.False(t, lifecycle.EOLDate.IsZero(), lifecycle.MajorMinor)
		}
	})

	t.Run("returns a copy", func(t *testing.T) {
		copied := ReleaseLifecycles()
		copied[0].ESR = !copied[0].ESR
		assert.NotEqual(t, copied[0].ESR, ReleaseLifecycles()[0].ESR)
	})
}

func TestProjectReleaseLifecycles(t *testing.T) {
	table := []ReleaseLifecycle{
		{MajorMinor: "12.3", EOLDate: eolDate(2027, time.April, 15)},
		{MajorMinor: "12.2", EOLDate: eolDate(2027, time.March, 15)},
	}

	t.Run("leaves the table alone when no line is newer", func(t *testing.T) {
		assert.Equal(t, table, projectReleaseLifecycles(table, []string{"12.3.1", "12.3.0", "12.2.0"}))
	})

	t.Run("projects newer lines monthly across a major release", func(t *testing.T) {
		projected := projectReleaseLifecycles(table, []string{"13.0.0", "12.5.1", "12.5.0", "12.4.0", "12.3.0", "12.2.0"})
		assert.Equal(t, []ReleaseLifecycle{
			{MajorMinor: "13.0", EOLDate: eolDate(2027, time.July, 15)},
			{MajorMinor: "12.5", EOLDate: eolDate(2027, time.June, 15)},
			{MajorMinor: "12.4", EOLDate: eolDate(2027, time.May, 15)},
		}, projected[:3])
		assert.Equal(t, table, projected[3:])
	})

	t.Run("counts from the newest regular release past an ESR", func(t *testing.T) {
		withESR := append([]ReleaseLifecycle{{MajorMinor: "12.4", EOLDate: eolDate(2028, time.February, 15), ESR: true}}, table...)
		projected := projectReleaseLifecycles(withESR, []string{"12.5.0", "12.4.0", "12.3.0"})
		assert.Equal(t, ReleaseLifecycle{MajorMinor: "12.5", EOLDate: eolDate(2027, time.June, 15)}, projected[0])
		assert.Equal(t, withESR, projected[1:])
	})

	t.Run("keeps projecting a line below an explicit ESR", func(t *testing.T) {
		esr := ReleaseLifecycle{MajorMinor: "12.5", EOLDate: eolDate(2028, time.March, 15), ESR: true}
		projected := projectReleaseLifecycles(append([]ReleaseLifecycle{esr}, table...), []string{"12.5.0", "12.4.0", "12.3.0"})
		assert.Equal(t, append([]ReleaseLifecycle{
			esr,
			{MajorMinor: "12.4", EOLDate: eolDate(2027, time.May, 15)},
		}, table...), projected)
	})

	t.Run("a version added without an entry is covered", func(t *testing.T) {
		newest, _, _ := SplitVersion(releaseLifecycles[0].MajorMinor)
		next := fmt.Sprintf("%d.0.0", newest+1)
		projected := projectReleaseLifecycles(releaseLifecycles, append([]string{next}, versions...))
		assert.Equal(t, fmt.Sprintf("%d.0", newest+1), projected[0].MajorMinor)
		assert.False(t, projected[0].ESR)
	})
}
