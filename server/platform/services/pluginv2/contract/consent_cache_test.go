// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package contract

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

// countingApprovalStore is a database shared by several nodes that can be made to fail or wait.
type countingApprovalStore struct {
	ApprovalStore

	mu      sync.Mutex
	recs    []ApprovalRecord
	err     error
	reads   atomic.Int64
	onReply func() // runs after the rows were read and before they are returned
}

func (s *countingApprovalStore) UpdateApproval(_ context.Context, _, _ string, fn func(*ApprovalRecord) (ApprovalRecord, error)) (ApprovalRecord, *ApprovalEvent, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	rec, err := fn(nil)
	if err = errors.Join(err, s.err); err != nil {
		return ApprovalRecord{}, nil, err
	}
	s.recs = append(s.recs, rec)
	return rec, &ApprovalEvent{}, nil
}

func (s *countingApprovalStore) RevokeApproval(context.Context, string, string, ApprovalActor) ([]ApprovalEvent, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for i := range s.recs {
		s.recs[i].Revoked = true
	}
	return nil, s.err
}

func (s *countingApprovalStore) ListApprovals(context.Context, string) ([]ApprovalRecord, error) {
	s.reads.Add(1)
	s.mu.Lock()
	recs, err, onReply := append([]ApprovalRecord(nil), s.recs...), s.err, s.onReply
	s.mu.Unlock()
	if onReply != nil {
		onReply()
	}
	if err != nil {
		return nil, err
	}
	return recs, nil
}

func (s *countingApprovalStore) ListAllApprovals(ctx context.Context) ([]ApprovalRecord, error) {
	return s.ListApprovals(ctx, "")
}

func (s *countingApprovalStore) setErr(err error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.err = err
}

type consentNode struct {
	eval *ConsentEvaluator
	gw   *ScopedGateway
	now  atomic.Int64
}

const cachedPlugin = "com.example.cached"

func newConsentNode(t *testing.T, store ApprovalStore, m ManifestPermissions) *consentNode {
	t.Helper()
	n := &consentNode{eval: NewConsentEvaluator()}
	n.now.Store(time.Now().UnixNano())
	n.eval.SetClock(func() time.Time { return time.Unix(0, n.now.Load()) })
	require.NoError(t, n.eval.SetStore(t.Context(), store))
	n.gw = NewScopedGateway(nil, n.eval, nil, nil)
	n.gw.RegisterGrant(PluginGrant{PluginID: m.PluginID, Scopes: map[string]struct{}{"posts:write": {}}, QPSLimit: 1 << 30, Manifest: m})
	return n
}

func (n *consentNode) advance(d time.Duration) { n.now.Add(int64(d)) }

func (n *consentNode) call() error {
	_, _, err := n.gw.AuthorizeRPC(cachedPlugin, "CreatePost", "")
	return err
}

func approvalFor(m ManifestPermissions) ApprovalRecord {
	return ApprovalRecord{
		PluginID: m.PluginID, PermissionsSHA256: m.PermissionsSHA256(), State: ApprovalStateApproved,
		Tier: ClassifyRiskTier(m), ApprovedBy: "admin", PrivilegedAcknowledged: true, ApprovedAt: time.Now().UTC(),
	}
}

func TestGatewayCallsReuseTheConsentDecision(t *testing.T) {
	m := ManifestPermissions{PluginID: cachedPlugin, Scopes: []string{"posts:write"}, LegacyFull: true}
	store := &countingApprovalStore{}
	node := newConsentNode(t, store, m)
	require.NoError(t, node.eval.RecordApproval(approvalFor(m)))
	store.reads.Store(0)

	var wg sync.WaitGroup
	for range 20 {
		wg.Go(func() {
			for range 50 {
				if err := node.call(); err != nil {
					t.Errorf("call refused: %v", err)
				}
			}
		})
	}
	wg.Wait()
	require.EqualValues(t, 1, store.reads.Load(), "one query must serve all calls")

	node.advance(decisionTTL + time.Second)
	require.NoError(t, node.call())
	require.EqualValues(t, 2, store.reads.Load())

	installs := 0
	for _, ev := range node.eval.AuditLog() {
		if ev.EventType == "privileged_install" {
			installs++
		}
	}
	require.Equal(t, 1, installs, "one approval must give one audit event")
}

