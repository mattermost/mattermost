// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package contract

import (
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestPrivilegedTier_ConsentWarningAuditAndAllSurfaces(t *testing.T) {
	ev := NewConsentEvaluator()

	var mu sync.Mutex
	var sinkEvents []PrivilegedAuditEvent
	ev.SetAuditSink(func(e PrivilegedAuditEvent) {
		mu.Lock()
		sinkEvents = append(sinkEvents, e)
		mu.Unlock()
	})

	manifest := ManifestPermissions{
		PluginID:       "com.mattermost.legal-hold",
		DatabaseAccess: DatabaseAccessAllTables,
		IsolationLevel: IsolationIsolated,
		Scopes:         []string{ScopeDBPrivileged, "files:read_all_bypass_membership"},
	}

	assert.True(t, IsPrivilegedManifest(manifest))
	assert.Equal(t, TierPrivileged, ClassifyRiskTier(manifest))

	// 1. Before approval: denied across all 6 surfaces with clear privileged warning.
	for _, surface := range AllSurfaces {
		dec := ev.Evaluate(surface, manifest)
		assert.False(t, dec.Allowed, "surface=%s", surface)
		assert.Equal(t, TierPrivileged, dec.RequiredTier)
		assert.True(t, dec.RequiresReapproval)
		assert.Equal(t, PrivilegedConsentWarning, dec.PrivilegedWarning)
		assert.Contains(t, dec.PrivilegedWarning, "read and write all Core database tables")
	}

	// 2. Approval WITHOUT explicit PrivilegedAcknowledged must still be rejected.
	require.NoError(t, ev.RecordApproval(ApprovalRecord{
		PluginID:               manifest.PluginID,
		PermissionsSHA256:      manifest.PermissionsSHA256(),
		Tier:                   TierPrivileged,
		ApprovedBy:             "admin-1",
		PrivilegedAcknowledged: false,
	}))
	decUnacked := ev.Evaluate(SurfaceSystemConsole, manifest)
	assert.False(t, decUnacked.Allowed)
	assert.Equal(t, PrivilegedConsentWarning, decUnacked.PrivilegedWarning)
	assert.Contains(t, decUnacked.Reason, "explicit admin acknowledgement")

	// 3. Approval WITH explicit PrivilegedAcknowledged succeeds and emits grant + install + use audits.
	require.NoError(t, ev.RecordApproval(ApprovalRecord{
		PluginID:               manifest.PluginID,
		PermissionsSHA256:      manifest.PermissionsSHA256(),
		Tier:                   TierPrivileged,
		ApprovedBy:             "admin-1",
		PrivilegedAcknowledged: true,
	}))
	decAcked := ev.Evaluate(SurfaceSystemConsole, manifest)
	assert.True(t, decAcked.Allowed)
	assert.Equal(t, TierPrivileged, decAcked.RequiredTier)
	assert.Equal(t, PrivilegedConsentWarning, decAcked.PrivilegedWarning)

	ev.RecordPrivilegedUse(manifest.PluginID, "legal-hold-worker", "export_batch=42")

	log := ev.AuditLog()
	require.Len(t, log, 3)
	assert.Equal(t, "privileged_grant", log[0].EventType)
	assert.Equal(t, "admin-1", log[0].Actor)
	assert.Equal(t, "privileged_install", log[1].EventType)
	assert.Equal(t, SurfaceSystemConsole, log[1].Surface)
	assert.Equal(t, "privileged_use", log[2].EventType)
	assert.Equal(t, "export_batch=42", log[2].Details)

	mu.Lock()
	assert.Len(t, sinkEvents, 3)
	mu.Unlock()
}
