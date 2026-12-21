// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

//go:build linux

package sdk

import (
	"fmt"
	"net"
	"syscall"
)

func verifyUnixPeerCred(conn net.Conn, expectedUID int, expectedPID int32) error {
	uc, ok := conn.(*net.UnixConn)
	if !ok {
		return nil
	}
	raw, err := uc.SyscallConn()
	if err != nil {
		return fmt.Errorf("sdk: unix syscall conn: %w", err)
	}
	var ucred *syscall.Ucred
	var ctlErr error
	if err := raw.Control(func(fd uintptr) {
		ucred, ctlErr = syscall.GetsockoptUcred(int(fd), syscall.SOL_SOCKET, syscall.SO_PEERCRED)
	}); err != nil {
		return fmt.Errorf("sdk: unix control: %w", err)
	}
	if ctlErr != nil {
		return fmt.Errorf("sdk: getsockopt SO_PEERCRED: %w", ctlErr)
	}
	if int(ucred.Uid) != expectedUID {
		return fmt.Errorf("sdk: UDS peer UID %d != expected %d", ucred.Uid, expectedUID)
	}
	if expectedPID > 0 && int32(ucred.Pid) != expectedPID {
		return fmt.Errorf("sdk: UDS peer PID %d != expected %d", ucred.Pid, expectedPID)
	}
	return nil
}
