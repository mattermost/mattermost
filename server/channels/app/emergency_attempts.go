// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package app

import (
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

func emergencyAddress(ip string) string {
	if ip == "" {
		return emergencyUnknownAddress
	}
	return ip
}

// blocked reports whether the address used up its failures in this window.
// While the table is full of other addresses, an address it does not hold is
// blocked too, rather than let through uncounted.
func (l *emergencyAttempts) blocked(ip string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := l.millis()
	f, ok := l.failures[emergencyAddress(ip)]
	if !ok {
		return l.fullLocked(now)
	}
	return now-f.since < emergencyFailureWindow.Milliseconds() && f.count >= emergencyMaxFailures
}

func (l *emergencyAttempts) fail(ip string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := l.millis()
	addr := emergencyAddress(ip)
	f, ok := l.failures[addr]
	if !ok && l.fullLocked(now) {
		return
	}
	if !ok || now-f.since >= emergencyFailureWindow.Milliseconds() {
		f = emergencyFailures{since: now}
	}
	f.count++
	if l.failures == nil {
		l.failures = map[string]emergencyFailures{}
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
