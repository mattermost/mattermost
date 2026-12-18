// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

//go:build linux

package setup

import (
	"fmt"
	"os"
	"os/user"
	"runtime"
	"strconv"
	"syscall"

	"golang.org/x/sys/unix"
)

// probeDirWritableAs changes credentials on the current OS thread. The probe
// runs on a goroutine that exits with its thread still locked, so Go discards
// that thread instead of handing it back to other goroutines.
func probeDirWritableAs(dir string, uid, gid int) error {
	result := make(chan error, 1)
	go func() {
		runtime.LockOSThread()
		result <- probeOnLockedThread(dir, uid, gid)
	}()
	return <-result
}

func probeOnLockedThread(dir string, uid, gid int) error {
	groups, err := serviceGroups(uid, gid)
	if err != nil {
		return err
	}
	prevGroups, err := unix.Getgroups()
	if err != nil {
		return fmt.Errorf("cannot read groups: %w", err)
	}
	if err = unix.Setgroups(groups); err != nil {
		return fmt.Errorf("cannot set groups for uid %d: %w", uid, err)
	}
	defer func() { _ = unix.Setgroups(prevGroups) }()

	restoreCaps, err := dropDACCapabilities()
	if err != nil {
		return err
	}
	defer restoreCaps()

	prevUID, err := unix.SetfsuidRetUid(uid)
	if err != nil {
		return fmt.Errorf("cannot switch filesystem user to %d: %w", uid, err)
	}
	defer func() { _, _ = unix.SetfsuidRetUid(prevUID) }()

	current, err := unix.SetfsuidRetUid(uid)
	if err != nil || current != uid {
		return fmt.Errorf("cannot switch filesystem user to %d", uid)
	}

	prevGID, err := unix.SetfsgidRetGid(gid)
	if err != nil {
		return fmt.Errorf("cannot switch filesystem group to %d: %w", gid, err)
	}
	defer func() { _, _ = unix.SetfsgidRetGid(prevGID) }()

	return createProbeFile(dir)
}

func serviceGroups(uid, gid int) ([]int, error) {
	ids := []int{gid}
	seen := map[int]bool{gid: true}
	account, err := user.LookupId(strconv.Itoa(uid))
	if err != nil {
		return ids, nil
	}
	extra, err := account.GroupIds()
	if err != nil {
		return ids, nil
	}
	for _, raw := range extra {
		n, convErr := strconv.Atoi(raw)
		if convErr != nil || seen[n] {
			continue
		}
		seen[n] = true
		ids = append(ids, n)
	}
	return ids, nil
}

func dropDACCapabilities() (func(), error) {
	hdr := unix.CapUserHeader{Version: unix.LINUX_CAPABILITY_VERSION_3}
	var data [2]unix.CapUserData
	if err := unix.Capget(&hdr, &data[0]); err != nil {
		return nil, fmt.Errorf("cannot read capabilities: %w", err)
	}
	saved := data
	// Only the effective set: a capability removed from the permitted set can't be raised again.
	for _, cap := range []int{unix.CAP_DAC_OVERRIDE, unix.CAP_DAC_READ_SEARCH, unix.CAP_FOWNER} {
		data[cap/32].Effective &^= uint32(1) << (uint(cap) % 32)
	}
	if err := unix.Capset(&hdr, &data[0]); err != nil {
		return nil, fmt.Errorf("cannot drop directory-override capabilities: %w", err)
	}
	return func() {
		restore := unix.CapUserHeader{Version: unix.LINUX_CAPABILITY_VERSION_3}
		_ = unix.Capset(&restore, &saved[0])
	}, nil
}

func statOwnership(path string) (pathOwnership, error) {
	info, err := os.Stat(path)
	if err != nil {
		return pathOwnership{}, err
	}
	stat, ok := info.Sys().(*syscall.Stat_t)
	if !ok {
		return pathOwnership{}, fmt.Errorf("cannot read the owner of %s", path)
	}
	return pathOwnership{uid: int(stat.Uid), gid: int(stat.Gid), mode: info.Mode()}, nil
}

func fileOwner(path string) string {
	info, err := os.Stat(path)
	if err != nil {
		return "unknown"
	}
	stat, ok := info.Sys().(*syscall.Stat_t)
	if !ok {
		return "unknown"
	}
	if account, err := user.LookupId(strconv.Itoa(int(stat.Uid))); err == nil {
		return account.Username
	}
	return strconv.Itoa(int(stat.Uid))
}
