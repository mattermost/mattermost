// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package main

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/mattermost/mattermost/server/public/model"
)

func eolDate(year int, month time.Month, day int) time.Time {
	return time.Date(year, month, day, 0, 0, 0, 0, time.UTC)
}

// published is the table as published on the releases page, newest first.
var published = []model.ReleaseLifecycle{
	{MajorMinor: "12.3", EOLDate: eolDate(2027, time.April, 15)},
	{MajorMinor: "12.2", EOLDate: eolDate(2027, time.March, 15)},
	{MajorMinor: "12.1", EOLDate: eolDate(2027, time.February, 15)},
	{MajorMinor: "12.0", EOLDate: eolDate(2027, time.January, 15)},
	{MajorMinor: "11.11", EOLDate: eolDate(2026, time.December, 15)},
	{MajorMinor: "11.10", EOLDate: eolDate(2026, time.November, 15)},
	{MajorMinor: "11.9", EOLDate: eolDate(2026, time.October, 15)},
	{MajorMinor: "11.8", EOLDate: eolDate(2026, time.September, 15)},
	{MajorMinor: "11.7", EOLDate: eolDate(2027, time.May, 15), ESR: true},
	{MajorMinor: "11.6", EOLDate: eolDate(2026, time.July, 15)},
	{MajorMinor: "11.5", EOLDate: eolDate(2026, time.June, 15)},
	{MajorMinor: "11.4", EOLDate: eolDate(2026, time.May, 15)},
	{MajorMinor: "11.3", EOLDate: eolDate(2026, time.April, 15)},
	{MajorMinor: "11.2", EOLDate: eolDate(2026, time.March, 15)},
	{MajorMinor: "11.1", EOLDate: eolDate(2026, time.February, 15)},
	{MajorMinor: "11.0", EOLDate: eolDate(2026, time.January, 15)},
	{MajorMinor: "10.12", EOLDate: eolDate(2025, time.December, 15)},
	{MajorMinor: "10.11", EOLDate: eolDate(2026, time.August, 15), ESR: true},
}

func TestNextLifecycle(t *testing.T) {
	t.Run("reproduces every published entry from the ones before it", func(t *testing.T) {
		for i := len(published) - 3; i >= 0; i-- {
			entry, err := nextLifecycle(published[i+1:], published[i].MajorMinor)
			require.NoError(t, err)
			assert.Equal(t, published[i], entry)
		}
	})

	t.Run("continues the cadence past the published table", func(t *testing.T) {
		table := slices.Clone(published)
		for _, want := range []model.ReleaseLifecycle{
			{MajorMinor: "12.4", EOLDate: eolDate(2028, time.February, 15), ESR: true},
			{MajorMinor: "12.5", EOLDate: eolDate(2027, time.June, 15)},
			{MajorMinor: "12.6", EOLDate: eolDate(2027, time.July, 15)},
			{MajorMinor: "12.7", EOLDate: eolDate(2027, time.August, 15)},
			{MajorMinor: "12.8", EOLDate: eolDate(2027, time.September, 15)},
			{MajorMinor: "12.9", EOLDate: eolDate(2027, time.October, 15)},
			{MajorMinor: "12.10", EOLDate: eolDate(2027, time.November, 15)},
			{MajorMinor: "12.11", EOLDate: eolDate(2027, time.December, 15)},
			{MajorMinor: "13.0", EOLDate: eolDate(2028, time.January, 15)},
			{MajorMinor: "13.1", EOLDate: eolDate(2028, time.November, 15), ESR: true},
		} {
			entry, err := nextLifecycle(table, want.MajorMinor)
			require.NoError(t, err)
			assert.Equal(t, want, entry)
			table = append([]model.ReleaseLifecycle{entry}, table...)
		}
	})

	t.Run("rejects a line that is not newer than the table", func(t *testing.T) {
		_, err := nextLifecycle(published, "12.3")
		assert.ErrorContains(t, err, "not newer")
	})

	t.Run("rejects a line that skips a release", func(t *testing.T) {
		for _, line := range []string{"12.5", "13.1", "14.0"} {
			_, err := nextLifecycle(published, line)
			assert.ErrorContains(t, err, "does not directly follow", line)
		}
	})

	t.Run("accepts the next major release", func(t *testing.T) {
		entry, err := nextLifecycle(published, "13.0")
		require.NoError(t, err)
		assert.Equal(t, "13.0", entry.MajorMinor)
	})
}

func TestRun(t *testing.T) {
	writeTable := func(t *testing.T) string {
		src, err := os.ReadFile(filepath.Join("..", "..", "public", "model", "version_lifecycle.go"))
		require.NoError(t, err)
		file := filepath.Join(t.TempDir(), "version_lifecycle.go")
		require.NoError(t, os.WriteFile(file, src, 0o600))
		return file
	}

	t.Run("adds the next line to the real table", func(t *testing.T) {
		table := model.ReleaseLifecycles()
		major, minor, _ := model.SplitVersion(table[0].MajorMinor)
		file := writeTable(t)

		require.NoError(t, run(fmt.Sprintf("%d.%d.0", major, minor+1), file, table))

		want, err := nextLifecycle(table, fmt.Sprintf("%d.%d", major, minor+1))
		require.NoError(t, err)
		src, err := os.ReadFile(file)
		require.NoError(t, err)
		assert.Contains(t, string(src), string(tableStart)+formatEntry(want)+formatEntry(table[0]))
	})

	t.Run("leaves a line that has an entry alone", func(t *testing.T) {
		file := writeTable(t)
		before, err := os.ReadFile(file)
		require.NoError(t, err)

		require.NoError(t, run(model.ReleaseLifecycles()[0].MajorMinor+".1", file, model.ReleaseLifecycles()))

		after, err := os.ReadFile(file)
		require.NoError(t, err)
		assert.Equal(t, before, after)
	})

	t.Run("rejects a malformed version", func(t *testing.T) {
		assert.ErrorContains(t, run("12.4", writeTable(t), published), "must look like")
	})
}

func TestFormatEntry(t *testing.T) {
	assert.Equal(t, `	{MajorMinor: "12.4", EOLDate: eolDate(2028, time.February, 15), ESR: true},`+"\n",
		formatEntry(model.ReleaseLifecycle{MajorMinor: "12.4", EOLDate: eolDate(2028, time.February, 15), ESR: true}))
	assert.Equal(t, `	{MajorMinor: "12.3", EOLDate: eolDate(2027, time.April, 15)},`+"\n", formatEntry(published[0]))
}
