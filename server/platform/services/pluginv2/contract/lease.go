// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package contract

import (
	"sync"
	"time"
)

type leaseEntry struct {
	holderID  string
	expiresAt time.Time
}

// LeaseService implements Gateway-first LeaseService (leases:own) for HA leader election
// (e.g., ensuring OnInstall runs exactly once across a 3-node HA Linux cluster).
type LeaseService struct {
	mu     sync.Mutex
	leases map[string]leaseEntry
	nowFn  func() time.Time
}

func NewLeaseService() *LeaseService {
	return &LeaseService{
		leases: make(map[string]leaseEntry),
		nowFn:  time.Now,
	}
}

func (l *LeaseService) Acquire(pluginID, key, holderID string, ttl time.Duration) (acquired bool, currentHolder string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := l.nowFn()
	fk := pluginID + ":" + key
	if cur, ok := l.leases[fk]; ok && now.Before(cur.expiresAt) && cur.holderID != holderID {
		return false, cur.holderID
	}
	l.leases[fk] = leaseEntry{holderID: holderID, expiresAt: now.Add(ttl)}
	return true, holderID
}

func (l *LeaseService) Renew(pluginID, key, holderID string, ttl time.Duration) (renewed bool, currentHolder string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := l.nowFn()
	fk := pluginID + ":" + key
	cur, ok := l.leases[fk]
	if !ok || !now.Before(cur.expiresAt) || cur.holderID != holderID {
		if ok && now.Before(cur.expiresAt) {
			return false, cur.holderID
		}
		return false, ""
	}
	l.leases[fk] = leaseEntry{holderID: holderID, expiresAt: now.Add(ttl)}
	return true, holderID
}

func (l *LeaseService) Release(pluginID, key, holderID string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	fk := pluginID + ":" + key
	if cur, ok := l.leases[fk]; ok && cur.holderID == holderID {
		delete(l.leases, fk)
	}
}
