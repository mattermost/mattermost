// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package version

import (
	"testing"

	"github.com/mattermost/mattermost/server/v8/platform/shared/healthcheck/rules/internal/versions"
	"github.com/stretchr/testify/assert"
)

func TestLookup(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		version    versions.Line
		running    string
		belowFloor bool
		ok         bool
	}{
		{version: versions.Line{Major: 11, Minor: 8}, running: "11.8", ok: true},
		{version: versions.Line{Major: 12, Minor: 0}, running: "12.0", ok: true},
		{version: versions.Line{Major: 11, Minor: 0}, running: "11.0", ok: true},
		{version: versions.Line{Major: 10, Minor: 5}, running: "10.5", ok: true},
		{version: versions.Line{Major: 10, Minor: 4}, belowFloor: true, ok: true},
		{version: versions.Line{Major: 9, Minor: 11}, belowFloor: true, ok: true},
		{version: versions.Line{Major: 12, Minor: 1}},
		{version: versions.Line{Major: 11, Minor: 5}},
	} {
		running, belowFloor, ok := lookup(stubTable, tc.version)
		assert.Equal(t, tc.ok, ok, tc.version.String())
		assert.Equal(t, tc.belowFloor, belowFloor, tc.version.String())
		assert.Equal(t, tc.running, running.MajorMinor, tc.version.String())
	}
}
