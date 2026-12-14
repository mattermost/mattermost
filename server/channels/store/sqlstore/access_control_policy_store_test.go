// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package sqlstore

import (
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/public/shared/request"
	"github.com/mattermost/mattermost/server/v8/channels/store"
	"github.com/mattermost/mattermost/server/v8/channels/store/storetest"
)

func TestAccessControlPolicyStore(t *testing.T) {
	StoreTestWithSqlStore(t, storetest.TestAccessControlPolicyStore)
}

func TestSearchPoliciesRespectsMasterContext(t *testing.T) {
	prevDefs := model.SystemSettingDefinitions
	t.Cleanup(func() { model.SystemSettingDefinitions = prevDefs })
	model.SystemSettingDefinitions = map[string]model.SystemSettingDefinition{
		"MobileEnableBiometrics": {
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
		},
	}

	StoreTestWithSqlStore(t, func(t *testing.T, rctx request.CTX, ss store.Store, s storetest.SqlStore) {
		sqlStore := ss.(*SqlStore)
		masterCtx := RequestContextWithMaster(rctx)
		require.False(t, HasMaster(rctx.Context()))
		require.True(t, HasMaster(masterCtx.Context()))
		require.Same(t, sqlStore.GetReplica(), sqlStore.DBXFromContext(rctx.Context()))
		require.Same(t, sqlStore.GetMaster(), sqlStore.DBXFromContext(masterCtx.Context()))

		rule := model.AccessControlPolicyRule{
			Actions:    []string{"MobileEnableBiometrics"},
			Expression: "true",
		}
		rule.SetValues(map[string]any{"MobileEnableBiometrics": true})

		saved, err := ss.AccessControlPolicy().Save(rctx, &model.AccessControlPolicy{
			ID:       model.NewId(),
			Name:     "Master Search Policy " + model.NewId(),
			Type:     model.AccessControlPolicyTypeSystemSetting,
			Version:  model.AccessControlPolicyVersionV0_3,
			Revision: 1,
			Roles:    []string{model.SystemUserRoleId},
			Rules:    []model.AccessControlPolicyRule{rule},
		})
		require.NoError(t, err)
		t.Cleanup(func() {
			_ = ss.AccessControlPolicy().Delete(rctx, saved.ID)
		})

		policies, total, err := ss.AccessControlPolicy().SearchPolicies(masterCtx, model.AccessControlPolicySearch{
			Type:  model.AccessControlPolicyTypeSystemSetting,
			Term:  saved.Name,
			Limit: 10,
		})
		require.NoError(t, err)
		assert.EqualValues(t, 1, total)
		require.Len(t, policies, 1)
		assert.Equal(t, saved.ID, policies[0].ID)
	})
}
