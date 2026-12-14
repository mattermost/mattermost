// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package storetest

import (
	"errors"
	"fmt"
	"maps"
	"strings"
	"testing"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/public/shared/request"
	"github.com/mattermost/mattermost/server/v8/channels/store"
	"github.com/stretchr/testify/require"
)

// A plugin-owned policy type and one of its plugin-defined actions.
const (
	testPluginPolicyType   = "mattermost-ai:agent"
	testPluginPolicyAction = "use"
)

func TestAccessControlPolicyStore(t *testing.T, rctx request.CTX, ss store.Store, s SqlStore) {
	t.Run("Save", func(t *testing.T) { testAccessControlPolicyStoreSaveAndGet(t, rctx, ss) })
	t.Run("SaveDuplicateName", func(t *testing.T) { testAccessControlPolicyStoreSaveDuplicateName(t, rctx, ss) })
	t.Run("Delete", func(t *testing.T) { testAccessControlPolicyStoreDelete(t, rctx, ss) })
	t.Run("SetMembershipAutoAdd", func(t *testing.T) { testAccessControlPolicyStoreSetMembershipAutoAdd(t, rctx, ss) })
	t.Run("GetAll", func(t *testing.T) { testAccessControlPolicyStoreGetAll(t, rctx, ss) })
	t.Run("GetByType", func(t *testing.T) { testAccessControlPolicyStoreGetByType(t, rctx, ss) })
	t.Run("Search", func(t *testing.T) { testAccessControlPolicyStoreSearch(t, rctx, ss) })
	t.Run("SearchChildCounts", func(t *testing.T) { testAccessControlPolicyStoreSearchChildCounts(t, rctx, ss) })
	t.Run("SearchByActions", func(t *testing.T) { testAccessControlPolicyStoreSearchByActions(t, rctx, ss) })
	t.Run("GetPoliciesByFieldID", func(t *testing.T) { testAccessControlPolicyStoreGetPoliciesByFieldID(t, rctx, ss) })
	t.Run("ScopeRoundtrip", func(t *testing.T) { testAccessControlPolicyStoreScopeRoundtrip(t, rctx, ss) })
	t.Run("SearchByTeamIDWithScope", func(t *testing.T) { testAccessControlPolicyStoreSearchByTeamIDWithScope(t, rctx, ss) })
	t.Run("GetActionsForPolicy", func(t *testing.T) { testAccessControlPolicyStoreGetActionsForPolicy(t, rctx, ss) })
	t.Run("GetActionsForPolicies", func(t *testing.T) { testAccessControlPolicyStoreGetActionsForPolicies(t, rctx, ss) })
	t.Run("GetTypesByIDs", func(t *testing.T) { testAccessControlPolicyStoreGetTypesByIDs(t, rctx, ss) })
	t.Run("GetEtagEpoch", func(t *testing.T) { testAccessControlPolicyStoreGetEtagEpoch(t, rctx, ss) })
	t.Run("PluginPolicy", func(t *testing.T) { testAccessControlPolicyStorePluginPolicy(t, rctx, ss) })
	t.Run("TypeImmutableOnSave", func(t *testing.T) { testAccessControlPolicyStoreTypeImmutableOnSave(t, rctx, ss) })
}

func testAccessControlPolicyStoreGetEtagEpoch(t *testing.T, rctx request.CTX, ss store.Store) {
	// baseline is the epoch contributed by any system-scoped permission policies already present
	// (queried against a channel ID that cannot match anything). Every per-channel assertion is
	// made relative to it, so the test stays deterministic regardless of unrelated policies.
	baseline, err := ss.AccessControlPolicy().GetEtagEpoch(rctx, model.NewId())
	require.NoError(t, err)

	channelID := model.NewId()
	policy := &model.AccessControlPolicy{
		ID:       channelID,
		Name:     "Name",
		Type:     model.AccessControlPolicyTypeChannel,
		Active:   true,
		Revision: 1,
		Version:  model.AccessControlPolicyVersionV0_2,
		Imports:  []string{},
		Rules: []model.AccessControlPolicyRule{
			{
				Actions:    []string{model.AccessControlPolicyActionUploadFileAttachment},
				Expression: "user.properties.program == \"engineering\"",
			},
		},
	}
	saved, err := ss.AccessControlPolicy().Save(rctx, policy)
	require.NoError(t, err)
	require.NotZero(t, saved.CreateAt)
	t.Cleanup(func() {
		require.NoError(t, ss.AccessControlPolicy().Delete(rctx, channelID))
	})

	t.Run("includes the target channel's own policy row", func(t *testing.T) {
		epoch, err := ss.AccessControlPolicy().GetEtagEpoch(rctx, channelID)
		require.NoError(t, err)
		require.NotEqual(t, baseline, epoch)
		require.True(t, strings.HasPrefix(epoch, fmt.Sprintf("%d-", saved.CreateAt)))
	})

	t.Run("a channel policy does not affect a different channel's epoch", func(t *testing.T) {
		epoch, err := ss.AccessControlPolicy().GetEtagEpoch(rctx, model.NewId())
		require.NoError(t, err)
		require.Equal(t, baseline, epoch)
	})

	t.Run("empty channel id is scoped to permission policies only", func(t *testing.T) {
		epoch, err := ss.AccessControlPolicy().GetEtagEpoch(rctx, "")
		require.NoError(t, err)
		require.Equal(t, baseline, epoch)
	})

	// Guards the case MAX(CreateAt) alone misses. Permission policies matter most here: they are
	// system-scoped, so every channel's epoch aggregates all of them.
	t.Run("deleting a permission policy that is not the newest still moves the epoch", func(t *testing.T) {
		permissionPolicy := func() *model.AccessControlPolicy {
			return &model.AccessControlPolicy{
				ID:       model.NewId(),
				Name:     "Permission " + model.NewId(),
				Type:     model.AccessControlPolicyTypePermission,
				Active:   true,
				Revision: 1,
				Version:  model.AccessControlPolicyVersionV0_3,
				Imports:  []string{},
				Roles:    []string{model.SystemUserRoleId},
				Rules: []model.AccessControlPolicyRule{
					{
						Actions:    []string{model.AccessControlPolicyActionUploadFileAttachment},
						Expression: "user.properties.program == \"engineering\"",
					},
				},
			}
		}

		older, err := ss.AccessControlPolicy().Save(rctx, permissionPolicy())
		require.NoError(t, err)

		newer, err := ss.AccessControlPolicy().Save(rctx, permissionPolicy())
		require.NoError(t, err)
		require.GreaterOrEqual(t, newer.CreateAt, older.CreateAt)
		t.Cleanup(func() {
			require.NoError(t, ss.AccessControlPolicy().Delete(rctx, newer.ID))
		})

		observerChannelID := model.NewId()
		before, err := ss.AccessControlPolicy().GetEtagEpoch(rctx, observerChannelID)
		require.NoError(t, err)

		require.NoError(t, ss.AccessControlPolicy().Delete(rctx, older.ID))

		after, err := ss.AccessControlPolicy().GetEtagEpoch(rctx, observerChannelID)
		require.NoError(t, err)
		require.NotEqual(t, before, after)
	})
}

// testAccessControlPolicyStoreTypeImmutableOnSave pins the invariant the plugin
// app layer depends on: a stored policy's Type never changes, so an ownership
// decision taken from an earlier read cannot be invalidated by a later save.
func testAccessControlPolicyStoreTypeImmutableOnSave(t *testing.T, rctx request.CTX, ss store.Store) {
	newPolicy := func(policyType, version, action string) *model.AccessControlPolicy {
		return &model.AccessControlPolicy{
			ID:       model.NewId(),
			Name:     "Type Immutability " + model.NewId(),
			Type:     policyType,
			Active:   true,
			Revision: 1,
			Version:  version,
			Rules: []model.AccessControlPolicyRule{{
				Actions:    []string{action},
				Expression: "true",
			}},
		}
	}

	tests := []struct {
		name    string
		policy  *model.AccessControlPolicy
		newType string
	}{
		{
			name:    "plugin type cannot become a core type",
			policy:  newPolicy(testPluginPolicyType, model.AccessControlPolicyVersionV0_5, testPluginPolicyAction),
			newType: model.AccessControlPolicyTypeChannel,
		},
		{
			name:    "core type cannot become a plugin type",
			policy:  newPolicy(model.AccessControlPolicyTypeChannel, model.AccessControlPolicyVersionV0_2, model.AccessControlPolicyActionMembership),
			newType: testPluginPolicyType,
		},
		{
			name:    "plugin type cannot be taken over by another plugin",
			policy:  newPolicy(testPluginPolicyType, model.AccessControlPolicyVersionV0_5, testPluginPolicyAction),
			newType: "other-plugin:agent",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			saved, err := ss.AccessControlPolicy().Save(rctx, tc.policy)
			require.NoError(t, err)
			t.Cleanup(func() {
				require.NoError(t, ss.AccessControlPolicy().Delete(rctx, saved.ID))
			})

			retyped := *saved
			retyped.Type = tc.newType
			_, err = ss.AccessControlPolicy().Save(rctx, &retyped)
			require.Error(t, err, "the store must reject a type change on an existing policy")

			got, err := ss.AccessControlPolicy().Get(rctx, saved.ID)
			require.NoError(t, err)
			require.Equal(t, tc.policy.Type, got.Type, "the stored type must survive the rejected save")
		})
	}
}

func testAccessControlPolicyStorePluginPolicy(t *testing.T, rctx request.CTX, ss store.Store) {
	policy := &model.AccessControlPolicy{
		ID:       model.NewId(),
		Name:     "Agent Gate " + model.NewId(),
		Type:     testPluginPolicyType,
		Active:   true,
		Revision: 1,
		Version:  model.AccessControlPolicyVersionV0_5,
		Rules: []model.AccessControlPolicyRule{{
			Actions:    []string{testPluginPolicyAction},
			Expression: `user.attributes.department == "eng"`,
		}},
	}

	saved, err := ss.AccessControlPolicy().Save(rctx, policy)
	require.NoError(t, err)
	require.NotNil(t, saved)
	require.Equal(t, testPluginPolicyType, saved.Type)

	t.Run("Get round-trips type and rules", func(t *testing.T) {
		got, err := ss.AccessControlPolicy().Get(rctx, policy.ID)
		require.NoError(t, err)
		require.Equal(t, testPluginPolicyType, got.Type)
		require.Equal(t, model.AccessControlPolicyVersionV0_5, got.Version)
		require.Equal(t, policy.Rules, got.Rules)
	})

	t.Run("SearchPolicies by plugin type finds it", func(t *testing.T) {
		results, total, err := ss.AccessControlPolicy().SearchPolicies(rctx, model.AccessControlPolicySearch{
			Type:  testPluginPolicyType,
			Limit: 10,
		})
		require.NoError(t, err)
		require.EqualValues(t, 1, total)
		require.Len(t, results, 1)
		require.Equal(t, policy.ID, results[0].ID)
	})

	t.Run("Delete removes it", func(t *testing.T) {
		require.NoError(t, ss.AccessControlPolicy().Delete(rctx, policy.ID))

		_, err := ss.AccessControlPolicy().Get(rctx, policy.ID)
		var nfErr *store.ErrNotFound
		require.True(t, errors.As(err, &nfErr))
	})
}

// autoAddMode maps a table-driven on/off case onto an auto-add mode, so the
// off case clears the setting rather than leaving whatever a shared rule
// fixture happens to carry.
func autoAddMode(on bool) string {
	if !on {
		return ""
	}
	return model.AccessControlAutoAddAlways
}

