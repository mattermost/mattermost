// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package model

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
)

// TODO(MM-72916): Remove before merging. Fails on the first attempt in each
// CI job and passes on gotestsum's retry, to exercise the flaky-test report.
func TestIntentionalFlakeMM72916(t *testing.T) {
	marker := filepath.Join(os.TempDir(), "mm-72916-intentional-flake")
	_, err := os.Stat(marker)
	firstAttempt := os.IsNotExist(err)
	require.NoError(t, os.WriteFile(marker, nil, 0o600))

	t.Logf("first attempt: %v, marker: %s", firstAttempt, marker)
	require.False(t, firstAttempt, "intentional flake for MM-72916: this assertion fails on the first attempt only")
}
