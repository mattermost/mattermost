// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

//go:build linux

package setup

import (
	"os"
	"path/filepath"
	"runtime"
	"syscall"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestProbeKeepsRootAccess(t *testing.T) {
	if os.Geteuid() != 0 {
		t.Skip("requires root")
	}
	const nobody = 65534

	tmp := t.TempDir()
	require.NoError(t, os.Chmod(filepath.Dir(tmp), 0755))
	require.NoError(t, os.Chmod(tmp, 0755))
	parent := filepath.Join(tmp, "state")
	child := filepath.Join(parent, "data")
	require.NoError(t, os.MkdirAll(child, 0750))
	require.NoError(t, os.Chown(parent, nobody, nobody))
	require.NoError(t, os.Chown(child, nobody, nobody))

	t.Run("same thread regains its capabilities", func(t *testing.T) {
		runtime.LockOSThread()
		defer runtime.UnlockOSThread()

		require.NoError(t, probeOnLockedThread(child, nobody, nobody))
		_, err := os.Stat(filepath.Join(parent, "plugins"))
		require.True(t, os.IsNotExist(err), "root lost access to %s: %v", parent, err)

		created := filepath.Join(parent, "after-probe")
		require.NoError(t, os.WriteFile(created, nil, 0600))
		info, err := os.Stat(created)
		require.NoError(t, err)
		require.Equal(t, uint32(0), info.Sys().(*syscall.Stat_t).Uid, "the probe left a non-root filesystem uid on the thread")
	})

	t.Run("repeated probes leave root able to traverse", func(t *testing.T) {
		for range 20 {
			require.NoError(t, probeDirWritableAs(child, nobody, nobody))
			_, err := os.Stat(filepath.Join(parent, "plugins"))
			require.True(t, os.IsNotExist(err), "root lost access to %s: %v", parent, err)
		}
	})
}