func testAccessControlPolicyStoreSaveAndGet(t *testing.T, rctx request.CTX, ss store.Store) {
	t.Run("Save parent policy", func(t *testing.T) {
		policy := &model.AccessControlPolicy{
			ID:       model.NewId(),
			Name:     "Save Parent " + model.NewId(),
			Type:     model.AccessControlPolicyTypeParent,
			Active:   true,
			Revision: 1,
			Version:  model.AccessControlPolicyVersionV0_2,
			Imports:  []string{},
			Rules: []model.AccessControlPolicyRule{
				{
					Actions:    []string{"action"},
					Expression: "user.properties.program == \"engineering\"",
				},
			},
		}

		policy, err := ss.AccessControlPolicy().Save(rctx, policy)
		require.NoError(t, err)
		require.NotNil(t, policy)

		t.Cleanup(func() {
			err := ss.AccessControlPolicy().Delete(rctx, policy.ID)
			require.NoError(t, err)
		})
	})

	t.Run("Save resource policy", func(t *testing.T) {
		parent1 := model.NewId()

		policy := &model.AccessControlPolicy{
			ID:       model.NewId(),
			Name:     "Name",
			Type:     model.AccessControlPolicyTypeChannel,
			Active:   true,
			Revision: 1,
			Version:  model.AccessControlPolicyVersionV0_2,
			Imports:  []string{parent1},
			Rules: []model.AccessControlPolicyRule{
				{
					Actions:    []string{"action"},
					Expression: "policies." + parent1 + " ==  true",
				},
			},
		}

		policy, err := ss.AccessControlPolicy().Save(rctx, policy)
		require.NoError(t, err)
		require.NotNil(t, policy)

		t.Cleanup(func() {
			err := ss.AccessControlPolicy().Delete(rctx, policy.ID)
			require.NoError(t, err)
		})
	})

	t.Run("update resource policy", func(t *testing.T) {
		policyID := model.NewId()

		policy := &model.AccessControlPolicy{
			ID:       policyID,
			Name:     "Name",
			Type:     model.AccessControlPolicyTypeChannel,
			Active:   true,
			Revision: 1,
			Version:  model.AccessControlPolicyVersionV0_2,
			Imports:  []string{},
			Rules: []model.AccessControlPolicyRule{
				{
					Actions:    []string{"action"},
					Expression: "user.properties.program == \"engineering\"",
				},
			},
		}

		policy, err := ss.AccessControlPolicy().Save(rctx, policy)
		require.NoError(t, err)
		require.NotNil(t, policy)

		policy.Rules = []model.AccessControlPolicyRule{
			{
				Actions:    []string{"action"},
				Expression: "user.properties.program == \"engineering\" || user.properties.department == \"engineering\"",
			},
		}

		policy, err = ss.AccessControlPolicy().Save(rctx, policy)
		require.NoError(t, err)
		require.NotNil(t, policy)

		policy, err = ss.AccessControlPolicy().Get(rctx, policyID)
		require.NoError(t, err)
		require.NotNil(t, policy)
		require.Equal(t, 2, policy.Revision)

		t.Cleanup(func() {
			err := ss.AccessControlPolicy().Delete(rctx, policy.ID)
			require.NoError(t, err)
		})
	})

	t.Run("Get non-existent policy", func(t *testing.T) {
		id := model.NewId()
		policy, err := ss.AccessControlPolicy().Get(rctx, id)
		require.EqualError(t, err, store.NewErrNotFound("AccessControlPolicy", id).Error())
		require.Nil(t, policy)
	})
}

func testAccessControlPolicyStoreSaveDuplicateName(t *testing.T, rctx request.CTX, ss store.Store) {
	t.Run("Duplicate parent policy name should fail", func(t *testing.T) {
		policy1 := &model.AccessControlPolicy{
			ID:       model.NewId(),
			Name:     "Unique Policy Name",
			Type:     model.AccessControlPolicyTypeParent,
			Active:   true,
			Revision: 1,
			Version:  model.AccessControlPolicyVersionV0_2,
			Imports:  []string{},
			Rules: []model.AccessControlPolicyRule{
				{
					Actions:    []string{"action"},
					Expression: "user.properties.program == \"engineering\"",
				},
			},
		}

		policy1, err := ss.AccessControlPolicy().Save(rctx, policy1)
		require.NoError(t, err)
		require.NotNil(t, policy1)

		t.Cleanup(func() {
			deleteErr := ss.AccessControlPolicy().Delete(rctx, policy1.ID)
			require.NoError(t, deleteErr)
		})

		policy2 := &model.AccessControlPolicy{
			ID:       model.NewId(),
			Name:     "Unique Policy Name",
			Type:     model.AccessControlPolicyTypeParent,
			Active:   true,
			Revision: 1,
			Version:  model.AccessControlPolicyVersionV0_2,
			Imports:  []string{},
			Rules: []model.AccessControlPolicyRule{
				{
					Actions:    []string{"action"},
					Expression: "user.properties.department == \"sales\"",
				},
			},
		}

		_, err = ss.AccessControlPolicy().Save(rctx, policy2)
		require.Error(t, err)
		var conflictErr *store.ErrConflict
		require.ErrorAs(t, err, &conflictErr)
	})

	t.Run("Same name across different types should succeed", func(t *testing.T) {
		parentPolicy := &model.AccessControlPolicy{
			ID:       model.NewId(),
			Name:     "Cross Type Name",
			Type:     model.AccessControlPolicyTypeParent,
			Active:   true,
			Revision: 1,
			Version:  model.AccessControlPolicyVersionV0_2,
			Imports:  []string{},
			Rules: []model.AccessControlPolicyRule{
				{
					Actions:    []string{"action"},
					Expression: "user.properties.program == \"engineering\"",
				},
			},
		}

		parentPolicy, err := ss.AccessControlPolicy().Save(rctx, parentPolicy)
		require.NoError(t, err)
		require.NotNil(t, parentPolicy)

		t.Cleanup(func() {
			deleteErr := ss.AccessControlPolicy().Delete(rctx, parentPolicy.ID)
			require.NoError(t, deleteErr)
		})

		channelPolicy := &model.AccessControlPolicy{
			ID:       model.NewId(),
			Name:     "Cross Type Name",
			Type:     model.AccessControlPolicyTypeChannel,
			Active:   true,
			Revision: 1,
			Version:  model.AccessControlPolicyVersionV0_2,
			Imports:  []string{},
			Rules: []model.AccessControlPolicyRule{
				{
					Actions:    []string{"action"},
					Expression: "user.properties.program == \"engineering\"",
				},
			},
		}

		channelPolicy, err = ss.AccessControlPolicy().Save(rctx, channelPolicy)
		require.NoError(t, err)
		require.NotNil(t, channelPolicy)

		t.Cleanup(func() {
			deleteErr := ss.AccessControlPolicy().Delete(rctx, channelPolicy.ID)
			require.NoError(t, deleteErr)
		})
	})

	t.Run("Updating same policy name should succeed", func(t *testing.T) {
		policy := &model.AccessControlPolicy{
			ID:       model.NewId(),
			Name:     "Update Same Name",
			Type:     model.AccessControlPolicyTypeParent,
			Active:   true,
			Revision: 1,
			Version:  model.AccessControlPolicyVersionV0_2,
			Imports:  []string{},
			Rules: []model.AccessControlPolicyRule{
				{
					Actions:    []string{"action"},
					Expression: "user.properties.program == \"engineering\"",
				},
			},
		}

		policy, err := ss.AccessControlPolicy().Save(rctx, policy)
		require.NoError(t, err)
		require.NotNil(t, policy)
		require.Equal(t, 1, policy.Revision)

		t.Cleanup(func() {
			deleteErr := ss.AccessControlPolicy().Delete(rctx, policy.ID)
			require.NoError(t, deleteErr)
		})

		// Update rules but keep same name — should succeed and bump revision
		policy.Rules = []model.AccessControlPolicyRule{
			{
				Actions:    []string{"action"},
				Expression: "user.properties.department == \"sales\"",
			},
		}

		policy, err = ss.AccessControlPolicy().Save(rctx, policy)
		require.NoError(t, err)
		require.NotNil(t, policy)
		require.Equal(t, 2, policy.Revision)
	})

	t.Run("Changing policy name should not bump revision", func(t *testing.T) {
		policy := &model.AccessControlPolicy{
			ID:       model.NewId(),
			Name:     "Original Name",
			Type:     model.AccessControlPolicyTypeParent,
			Active:   true,
			Revision: 1,
			Version:  model.AccessControlPolicyVersionV0_2,
			Imports:  []string{},
			Rules: []model.AccessControlPolicyRule{
				{
					Actions:    []string{"action"},
					Expression: "user.properties.program == \"engineering\"",
				},
			},
		}

		policy, err := ss.AccessControlPolicy().Save(rctx, policy)
		require.NoError(t, err)
		require.Equal(t, 1, policy.Revision)

		t.Cleanup(func() {
			deleteErr := ss.AccessControlPolicy().Delete(rctx, policy.ID)
			require.NoError(t, deleteErr)
		})

		// Change only the name — revision should NOT bump
		policy.Name = "Renamed Policy"

		policy, err = ss.AccessControlPolicy().Save(rctx, policy)
		require.NoError(t, err)
		require.NotNil(t, policy)
		require.Equal(t, "Renamed Policy", policy.Name)
		require.Equal(t, 1, policy.Revision)

		// Verify the name persisted
		fetched, err := ss.AccessControlPolicy().Get(rctx, policy.ID)
		require.NoError(t, err)
		require.Equal(t, "Renamed Policy", fetched.Name)
		require.Equal(t, 1, fetched.Revision)
	})

	t.Run("Reusing name after deletion should succeed", func(t *testing.T) {
		policy1 := &model.AccessControlPolicy{
			ID:       model.NewId(),
			Name:     "Reusable Name",
			Type:     model.AccessControlPolicyTypeParent,
			Active:   true,
			Revision: 1,
			Version:  model.AccessControlPolicyVersionV0_2,
			Imports:  []string{},
			Rules: []model.AccessControlPolicyRule{
				{
					Actions:    []string{"action"},
					Expression: "user.properties.program == \"engineering\"",
				},
			},
		}

		policy1, err := ss.AccessControlPolicy().Save(rctx, policy1)
		require.NoError(t, err)

		err = ss.AccessControlPolicy().Delete(rctx, policy1.ID)
		require.NoError(t, err)

		policy2 := &model.AccessControlPolicy{
			ID:       model.NewId(),
			Name:     "Reusable Name",
			Type:     model.AccessControlPolicyTypeParent,
			Active:   true,
			Revision: 1,
			Version:  model.AccessControlPolicyVersionV0_2,
			Imports:  []string{},
			Rules: []model.AccessControlPolicyRule{
				{
					Actions:    []string{"action"},
					Expression: "user.properties.department == \"sales\"",
				},
			},
		}

		policy2, err = ss.AccessControlPolicy().Save(rctx, policy2)
		require.NoError(t, err)
		require.NotNil(t, policy2)

		t.Cleanup(func() {
			deleteErr := ss.AccessControlPolicy().Delete(rctx, policy2.ID)
			require.NoError(t, deleteErr)
		})
	})
}

