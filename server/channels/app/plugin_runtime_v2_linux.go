// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

//go:build linux

package app

import (
	"os/exec"
	"syscall"
)

// configureMode3SysProcAttr sets PR_SET_PDEATHSIG=SIGTERM on Linux so Mode 3 child
// plugin processes automatically receive SIGTERM if the parent Core process dies.
func configureMode3SysProcAttr(cmd *exec.Cmd) {
	if cmd == nil {
		return
	}
	if cmd.SysProcAttr == nil {
		cmd.SysProcAttr = &syscall.SysProcAttr{}
	}
	cmd.SysProcAttr.Pdeathsig = syscall.SIGTERM
}
