// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

//go:build !linux

package app

import "os/exec"

// configureMode3SysProcAttr is a no-op on non-Linux platforms where Pdeathsig is unavailable.
func configureMode3SysProcAttr(_ *exec.Cmd) {}