func testAccessControlPolicyStoreDelete(t *testing.T, rctx request.CTX, ss store.Store) {
	t.Run("Delete parent policy", func(t *testing.T) {
		policy := &model.AccessControlPolicy{
			ID:       model.NewId(),
			Name:     "Delete Parent " + model.NewId(),
			Type:     model.AccessControlPolicyTypeParent,
			Active:   true,
			Revision: 1,
			Version:  model.AccessControlPolicyVersionV0_2,
			Imports:  []string{},
			Rules: []model.AccessControlPolicyRule{
				{
					Actions:    []string{"action"},
					Expression: "user.properties.program == \"engineering\"",
				},
			},
		}

		policy, err := ss.AccessControlPolicy().Save(rctx, policy)
		require.NoError(t, err)
		require.NotNil(t, policy)

		err = ss.AccessControlPolicy().Delete(rctx, policy.ID)
		require.NoError(t, err)

		id := policy.ID
		policy, err = ss.AccessControlPolicy().Get(rctx, policy.ID)
		require.EqualError(t, err, store.NewErrNotFound("AccessControlPolicy", id).Error())
		require.Nil(t, policy)
	})

	t.Run("Delete resource policy", func(t *testing.T) {
		parent1 := model.NewId()

		policy := &model.AccessControlPolicy{
			ID:       model.NewId(),
			Name:     "Name",
			Type:     model.AccessControlPolicyTypeChannel,
			Active:   true,
			Revision: 1,
			Version:  model.AccessControlPolicyVersionV0_2,
			Imports:  []string{parent1},
			Rules: []model.AccessControlPolicyRule{
				{
					Actions:    []string{"action"},
					Expression: "policies." + parent1 + " ==  true",
				},
			},
		}

		policy, err := ss.AccessControlPolicy().Save(rctx, policy)
		require.NoError(t, err)
		require.NotNil(t, policy)

		err = ss.AccessControlPolicy().Delete(rctx, policy.ID)
		require.NoError(t, err)

		id := policy.ID
		policy, err = ss.AccessControlPolicy().Get(rctx, policy.ID)
		require.EqualError(t, err, store.NewErrNotFound("AccessControlPolicy", id).Error())
		require.Nil(t, policy)
	})

	t.Run("Delete non-existent policy", func(t *testing.T) {
		err := ss.AccessControlPolicy().Delete(rctx, model.NewId())
		require.NoError(t, err)
	})
}

func testAccessControlPolicyStoreSetMembershipAutoAdd(t *testing.T, rctx request.CTX, ss store.Store) {
	savePolicy := func(t *testing.T, policy *model.AccessControlPolicy) *model.AccessControlPolicy {
		t.Helper()
		saved, err := ss.AccessControlPolicy().Save(rctx, policy)
		require.NoError(t, err)
		require.NotNil(t, saved)
		t.Cleanup(func() {
			require.NoError(t, ss.AccessControlPolicy().Delete(rctx, saved.ID))
		})
		return saved
	}

	t.Run("sets the mode on an existing membership rule", func(t *testing.T) {
		policy := savePolicy(t, &model.AccessControlPolicy{
			ID:       model.NewId(),
			Name:     "AutoAdd " + model.NewId(),
			Type:     model.AccessControlPolicyTypeChannel,
			Revision: 1,
			Version:  model.AccessControlPolicyVersionV0_3,
			Imports:  []string{},
			Rules: []model.AccessControlPolicyRule{
				{
					Actions:    []string{model.AccessControlPolicyActionMembership},
					Expression: "user.attributes.program == \"engineering\"",
				},
			},
		})
		require.False(t, policy.AutoAddMembers())

		updated, err := ss.AccessControlPolicy().SetMembershipAutoAdd(rctx, []model.AccessControlPolicyAutoAddUpdate{
			{ID: policy.ID, AutoAdd: model.AccessControlAutoAddAlways},
		})
		require.NoError(t, err)
		require.Len(t, updated, 1)
		require.True(t, updated[0].AutoAddMembers())

		stored, err := ss.AccessControlPolicy().Get(rctx, policy.ID)
		require.NoError(t, err)
		require.Equal(t, model.AccessControlAutoAddAlways, stored.AutoAddMode())
		require.Len(t, stored.Rules, 1, "the mode rides on the existing rule")
		require.Equal(t, "user.attributes.program == \"engineering\"", stored.Rules[0].Expression)

		updated, err = ss.AccessControlPolicy().SetMembershipAutoAdd(rctx, []model.AccessControlPolicyAutoAddUpdate{
			{ID: policy.ID, AutoAdd: ""},
		})
		require.NoError(t, err)
		require.Len(t, updated, 1)
		require.False(t, updated[0].AutoAddMembers())

		stored, err = ss.AccessControlPolicy().Get(rctx, policy.ID)
		require.NoError(t, err)
		require.False(t, stored.AutoAddMembers())
		require.Nil(t, stored.Rules[0].Metadata, "clearing the mode must leave no residue")
	})

	t.Run("leaves the reserved Active column alone", func(t *testing.T) {
		policy := savePolicy(t, &model.AccessControlPolicy{
			ID:       model.NewId(),
			Name:     "Reserved " + model.NewId(),
			Type:     model.AccessControlPolicyTypeChannel,
			Active:   true,
			Revision: 1,
			Version:  model.AccessControlPolicyVersionV0_3,
			Imports:  []string{},
			Rules: []model.AccessControlPolicyRule{
				{
					Actions:    []string{model.AccessControlPolicyActionMembership},
					Expression: "user.attributes.program == \"engineering\"",
				},
			},
		})

		_, err := ss.AccessControlPolicy().SetMembershipAutoAdd(rctx, []model.AccessControlPolicyAutoAddUpdate{
			{ID: policy.ID, AutoAdd: ""},
		})
		require.NoError(t, err)

		stored, err := ss.AccessControlPolicy().Get(rctx, policy.ID)
		require.NoError(t, err)
		require.True(t, stored.Active)
		require.False(t, stored.AutoAddMembers())
	})

	t.Run("adds a carrier rule to an import-only policy", func(t *testing.T) {
		parent := savePolicy(t, &model.AccessControlPolicy{
			ID:       model.NewId(),
			Name:     "Parent " + model.NewId(),
			Type:     model.AccessControlPolicyTypeParent,
			Revision: 1,
			Version:  model.AccessControlPolicyVersionV0_3,
			Imports:  []string{},
			Rules: []model.AccessControlPolicyRule{
				{
					Actions:    []string{model.AccessControlPolicyActionMembership},
					Expression: "user.attributes.program == \"engineering\"",
				},
			},
		})
		child := savePolicy(t, &model.AccessControlPolicy{
			ID:       model.NewId(),
			Name:     "Child " + model.NewId(),
			Type:     model.AccessControlPolicyTypeChannel,
			Revision: 1,
			Version:  model.AccessControlPolicyVersionV0_3,
			Imports:  []string{parent.ID},
		})

		_, err := ss.AccessControlPolicy().SetMembershipAutoAdd(rctx, []model.AccessControlPolicyAutoAddUpdate{
			{ID: child.ID, AutoAdd: model.AccessControlAutoAddAlways},
		})
		require.NoError(t, err)

		stored, err := ss.AccessControlPolicy().Get(rctx, child.ID)
		require.NoError(t, err)
		require.True(t, stored.AutoAddMembers())
		require.Len(t, stored.Rules, 1)
		require.Empty(t, stored.Rules[0].Expression)
		require.False(t, stored.HasEffectiveRules(), "a carrier rule governs nothing")

		storedParent, err := ss.AccessControlPolicy().Get(rctx, parent.ID)
		require.NoError(t, err)
		require.False(t, storedParent.AutoAddMembers(), "the parent is not touched")
	})

	t.Run("applies mixed values in one call and skips unknown ids", func(t *testing.T) {
		makePolicy := func(t *testing.T, autoAdd bool) *model.AccessControlPolicy {
			policy := &model.AccessControlPolicy{
				ID:       model.NewId(),
				Name:     "Mixed " + model.NewId(),
				Type:     model.AccessControlPolicyTypeChannel,
				Revision: 1,
				Version:  model.AccessControlPolicyVersionV0_3,
				Imports:  []string{},
				Rules: []model.AccessControlPolicyRule{
					{
						Actions:    []string{model.AccessControlPolicyActionMembership},
						Expression: "user.attributes.program == \"engineering\"",
					},
				},
			}
			policy.SetAutoAddMode(autoAddMode(autoAdd))
			return savePolicy(t, policy)
		}

		turningOn := makePolicy(t, false)
		turningOff := makePolicy(t, true)

		updated, err := ss.AccessControlPolicy().SetMembershipAutoAdd(rctx, []model.AccessControlPolicyAutoAddUpdate{
			{ID: turningOn.ID, AutoAdd: model.AccessControlAutoAddAlways},
			{ID: turningOff.ID, AutoAdd: ""},
			{ID: model.NewId(), AutoAdd: model.AccessControlAutoAddAlways},
		})
		require.NoError(t, err)
		require.Len(t, updated, 2, "a missing policy is skipped rather than failing the batch")

		byID := make(map[string]*model.AccessControlPolicy, len(updated))
		for _, p := range updated {
			byID[p.ID] = p
		}
		require.True(t, byID[turningOn.ID].AutoAddMembers())
		require.False(t, byID[turningOff.ID].AutoAddMembers())
	})

	t.Run("no updates is a no-op", func(t *testing.T) {
		updated, err := ss.AccessControlPolicy().SetMembershipAutoAdd(rctx, nil)
		require.NoError(t, err)
		require.Empty(t, updated)
	})
}

func registerTestBoolSystemSetting(t *testing.T, key string) {
	t.Helper()
	prevDefs := model.SystemSettingDefinitions
	t.Cleanup(func() {
		model.SystemSettingDefinitions = prevDefs
	})
	defs := make(map[string]model.SystemSettingDefinition, len(prevDefs)+1)
	maps.Copy(defs, prevDefs)
	defs[key] = model.SystemSettingDefinition{
		Validate: func(val any) error {
			if _, ok := val.(bool); !ok {
				return errors.New("must be bool")
			}
			return nil
		},
		Format: func(val any) string {
			if val.(bool) {
				return "true"
			}
			return "false"
		},
	}
	model.SystemSettingDefinitions = defs
}

