// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package properties

import (
	"testing"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/public/shared/request"
	"github.com/stretchr/testify/require"
)

func TestGlobalAttributeSortOrderAccess(t *testing.T) {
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
	reorderCtx := func(rctx request.CTX) request.CTX {
		return WithListingSortOrderWrite(rctx, th.CPAGroupID)
	}
	withSortOrder := func(field *model.PropertyField, sortOrder float64) *model.PropertyField {
		field.Attrs[model.PropertyFieldAttrSortOrder] = sortOrder
		return field
	}

	t.Run("a human reorder write moves a plugin-owned field.write none row", func(t *testing.T) {
		field := createProtected(t, "alpha_"+model.NewId(), "listing-plugin", 0)

		updated, _, err := th.service.UpdatePropertyField(reorderCtx(rctxAdmin), th.CPAGroupID, withSortOrder(field, 5))
		require.NoError(t, err)
		require.EqualValues(t, float64(5), updated.Attrs[model.PropertyFieldAttrSortOrder])

		saved, err := th.dbStore.PropertyField().Get(th.Context, th.CPAGroupID, field.ID)
		require.NoError(t, err)
		require.EqualValues(t, float64(5), saved.Attrs[model.PropertyFieldAttrSortOrder])
	})

	t.Run("the batch update takes the same exemption", func(t *testing.T) {
		alpha := createProtected(t, "alpha_"+model.NewId(), "listing-plugin", 0)
		bravo := createProtected(t, "bravo_"+model.NewId(), "listing-plugin", 1)

		_, _, _, err := th.service.UpdatePropertyFields(reorderCtx(rctxAdmin), th.CPAGroupID, []*model.PropertyField{
			withSortOrder(alpha, 1),
			withSortOrder(bravo, 0),
		})
		require.NoError(t, err)
	})

	refused := map[string]func(*model.PropertyField) (request.CTX, *model.PropertyField){
		"without the reorder marker": func(f *model.PropertyField) (request.CTX, *model.PropertyField) {
			return rctxAdmin, withSortOrder(f, 9)
		},
		"with the marker of another group": func(f *model.PropertyField) (request.CTX, *model.PropertyField) {
			return WithListingSortOrderWrite(rctxAdmin, model.NewId()), withSortOrder(f, 9)
		},
		"by a plugin caller without the marker": func(f *model.PropertyField) (request.CTX, *model.PropertyField) {
			return RequestContextWithCallerID(th.Context, "other-plugin"), withSortOrder(f, 9)
		},
		"by a plugin caller even with the marker": func(f *model.PropertyField) (request.CTX, *model.PropertyField) {
			return reorderCtx(RequestContextWithCallerID(th.Context, "other-plugin")), withSortOrder(f, 9)
		},
		"with no caller": func(f *model.PropertyField) (request.CTX, *model.PropertyField) {
			return reorderCtx(th.Context), withSortOrder(f, 9)
		},
		"when the write also changes the display name": func(f *model.PropertyField) (request.CTX, *model.PropertyField) {
			f.Attrs[model.PropertyFieldAttrDisplayName] = "Renamed"
			return reorderCtx(rctxAdmin), withSortOrder(f, 9)
		},
		"when the write also renames the field": func(f *model.PropertyField) (request.CTX, *model.PropertyField) {
			f.Name = "renamed_" + model.NewId()
			return reorderCtx(rctxAdmin), withSortOrder(f, 9)
		},
		"when the name only differs by surrounding whitespace": func(f *model.PropertyField) (request.CTX, *model.PropertyField) {
			f.Name = " " + f.Name + " "
			return reorderCtx(rctxAdmin), withSortOrder(f, 9)
		},
	}
	for name, build := range refused {
		t.Run("sort_order is refused "+name, func(t *testing.T) {
			field := createProtected(t, "refused_"+model.NewId(), "listing-plugin", 3)
			rctx, updated := build(field)

			_, _, err := th.service.UpdatePropertyField(rctx, th.CPAGroupID, updated)
			require.ErrorIs(t, err, ErrAccessDenied)

			saved, getErr := th.dbStore.PropertyField().Get(th.Context, th.CPAGroupID, field.ID)
			require.NoError(t, getErr)
			require.EqualValues(t, float64(3), saved.Attrs[model.PropertyFieldAttrSortOrder])
		})
	}
}
