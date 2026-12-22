// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package contract

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func forEachApprovalStore(t *testing.T, fn func(t *testing.T, store ApprovalStore)) {
	t.Run("memory", func(t *testing.T) {
		fn(t, newMemoryApprovalStore(time.Now))
	})
	t.Run("postgres", func(t *testing.T) {
		db := openTestDB(t)
		applyMigrationFile(t, db, "000250_create_plugin_approvals.up.sql")
		fn(t, NewPGApprovalStore(db))
	})
}

func testApproval(version string, scopes ...string) ApprovalRecord {
	m := ManifestPermissions{PluginID: "github", Scopes: scopes, IsolationLevel: IsolationNone}
	return ApprovalRecord{
		PluginID:           m.PluginID,
		PermissionsSHA256:  m.PermissionsSHA256(),
		State:              ApprovalStateApproved,
		Tier:               ClassifyRiskTier(m),
		IsolationLevel:     IsolationNone,
		ApprovedBy:         "user-1",
		ApprovedByUsername: "maria",
		ApprovedAt:         time.Now().UTC().Truncate(time.Millisecond),
		ApprovalSource:     ApprovalSourceAdmin,
		SignOff:            SignOffConfirmed,
		PluginName:         "GitHub",
		PluginVersion:      version,
		Permissions:        m,
		Justifications:     map[string]string{"posts:read": "Looks up a message."},
	}
}

func approve(t *testing.T, store ApprovalStore, rec ApprovalRecord) *ApprovalEvent {
	t.Helper()
	_, ev, err := store.UpdateApproval(context.Background(), rec.PluginID, rec.PermissionsSHA256, func(*ApprovalRecord) (ApprovalRecord, error) {
		return rec, nil
	})
	require.NoError(t, err)
	return ev
}

func getApproval(t *testing.T, store ApprovalStore, sha string) ApprovalRecord {
	t.Helper()
	recs, err := store.ListApprovals(context.Background(), "github")
	require.NoError(t, err)
	for _, r := range recs {
		if r.PermissionsSHA256 == sha {
			return r
		}
	}
	require.Fail(t, "approval not found")
	return ApprovalRecord{}
}

func TestApprovalStoreKeepsHistory(t *testing.T) {
	forEachApprovalStore(t, func(t *testing.T, store ApprovalStore) {
		ctx := context.Background()
		rec := testApproval("1.0.0", "posts:read")

		require.NotNil(t, approve(t, store, rec))
		stored := getApproval(t, store, rec.PermissionsSHA256)
		require.Equal(t, rec.Permissions, stored.Permissions)
		require.Equal(t, rec.Justifications, stored.Justifications)
		require.Equal(t, "GitHub", stored.PluginName)

		require.Nil(t, approve(t, store, rec), "approving again changes nothing")

		actor := ApprovalActor{ID: "user-2", Username: "omar", Source: ApprovalSourceAdmin}
		revoked, err := store.RevokeApproval(ctx, "github", rec.PermissionsSHA256, actor)
		require.NoError(t, err)
		require.Len(t, revoked, 1)
		revoked, err = store.RevokeApproval(ctx, "github", rec.PermissionsSHA256, actor)
		require.NoError(t, err)
		require.Empty(t, revoked, "revoking again changes nothing")

		again := rec
		again.Justifications = map[string]string{"posts:read": "A new reason."}
		require.NotNil(t, approve(t, store, again))

		events, err := store.ListEvents(ctx, "github", "", 10)
		require.NoError(t, err)
		require.Len(t, events, 3)
		require.Equal(t, []string{ApprovalEventApproved, ApprovalEventRevoked, ApprovalEventApproved}, []string{events[0].Event, events[1].Event, events[2].Event})
		require.Equal(t, "omar", events[1].ActorUsername)
		require.Equal(t, "maria", events[2].ActorUsername)
		require.Equal(t, SignOffConfirmed, events[2].SignOff)
		require.Equal(t, "Looks up a message.", events[2].Justifications["posts:read"], "history keeps the text that was approved")

		page, err := store.ListEvents(ctx, "github", events[0].ID, 1)
		require.NoError(t, err)
		require.Equal(t, events[1].ID, page[0].ID)

		counts, err := store.CountEvents(ctx)
		require.NoError(t, err)
		require.Equal(t, map[string]int{"github": 3}, counts)

		latest, err := store.ListLatestEvents(ctx)
		require.NoError(t, err)
		require.Len(t, latest, 2)
	})
}

func TestApprovalStoreRequests(t *testing.T) {
	forEachApprovalStore(t, func(t *testing.T, store ApprovalStore) {
		ctx := context.Background()
		installed := testApproval("1.0.0", "posts:read")
		approve(t, store, installed)

		first := testApproval("1.1.0", "posts:read", "posts:write")
		second := testApproval("1.2.0", "posts:read", "posts:delete")
		require.NoError(t, store.SaveRequest(ctx, first))
		require.NoError(t, store.SaveRequest(ctx, second))
		recs, err := store.ListApprovals(ctx, "github")
		require.NoError(t, err)
		require.Len(t, recs, 2, "only the newest version waits")
		waiting := getApproval(t, store, second.PermissionsSHA256)
		require.Equal(t, ApprovalStatePending, waiting.State)
		require.True(t, waiting.ApprovedAt.IsZero())
		require.False(t, waiting.RequestedAt.IsZero())

		require.NoError(t, store.SaveRequest(ctx, installed))
		require.Equal(t, ApprovalStateApproved, getApproval(t, store, installed.PermissionsSHA256).State, "a request never replaces an approval")

		_, err = store.RevokeApproval(ctx, "github", "", ApprovalActor{})
		require.NoError(t, err)
		require.NoError(t, store.SaveRequest(ctx, installed))
		revoked := getApproval(t, store, installed.PermissionsSHA256)
		require.True(t, revoked.Revoked, "a request never erases a revocation")
		require.Equal(t, ApprovalStateRevoked, revoked.State)
		require.False(t, revoked.RequestedAt.IsZero())

		require.NoError(t, store.ClearRequests(ctx, "github"))
		require.True(t, getApproval(t, store, installed.PermissionsSHA256).RequestedAt.IsZero())
	})
}