func testAccessControlPolicyStoreGetByType(t *testing.T, rctx request.CTX, ss store.Store) {
	const settingKey = "MobileEnableBiometrics"
	registerTestBoolSystemSetting(t, settingKey)

	save := func(policy *model.AccessControlPolicy) string {
		t.Helper()
		policy.Name = "GetByType " + policy.ID
		policy.Active = true
		policy.Revision = 1
		_, err := ss.AccessControlPolicy().Save(rctx, policy)
		require.NoError(t, err)
		t.Cleanup(func() {
			require.NoError(t, ss.AccessControlPolicy().Delete(rctx, policy.ID))
		})
		return policy.ID
	}

	settingRule := model.AccessControlPolicyRule{
		Actions:    []string{settingKey},
		Expression: "true",
	}
	settingRule.SetValues(map[string]any{settingKey: true})
	settingRules := []model.AccessControlPolicyRule{settingRule}

	saveSettingPolicy := func(idPrefix string) string {
		t.Helper()
		return save(&model.AccessControlPolicy{
			ID:      idPrefix + model.NewId()[len(idPrefix):],
			Type:    model.AccessControlPolicyTypeSystemSetting,
			Version: model.AccessControlPolicyVersionV0_3,
			Roles:   []string{model.SystemUserRoleId},
			Rules:   settingRules,
		})
	}

	first := saveSettingPolicy("aaa")
	second := saveSettingPolicy("mmm")
	third := saveSettingPolicy("zzz")
	save(&model.AccessControlPolicy{
		ID:      model.NewId(),
		Type:    model.AccessControlPolicyTypeParent,
		Version: model.AccessControlPolicyVersionV0_2,
		Imports: []string{},
		Rules: []model.AccessControlPolicyRule{{
			Actions:    []string{"action"},
			Expression: "true",
		}},
	})

	ids := func(policies []*model.AccessControlPolicy) []string {
		result := make([]string, 0, len(policies))
		for _, p := range policies {
			result = append(result, p.ID)
		}
		return result
	}

	t.Run("returns policies of the type ordered by ID", func(t *testing.T) {
		policies, err := ss.AccessControlPolicy().GetByType(rctx, model.AccessControlPolicyTypeSystemSetting, model.AccessControlPolicyCursor{}, 100)
		require.NoError(t, err)
		require.Equal(t, []string{first, second, third}, ids(policies))
		require.Equal(t, settingRules, policies[0].Rules)
		require.Equal(t, []string{model.SystemUserRoleId}, policies[0].Roles)
	})

	t.Run("pages after the cursor", func(t *testing.T) {
		page, err := ss.AccessControlPolicy().GetByType(rctx, model.AccessControlPolicyTypeSystemSetting, model.AccessControlPolicyCursor{}, 2)
		require.NoError(t, err)
		require.Equal(t, []string{first, second}, ids(page))

		page, err = ss.AccessControlPolicy().GetByType(rctx, model.AccessControlPolicyTypeSystemSetting, model.AccessControlPolicyCursor{ID: second}, 2)
		require.NoError(t, err)
		require.Equal(t, []string{third}, ids(page))
	})

	t.Run("reads from the master when requested", func(t *testing.T) {
		policies, err := ss.AccessControlPolicy().GetByType(store.RequestContextWithMaster(rctx), model.AccessControlPolicyTypeSystemSetting, model.AccessControlPolicyCursor{}, 100)
		require.NoError(t, err)
		require.Equal(t, []string{first, second, third}, ids(policies))
	})

	t.Run("returns nothing for a type without policies", func(t *testing.T) {
		policies, err := ss.AccessControlPolicy().GetByType(rctx, testPluginPolicyType, model.AccessControlPolicyCursor{}, 100)
		require.NoError(t, err)
		require.Empty(t, policies)
	})

	t.Run("rejects a non-positive limit", func(t *testing.T) {
		_, err := ss.AccessControlPolicy().GetByType(rctx, model.AccessControlPolicyTypeSystemSetting, model.AccessControlPolicyCursor{}, 0)
		var invErr *store.ErrInvalidInput
		require.ErrorAs(t, err, &invErr)
	})
}

func testAccessControlPolicyStoreGetAll(t *testing.T, rctx request.CTX, ss store.Store) {
	id := model.NewId()
	parentPolicy := &model.AccessControlPolicy{
		ID:       id,
		Name:     "GetAll Parent " + id,
		Type:     model.AccessControlPolicyTypeParent,
		Active:   true,
		Revision: 1,
		Version:  model.AccessControlPolicyVersionV0_2,
		Imports:  []string{},
		Rules: []model.AccessControlPolicyRule{
			{
				Actions:    []string{"action"},
				Expression: "user.properties.program == \"engineering\"",
			},
		},
	}
	t.Cleanup(func() {
		err := ss.AccessControlPolicy().Delete(rctx, id)
		require.NoError(t, err)
	})

	parentPolicy, err := ss.AccessControlPolicy().Save(rctx, parentPolicy)
	require.NoError(t, err)
	require.NotNil(t, parentPolicy)

	id2 := model.NewId()
	resourcePolicy := &model.AccessControlPolicy{
		ID:       id2,
		Name:     "Name",
		Type:     model.AccessControlPolicyTypeChannel,
		Active:   true,
		Revision: 1,
		Version:  model.AccessControlPolicyVersionV0_2,
		Imports:  []string{parentPolicy.ID},
		Rules: []model.AccessControlPolicyRule{
			{
				Actions:    []string{"action"},
				Expression: "policies." + parentPolicy.ID + " ==  true",
			},
		},
	}
	t.Cleanup(func() {
		err = ss.AccessControlPolicy().Delete(rctx, id2)
		require.NoError(t, err)
	})

	id3 := "zzz" + model.NewId()[3:] // ensure the order of the ID
	parentPolicy2 := &model.AccessControlPolicy{
		ID:       id3,
		Name:     "Name2",
		Type:     model.AccessControlPolicyTypeParent,
		Active:   true,
		Revision: 1,
		Version:  model.AccessControlPolicyVersionV0_2,
		Imports:  []string{},
		Rules: []model.AccessControlPolicyRule{
			{
				Actions:    []string{"action"},
				Expression: "user.properties.program == \"engineering\"",
			},
		},
	}
	t.Cleanup(func() {
		err = ss.AccessControlPolicy().Delete(rctx, id3)
		require.NoError(t, err)
	})

	_, err = ss.AccessControlPolicy().Save(rctx, parentPolicy2)
	require.NoError(t, err)
	require.NotNil(t, parentPolicy)

	resourcePolicy, err = ss.AccessControlPolicy().Save(rctx, resourcePolicy)
	require.NoError(t, err)
	require.NotNil(t, resourcePolicy)
	t.Run("GetAll", func(t *testing.T) {
		policies, _, err := ss.AccessControlPolicy().SearchPolicies(rctx, model.AccessControlPolicySearch{Limit: 10})
		require.NoError(t, err)
		require.NotNil(t, policies)
		require.Len(t, policies, 3)
	})

	t.Run("GetAll by type", func(t *testing.T) {
		policies, _, err := ss.AccessControlPolicy().SearchPolicies(rctx, model.AccessControlPolicySearch{Type: model.AccessControlPolicyTypeParent, IncludeChildren: true, Limit: 10})
		require.NoError(t, err)
		require.NotNil(t, policies)
		require.Len(t, policies, 2)
		require.Equal(t, parentPolicy.ID, policies[0].ID)
		require.Equal(t, map[string]any{"child_ids": []string{resourcePolicy.ID}, "channel_count": 1, "team_count": 0}, policies[0].Props)
		require.Equal(t, map[string]any{"child_ids": []string{}, "channel_count": 0, "team_count": 0}, policies[1].Props)

		policies, _, err = ss.AccessControlPolicy().SearchPolicies(rctx, model.AccessControlPolicySearch{Type: model.AccessControlPolicyTypeChannel})
		require.NoError(t, err)
		require.NotNil(t, policies)
		require.Len(t, policies, 1)
		require.Equal(t, resourcePolicy.ID, policies[0].ID)
	})

	t.Run("GetAll by parent", func(t *testing.T) {
		policies, _, err := ss.AccessControlPolicy().SearchPolicies(rctx, model.AccessControlPolicySearch{ParentID: parentPolicy.ID})
		require.NoError(t, err)
		require.NotNil(t, policies)
		require.Len(t, policies, 1)
		require.Equal(t, resourcePolicy.ID, policies[0].ID)

		policies, _, err = ss.AccessControlPolicy().SearchPolicies(rctx, model.AccessControlPolicySearch{ParentID: model.NewId()})
		require.NoError(t, err)
		require.NotNil(t, policies)
		require.Len(t, policies, 0)
	})

	t.Run("GetAll by IDs", func(t *testing.T) {
		// Test searching by specific IDs
		policies, _, err := ss.AccessControlPolicy().SearchPolicies(rctx, model.AccessControlPolicySearch{
			IDs:   []string{parentPolicy.ID, resourcePolicy.ID},
			Limit: 10,
		})
		require.NoError(t, err)
		require.NotNil(t, policies)
		require.Len(t, policies, 2)

		// Verify we got the correct policies
		foundIDs := make([]string, len(policies))
		for i, p := range policies {
			foundIDs[i] = p.ID
		}
		require.Contains(t, foundIDs, parentPolicy.ID)
		require.Contains(t, foundIDs, resourcePolicy.ID)

		// Test searching by single ID
		policies, _, err = ss.AccessControlPolicy().SearchPolicies(rctx, model.AccessControlPolicySearch{
			IDs:   []string{parentPolicy.ID},
			Limit: 10,
		})
		require.NoError(t, err)
		require.NotNil(t, policies)
		require.Len(t, policies, 1)
		require.Equal(t, parentPolicy.ID, policies[0].ID)

		// Test searching by non-existent IDs
		policies, _, err = ss.AccessControlPolicy().SearchPolicies(rctx, model.AccessControlPolicySearch{
			IDs:   []string{model.NewId(), model.NewId()},
			Limit: 10,
		})
		require.NoError(t, err)
		require.NotNil(t, policies)
		require.Len(t, policies, 0)

		// Test combining IDs with Type filter
		policies, _, err = ss.AccessControlPolicy().SearchPolicies(rctx, model.AccessControlPolicySearch{
			IDs:   []string{parentPolicy.ID, resourcePolicy.ID},
			Type:  model.AccessControlPolicyTypeParent,
			Limit: 10,
		})
		require.NoError(t, err)
		require.NotNil(t, policies)
		require.Len(t, policies, 1)
		require.Equal(t, parentPolicy.ID, policies[0].ID)
	})
}

func testAccessControlPolicyStoreSearchChildCounts(t *testing.T, rctx request.CTX, ss store.Store) {
	saveParent := func() string {
		id := model.NewId()
		_, err := ss.AccessControlPolicy().Save(rctx, &model.AccessControlPolicy{
			ID:       id,
			Name:     "Parent " + id,
			Type:     model.AccessControlPolicyTypeParent,
			Active:   true,
			Revision: 1,
			Version:  model.AccessControlPolicyVersionV0_2,
			Imports:  []string{},
			Rules: []model.AccessControlPolicyRule{{
				Actions:    []string{model.AccessControlPolicyActionMembership},
				Expression: "user.properties.program == \"engineering\"",
			}},
		})
		require.NoError(t, err)
		t.Cleanup(func() {
			require.NoError(t, ss.AccessControlPolicy().Delete(rctx, id))
		})
		return id
	}

	saveChild := func(parentID, policyType string) {
		id := model.NewId()
		// team-type policies validate only from v0.3 onward.
		version := model.AccessControlPolicyVersionV0_2
		if policyType == model.AccessControlPolicyTypeTeam {
			version = model.AccessControlPolicyVersionV0_3
		}
		_, err := ss.AccessControlPolicy().Save(rctx, &model.AccessControlPolicy{
			ID:       id,
			Name:     id,
			Type:     policyType,
			Active:   true,
			Revision: 1,
			Version:  version,
			Imports:  []string{parentID},
			Rules: []model.AccessControlPolicyRule{{
				Actions:    []string{model.AccessControlPolicyActionMembership},
				Expression: "policies." + parentID + " == true",
			}},
		})
		require.NoError(t, err)
		t.Cleanup(func() {
			require.NoError(t, ss.AccessControlPolicy().Delete(rctx, id))
		})
	}

	counts := func(parentID string) (int, int) {
		policies, _, err := ss.AccessControlPolicy().SearchPolicies(rctx, model.AccessControlPolicySearch{
			IDs:             []string{parentID},
			IncludeChildren: true,
			Limit:           10,
		})
		require.NoError(t, err)
		require.Len(t, policies, 1)
		return policies[0].Props["channel_count"].(int), policies[0].Props["team_count"].(int)
	}

	t.Run("3 channel + 2 team children", func(t *testing.T) {
		parentID := saveParent()
		for range 3 {
			saveChild(parentID, model.AccessControlPolicyTypeChannel)
		}
		for range 2 {
			saveChild(parentID, model.AccessControlPolicyTypeTeam)
		}
		channelCount, teamCount := counts(parentID)
		require.Equal(t, 3, channelCount)
		require.Equal(t, 2, teamCount)
	})

	t.Run("only channel children", func(t *testing.T) {
		parentID := saveParent()
		for range 4 {
			saveChild(parentID, model.AccessControlPolicyTypeChannel)
		}
		channelCount, teamCount := counts(parentID)
		require.Equal(t, 4, channelCount)
		require.Equal(t, 0, teamCount)
	})

	t.Run("no children", func(t *testing.T) {
		parentID := saveParent()
		channelCount, teamCount := counts(parentID)
		require.Equal(t, 0, channelCount)
		require.Equal(t, 0, teamCount)
	})
}