func TestRevokeStopsGatewayCalls(t *testing.T) {
	m := ManifestPermissions{PluginID: cachedPlugin, Scopes: []string{"posts:write"}}
	setup := func(t *testing.T) (*countingApprovalStore, *consentNode, *consentNode) {
		store := &countingApprovalStore{}
		a, b := newConsentNode(t, store, m), newConsentNode(t, store, m)
		require.NoError(t, a.eval.RecordApproval(approvalFor(m)))
		b.eval.InvalidateDecisions(cachedPlugin)
		require.NoError(t, a.call())
		require.NoError(t, b.call())
		return store, a, b
	}

	t.Run("at once on both nodes", func(t *testing.T) {
		_, a, b := setup(t)
		require.NoError(t, a.eval.RevokeApprovalContext(t.Context(), cachedPlugin, ""))
		b.eval.InvalidateDecisions(cachedPlugin)
		require.ErrorIs(t, a.call(), ErrScopeDenied)
		require.ErrorIs(t, b.call(), ErrScopeDenied)
	})

	t.Run("soon on a node that missed the cluster message", func(t *testing.T) {
		_, a, b := setup(t)
		require.NoError(t, a.eval.RevokeApprovalContext(t.Context(), cachedPlugin, ""))
		b.advance(decisionTTL)
		require.ErrorIs(t, b.call(), ErrScopeDenied)
	})

	t.Run("while a lookup is running", func(t *testing.T) {
		store, a, _ := setup(t)
		a.eval.InvalidateDecisions(cachedPlugin)
		store.onReply = sync.OnceFunc(func() { _ = a.eval.RevokeApprovalContext(context.Background(), cachedPlugin, "") })
		_ = a.call() // The lookup read the approval before the revoke.
		require.ErrorIs(t, a.call(), ErrScopeDenied)
	})

	t.Run("during a database outage", func(t *testing.T) {
		store, a, b := setup(t)
		require.NoError(t, a.eval.RevokeApprovalContext(t.Context(), cachedPlugin, ""))
		store.setErr(errors.New("connection refused"))
		b.eval.InvalidateDecisions(cachedPlugin)
		require.ErrorIs(t, a.call(), ErrScopeDenied)
		require.ErrorIs(t, b.call(), ErrScopeDenied)
	})
}

func TestGatewayCallsDuringADatabaseOutage(t *testing.T) {
	m := ManifestPermissions{PluginID: cachedPlugin, Scopes: []string{"posts:write"}}
	outage := errors.New("connection refused")

	t.Run("an approval that was read stays valid for a minute", func(t *testing.T) {
		store := &countingApprovalStore{}
		node := newConsentNode(t, store, m)
		require.NoError(t, node.eval.RecordApproval(approvalFor(m)))
		require.NoError(t, node.call())

		store.setErr(outage)
		for elapsed := time.Duration(0); elapsed < decisionOutageGrace-decisionTTL; elapsed += 5 * time.Second {
			node.advance(5 * time.Second)
			require.NoError(t, node.call(), "after %s", elapsed)
		}
		node.advance(decisionTTL)
		require.ErrorIs(t, node.call(), ErrScopeDenied)

		store.setErr(nil)
		node.advance(decisionRetry)
		require.NoError(t, node.call(), "the plugin must recover with the database")
	})

	t.Run("calls do not wait for a query that hangs", func(t *testing.T) {
		store := &countingApprovalStore{}
		node := newConsentNode(t, store, m)
		require.NoError(t, node.eval.RecordApproval(approvalFor(m)))
		require.NoError(t, node.call())
		store.setErr(outage)
		node.advance(decisionTTL)
		require.NoError(t, node.call())

		release := make(chan struct{})
		defer close(release)
		store.mu.Lock()
		store.onReply = func() { <-release }
		store.mu.Unlock()
		node.advance(decisionRetry)
		done := make(chan error, 1)
		go func() { done <- node.call() }()
		select {
		case err := <-done:
			require.NoError(t, err)
		case <-time.After(5 * time.Second):
			require.Fail(t, "the call waited for the database")
		}
	})

	t.Run("an approval that expires is not extended", func(t *testing.T) {
		store := &countingApprovalStore{}
		node := newConsentNode(t, store, m)
		rec := approvalFor(m)
		rec.ExpiresAt = time.Unix(0, node.now.Load()).Add(5 * time.Second)
		require.NoError(t, node.eval.RecordApproval(rec))
		require.NoError(t, node.call())
		store.setErr(outage)
		node.advance(5 * time.Second)
		require.ErrorIs(t, node.call(), ErrScopeDenied)
	})

	t.Run("a plugin that was not checked before is refused", func(t *testing.T) {
		store := &countingApprovalStore{}
		node := newConsentNode(t, store, m)
		store.recs = []ApprovalRecord{approvalFor(m)}
		store.setErr(outage)
		require.ErrorIs(t, node.call(), ErrScopeDenied)
	})
}

func TestTurningOffPrivilegedPluginsStopsGatewayCalls(t *testing.T) {
	m := ManifestPermissions{PluginID: cachedPlugin, Scopes: []string{"posts:write"}, LegacyFull: true}
	node := newConsentNode(t, &countingApprovalStore{}, m)
	var allowed atomic.Bool
	allowed.Store(true)
	node.eval.SetPrivilegedAllowed(allowed.Load)
	require.NoError(t, node.eval.RecordApproval(approvalFor(m)))
	require.NoError(t, node.call())
	allowed.Store(false)
	require.ErrorIs(t, node.call(), ErrScopeDenied)
}
