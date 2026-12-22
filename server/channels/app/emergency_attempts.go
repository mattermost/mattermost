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
// by network address, never by account, so nobody can lock an emergency
// account out. Each node keeps its own count.
type emergencyAttempts struct {
	mu       sync.Mutex
	failures map[string]emergencyFailures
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
// false when none is left. While the table is full of other addresses, an
// address it does not hold is refused too, rather than let through uncounted.
func (l *emergencyAttempts) claim(ip string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := l.millis()
	addr := emergencyAddress(ip)
	f, ok := l.failures[addr]
	if !ok && l.fullLocked(now) {
		return false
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

// giveBack returns a claimed attempt that did not fail.
func (l *emergencyAttempts) giveBack(ip string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	addr := emergencyAddress(ip)
	f, ok := l.failures[addr]
	if !ok {
		return
	}
	f.count--
	if f.count <= 0 {
		delete(l.failures, addr)
		return
	}
	l.failures[addr] = f
}

// fullLocked drops the addresses whose window ended and reports whether the
// table is still full.
func (l *emergencyAttempts) fullLocked(now int64) bool {
	if len(l.failures) < emergencyMaxAddresses {
		return false
	}
	for addr, f := range l.failures {
		if now-f.since >= emergencyFailureWindow.Milliseconds() {
			delete(l.failures, addr)
		}
	}
	return len(l.failures) >= emergencyMaxAddresses
}