func testAccessControlPolicyStoreSearch(t *testing.T, rctx request.CTX, ss store.Store) {
	t.Run("ensure paging works fine", func(t *testing.T) {
		ids := make([]string, 0, 15)
		// Create 15 policies
		for i := range 15 {
			policy := &model.AccessControlPolicy{
				ID:       model.NewId(),
				Name:     "Policy " + string(rune('A'+i)),
				Type:     model.AccessControlPolicyTypeChannel,
				Active:   true,
				Revision: 1,
				Version:  model.AccessControlPolicyVersionV0_2,
				Imports:  []string{},
				Rules: []model.AccessControlPolicyRule{
					{
						Actions:    []string{"action"},
						Expression: "user.properties.program == \"engineering\"",
					},
				},
			}

			policy, err := ss.AccessControlPolicy().Save(rctx, policy)
			require.NoError(t, err)
			require.NotNil(t, policy)
			ids = append(ids, policy.ID)
		}

		t.Cleanup(func() {
			// Clean up created policies
			for _, id := range ids {
				err := ss.AccessControlPolicy().Delete(rctx, id)
				require.NoError(t, err)
			}
		})

		// firt page should get 10
		policies, _, err := ss.AccessControlPolicy().SearchPolicies(rctx, model.AccessControlPolicySearch{
			Limit: 10,
		})
		require.NoError(t, err)
		require.NotNil(t, policies)
		require.Len(t, policies, 10)

		// second page should get only 5
		policies, _, err = ss.AccessControlPolicy().SearchPolicies(rctx, model.AccessControlPolicySearch{
			Limit: 10,
			Cursor: model.AccessControlPolicyCursor{
				ID: policies[len(policies)-1].ID,
			},
		})
		require.NoError(t, err)
		require.NotNil(t, policies)
		require.Len(t, policies, 5)

		// should get all 15 when no paging
		policies, _, err = ss.AccessControlPolicy().SearchPolicies(rctx, model.AccessControlPolicySearch{
			Limit: 20,
		})
		require.NoError(t, err)
		require.NotNil(t, policies)
		require.Len(t, policies, 15)
	})

	t.Run("search by term is case-insensitive", func(t *testing.T) {
		policy := &model.AccessControlPolicy{
			ID:       model.NewId(),
			Name:     "Engineering Department Policy",
			Type:     model.AccessControlPolicyTypeParent,
			Revision: 1,
			Version:  model.AccessControlPolicyVersionV0_2,
			Imports:  []string{},
			Rules:    []model.AccessControlPolicyRule{{Actions: []string{"*"}, Expression: "true"}},
		}

		_, err := ss.AccessControlPolicy().Save(rctx, policy)
		require.NoError(t, err)
		t.Cleanup(func() { _ = ss.AccessControlPolicy().Delete(rctx, policy.ID) })

		// Search with different casings
		for _, term := range []string{"engineering", "ENGINEERING", "Engineering", "eNgInEeRiNg"} {
			results, _, err := ss.AccessControlPolicy().SearchPolicies(rctx, model.AccessControlPolicySearch{
				Term:  term,
				IDs:   []string{policy.ID},
				Limit: 10,
			})
			require.NoError(t, err, "search for %q should not error", term)
			require.Len(t, results, 1, "search for %q should find the policy", term)
			require.Equal(t, policy.ID, results[0].ID)
		}
	})

	// The AutoAdd filter is a jsonb containment on the membership rule so the
	// rules index can serve it. Active is stored inverted throughout to prove the
	// filter no longer reads the reserved column.
	t.Run("filter by auto-add", func(t *testing.T) {
		save := func(name string, autoAdd bool, rules []model.AccessControlPolicyRule) *model.AccessControlPolicy {
			policy := &model.AccessControlPolicy{
				ID:       model.NewId(),
				Name:     name + " " + model.NewId(),
				Type:     model.AccessControlPolicyTypeChannel,
				Active:   !autoAdd,
				Revision: 1,
				Version:  model.AccessControlPolicyVersionV0_3,
				Imports:  []string{},
				Rules:    rules,
			}
			policy.SetAutoAddMode(autoAddMode(autoAdd))

			saved, err := ss.AccessControlPolicy().Save(rctx, policy)
			require.NoError(t, err)
			t.Cleanup(func() { _ = ss.AccessControlPolicy().Delete(rctx, saved.ID) })
			return saved
		}

		membershipRules := []model.AccessControlPolicyRule{{
			Actions:    []string{model.AccessControlPolicyActionMembership},
			Expression: `user.properties.program == "engineering"`,
		}}

		on := save("AutoAddOn", true, membershipRules)
		off := save("AutoAddOff", false, membershipRules)
		carrier := save("AutoAddCarrier", true, []model.AccessControlPolicyRule{{
			Actions:    []string{model.AccessControlPolicyActionMembership},
			Expression: "",
		}})

		ids := []string{on.ID, off.ID, carrier.ID}

		search := func(autoAdd *bool) []string {
			results, _, err := ss.AccessControlPolicy().SearchPolicies(rctx, model.AccessControlPolicySearch{
				IDs:     ids,
				AutoAdd: autoAdd,
				Limit:   10,
			})
			require.NoError(t, err)

			found := make([]string, 0, len(results))
			for _, p := range results {
				found = append(found, p.ID)
			}
			return found
		}

		require.ElementsMatch(t, []string{on.ID, carrier.ID}, search(model.NewPointer(true)))
		require.ElementsMatch(t, []string{off.ID}, search(model.NewPointer(false)))
		require.ElementsMatch(t, ids, search(nil), "an unset filter must not narrow the results")
	})

	t.Run("exclude types omits excluded policies from results and total", func(t *testing.T) {
		const settingKey = "MobileEnableBiometrics"
		registerTestBoolSystemSetting(t, settingKey)

		parent := &model.AccessControlPolicy{
			ID:       model.NewId(),
			Name:     "ExcludeTypes Parent " + model.NewId(),
			Type:     model.AccessControlPolicyTypeParent,
			Revision: 1,
			Version:  model.AccessControlPolicyVersionV0_3,
			Rules: []model.AccessControlPolicyRule{{
				Actions:    []string{model.AccessControlPolicyActionMembership},
				Expression: "true",
			}},
		}
		_, err := ss.AccessControlPolicy().Save(rctx, parent)
		require.NoError(t, err)
		t.Cleanup(func() { _ = ss.AccessControlPolicy().Delete(rctx, parent.ID) })

		settingRule := model.AccessControlPolicyRule{
			Actions:    []string{settingKey},
			Expression: "true",
		}
		settingRule.SetValues(map[string]any{settingKey: true})
		setting := &model.AccessControlPolicy{
			ID:       model.NewId(),
			Name:     "ExcludeTypes Setting " + model.NewId(),
			Type:     model.AccessControlPolicyTypeSystemSetting,
			Revision: 1,
			Version:  model.AccessControlPolicyVersionV0_3,
			Roles:    []string{model.SystemUserRoleId},
			Rules:    []model.AccessControlPolicyRule{settingRule},
		}
		_, err = ss.AccessControlPolicy().Save(rctx, setting)
		require.NoError(t, err)
		t.Cleanup(func() { _ = ss.AccessControlPolicy().Delete(rctx, setting.ID) })

		results, total, err := ss.AccessControlPolicy().SearchPolicies(rctx, model.AccessControlPolicySearch{
			IDs:          []string{parent.ID, setting.ID},
			ExcludeTypes: []string{model.AccessControlPolicyTypeSystemSetting},
			Limit:        10,
		})
		require.NoError(t, err)
		require.EqualValues(t, 1, total)
		require.Len(t, results, 1)
		require.Equal(t, parent.ID, results[0].ID)
	})
}

func testAccessControlPolicyStoreSearchByActions(t *testing.T, rctx request.CTX, ss store.Store) {
	membershipOnly := &model.AccessControlPolicy{
		ID:       model.NewId(),
		Name:     "MembershipOnly " + model.NewId(),
		Type:     model.AccessControlPolicyTypeParent,
		Active:   true,
		Revision: 1,
		Version:  model.AccessControlPolicyVersionV0_3,
		Rules: []model.AccessControlPolicyRule{{
			Actions:    []string{model.AccessControlPolicyActionMembership},
			Expression: "true",
		}},
	}
	uploadOnly := &model.AccessControlPolicy{
		ID:       model.NewId(),
		Name:     "UploadOnly " + model.NewId(),
		Type:     model.AccessControlPolicyTypeParent,
		Active:   true,
		Revision: 1,
		Version:  model.AccessControlPolicyVersionV0_3,
		Rules: []model.AccessControlPolicyRule{{
			Actions:    []string{model.AccessControlPolicyActionUploadFileAttachment},
			Expression: "true",
		}},
	}
	multiAction := &model.AccessControlPolicy{
		ID:       model.NewId(),
		Name:     "Multi " + model.NewId(),
		Type:     model.AccessControlPolicyTypeParent,
		Active:   true,
		Revision: 1,
		Version:  model.AccessControlPolicyVersionV0_3,
		Rules: []model.AccessControlPolicyRule{
			{
				Actions:    []string{model.AccessControlPolicyActionMembership},
				Expression: "true",
			},
			{
				Actions:    []string{model.AccessControlPolicyActionDownloadFileAttachment},
				Expression: "true",
			},
		},
	}
	multiActionSingleRule := &model.AccessControlPolicy{
		ID:       model.NewId(),
		Name:     "MultiSingleRule " + model.NewId(),
		Type:     model.AccessControlPolicyTypeParent,
		Active:   true,
		Revision: 1,
		Version:  model.AccessControlPolicyVersionV0_3,
		Rules: []model.AccessControlPolicyRule{{
			Actions: []string{
				model.AccessControlPolicyActionMembership,
				model.AccessControlPolicyActionDownloadFileAttachment,
			},
			Expression: "true",
		}},
	}

	for _, p := range []*model.AccessControlPolicy{membershipOnly, uploadOnly, multiAction, multiActionSingleRule} {
		saved, err := ss.AccessControlPolicy().Save(rctx, p)
		require.NoError(t, err)
		require.NotNil(t, saved)
	}
	t.Cleanup(func() {
		for _, p := range []*model.AccessControlPolicy{membershipOnly, uploadOnly, multiAction, multiActionSingleRule} {
			_ = ss.AccessControlPolicy().Delete(rctx, p.ID)
		}
	})

	t.Run("single action filter returns matching policies", func(t *testing.T) {
		policies, _, err := ss.AccessControlPolicy().SearchPolicies(rctx, model.AccessControlPolicySearch{
			Actions: []string{model.AccessControlPolicyActionMembership},
			Limit:   10,
		})
		require.NoError(t, err)
		ids := make([]string, len(policies))
		for i, p := range policies {
			ids[i] = p.ID
		}
		require.Contains(t, ids, membershipOnly.ID)
		require.Contains(t, ids, multiAction.ID)
		require.Contains(t, ids, multiActionSingleRule.ID)
		require.NotContains(t, ids, uploadOnly.ID)
	})

	t.Run("upload action filter", func(t *testing.T) {
		policies, _, err := ss.AccessControlPolicy().SearchPolicies(rctx, model.AccessControlPolicySearch{
			Actions: []string{model.AccessControlPolicyActionUploadFileAttachment},
			Limit:   10,
		})
		require.NoError(t, err)
		ids := make([]string, len(policies))
		for i, p := range policies {
			ids[i] = p.ID
		}
		require.Contains(t, ids, uploadOnly.ID)
		require.NotContains(t, ids, membershipOnly.ID)
		require.NotContains(t, ids, multiAction.ID)
		require.NotContains(t, ids, multiActionSingleRule.ID)
	})

	t.Run("multiple actions OR semantics", func(t *testing.T) {
		policies, _, err := ss.AccessControlPolicy().SearchPolicies(rctx, model.AccessControlPolicySearch{
			Actions: []string{model.AccessControlPolicyActionUploadFileAttachment, model.AccessControlPolicyActionDownloadFileAttachment},
			Limit:   10,
		})
		require.NoError(t, err)
		ids := make([]string, len(policies))
		for i, p := range policies {
			ids[i] = p.ID
		}
		require.Contains(t, ids, uploadOnly.ID)
		require.Contains(t, ids, multiAction.ID)
		require.Contains(t, ids, multiActionSingleRule.ID)
		require.NotContains(t, ids, membershipOnly.ID)
	})

	t.Run("non-existent action returns nothing from scoped set", func(t *testing.T) {
		policies, _, err := ss.AccessControlPolicy().SearchPolicies(rctx, model.AccessControlPolicySearch{
			Actions: []string{"nonexistent_action"},
			Limit:   10,
		})
		require.NoError(t, err)
		require.Len(t, policies, 0)
	})
}

