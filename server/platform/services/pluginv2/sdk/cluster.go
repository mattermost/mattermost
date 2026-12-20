// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package sdk

import (
	"context"
	"fmt"
	"strconv"
	"sync"
	"time"
)

// LeaseClient is the minimal LeaseService client interface implemented by *GatewayClient
// (or an in-process adapter over contract.LeaseService).
type LeaseClient interface {
	LeaseAcquire(ctx context.Context, key, holderID string, ttlSeconds int64) (acquired bool, currentHolder string, err error)
	LeaseRenew(ctx context.Context, key, holderID string, ttlSeconds int64) (renewed bool, currentHolder string, err error)
	LeaseRelease(ctx context.Context, key, holderID string) error
}

// LeaseMutex replaces pluginapi/cluster.Mutex (KVSetWithOptions CAS spin loop) with
// Gateway-first LeaseService acquire/renew/release semantics that always honor ctx.
type LeaseMutex struct {
	client     LeaseClient
	key        string
	holderID   string
	ttl        time.Duration
	retryDelay time.Duration

	mu          sync.Mutex
	renewCancel context.CancelFunc
	renewDone   chan struct{}
}

func NewLeaseMutex(client LeaseClient, key, holderID string, ttl time.Duration) *LeaseMutex {
	if ttl < time.Second {
		ttl = 15 * time.Second
	}
	return &LeaseMutex{
		client:     client,
		key:        key,
		holderID:   holderID,
		ttl:        ttl,
		retryDelay: 10 * time.Millisecond,
	}
}

func (m *LeaseMutex) ttlSeconds() int64 {
	sec := int64(m.ttl / time.Second)
	if sec < 1 {
		sec = 1
	}
	return sec
}

// TryLock attempts a single non-blocking lease acquisition.
func (m *LeaseMutex) TryLock(ctx context.Context) (bool, error) {
	ok, _, err := m.client.LeaseAcquire(ctx, m.key, m.holderID, m.ttlSeconds())
	if err != nil || !ok {
		return false, err
	}
	m.startRenewal()
	return true, nil
}

// LockWithContext acquires the distributed lease with bounded backoff, returning immediately
// if ctx is canceled or its deadline expires (preventing OnActivate deadlocks).
func (m *LeaseMutex) LockWithContext(ctx context.Context) error {
	backoff := m.retryDelay
	maxBackoff := 200 * time.Millisecond
	for {
		ok, _, err := m.client.LeaseAcquire(ctx, m.key, m.holderID, m.ttlSeconds())
		if err != nil {
			return err
		}
		if ok {
			m.startRenewal()
			return nil
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(backoff):
		}
		backoff *= 2
		if backoff > maxBackoff {
			backoff = maxBackoff
		}
	}
}

func (m *LeaseMutex) startRenewal() {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.renewCancel != nil {
		return
	}
	renewCtx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	m.renewCancel = cancel
	m.renewDone = done

	renewEvery := m.ttl / 2
	if renewEvery < 10*time.Millisecond {
		renewEvery = 10 * time.Millisecond
	}
	go func() {
		defer close(done)
		t := time.NewTicker(renewEvery)
		defer t.Stop()
		for {
			select {
			case <-renewCtx.Done():
				return
			case <-t.C:
				_, _, _ = m.client.LeaseRenew(renewCtx, m.key, m.holderID, m.ttlSeconds())
			}
		}
	}()
}

// Unlock stops background renewal and releases the lease.
func (m *LeaseMutex) Unlock() {
	m.mu.Lock()
	cancel := m.renewCancel
	done := m.renewDone
	m.renewCancel = nil
	m.renewDone = nil
	m.mu.Unlock()

	if cancel != nil {
		cancel()
		<-done
	}
	ctx, relCancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer relCancel()
	_ = m.client.LeaseRelease(ctx, m.key, m.holderID)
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
		holderID: holderID,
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

	ttlSec := int64((s.interval * 2) / time.Second)
	if ttlSec < 1 {
		ttlSec = 1
	}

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
			slotKey := fmt.Sprintf("%s:slot:%s", s.key, strconv.FormatInt(slot, 10))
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
