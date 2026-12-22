// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package app

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/v8/platform/services/pluginv2/contract"
)

func TestConsentMatrix_108Cases(t *testing.T) {
	tiers := []struct {
		name string
		mp   contract.ManifestPermissions
	}{
		{
			name: "standard",
			mp: contract.ManifestPermissions{
				PluginID:       "com.matrix.std",
				Scopes:         []string{"config:site"},
				IsolationLevel: contract.IsolationNone,
			},
		},
		{
			name: "elevated",
			mp: contract.ManifestPermissions{
				PluginID:       "com.matrix.elev",
				Scopes:         []string{"posts:read", "posts:write"},
				IsolationLevel: contract.IsolationNone,
			},
		},
		{
			name: "privileged",
			mp: contract.ManifestPermissions{
				PluginID:       "com.matrix.priv",
				DatabaseAccess: contract.DatabaseAccessAllTables,
				IsolationLevel: contract.IsolationShared,
			},
		},
	}

	states := []string{"none", "pending", "approved", "approved_wrong_hash", "revoked", "expired"}
	totalCases := 0

	for _, surface := range contract.AllSurfaces {
		for _, tc := range tiers {
			for _, st := range states {
				totalCases++
				t.Run(string(surface)+"/"+tc.name+"/"+st, func(t *testing.T) {
					ev := contract.NewConsentEvaluator()
					sha := tc.mp.PermissionsSHA256()
					now := time.Now().UTC()

					switch st {
					case "none":
					case "pending":
						require.NoError(t, ev.RecordApproval(contract.ApprovalRecord{
							PluginID:          tc.mp.PluginID,
							PermissionsSHA256: sha,
							State:             contract.ApprovalStatePending,
							Tier:              contract.ClassifyRiskTier(tc.mp),
							IsolationLevel:    tc.mp.IsolationLevel,
						}))
					case "approved":
						require.NoError(t, ev.RecordApproval(contract.ApprovalRecord{
							PluginID:               tc.mp.PluginID,
							PermissionsSHA256:      sha,
							State:                  contract.ApprovalStateApproved,
							Tier:                   contract.ClassifyRiskTier(tc.mp),
							IsolationLevel:         tc.mp.IsolationLevel,
							ApprovedBy:             "admin-1",
							ApprovedAt:             now,
							PrivilegedAcknowledged: tc.name == "privileged",
						}))
					case "approved_wrong_hash":
						require.NoError(t, ev.RecordApproval(contract.ApprovalRecord{
							PluginID:               tc.mp.PluginID,
							PermissionsSHA256:      "0000000000000000000000000000000000000000000000000000000000000000",
							State:                  contract.ApprovalStateApproved,
							Tier:                   contract.ClassifyRiskTier(tc.mp),
							IsolationLevel:         tc.mp.IsolationLevel,
							ApprovedBy:             "admin-1",
							ApprovedAt:             now,
							PrivilegedAcknowledged: tc.name == "privileged",
						}))
					case "revoked":
						require.NoError(t, ev.RecordApproval(contract.ApprovalRecord{
							PluginID:               tc.mp.PluginID,
							PermissionsSHA256:      sha,
							State:                  contract.ApprovalStateApproved,
							Tier:                   contract.ClassifyRiskTier(tc.mp),
							IsolationLevel:         tc.mp.IsolationLevel,
							ApprovedBy:             "admin-1",
							ApprovedAt:             now,
							PrivilegedAcknowledged: tc.name == "privileged",
						}))
						ev.RevokeApproval(tc.mp.PluginID, sha)
					case "expired":
						require.NoError(t, ev.RecordApproval(contract.ApprovalRecord{
							PluginID:               tc.mp.PluginID,
							PermissionsSHA256:      sha,
							State:                  contract.ApprovalStateApproved,
							Tier:                   contract.ClassifyRiskTier(tc.mp),
							IsolationLevel:         tc.mp.IsolationLevel,
							ApprovedBy:             "admin-1",
							ApprovedAt:             now.Add(-2 * time.Hour),
							ExpiresAt:              now.Add(-1 * time.Hour),
							PrivilegedAcknowledged: tc.name == "privileged",
						}))
					}

					dec := ev.Evaluate(surface, tc.mp)
					switch st {
					case "approved":
						require.True(t, dec.Allowed)
					case "none":
						if tc.name == "standard" {
							require.True(t, dec.Allowed)
						} else {
							require.False(t, dec.Allowed)
						}
					case "approved_wrong_hash":
						if tc.name == "standard" {
							require.True(t, dec.Allowed)
						} else {
							require.False(t, dec.Allowed)
						}
					case "revoked", "expired":
						require.False(t, dec.Allowed)
					case "pending":
						if tc.name == "standard" {
							require.True(t, dec.Allowed)
						} else {
							require.False(t, dec.Allowed)
						}
					}
				})
			}
		}
	}
	require.Equal(t, 108, totalCases)
}

func TestApprovalStatusOfAnUnacknowledgedPrivilegedPlugin(t *testing.T) {
	now := time.Now().UTC()
	for name, mp := range map[string]contract.ManifestPermissions{
		"scope":       {PluginID: "p1", Scopes: []string{"files:read_all_bypass_membership"}},
		"legacy_full": {PluginID: "p1", LegacyFull: true},
		"all_tables":  {PluginID: "p1", DatabaseAccess: contract.DatabaseAccessAllTables, IsolationLevel: contract.IsolationShared},
	} {
		t.Run(name, func(t *testing.T) {
			ev := contract.NewConsentEvaluator()
			rec := contract.ApprovalRecord{
				PluginID: "p1", PermissionsSHA256: mp.PermissionsSHA256(), State: contract.ApprovalStateApproved,
				Tier: contract.TierPrivileged, IsolationLevel: mp.IsolationLevel, ApprovedBy: "admin", ApprovedAt: now, Permissions: mp,
			}
			for acknowledged, want := range map[bool]string{
				false: model.PluginV2ApprovalStatePending,
				true:  model.PluginV2ApprovalStateApproved,
			} {
				rec.PrivilegedAcknowledged = acknowledged
				require.NoError(t, ev.RecordApproval(rec))
				b := pluginV2StatusBuilder{eval: ev, now: now, allowPrivileged: true, recordsByPluginID: map[string][]contract.ApprovalRecord{"p1": {rec}}}
				for _, st := range []*model.PluginV2ApprovalStatus{
					b.installed("p1", pluginV2Target{snapshot: rec.Snapshot(), sha: rec.PermissionsSHA256}),
					b.other(rec, pluginV2Target{}),
				} {
					require.Equal(t, want, st.State)
					require.Equal(t, acknowledged, st.Allowed)
				}
			}
		})
	}
}
