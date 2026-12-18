// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package properties

import (
	"testing"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestAssignListingSortOrder(t *testing.T) {
	th := Setup(t).RegisterCPAPropertyGroup(t)

	listingField := func(groupID, name string, attrs model.StringInterface) *model.PropertyField {
		return &model.PropertyField{
			GroupID:    groupID,
			Name:       name,
			Type:       model.PropertyFieldTypeText,
			ObjectType: model.PropertyFieldObjectTypeTemplate,
			TargetType: string(model.PropertyFieldTargetLevelSystem),
			Attrs:      attrs,
		}
	}
	seed := func(t *testing.T, groupID string, sortOrders ...any) []*model.PropertyField {
		t.Helper()
		rows := make([]*model.PropertyField, len(sortOrders))
		for i, sortOrder := range sortOrders {
			attrs := model.StringInterface{}
			if sortOrder != nil {
				attrs[model.PropertyFieldAttrSortOrder] = sortOrder
			}
			rows[i] = th.CreatePropertyFieldDirect(t, listingField(groupID, "seed_"+model.NewId(), attrs))
		}
		return rows
	}
	clearListing := func(t *testing.T, groupID string) {
		t.Helper()
		rows, err := th.dbStore.PropertyField().SearchGlobalAttributeListing(th.Context, ListingUniverseOpts(groupID))
		require.NoError(t, err)
		for _, row := range rows {
			require.NoError(t, th.dbStore.PropertyField().Delete(groupID, row.ID))
		}
	}
	assign := func(t *testing.T, field *model.PropertyField) (float64, bool) {
		t.Helper()
		require.NoError(t, th.service.assignListingSortOrder(th.Context, field))
		return model.PropertyFieldSortOrder(field.Attrs)
	}

	t.Run("an empty listing starts at 0", func(t *testing.T) {
		clearListing(t, th.CPAGroupID)
		got, ok := assign(t, listingField(th.CPAGroupID, "new_"+model.NewId(), nil))
		require.True(t, ok)
		assert.Equal(t, float64(0), got)
	})

	t.Run("a fully numbered listing appends after the highest", func(t *testing.T) {
		clearListing(t, th.CPAGroupID)
		seed(t, th.CPAGroupID, float64(3), float64(0), float64(7))
		got, ok := assign(t, listingField(th.CPAGroupID, "new_"+model.NewId(), nil))
		require.True(t, ok)
		assert.Equal(t, float64(8), got)
	})

	t.Run("a listing with one unnumbered row leaves the new row unnumbered", func(t *testing.T) {
		clearListing(t, th.CPAGroupID)
		seed(t, th.CPAGroupID, float64(0), nil, float64(2))
		_, ok := assign(t, listingField(th.CPAGroupID, "new_"+model.NewId(), nil))
		assert.False(t, ok)
	})

	t.Run("a sort_order the caller sent is kept", func(t *testing.T) {
		clearListing(t, th.CPAGroupID)
		seed(t, th.CPAGroupID, float64(0), float64(1))
		got, ok := assign(t, listingField(th.CPAGroupID, "new_"+model.NewId(), model.StringInterface{model.PropertyFieldAttrSortOrder: float64(0)}))
		require.True(t, ok)
		assert.Equal(t, float64(0), got)
	})

	t.Run("a linked field is not a listing row", func(t *testing.T) {
		clearListing(t, th.CPAGroupID)
		template := seed(t, th.CPAGroupID, float64(0))[0]
		linked := listingField(th.CPAGroupID, "linked_"+model.NewId(), nil)
		linked.ObjectType = model.PropertyFieldObjectTypeUser
		linked.LinkedFieldID = &template.ID
		_, ok := assign(t, linked)
		assert.False(t, ok)
	})

	t.Run("a field that is not system-level is not a listing row", func(t *testing.T) {
		clearListing(t, th.CPAGroupID)
		seed(t, th.CPAGroupID, float64(0))
		field := listingField(th.CPAGroupID, "channel_level_"+model.NewId(), nil)
		field.ObjectType = model.PropertyFieldObjectTypeChannel
		field.TargetType = string(model.PropertyFieldTargetLevelChannel)
		field.TargetID = model.NewId()
		_, ok := assign(t, field)
		assert.False(t, ok)
	})

	t.Run("a field of another group is left alone", func(t *testing.T) {
		clearListing(t, th.CPAGroupID)
		seed(t, th.CPAGroupID, float64(0), float64(1))
		other := th.RegisterPropertyGroup(t, model.PropertyGroupVersionV2)
		_, ok := assign(t, listingField(other.ID, "other_"+model.NewId(), nil))
		assert.False(t, ok)
	})

	t.Run("a group that cannot be resolved is left alone", func(t *testing.T) {
		_, ok := assign(t, listingField(model.NewId(), "orphan_"+model.NewId(), nil))
		assert.False(t, ok)
	})

	t.Run("creating through the service appends and writes no other row", func(t *testing.T) {
		clearListing(t, th.CPAGroupID)
		rows := seed(t, th.CPAGroupID, float64(0), float64(1))
		rctx := RequestContextWithCallerID(th.Context, model.CallerIDLocalAdmin)

		created, err := th.service.CreatePropertyField(rctx, listingField(th.CPAGroupID, "created_"+model.NewId(), nil))
		require.NoError(t, err)
		assert.EqualValues(t, float64(2), created.Attrs[model.PropertyFieldAttrSortOrder])

		for _, before := range rows {
			after, getErr := th.dbStore.PropertyField().Get(th.Context, th.CPAGroupID, before.ID)
			require.NoError(t, getErr)
			assert.Equal(t, before.Attrs, after.Attrs)
			assert.Equal(t, before.UpdateAt, after.UpdateAt)
		}
	})
}