func TestApprovalStoreRevokeAllSkipsWaitingVersions(t *testing.T) {
	forEachApprovalStore(t, func(t *testing.T, store ApprovalStore) {
		ctx := context.Background()
		approve(t, store, testApproval("1.0.0", "posts:read"))
		waiting := testApproval("1.1.0", "posts:write")
		require.NoError(t, store.SaveRequest(ctx, waiting))

		events, err := store.RevokeApproval(ctx, "github", "", ApprovalActor{})
		require.NoError(t, err)
		require.Len(t, events, 1)
		require.Equal(t, ApprovalStatePending, getApproval(t, store, waiting.PermissionsSHA256).State)
	})
}

func TestApprovalStoreConcurrentApprovalsAddOneEvent(t *testing.T) {
	forEachApprovalStore(t, func(t *testing.T, store ApprovalStore) {
		rec := testApproval("1.0.0", "posts:read")
		var wg sync.WaitGroup
		for range 8 {
			wg.Go(func() {
				_, _, err := store.UpdateApproval(context.Background(), rec.PluginID, rec.PermissionsSHA256, func(current *ApprovalRecord) (ApprovalRecord, error) {
					if current != nil {
						return *current, nil
					}
					return rec, nil
				})
				assert.NoError(t, err)
			})
		}
		wg.Wait()
		events, err := store.ListEvents(context.Background(), "github", "", 10)
		require.NoError(t, err)
		require.Len(t, events, 1)
	})
}

func TestApprovalStoreCanceledUpdateChangesNothing(t *testing.T) {
	forEachApprovalStore(t, func(t *testing.T, store ApprovalStore) {
		stale := errors.New("stale")
		rec := testApproval("1.0.0", "posts:read")
		_, _, err := store.UpdateApproval(context.Background(), rec.PluginID, rec.PermissionsSHA256, func(*ApprovalRecord) (ApprovalRecord, error) {
			return rec, stale
		})
		require.ErrorIs(t, err, stale)
		recs, err := store.ListAllApprovals(context.Background())
		require.NoError(t, err)
		require.Empty(t, recs)
	})
}

func TestEvaluateStoresNarrowedApproval(t *testing.T) {
	forEachApprovalStore(t, func(t *testing.T, store ApprovalStore) {
		ctx := context.Background()
		eval := NewConsentEvaluator()
		require.NoError(t, eval.SetStore(ctx, store))
		approved := testApproval("1.0.0", "posts:read", "posts:write")
		approved.ExpiresAt = time.Now().UTC().Add(time.Hour).Truncate(time.Millisecond)
		require.NoError(t, eval.RecordApproval(approved))
		eval.SetActiveManifest(approved.Permissions)

		narrowed := testApproval("1.1.0", "posts:read")
		require.True(t, eval.EvaluateSnapshot(SurfaceSystemConsole, narrowed.Snapshot()).Allowed)

		rec := getApproval(t, store, narrowed.PermissionsSHA256)
		require.Equal(t, ApprovalSourceCovered, rec.ApprovalSource)
		require.Equal(t, "1.1.0", rec.PluginVersion)
		require.True(t, approved.ExpiresAt.Equal(rec.ExpiresAt), "it ends with the approval that covers it")

		restarted := NewConsentEvaluator()
		require.NoError(t, restarted.SetStore(ctx, store))
		require.True(t, restarted.Evaluate(SurfaceReplicaReg, narrowed.Permissions).Allowed)
	})
}

func TestEvaluateNeverRevivesRevokedStandardApproval(t *testing.T) {
	forEachApprovalStore(t, func(t *testing.T, store ApprovalStore) {
		ctx := context.Background()
		eval := NewConsentEvaluator()
		require.NoError(t, eval.SetStore(ctx, store))
		rec := testApproval("1.0.0", "users:read")
		require.True(t, eval.EvaluateSnapshot(SurfaceSystemConsole, rec.Snapshot()).Allowed)
		require.NoError(t, eval.RevokeApprovalContext(ctx, "github", ""))
		require.NoError(t, store.SaveRequest(ctx, rec))
		require.False(t, eval.EvaluateSnapshot(SurfaceSystemConsole, rec.Snapshot()).Allowed)
	})
}

func TestPreviewStoresNothing(t *testing.T) {
	forEachApprovalStore(t, func(t *testing.T, store ApprovalStore) {
		ctx := context.Background()
		eval := NewConsentEvaluator()
		require.NoError(t, eval.SetStore(ctx, store))
		require.True(t, eval.Preview(testApproval("1.0.0", "users:read").Permissions).Allowed)
		require.False(t, eval.Preview(testApproval("1.0.0", "posts:read").Permissions).Allowed)
		records, err := store.ListAllApprovals(ctx)
		require.NoError(t, err)
		require.Empty(t, records)
	})
}
