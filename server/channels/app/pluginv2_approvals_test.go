// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package app

import (
	"context"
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
				Scopes:         []string{"db:privileged"},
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

func TestApprovePluginV2FromOperatorCR_D7HashCheckAndPrivilegedPolicy(t *testing.T) {
	th := Setup(t)

	elevatedManifest := &model.Manifest{
		Id:      "com.example.gitops",
		Name:    "GitOps Elevated",
		Version: "1.0.0",
		Permissions: &model.ManifestPermissions{
			APIScopes: []string{"posts:read"},
		},
	}
	computedSHA := ManifestPermissionsFromModel(elevatedManifest).PermissionsSHA256()

	// Mismatched CR hash is rejected.
	appErr := model.AsAppError(th.App.ApprovePluginV2FromOperatorCR(context.Background(), elevatedManifest, "ffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffff", false))
	require.NotNil(t, appErr)
	require.Equal(t, 403, appErr.StatusCode)

	// Matching CR hash is accepted and stored as gitops approval.
	appErr = model.AsAppError(th.App.ApprovePluginV2FromOperatorCR(context.Background(), elevatedManifest, computedSHA, false))
	require.Nil(t, appErr)
	recs, err := th.Server.PluginV2ConsentEvaluator().ListApprovals(context.Background(), elevatedManifest.Id)
	require.NoError(t, err)
	require.Len(t, recs, 1)
	require.Equal(t, "gitops", recs[0].ApprovalSource)

	// Revocation invokes the SetOnPluginV2ApprovalRevoked callback.
	var revokedID string
	th.Server.SetOnPluginV2ApprovalRevoked(func(pluginID string) {
		revokedID = pluginID
	})
	require.NoError(t, th.Server.RevokePluginV2Permissions(elevatedManifest.Id, computedSHA))
	require.Equal(t, elevatedManifest.Id, revokedID)

	// Privileged CR rejected while AllowPrivilegedPlugins is false.
	for name, perms := range map[string]*model.ManifestPermissions{
		"all tables": {DatabaseAccess: contract.DatabaseAccessAllTables},
		"scope only": {APIScopes: []string{"files:read_all_bypass_membership"}},
	} {
		t.Run(name, func(t *testing.T) {
			m := &model.Manifest{Id: "com.example.privcr", Version: "1.0.0", Permissions: perms}
			sha := ManifestPermissionsFromModel(m).PermissionsSHA256()
			appErr := model.AsAppError(th.App.ApprovePluginV2FromOperatorCR(context.Background(), m, sha, true))
			require.NotNil(t, appErr)
			require.Equal(t, "api.plugin.approval.privileged_disabled.app_error", appErr.Id)
		})
	}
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
				Tier: contract.TierPrivileged, IsolationLevel: mp.IsolationLevel, ApprovedBy: "admin", ApprovedAt: now,
			}
			for acknowledged, want := range map[bool]string{
				false: model.PluginV2ApprovalStatePending,
				true:  model.PluginV2ApprovalStateApproved,
			} {
				rec.PrivilegedAcknowledged = acknowledged
				require.NoError(t, ev.RecordApproval(rec))
				for _, st := range []*model.PluginV2ApprovalStatus{
					buildPluginV2ApprovalStatus(ev, mp, "p1", "1.0.0", true, false, []contract.ApprovalRecord{rec}, now),
					buildOrphanedApprovalStatus(rec, now),
				} {
					require.Equal(t, want, st.ApprovalState)
					require.Equal(t, acknowledged, st.Allowed)
					require.True(t, st.Privileged)
				}
			}
		})
	}
}

func TestApprovalStatusShowsHookFailPolicies(t *testing.T) {
	status := func(policies map[string]string, hooks ...string) map[string]string {
		mp := contract.ManifestPermissions{PluginID: "com.example.saml", StaticHooks: hooks, HookFailPolicies: policies}
		return buildPluginV2ApprovalStatus(contract.NewConsentEvaluator(), mp, "SAML", "1.0.0", true, false, nil, time.Now()).HookFailPolicies
	}
	require.Empty(t, status(nil, "MessageWillBePosted"))
	require.Equal(t, map[string]string{"OnSAMLLogin": "fail_closed", "ConfigurationWillBeSaved": "fail_open"},
		status(map[string]string{"ConfigurationWillBeSaved": "fail_open"}, "OnSAMLLogin", "ConfigurationWillBeSaved", "MessageWillBePosted"))
}
