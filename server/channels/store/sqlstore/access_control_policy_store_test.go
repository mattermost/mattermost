// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package sqlstore

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/public/shared/mlog"
	"github.com/mattermost/mattermost/server/public/shared/request"
	"github.com/mattermost/mattermost/server/v8/channels/store"
	"github.com/mattermost/mattermost/server/v8/channels/store/storetest"
)

func TestAccessControlPolicyStore(t *testing.T) {
	StoreTestWithSqlStore(t, storetest.TestAccessControlPolicyStore)
}

func TestAccessControlPolicyStoreMasterContextRouting(t *testing.T) {
	logger := mlog.CreateTestLogger(t)

	primarySettings, err := makeSqlSettings(model.DatabaseDriverPostgres)
	require.NoError(t, err)
	t.Cleanup(func() { storetest.CleanupSqlSettings(primarySettings) })

	replicaSettings, err := makeSqlSettings(model.DatabaseDriverPostgres)
	require.NoError(t, err)
	t.Cleanup(func() { storetest.CleanupSqlSettings(replicaSettings) })

	replicaStore, err := New(*replicaSettings, logger, nil)
	require.NoError(t, err)
	replicaStore.Close()

	primarySettings.DataSourceReplicas = []string{*replicaSettings.DataSource}
	sqlStore, err := New(*primarySettings, logger, nil)
	require.NoError(t, err)
	t.Cleanup(func() { sqlStore.Close() })
	sqlStore.UpdateLicense(&model.License{})

	rctx := request.TestContext(t)
	masterCtx := RequestContextWithMaster(rctx)

	permPolicy := &model.AccessControlPolicy{
		ID:      model.NewId(),
		Name:    "primary-permission-policy",
		Type:    model.AccessControlPolicyTypePermission,
		Active:  true,
		Version: model.AccessControlPolicyVersionV0_3,
		Roles:   []string{model.SystemUserRoleId},
		Rules: []model.AccessControlPolicyRule{{
			Actions:    []string{model.AccessControlPolicyActionUploadFileAttachment},
			Expression: "true",
		}},
	}
	_, err = sqlStore.AccessControlPolicy().Save(rctx, permPolicy)
	require.NoError(t, err)

	channelPolicy := &model.AccessControlPolicy{
		ID:      model.NewId(),
		Name:    "primary-channel-policy",
		Type:    model.AccessControlPolicyTypeChannel,
		Active:  true,
		Version: model.AccessControlPolicyVersionV0_4,
		Rules: []model.AccessControlPolicyRule{{
			Name:       "allow-uploads",
			Actions:    []string{model.AccessControlPolicyActionUploadFileAttachment},
			Role:       model.ChannelUserRoleId,
			Expression: "true",
		}},
	}
	_, err = sqlStore.AccessControlPolicy().Save(rctx, channelPolicy)
	require.NoError(t, err)

	searchOpts := model.AccessControlPolicySearch{
		Type:    model.AccessControlPolicyTypePermission,
		Actions: []string{model.AccessControlPolicyActionUploadFileAttachment},
		Limit:   1,
	}

	replicaPolicies, replicaTotal, err := sqlStore.AccessControlPolicy().SearchPolicies(rctx, searchOpts)
	require.NoError(t, err)
	require.Empty(t, replicaPolicies)
	require.Zero(t, replicaTotal)

	primaryPolicies, primaryTotal, err := sqlStore.AccessControlPolicy().SearchPolicies(masterCtx, searchOpts)
	require.NoError(t, err)
	require.Len(t, primaryPolicies, 1)
	require.Equal(t, permPolicy.ID, primaryPolicies[0].ID)
	require.Equal(t, int64(1), primaryTotal)

	_, err = sqlStore.AccessControlPolicy().GetActionsForPolicy(rctx, channelPolicy.ID)
	var notFoundErr *store.ErrNotFound
	require.ErrorAs(t, err, &notFoundErr)

	actions, err := sqlStore.AccessControlPolicy().GetActionsForPolicy(masterCtx, channelPolicy.ID)
	require.NoError(t, err)
	require.Equal(t, map[string]bool{model.AccessControlPolicyActionUploadFileAttachment: true}, actions)
}
