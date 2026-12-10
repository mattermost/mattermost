// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package properties

import (
	"testing"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/stretchr/testify/require"
)

func TestGlobalAttributeSortOrderFieldWriteExemption(t *testing.T) {
	th := Setup(t).RegisterCPAPropertyGroup(t)
	th.service.setLadderCheckerForTests(sysadminLadderCheckerForTests)
	t.Cleanup(func() { th.service.setLadderCheckerForTests(defaultLadderCheckerForTests) })
	th.service.setPluginCheckerForTests(func(pluginID string) bool {
		return pluginID == "listing-plugin" || pluginID == "other-plugin"
	})

	createProtected := func(t *testing.T, name, sourcePluginID string, sortOrder float64) *model.PropertyField {
		t.Helper()
		sysadmin := model.PermissionLevelSysadmin
		return th.CreatePropertyFieldDirect(t, &model.PropertyField{
			GroupID:    th.CPAGroupID,
			Name:       name,
			Type:       model.PropertyFieldTypeText,
			ObjectType: model.PropertyFieldObjectTypeTemplate,
			TargetType: string(model.PropertyFieldTargetLevelSystem),
			Attrs: model.StringInterface{
				model.PropertyAttrsSourcePluginID: sourcePluginID,
				model.PropertyAttrsProtected:      true,
				model.PropertyFieldAttrSortOrder:  sortOrder,
			},
			PermissionField: &sysadmin,
			Permissions: &model.Permissions{
				Restrictions: &model.Restrictions{
					Field:  model.WriteOnly{Write: model.PermissionLevelNone},
					Value:  model.ReadWrite{Read: model.PermissionLevelEveryone, Write: model.PermissionLevelNone},
					Option: model.ReadWrite{Read: model.PermissionLevelEveryone, Write: model.PermissionLevelNone},
				},
				Grants: []model.Grant{{
					Type: model.PropertyOwnerTypePlugin, ID: sourcePluginID,
					Allow: []string{model.PropertyActionFieldWrite, model.PropertyActionOptionRead, model.PropertyActionOptionWrite, model.PropertyActionValueRead, model.PropertyActionValueWrite},
				}},
			},
		})
	}

	rctxAdmin := RequestContextWithCallerID(th.Context, "admin-user")

	t.Run("SetGlobalAttributeSortOrders updates plugin-owned field.write none rows", func(t *testing.T) {
		alpha := createProtected(t, "alpha_"+model.NewId(), "listing-plugin", 0)
		bravo := createProtected(t, "bravo_"+model.NewId(), "listing-plugin", 1)

		opts := model.GlobalAttributeListingOpts{
			GroupID:              th.CPAGroupID,
			AllowedResourceTypes: []string{model.PropertyFieldObjectTypeUser, model.PropertyFieldObjectTypeChannel, model.PropertyFieldObjectTypePost},
		}
		require.NoError(t, th.service.SetGlobalAttributeSortOrders(th.CPAGroupID, []string{bravo.ID, alpha.ID}, opts))

		savedBravo, err := th.dbStore.PropertyField().Get(th.Context, th.CPAGroupID, bravo.ID)
		require.NoError(t, err)
		require.EqualValues(t, float64(0), savedBravo.Attrs[model.PropertyFieldAttrSortOrder])

		savedAlpha, err := th.dbStore.PropertyField().Get(th.Context, th.CPAGroupID, alpha.ID)
		require.NoError(t, err)
		require.EqualValues(t, float64(1), savedAlpha.Attrs[model.PropertyFieldAttrSortOrder])
	})

	t.Run("sort_order-only UpdatePropertyField still requires field.write", func(t *testing.T) {
		field := createProtected(t, "sort_"+model.NewId(), "listing-plugin", 3)
		field.Attrs[model.PropertyFieldAttrSortOrder] = float64(9)

		_, _, err := th.service.UpdatePropertyField(rctxAdmin, th.CPAGroupID, field)
		require.ErrorIs(t, err, ErrAccessDenied)
	})

	t.Run("a plugin without field.write cannot sort_order-only update another plugin's row", func(t *testing.T) {
		field := createProtected(t, "owned_"+model.NewId(), "listing-plugin", 1)
		field.Attrs[model.PropertyFieldAttrSortOrder] = float64(4)

		_, _, err := th.service.UpdatePropertyField(RequestContextWithCallerID(th.Context, "other-plugin"), th.CPAGroupID, field)
		require.ErrorIs(t, err, ErrAccessDenied)
	})

	t.Run("a definition change on field.write none is still refused", func(t *testing.T) {
		field := createProtected(t, "name_"+model.NewId(), "listing-plugin", 1)
		field.Name = "renamed_" + model.NewId()

		_, _, err := th.service.UpdatePropertyField(rctxAdmin, th.CPAGroupID, field)
		require.ErrorIs(t, err, ErrAccessDenied)
	})
}