func testAccessControlPolicyStoreGetPoliciesByFieldID(t *testing.T, rctx request.CTX, ss store.Store) {
	fieldA := model.NewId()
	fieldB := model.NewId()

	makePolicy := func(t *testing.T, expression string) *model.AccessControlPolicy {
		t.Helper()
		policy := &model.AccessControlPolicy{
			ID:       model.NewId(),
			Name:     "Policy " + model.NewId(),
			Type:     model.AccessControlPolicyTypeParent,
			Active:   true,
			Revision: 1,
			Version:  model.AccessControlPolicyVersionV0_2,
			Imports:  []string{},
			Rules: []model.AccessControlPolicyRule{
				{
					Actions:    []string{"*"},
					Expression: expression,
				},
			},
		}
		saved, err := ss.AccessControlPolicy().Save(rctx, policy)
		require.NoError(t, err)
		t.Cleanup(func() {
			_ = ss.AccessControlPolicy().Delete(rctx, saved.ID)
		})
		return saved
	}

	t.Run("Single policy matches", func(t *testing.T) {
		p := makePolicy(t, fmt.Sprintf("user.attributes.id_%s == \"Engineering\"", fieldA))

		policies, err := ss.AccessControlPolicy().GetPoliciesByFieldID(rctx, fieldA)
		require.NoError(t, err)
		require.Len(t, policies, 1)
		require.Equal(t, p.ID, policies[0].ID)
	})

	t.Run("Multiple policies match same field", func(t *testing.T) {
		sharedField := model.NewId()
		p1 := makePolicy(t, fmt.Sprintf("user.attributes.id_%s == \"Engineering\"", sharedField))
		p2 := makePolicy(t, fmt.Sprintf("user.attributes.id_%s == \"Sales\"", sharedField))

		policies, err := ss.AccessControlPolicy().GetPoliciesByFieldID(rctx, sharedField)
		require.NoError(t, err)
		require.Len(t, policies, 2)

		ids := []string{policies[0].ID, policies[1].ID}
		require.Contains(t, ids, p1.ID)
		require.Contains(t, ids, p2.ID)
	})

	t.Run("No policies match", func(t *testing.T) {
		policies, err := ss.AccessControlPolicy().GetPoliciesByFieldID(rctx, model.NewId())
		require.NoError(t, err)
		require.Empty(t, policies)
	})

	t.Run("Multiple fields in one expression", func(t *testing.T) {
		expr := fmt.Sprintf("user.attributes.id_%s == \"x\" && user.attributes.id_%s == \"y\"", fieldA, fieldB)
		makePolicy(t, expr)

		policiesA, err := ss.AccessControlPolicy().GetPoliciesByFieldID(rctx, fieldA)
		require.NoError(t, err)
		require.Len(t, policiesA, 1)

		policiesB, err := ss.AccessControlPolicy().GetPoliciesByFieldID(rctx, fieldB)
		require.NoError(t, err)
		require.Len(t, policiesB, 1)

		unusedField := model.NewId()
		policiesC, err := ss.AccessControlPolicy().GetPoliciesByFieldID(rctx, unusedField)
		require.NoError(t, err)
		require.Empty(t, policiesC)
	})

	t.Run("Field removed after policy update", func(t *testing.T) {
		updatableField := model.NewId()
		replacementField := model.NewId()

		p := makePolicy(t, fmt.Sprintf("user.attributes.id_%s == \"v1\"", updatableField))

		policies, err := ss.AccessControlPolicy().GetPoliciesByFieldID(rctx, updatableField)
		require.NoError(t, err)
		require.Len(t, policies, 1)

		p.Rules = []model.AccessControlPolicyRule{
			{
				Actions:    []string{"*"},
				Expression: fmt.Sprintf("user.attributes.id_%s == \"v2\"", replacementField),
			},
		}
		_, err = ss.AccessControlPolicy().Save(rctx, p)
		require.NoError(t, err)

		policies, err = ss.AccessControlPolicy().GetPoliciesByFieldID(rctx, updatableField)
		require.NoError(t, err)
		require.Empty(t, policies)

		policies, err = ss.AccessControlPolicy().GetPoliciesByFieldID(rctx, replacementField)
		require.NoError(t, err)
		require.Len(t, policies, 1)
	})

	t.Run("Deleted policy no longer matches", func(t *testing.T) {
		deletableField := model.NewId()
		policy := &model.AccessControlPolicy{
			ID:       model.NewId(),
			Name:     "Policy " + model.NewId(),
			Type:     model.AccessControlPolicyTypeParent,
			Active:   true,
			Revision: 1,
			Version:  model.AccessControlPolicyVersionV0_2,
			Imports:  []string{},
			Rules: []model.AccessControlPolicyRule{
				{
					Actions:    []string{"*"},
					Expression: fmt.Sprintf("user.attributes.id_%s == \"test\"", deletableField),
				},
			},
		}
		saved, err := ss.AccessControlPolicy().Save(rctx, policy)
		require.NoError(t, err)

		policies, err := ss.AccessControlPolicy().GetPoliciesByFieldID(rctx, deletableField)
		require.NoError(t, err)
		require.Len(t, policies, 1)

		err = ss.AccessControlPolicy().Delete(rctx, saved.ID)
		require.NoError(t, err)

		policies, err = ss.AccessControlPolicy().GetPoliciesByFieldID(rctx, deletableField)
		require.NoError(t, err)
		require.Empty(t, policies)
	})

	t.Run("Invalid field ID returns error", func(t *testing.T) {
		policies, err := ss.AccessControlPolicy().GetPoliciesByFieldID(rctx, "invalid")
		require.Error(t, err)
		require.Nil(t, policies)
	})
}

func testAccessControlPolicyStoreScopeRoundtrip(t *testing.T, rctx request.CTX, ss store.Store) {
	t.Run("scope and scope_id persist through save and get", func(t *testing.T) {
		policy := &model.AccessControlPolicy{
			ID:       model.NewId(),
			Name:     "Scope Roundtrip Test",
			Type:     model.AccessControlPolicyTypeParent,
			Revision: 1,
			Version:  model.AccessControlPolicyVersionV0_2,
			Imports:  []string{},
			Rules:    []model.AccessControlPolicyRule{{Actions: []string{"*"}, Expression: "true"}},
			Scope:    model.AccessControlPolicyScopeTeam,
			ScopeID:  model.NewId(),
		}

		saved, err := ss.AccessControlPolicy().Save(rctx, policy)
		require.NoError(t, err)
		require.Equal(t, model.AccessControlPolicyScopeTeam, saved.Scope)
		require.Equal(t, policy.ScopeID, saved.ScopeID)

		t.Cleanup(func() { _ = ss.AccessControlPolicy().Delete(rctx, policy.ID) })

		// Get via direct fetch
		got, err := ss.AccessControlPolicy().Get(rctx, policy.ID)
		require.NoError(t, err)
		require.Equal(t, model.AccessControlPolicyScopeTeam, got.Scope)
		require.Equal(t, policy.ScopeID, got.ScopeID)
	})

	t.Run("empty scope persists as empty", func(t *testing.T) {
		policy := &model.AccessControlPolicy{
			ID:       model.NewId(),
			Name:     "No Scope Test",
			Type:     model.AccessControlPolicyTypeParent,
			Revision: 1,
			Version:  model.AccessControlPolicyVersionV0_2,
			Imports:  []string{},
			Rules:    []model.AccessControlPolicyRule{{Actions: []string{"*"}, Expression: "true"}},
		}

		saved, err := ss.AccessControlPolicy().Save(rctx, policy)
		require.NoError(t, err)
		require.Empty(t, saved.Scope)
		require.Empty(t, saved.ScopeID)

		t.Cleanup(func() { _ = ss.AccessControlPolicy().Delete(rctx, policy.ID) })

		got, err := ss.AccessControlPolicy().Get(rctx, policy.ID)
		require.NoError(t, err)
		require.Empty(t, got.Scope)
		require.Empty(t, got.ScopeID)
	})

	t.Run("scope can be updated from empty to team", func(t *testing.T) {
		teamID := model.NewId()
		policy := &model.AccessControlPolicy{
			ID:       model.NewId(),
			Name:     "Scope Update Test",
			Type:     model.AccessControlPolicyTypeParent,
			Revision: 1,
			Version:  model.AccessControlPolicyVersionV0_2,
			Imports:  []string{},
			Rules:    []model.AccessControlPolicyRule{{Actions: []string{"*"}, Expression: "true"}},
		}

		_, err := ss.AccessControlPolicy().Save(rctx, policy)
		require.NoError(t, err)
		t.Cleanup(func() { _ = ss.AccessControlPolicy().Delete(rctx, policy.ID) })

		// Update scope
		policy.Scope = model.AccessControlPolicyScopeTeam
		policy.ScopeID = teamID
		updated, err := ss.AccessControlPolicy().Save(rctx, policy)
		require.NoError(t, err)
		require.Equal(t, model.AccessControlPolicyScopeTeam, updated.Scope)
		require.Equal(t, teamID, updated.ScopeID)

		// Verify revision incremented (scope change triggers new revision)
		require.Equal(t, 2, updated.Revision)
	})

	t.Run("scope can be cleared", func(t *testing.T) {
		policy := &model.AccessControlPolicy{
			ID:       model.NewId(),
			Name:     "Scope Clear Test",
			Type:     model.AccessControlPolicyTypeParent,
			Revision: 1,
			Version:  model.AccessControlPolicyVersionV0_2,
			Imports:  []string{},
			Rules:    []model.AccessControlPolicyRule{{Actions: []string{"*"}, Expression: "true"}},
			Scope:    model.AccessControlPolicyScopeTeam,
			ScopeID:  model.NewId(),
		}

		_, err := ss.AccessControlPolicy().Save(rctx, policy)
		require.NoError(t, err)
		t.Cleanup(func() { _ = ss.AccessControlPolicy().Delete(rctx, policy.ID) })

		// Clear scope
		policy.Scope = ""
		policy.ScopeID = ""
		updated, err := ss.AccessControlPolicy().Save(rctx, policy)
		require.NoError(t, err)
		require.Empty(t, updated.Scope)
		require.Empty(t, updated.ScopeID)
	})
}

