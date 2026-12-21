// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package pluginv2

import (
	"context"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

type memLeaseEntry struct {
	holder    string
	expiresAt time.Time
}

type memLeaseClient struct {
	mu     sync.Mutex
	leases map[string]memLeaseEntry
}

func newMemLeaseClient() *memLeaseClient {
	return &memLeaseClient{leases: make(map[string]memLeaseEntry)}
}

func (m *memLeaseClient) LeaseAcquire(_ context.Context, key, holderID string, ttlSeconds int64) (bool, string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	now := time.Now()
	if cur, ok := m.leases[key]; ok && now.Before(cur.expiresAt) && cur.holder != holderID {
		return false, cur.holder, nil
	}
	m.leases[key] = memLeaseEntry{holder: holderID, expiresAt: now.Add(time.Duration(ttlSeconds) * time.Second)}
	return true, holderID, nil
}

func (m *memLeaseClient) LeaseRenew(_ context.Context, key, holderID string, ttlSeconds int64) (bool, string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	now := time.Now()
	cur, ok := m.leases[key]
	if !ok || !now.Before(cur.expiresAt) || cur.holder != holderID {
		return false, cur.holder, nil
	}
	m.leases[key] = memLeaseEntry{holder: holderID, expiresAt: now.Add(time.Duration(ttlSeconds) * time.Second)}
	return true, holderID, nil
}

func (m *memLeaseClient) LeaseRelease(_ context.Context, key, holderID string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if cur, ok := m.leases[key]; ok && cur.holder == holderID {
		delete(m.leases, key)
	}
	return nil
}

func TestLeaseMutex_MutualExclusionAndContextCancel(t *testing.T) {
	lc := newMemLeaseClient()
	m1 := NewLeaseMutex(lc, "mmi_bot_ensure", "replica-1", 5*time.Second)
	m2 := NewLeaseMutex(lc, "mmi_bot_ensure", "replica-2", 5*time.Second)

	require.NoError(t, m1.LockWithContext(context.Background()))

	// Replica 2 respects ctx deadline instead of deadlocking forever.
	ctx, cancel := context.WithTimeout(context.Background(), 40*time.Millisecond)
	defer cancel()
	require.ErrorIs(t, m2.LockWithContext(ctx), context.DeadlineExceeded)

	// Once replica 1 unlocks, replica 2 acquires immediately.
	m1.Unlock()
	require.NoError(t, m2.LockWithContext(context.Background()))
	m2.Unlock()
}

func TestLeaseSchedule_ThreeReplicasOneFirePerInterval(t *testing.T) {
	lc := newMemLeaseClient()
	const interval = 50 * time.Millisecond

	var mu sync.Mutex
	firesPerSlot := make(map[int64]int)
	var totalFires atomic.Int64

	startReplica := func(id string) *LeaseSchedule {
		return NewLeaseSchedule(lc, "boards_cleanup", id, interval, func(_ context.Context) {
			slot := time.Now().UnixNano() / interval.Nanoseconds()
			mu.Lock()
			firesPerSlot[slot]++
			mu.Unlock()
			totalFires.Add(1)
		})
	}

	r1 := startReplica("replica-1")
	r2 := startReplica("replica-2")
	r3 := startReplica("replica-3")

	require.Eventually(t, func() bool {
		return totalFires.Load() >= 3
	}, 2*time.Second, 10*time.Millisecond)

	r1.Close()
	r2.Close()
	r3.Close()

	mu.Lock()
	defer mu.Unlock()
	require.NotEmpty(t, firesPerSlot)
	for slot, count := range firesPerSlot {
		require.Equal(t, 1, count, "interval slot %d fired %d times across 3 replicas; expected exactly 1", slot, count)
	}
}
