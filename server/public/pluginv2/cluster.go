// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package pluginv2

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"sync"
	"time"
)

// LeaseClient is the subset of the LeaseService RPCs that LeaseMutex and LeaseSchedule need.
// *GatewayClient implements it.
type LeaseClient interface {
	LeaseAcquire(ctx context.Context, key, holderID string, ttlSeconds int64) (acquired bool, currentHolder string, err error)
	LeaseRenew(ctx context.Context, key, holderID string, ttlSeconds int64) (renewed bool, currentHolder string, err error)
	LeaseRelease(ctx context.Context, key, holderID string) error
}

// ErrLeaseLost is returned by LeaseMutex.Unlock when the lease ended before Unlock was called,
// so another holder may have run at the same time.
var ErrLeaseLost = errors.New("sdk/cluster: lease was lost before unlock")

// ErrLeaseNotHeld is returned by LeaseMutex.Unlock when the mutex is not locked.
var ErrLeaseNotHeld = errors.New("sdk/cluster: lease is not held")

// uniqueHolderID keeps two users of one holder ID apart. The lease service lets the same
// holder acquire a lease it already has.
func uniqueHolderID(holderID string) string {
	return holderID + "-" + rand.Text()
}

// LeaseMutex replaces pluginapi/cluster.Mutex (a KVSetWithOptions CAS spin loop) with a
// LeaseService lease that is renewed in the background while held. It excludes other replicas
// and other goroutines in this process. Locking honors ctx.
type LeaseMutex struct {
	client     LeaseClient
	key        string
	holderID   string
	ttl        time.Duration
	retryDelay time.Duration

	local chan struct{} // holds one token while this mutex has, or is acquiring, the lease

	mu   sync.Mutex
	held *heldLease
	lost chan struct{}
}

type heldLease struct {
	cancel context.CancelFunc
	done   chan struct{}
	lost   chan struct{}
}

func NewLeaseMutex(client LeaseClient, key, holderID string, ttl time.Duration) *LeaseMutex {
	if ttl < time.Second {
		ttl = 15 * time.Second
	}
	return &LeaseMutex{
		client:     client,
		key:        key,
		holderID:   uniqueHolderID(holderID),
		ttl:        ttl.Truncate(time.Second),
		retryDelay: 10 * time.Millisecond,
		local:      make(chan struct{}, 1),
	}
}

func (m *LeaseMutex) ttlSeconds() int64 {
	return int64(m.ttl / time.Second)
}

// TryLock attempts a single non-blocking lease acquisition.
func (m *LeaseMutex) TryLock(ctx context.Context) (bool, error) {
	select {
	case m.local <- struct{}{}:
	default:
		return false, nil
	}
	ok, err := m.acquire(ctx)
	if !ok {
		<-m.local
	}
	return ok, err
}

// LockWithContext acquires the distributed lease with bounded backoff, returning immediately
// if ctx is canceled or its deadline expires (preventing OnActivate deadlocks).
func (m *LeaseMutex) LockWithContext(ctx context.Context) error {
	select {
	case m.local <- struct{}{}:
	case <-ctx.Done():
		return ctx.Err()
	}
	backoff := m.retryDelay
	maxBackoff := 200 * time.Millisecond
	for {
		ok, err := m.acquire(ctx)
		if ok {
			return nil
		}
		if err != nil {
			<-m.local
			return err
		}
		select {
		case <-ctx.Done():
			<-m.local
			return ctx.Err()
		case <-time.After(backoff):
		}
		backoff = min(backoff*2, maxBackoff)
	}
}

// acquire must be called with the local token held.
func (m *LeaseMutex) acquire(ctx context.Context) (bool, error) {
	start := time.Now()
	ok, _, err := m.client.LeaseAcquire(ctx, m.key, m.holderID, m.ttlSeconds())
	if err != nil || !ok {
		return false, err
	}
	renewCtx, cancel := context.WithCancel(context.Background())
	h := &heldLease{cancel: cancel, done: make(chan struct{}), lost: make(chan struct{})}
	m.mu.Lock()
	m.held = h
	m.lost = h.lost
	m.mu.Unlock()
	go m.renew(renewCtx, h, start)
	return true, nil
}

// renew extends the lease until ctx ends. It closes h.lost when the service says the lease is
// gone, or when renewals have failed for so long that it would expire before the next attempt.
func (m *LeaseMutex) renew(ctx context.Context, h *heldLease, renewedAt time.Time) {
	defer close(h.done)
	interval := m.ttl / 3
	t := time.NewTicker(interval)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
		start := time.Now()
		callCtx, cancel := context.WithTimeout(ctx, interval)
		renewed, _, err := m.client.LeaseRenew(callCtx, m.key, m.holderID, m.ttlSeconds())
		cancel()
		if ctx.Err() != nil {
			return
		}
		if err == nil && renewed {
			renewedAt = start
			continue
		}
		if err == nil || time.Since(renewedAt)+interval >= m.ttl {
			close(h.lost)
			return
		}
	}
}

// Lost returns a channel that is closed if the current lease ends before Unlock. Work that
// must not overlap with another holder should stop when it closes.
func (m *LeaseMutex) Lost() <-chan struct{} {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.lost
}

// Unlock stops background renewal and releases the lease. It returns ErrLeaseLost if the lease
// was already lost.
func (m *LeaseMutex) Unlock() error {
	m.mu.Lock()
	h := m.held
	m.held = nil
	m.mu.Unlock()
	if h == nil {
		return ErrLeaseNotHeld
	}
	defer func() { <-m.local }()

	h.cancel()
	<-h.done
	select {
	case <-h.lost:
		return ErrLeaseLost
	default:
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	return m.client.LeaseRelease(ctx, m.key, m.holderID)
}

// LeaseSchedule replaces pluginapi/cluster.Schedule with a LeaseService-backed periodic
// scheduler that executes job on exactly one replica per interval across an HA cluster.
type LeaseSchedule struct {
	client   LeaseClient
	key      string
	holderID string
	interval time.Duration
	job      func(ctx context.Context)

	cancel context.CancelFunc
	done   chan struct{}
	once   sync.Once
}

func NewLeaseSchedule(client LeaseClient, key, holderID string, interval time.Duration, job func(ctx context.Context)) *LeaseSchedule {
	if interval <= 0 {
		interval = time.Minute
	}
	ctx, cancel := context.WithCancel(context.Background())
	s := &LeaseSchedule{
		client:   client,
		key:      key,
		holderID: uniqueHolderID(holderID),
		interval: interval,
		job:      job,
		cancel:   cancel,
		done:     make(chan struct{}),
	}
	go s.loop(ctx)
	return s
}

func (s *LeaseSchedule) loop(ctx context.Context) {
	defer close(s.done)
	ticker := time.NewTicker(s.interval)
	defer ticker.Stop()

	ttlSec := max(int64((s.interval*2)/time.Second), 1)

	var lastSlot int64 = -1
	for {
		select {
		case <-ctx.Done():
			return
		case now := <-ticker.C:
			slot := now.UnixNano() / s.interval.Nanoseconds()
			if slot == lastSlot {
				continue
			}
			lastSlot = slot
			slotKey := fmt.Sprintf("%s:slot:%d", s.key, slot)
			acquired, _, err := s.client.LeaseAcquire(ctx, slotKey, s.holderID, ttlSec)
			if err != nil || !acquired {
				continue
			}
			s.job(ctx)
		}
	}
}

// Close stops the schedule and waits for any in-flight job execution to finish.
func (s *LeaseSchedule) Close() {
	s.once.Do(func() {
		s.cancel()
		<-s.done
	})
}