func testAccessControlPolicyStoreSearchByTeamIDWithScope(t *testing.T, rctx request.CTX, ss store.Store) {
	// Create two teams (just IDs — the Channels table references TeamId)
	teamA := model.NewId()
	teamB := model.NewId()

	// Create channels in each team
	chA := &model.Channel{TeamId: teamA, Name: "abac-scope-test-a-" + model.NewId(), DisplayName: "Scope A", Type: model.ChannelTypePrivate}
	chA, err := ss.Channel().Save(rctx, chA, -1)
	require.NoError(t, err)

	chB := &model.Channel{TeamId: teamB, Name: "abac-scope-test-b-" + model.NewId(), DisplayName: "Scope B", Type: model.ChannelTypePrivate}
	chB, err = ss.Channel().Save(rctx, chB, -1)
	require.NoError(t, err)

	t.Cleanup(func() {
		_ = ss.Channel().PermanentDelete(rctx, chA.Id)
		_ = ss.Channel().PermanentDelete(rctx, chB.Id)
	})

	t.Run("scope-based: channelless policy found by Scope and ScopeID filter", func(t *testing.T) {
		policy := &model.AccessControlPolicy{
			ID:       model.NewId(),
			Name:     "Scoped No Channels",
			Type:     model.AccessControlPolicyTypeParent,
			Revision: 1,
			Version:  model.AccessControlPolicyVersionV0_2,
			Imports:  []string{},
			Rules:    []model.AccessControlPolicyRule{{Actions: []string{"*"}, Expression: "true"}},
			Scope:    model.AccessControlPolicyScopeTeam,
			ScopeID:  teamA,
		}

		_, err := ss.AccessControlPolicy().Save(rctx, policy)
		require.NoError(t, err)
		t.Cleanup(func() { _ = ss.AccessControlPolicy().Delete(rctx, policy.ID) })

		results, _, err := ss.AccessControlPolicy().SearchPolicies(rctx, model.AccessControlPolicySearch{
			Scope:   model.AccessControlPolicyScopeTeam,
			ScopeID: teamA,
			Limit:   10,
		})
		require.NoError(t, err)

		found := false
		for _, p := range results {
			if p.ID == policy.ID {
				found = true
				break
			}
		}
		require.True(t, found, "channelless policy with scope should be found by Scope/ScopeID filter")
	})

	t.Run("scope-based: policy with wrong scope not found", func(t *testing.T) {
		policy := &model.AccessControlPolicy{
			ID:       model.NewId(),
			Name:     "Scoped Wrong Team",
			Type:     model.AccessControlPolicyTypeParent,
			Revision: 1,
			Version:  model.AccessControlPolicyVersionV0_2,
			Imports:  []string{},
			Rules:    []model.AccessControlPolicyRule{{Actions: []string{"*"}, Expression: "true"}},
			Scope:    model.AccessControlPolicyScopeTeam,
			ScopeID:  teamB,
		}

		_, err := ss.AccessControlPolicy().Save(rctx, policy)
		require.NoError(t, err)
		t.Cleanup(func() { _ = ss.AccessControlPolicy().Delete(rctx, policy.ID) })

		results, _, err := ss.AccessControlPolicy().SearchPolicies(rctx, model.AccessControlPolicySearch{
			Scope:   model.AccessControlPolicyScopeTeam,
			ScopeID: teamA,
			IDs:     []string{policy.ID},
			Limit:   10,
		})
		require.NoError(t, err)
		require.Empty(t, results, "policy scoped to team B should not appear in team A scope filter")
	})

	t.Run("channel-inference: pre-scope policy with single-team channels found", func(t *testing.T) {
		parent := &model.AccessControlPolicy{
			ID:       model.NewId(),
			Name:     "Pre-Scope Inferred",
			Type:     model.AccessControlPolicyTypeParent,
			Revision: 1,
			Version:  model.AccessControlPolicyVersionV0_2,
			Imports:  []string{},
			Rules:    []model.AccessControlPolicyRule{{Actions: []string{"*"}, Expression: "true"}},
			// No Scope set — simulates pre-scope policy
		}

		_, err := ss.AccessControlPolicy().Save(rctx, parent)
		require.NoError(t, err)
		t.Cleanup(func() { _ = ss.AccessControlPolicy().Delete(rctx, parent.ID) })

		// Create child channel policy pointing to parent, using channel A's ID
		child := &model.AccessControlPolicy{
			ID:       chA.Id,
			Type:     model.AccessControlPolicyTypeChannel,
			Revision: 1,
			Version:  model.AccessControlPolicyVersionV0_2,
			Imports:  []string{parent.ID},
			Rules:    []model.AccessControlPolicyRule{},
		}
		_, err = ss.AccessControlPolicy().Save(rctx, child)
		require.NoError(t, err)
		t.Cleanup(func() { _ = ss.AccessControlPolicy().Delete(rctx, child.ID) })

		results, _, err := ss.AccessControlPolicy().SearchPolicies(rctx, model.AccessControlPolicySearch{
			TeamID: teamA,
			IDs:    []string{parent.ID},
			Limit:  10,
		})
		require.NoError(t, err)
		require.Len(t, results, 1, "pre-scope policy should be found via channel inference")
		require.Equal(t, parent.ID, results[0].ID)
	})

	t.Run("channel-inference: cross-team channels not found", func(t *testing.T) {
		parent := &model.AccessControlPolicy{
			ID:       model.NewId(),
			Name:     "Cross Team Inferred",
			Type:     model.AccessControlPolicyTypeParent,
			Revision: 1,
			Version:  model.AccessControlPolicyVersionV0_2,
			Imports:  []string{},
			Rules:    []model.AccessControlPolicyRule{{Actions: []string{"*"}, Expression: "true"}},
		}

		_, err := ss.AccessControlPolicy().Save(rctx, parent)
		require.NoError(t, err)
		t.Cleanup(func() { _ = ss.AccessControlPolicy().Delete(rctx, parent.ID) })

		// Create two additional channels for this test to avoid conflicts
		chA2 := &model.Channel{TeamId: teamA, Name: "abac-cross-a-" + model.NewId(), DisplayName: "Cross A", Type: model.ChannelTypePrivate}
		chA2, err = ss.Channel().Save(rctx, chA2, -1)
		require.NoError(t, err)
		t.Cleanup(func() { _ = ss.Channel().PermanentDelete(rctx, chA2.Id) })

		chB2 := &model.Channel{TeamId: teamB, Name: "abac-cross-b-" + model.NewId(), DisplayName: "Cross B", Type: model.ChannelTypePrivate}
		chB2, err = ss.Channel().Save(rctx, chB2, -1)
		require.NoError(t, err)
		t.Cleanup(func() { _ = ss.Channel().PermanentDelete(rctx, chB2.Id) })

		// Child policies for both channels
		childA := &model.AccessControlPolicy{
			ID: chA2.Id, Type: model.AccessControlPolicyTypeChannel, Revision: 1,
			Version: model.AccessControlPolicyVersionV0_2, Imports: []string{parent.ID}, Rules: []model.AccessControlPolicyRule{},
		}
		childB := &model.AccessControlPolicy{
			ID: chB2.Id, Type: model.AccessControlPolicyTypeChannel, Revision: 1,
			Version: model.AccessControlPolicyVersionV0_2, Imports: []string{parent.ID}, Rules: []model.AccessControlPolicyRule{},
		}
		_, err = ss.AccessControlPolicy().Save(rctx, childA)
		require.NoError(t, err)
		t.Cleanup(func() { _ = ss.AccessControlPolicy().Delete(rctx, childA.ID) })
		_, err = ss.AccessControlPolicy().Save(rctx, childB)
		require.NoError(t, err)
		t.Cleanup(func() { _ = ss.AccessControlPolicy().Delete(rctx, childB.ID) })

		results, _, err := ss.AccessControlPolicy().SearchPolicies(rctx, model.AccessControlPolicySearch{
			TeamID: teamA,
			IDs:    []string{parent.ID},
			Limit:  10,
		})
		require.NoError(t, err)
		require.Empty(t, results, "cross-team policy should not match single-team search")
	})
}

