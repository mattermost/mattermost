// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package app

import (
	"net/netip"
	"sync"
	"time"

	"github.com/mattermost/mattermost/server/public/model"
)

const (
	emergencyMaxFailures    = 5
	emergencyFailureWindow  = 15 * time.Minute
	emergencyMaxAddresses   = 10000
	emergencyUnknownAddress = "unknown"
)

// emergencyAttempts limits failed emergency sign-ins and setup link attempts
// by network address, and emergency sign-ins also by the account being tried,
// so attempts spread over many addresses still slow down. Each node keeps
// its own count. A full table drops its oldest entries instead of refusing
// everyone; the limits above are what an attacker then faces.
type emergencyAttempts struct {
	mu       sync.Mutex
	failures map[string]emergencyFailures
	accounts map[string]emergencyFailures
	now      func() int64
}

type emergencyFailures struct {
	count int
	since int64
}

func (l *emergencyAttempts) millis() int64 {
	if l.now != nil {
		return l.now()
	}
	return model.GetMillis()
}

// emergencyAddress is the address failures are counted under. An IPv6 address
// counts as its /64, the smallest network a single customer is given.
func emergencyAddress(ip string) string {
	addr, err := netip.ParseAddr(ip)
	if err != nil {
		return emergencyUnknownAddress
	}
	addr = addr.Unmap().WithZone("")
	if addr.Is6() {
		return netip.PrefixFrom(addr, 64).Masked().String()
	}
	return addr.String()
}

// claim takes one of the address's attempts in this window before anything is
// checked, so that attempts made together cannot pass the limit. It reports
// false when none is left. A full table makes room by dropping its oldest
// addresses, so nobody can block emergency access for everyone by filling it.
func (l *emergencyAttempts) claim(ip string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := l.millis()
	addr := emergencyAddress(ip)
	f, ok := l.failures[addr]
	if !ok {
		makeRoomForFailures(l.failures, now)
	}
	if !ok || now-f.since >= emergencyFailureWindow.Milliseconds() {
		f = emergencyFailures{since: now}
	}
	if f.count >= emergencyMaxFailures {
		return false
	}
	f.count++
	if l.failures == nil {
		l.failures = map[string]emergencyFailures{}
	}
	l.failures[addr] = f
	return true
}

// claimAccount takes one of the account's emergency sign-in attempts in this
// window. It is claimed once the account is known, before its password is
// checked, so spreading attempts over addresses cannot pass it.
func (l *emergencyAttempts) claimAccount(userID string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := l.millis()
	f, ok := l.accounts[userID]
	if !ok {
		makeRoomForFailures(l.accounts, now)
	}
	if !ok || now-f.since >= emergencyFailureWindow.Milliseconds() {
		f = emergencyFailures{since: now}
	}
	if f.count >= emergencyMaxFailures {
		return false
	}
	f.count++
	if l.accounts == nil {
		l.accounts = map[string]emergencyFailures{}
	}
	l.accounts[userID] = f
	return true
}

// giveBack returns a claimed address attempt that did not fail.
func (l *emergencyAttempts) giveBack(ip string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	giveBackFailure(l.failures, emergencyAddress(ip))
}

// giveBackAccount returns a claimed account attempt that did not fail.
func (l *emergencyAttempts) giveBackAccount(userID string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	giveBackFailure(l.accounts, userID)
}

func giveBackFailure(failures map[string]emergencyFailures, key string) {
	f, ok := failures[key]
	if !ok {
		return
	}
	f.count--
	if f.count <= 0 {
		delete(failures, key)
		return
	}
	failures[key] = f
}

// makeRoomForFailures drops the entries whose window ended and, while the
// table is still full, the oldest ones, so a new key always fits.
func makeRoomForFailures(failures map[string]emergencyFailures, now int64) {
	if len(failures) < emergencyMaxAddresses {
		return
	}
	for key, f := range failures {
		if now-f.since >= emergencyFailureWindow.Milliseconds() {
			delete(failures, key)
		}
	}
	for len(failures) >= emergencyMaxAddresses {
		oldestKey := ""
		var oldest emergencyFailures
		first := true
		for key, f := range failures {
			if first || f.since < oldest.since || (f.since == oldest.since && key < oldestKey) {
				oldestKey, oldest, first = key, f, false
			}
		}
		delete(failures, oldestKey)
	}
}