func testAccessControlPolicyStoreGetActionsForPolicy(t *testing.T, rctx request.CTX, ss store.Store) {
	savePolicy := func(t *testing.T, policy *model.AccessControlPolicy) *model.AccessControlPolicy {
		t.Helper()
		saved, err := ss.AccessControlPolicy().Save(rctx, policy)
		require.NoError(t, err)
		t.Cleanup(func() {
			_ = ss.AccessControlPolicy().Delete(rctx, saved.ID)
		})
		return saved
	}

	t.Run("membership-only policy returns membership action", func(t *testing.T) {
		policy := savePolicy(t, &model.AccessControlPolicy{
			ID:       model.NewId(),
			Name:     "Membership Only " + model.NewId(),
			Type:     model.AccessControlPolicyTypeParent,
			Active:   true,
			Revision: 1,
			Version:  model.AccessControlPolicyVersionV0_2,
			Imports:  []string{},
			Rules: []model.AccessControlPolicyRule{
				{
					Actions:    []string{model.AccessControlPolicyActionMembership},
					Expression: "user.attributes.program == \"engineering\"",
				},
			},
		})

		actions, err := ss.AccessControlPolicy().GetActionsForPolicy(rctx, policy.ID)
		require.NoError(t, err)
		require.Equal(t, map[string]bool{model.AccessControlPolicyActionMembership: true}, actions)
	})

	t.Run("permission-only policy returns the non-membership action", func(t *testing.T) {
		policy := savePolicy(t, &model.AccessControlPolicy{
			ID:       model.NewId(),
			Name:     "Permission Only " + model.NewId(),
			Type:     model.AccessControlPolicyTypeParent,
			Active:   true,
			Revision: 1,
			Version:  model.AccessControlPolicyVersionV0_2,
			Imports:  []string{},
			Rules: []model.AccessControlPolicyRule{
				{
					Actions:    []string{model.AccessControlPolicyActionUploadFileAttachment},
					Expression: "user.attributes.program == \"engineering\"",
				},
			},
		})

		actions, err := ss.AccessControlPolicy().GetActionsForPolicy(rctx, policy.ID)
		require.NoError(t, err)
		require.Equal(t, map[string]bool{model.AccessControlPolicyActionUploadFileAttachment: true}, actions)
		require.False(t, actions[model.AccessControlPolicyActionMembership], "membership must not leak in")
	})

	t.Run("mixed actions are deduplicated across rules", func(t *testing.T) {
		policy := savePolicy(t, &model.AccessControlPolicy{
			ID:       model.NewId(),
			Name:     "Mixed " + model.NewId(),
			Type:     model.AccessControlPolicyTypeParent,
			Active:   true,
			Revision: 1,
			Version:  model.AccessControlPolicyVersionV0_2,
			Imports:  []string{},
			Rules: []model.AccessControlPolicyRule{
				{
					Actions:    []string{model.AccessControlPolicyActionMembership, model.AccessControlPolicyActionUploadFileAttachment},
					Expression: "user.attributes.program == \"engineering\"",
				},
				{
					Actions:    []string{model.AccessControlPolicyActionMembership},
					Expression: "user.attributes.region == \"emea\"",
				},
			},
		})

		actions, err := ss.AccessControlPolicy().GetActionsForPolicy(rctx, policy.ID)
		require.NoError(t, err)
		require.Equal(t, map[string]bool{
			model.AccessControlPolicyActionMembership:           true,
			model.AccessControlPolicyActionUploadFileAttachment: true,
		}, actions)
	})

	t.Run("child policy with no rules inherits parent's actions via imports", func(t *testing.T) {
		parent := savePolicy(t, &model.AccessControlPolicy{
			ID:       model.NewId(),
			Name:     "Parent For Inherit " + model.NewId(),
			Type:     model.AccessControlPolicyTypeParent,
			Active:   true,
			Revision: 1,
			Version:  model.AccessControlPolicyVersionV0_2,
			Imports:  []string{},
			Rules: []model.AccessControlPolicyRule{
				{
					Actions:    []string{model.AccessControlPolicyActionMembership},
					Expression: "user.attributes.program == \"engineering\"",
				},
			},
		})

		child := savePolicy(t, &model.AccessControlPolicy{
			ID:       model.NewId(),
			Name:     "Child " + model.NewId(),
			Type:     model.AccessControlPolicyTypeChannel,
			Active:   true,
			Revision: 1,
			Version:  model.AccessControlPolicyVersionV0_2,
			Imports:  []string{parent.ID},
			Rules:    []model.AccessControlPolicyRule{},
		})

		actions, err := ss.AccessControlPolicy().GetActionsForPolicy(rctx, child.ID)
		require.NoError(t, err)
		require.Equal(t, map[string]bool{model.AccessControlPolicyActionMembership: true}, actions, "child must inherit parent's action union")
	})

	t.Run("child policy unions own rules with parent imports", func(t *testing.T) {
		parent := savePolicy(t, &model.AccessControlPolicy{
			ID:       model.NewId(),
			Name:     "Parent Membership " + model.NewId(),
			Type:     model.AccessControlPolicyTypeParent,
			Active:   true,
			Revision: 1,
			Version:  model.AccessControlPolicyVersionV0_2,
			Imports:  []string{},
			Rules: []model.AccessControlPolicyRule{
				{Actions: []string{model.AccessControlPolicyActionMembership}, Expression: "true"},
			},
		})

		child := savePolicy(t, &model.AccessControlPolicy{
			ID:       model.NewId(),
			Name:     "Child Upload " + model.NewId(),
			Type:     model.AccessControlPolicyTypeChannel,
			Active:   true,
			Revision: 1,
			Version:  model.AccessControlPolicyVersionV0_2,
			Imports:  []string{parent.ID},
			Rules: []model.AccessControlPolicyRule{
				{Actions: []string{model.AccessControlPolicyActionUploadFileAttachment}, Expression: "true"},
			},
		})

		actions, err := ss.AccessControlPolicy().GetActionsForPolicy(rctx, child.ID)
		require.NoError(t, err)
		require.Equal(t, map[string]bool{
			model.AccessControlPolicyActionMembership:           true,
			model.AccessControlPolicyActionUploadFileAttachment: true,
		}, actions)
	})

	t.Run("non-existent policy returns ErrNotFound", func(t *testing.T) {
		_, err := ss.AccessControlPolicy().GetActionsForPolicy(rctx, model.NewId())
		require.Error(t, err)
		var nfErr *store.ErrNotFound
		require.True(t, errors.As(err, &nfErr), "expected ErrNotFound, got %T: %v", err, err)
	})

	t.Run("invalid policy id returns ErrInvalidInput", func(t *testing.T) {
		_, err := ss.AccessControlPolicy().GetActionsForPolicy(rctx, "not-a-valid-id")
		require.Error(t, err)
		var invErr *store.ErrInvalidInput
		require.True(t, errors.As(err, &invErr), "expected ErrInvalidInput, got %T: %v", err, err)
	})
}

func testAccessControlPolicyStoreGetTypesByIDs(t *testing.T, rctx request.CTX, ss store.Store) {
	savePolicy := func(t *testing.T, policy *model.AccessControlPolicy) *model.AccessControlPolicy {
		t.Helper()
		saved, err := ss.AccessControlPolicy().Save(rctx, policy)
		require.NoError(t, err)
		t.Cleanup(func() {
			_ = ss.AccessControlPolicy().Delete(rctx, saved.ID)
		})
		return saved
	}

	t.Run("empty input returns empty map", func(t *testing.T) {
		result, err := ss.AccessControlPolicy().GetTypesByIDs(rctx, nil)
		require.NoError(t, err)
		require.NotNil(t, result)
		require.Empty(t, result)
	})

	t.Run("returns the type of each stored policy and omits missing IDs", func(t *testing.T) {
		pluginPolicy := savePolicy(t, &model.AccessControlPolicy{
			ID:       model.NewId(),
			Name:     "Types Plugin " + model.NewId(),
			Type:     testPluginPolicyType,
			Active:   true,
			Revision: 1,
			Version:  model.AccessControlPolicyVersionV0_5,
			Rules: []model.AccessControlPolicyRule{{
				Actions:    []string{testPluginPolicyAction},
				Expression: `user.attributes.department == "eng"`,
			}},
		})
		parentPolicy := savePolicy(t, &model.AccessControlPolicy{
			ID:       model.NewId(),
			Name:     "Types Parent " + model.NewId(),
			Type:     model.AccessControlPolicyTypeParent,
			Active:   true,
			Revision: 1,
			Version:  model.AccessControlPolicyVersionV0_2,
			Imports:  []string{},
			Rules: []model.AccessControlPolicyRule{
				{Actions: []string{model.AccessControlPolicyActionMembership}, Expression: "true"},
			},
		})
		missing := model.NewId()

		result, err := ss.AccessControlPolicy().GetTypesByIDs(rctx, []string{pluginPolicy.ID, parentPolicy.ID, missing})
		require.NoError(t, err)
		require.Equal(t, map[string]string{
			pluginPolicy.ID: testPluginPolicyType,
			parentPolicy.ID: model.AccessControlPolicyTypeParent,
		}, result)
	})

	t.Run("rejects a malformed ID", func(t *testing.T) {
		_, err := ss.AccessControlPolicy().GetTypesByIDs(rctx, []string{model.NewId(), "not-a-valid-id"})
		require.Error(t, err)
		var invalidInput *store.ErrInvalidInput
		require.ErrorAs(t, err, &invalidInput)
	})
}

func testAccessControlPolicyStoreGetActionsForPolicies(t *testing.T, rctx request.CTX, ss store.Store) {
	savePolicy := func(t *testing.T, policy *model.AccessControlPolicy) *model.AccessControlPolicy {
		t.Helper()
		saved, err := ss.AccessControlPolicy().Save(rctx, policy)
		require.NoError(t, err)
		t.Cleanup(func() {
			_ = ss.AccessControlPolicy().Delete(rctx, saved.ID)
		})
		return saved
	}

	t.Run("empty input returns empty map", func(t *testing.T) {
		result, err := ss.AccessControlPolicy().GetActionsForPolicies(rctx, []string{})
		require.NoError(t, err)
		require.Empty(t, result)
		require.NotNil(t, result, "empty result must not be nil so callers can range safely")
	})

	t.Run("returns per-policy action union for each ID", func(t *testing.T) {
		membershipPolicy := savePolicy(t, &model.AccessControlPolicy{
			ID:       model.NewId(),
			Name:     "Batch Membership " + model.NewId(),
			Type:     model.AccessControlPolicyTypeParent,
			Active:   true,
			Revision: 1,
			Version:  model.AccessControlPolicyVersionV0_2,
			Imports:  []string{},
			Rules: []model.AccessControlPolicyRule{
				{Actions: []string{model.AccessControlPolicyActionMembership}, Expression: "true"},
			},
		})

		permissionPolicy := savePolicy(t, &model.AccessControlPolicy{
			ID:       model.NewId(),
			Name:     "Batch Permission " + model.NewId(),
			Type:     model.AccessControlPolicyTypeParent,
			Active:   true,
			Revision: 1,
			Version:  model.AccessControlPolicyVersionV0_2,
			Imports:  []string{},
			Rules: []model.AccessControlPolicyRule{
				{Actions: []string{model.AccessControlPolicyActionUploadFileAttachment}, Expression: "true"},
			},
		})

		result, err := ss.AccessControlPolicy().GetActionsForPolicies(rctx, []string{membershipPolicy.ID, permissionPolicy.ID})
		require.NoError(t, err)
		require.Len(t, result, 2)
		require.Equal(t, map[string]bool{model.AccessControlPolicyActionMembership: true}, result[membershipPolicy.ID])
		require.Equal(t, map[string]bool{model.AccessControlPolicyActionUploadFileAttachment: true}, result[permissionPolicy.ID])
	})

	t.Run("missing IDs are absent from the result map (not nil-valued)", func(t *testing.T) {
		policy := savePolicy(t, &model.AccessControlPolicy{
			ID:       model.NewId(),
			Name:     "Batch Existing " + model.NewId(),
			Type:     model.AccessControlPolicyTypeParent,
			Active:   true,
			Revision: 1,
			Version:  model.AccessControlPolicyVersionV0_2,
			Imports:  []string{},
			Rules: []model.AccessControlPolicyRule{
				{Actions: []string{model.AccessControlPolicyActionMembership}, Expression: "true"},
			},
		})

		missing := model.NewId()
		result, err := ss.AccessControlPolicy().GetActionsForPolicies(rctx, []string{policy.ID, missing})
		require.NoError(t, err)
		require.Len(t, result, 1, "missing ID should be absent (not nil-valued)")
		require.Contains(t, result, policy.ID)
		require.NotContains(t, result, missing)
	})

	t.Run("imports are unioned for batch reads", func(t *testing.T) {
		parent := savePolicy(t, &model.AccessControlPolicy{
			ID:       model.NewId(),
			Name:     "Batch Parent " + model.NewId(),
			Type:     model.AccessControlPolicyTypeParent,
			Active:   true,
			Revision: 1,
			Version:  model.AccessControlPolicyVersionV0_2,
			Imports:  []string{},
			Rules: []model.AccessControlPolicyRule{
				{Actions: []string{model.AccessControlPolicyActionMembership}, Expression: "true"},
			},
		})

		child := savePolicy(t, &model.AccessControlPolicy{
			ID:       model.NewId(),
			Name:     "Batch Child " + model.NewId(),
			Type:     model.AccessControlPolicyTypeChannel,
			Active:   true,
			Revision: 1,
			Version:  model.AccessControlPolicyVersionV0_2,
			Imports:  []string{parent.ID},
			Rules: []model.AccessControlPolicyRule{
				{Actions: []string{model.AccessControlPolicyActionUploadFileAttachment}, Expression: "true"},
			},
		})

		result, err := ss.AccessControlPolicy().GetActionsForPolicies(rctx, []string{child.ID})
		require.NoError(t, err)
		require.Len(t, result, 1)
		require.Equal(t, map[string]bool{
			model.AccessControlPolicyActionMembership:           true,
			model.AccessControlPolicyActionUploadFileAttachment: true,
		}, result[child.ID])
	})

	t.Run("invalid ID in batch surfaces ErrInvalidInput", func(t *testing.T) {
		_, err := ss.AccessControlPolicy().GetActionsForPolicies(rctx, []string{"not-a-valid-id"})
		require.Error(t, err)
		var invErr *store.ErrInvalidInput
		require.True(t, errors.As(err, &invErr), "expected ErrInvalidInput, got %T: %v", err, err)
	})
}
