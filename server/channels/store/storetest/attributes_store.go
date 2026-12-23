// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package storetest

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/public/shared/request"
	"github.com/mattermost/mattermost/server/v8/channels/store"
	"github.com/stretchr/testify/require"
)

const (
	testPropertyGroupName = model.AccessControlPropertyGroupName
	testPropertyA         = "test_property_a"
	testPropertyB         = "test_property_b"
	testPropertyC         = "test_property_c"
	testPropertyValueA1   = "value_a1"
	testPropertyValueA2   = "value_a2"
	testPropertyValueB1   = "value_b1"
	testPropertyValueC1   = "option_1"
	testPropertyValueC2   = "option_2"
)

var (
	testTeamID = model.NewId()
)

func TestAttributesStore(t *testing.T, rctx request.CTX, ss store.Store, s SqlStore) {
	t.Run("RefreshAndGet", func(t *testing.T) { testAttributesStoreRefresh(t, rctx, ss) })
	t.Run("GetChannelSubject", func(t *testing.T) { testAttributesStoreGetChannelSubject(t, rctx, ss) })
	t.Run("EmptyMultiselect", func(t *testing.T) { testAttributesStoreEmptyMultiselect(t, rctx, ss) })
	t.Run("DeletedOptions", func(t *testing.T) { testAttributesStoreDeletedOptions(t, rctx, ss, s) })
	t.Run("ClearedValues", func(t *testing.T) { testAttributesStoreClearedValues(t, rctx, ss) })
	t.Run("SearchUsers", func(t *testing.T) { testAttributesStoreSearchUsers(t, rctx, ss, s) })
	t.Run("SearchUsersBySubjectID", func(t *testing.T) { testAttributesStoreSearchUsersBySubjectID(t, rctx, ss, s) })
	t.Run("GetChannelMembersToRemove", func(t *testing.T) { testAttributesStoreGetChannelMembersToRemove(t, rctx, ss, s) })
	t.Run("GetTeamMembersToRemove", func(t *testing.T) { testAttributesStoreGetTeamMembersToRemove(t, rctx, ss, s) })
	t.Run("GetAttributeChangesSince", func(t *testing.T) { testAttributesStoreGetAttributeChangesSince(t, rctx, ss) })
	t.Run("GetUserNatives", func(t *testing.T) { testAttributesStoreGetUserNatives(t, rctx, ss) })
	t.Run("MembersPages", func(t *testing.T) { testAttributesStoreMembersPages(t, rctx, ss) })
}

// To help mental model of the test users created by this function:
//   - user[0] : {
//     "test_property_a":"value_a1",
//     "test_property_b":"value_b1"
//     }
//   - user[1] : {
//     "test_property_a":"value_a2"
//     }
//   - user[2] : {
//     "test_property_a": "value_a1"
//     "test_property_c": "option_2" // this is select type
//     }
//   - user[3] : {}
func createTestUsers(t *testing.T, rctx request.CTX, ss store.Store) ([]*model.User, string, func()) {
	maxUsersPerTeam := 50

	u1 := model.User{
		Email:    MakeEmail(),
		Username: model.NewUsername(),
	}

	_, err := ss.User().Save(rctx, &u1)
	require.NoError(t, err, "couldn't save user")

	_, nErr := ss.Team().SaveMember(rctx, &model.TeamMember{TeamId: testTeamID, UserId: u1.Id}, maxUsersPerTeam)
	require.NoError(t, nErr)

	u2 := model.User{
		Email:    MakeEmail(),
		Username: model.NewUsername(),
	}
	_, err = ss.User().Save(rctx, &u2)
	require.NoError(t, err, "couldn't save user")

	_, nErr = ss.Team().SaveMember(rctx, &model.TeamMember{TeamId: testTeamID, UserId: u2.Id}, maxUsersPerTeam)
	require.NoError(t, nErr)

	// user3 does not have any attributes
	u3 := model.User{
		Email:    MakeEmail(),
		Username: model.NewUsername(),
	}

	_, err = ss.User().Save(rctx, &u3)
	require.NoError(t, err, "couldn't save user")

	// user3 does not have any attributes
	u4 := model.User{
		Email:    MakeEmail(),
		Username: model.NewUsername(),
	}

	_, err = ss.User().Save(rctx, &u4)
	require.NoError(t, err, "couldn't save user")

	group, err := ss.PropertyGroup().Register(&model.PropertyGroup{Name: testPropertyGroupName, Version: model.PropertyGroupVersionV1})
	require.NoError(t, err)
	require.NotZero(t, group.ID)
	require.Equal(t, testPropertyGroupName, group.Name)
	groupID := group.ID

	fieldA, err := ss.PropertyField().Create(&model.PropertyField{
		GroupID:    groupID,
		Name:       testPropertyA,
		Type:       model.PropertyFieldTypeText,
		ObjectType: model.PropertyFieldObjectTypeUser,
		TargetType: string(model.PropertyFieldTargetLevelSystem),
	})
	require.NoError(t, err)
	fieldB, err := ss.PropertyField().Create(&model.PropertyField{
		GroupID:    groupID,
		Name:       testPropertyB,
		Type:       model.PropertyFieldTypeText,
		ObjectType: model.PropertyFieldObjectTypeUser,
		TargetType: string(model.PropertyFieldTargetLevelSystem),
	})
	require.NoError(t, err)
	attrs := map[string]any{
		"options": []any{
			map[string]any{"id": model.NewId(), "name": testPropertyValueC1, "color": ""},
			map[string]any{"id": model.NewId(), "name": testPropertyValueC2, "color": ""},
		},
	}
	fieldC, err := ss.PropertyField().Create(&model.PropertyField{
		GroupID:    groupID,
		Name:       "test_property_c",
		Type:       model.PropertyFieldTypeSelect,
		Attrs:      attrs,
		ObjectType: model.PropertyFieldObjectTypeUser,
		TargetType: string(model.PropertyFieldTargetLevelSystem),
	})
	require.NoError(t, err)

	vala1, err := json.Marshal(testPropertyValueA1)
	require.NoError(t, err)
	vala2, err := json.Marshal(testPropertyValueA2)
	require.NoError(t, err)
	valab1, err := json.Marshal(testPropertyValueB1)
	require.NoError(t, err)
	valc2, err := json.Marshal(attrs["options"].([]any)[0].(map[string]any)["id"])
	require.NoError(t, err)

	pva1, err := ss.PropertyValue().Create(&model.PropertyValue{
		TargetID:   u1.Id,
		TargetType: model.PropertyValueTargetTypeUser,
		GroupID:    groupID,
		FieldID:    fieldA.ID,
		Value:      vala1,
	})
	require.NoError(t, err)

	pvb1, err := ss.PropertyValue().Create(&model.PropertyValue{
		TargetID:   u1.Id,
		TargetType: model.PropertyValueTargetTypeUser,
		GroupID:    groupID,
		FieldID:    fieldB.ID,
		Value:      valab1,
	})
	require.NoError(t, err)

	pva2, err := ss.PropertyValue().Create(&model.PropertyValue{
		TargetID:   u2.Id,
		TargetType: model.PropertyValueTargetTypeUser,
		GroupID:    groupID,
		FieldID:    fieldA.ID,
		Value:      vala2,
	})
	require.NoError(t, err)

	pva3, err := ss.PropertyValue().Create(&model.PropertyValue{
		TargetID:   u3.Id,
		TargetType: model.PropertyValueTargetTypeUser,
		GroupID:    groupID,
		FieldID:    fieldA.ID,
		Value:      vala1,
	})
	require.NoError(t, err)

	pva4, err := ss.PropertyValue().Create(&model.PropertyValue{
		TargetID:   u3.Id,
		TargetType: model.PropertyValueTargetTypeUser,
		GroupID:    groupID,
		FieldID:    fieldC.ID,
		Value:      valc2,
	})
	require.NoError(t, err)

	return []*model.User{&u1, &u2, &u3}, groupID, func() {
		for _, pv := range []*model.PropertyValue{pva1, pvb1, pva2, pva3, pva4} {
			dErr := ss.PropertyValue().Delete(groupID, pv.ID)
			require.NoError(t, dErr, "couldn't delete property value")
		}
		for _, field := range []*model.PropertyField{fieldA, fieldB, fieldC} {
			dErr := ss.PropertyField().Delete(groupID, field.ID)
			require.NoError(t, dErr, "couldn't delete property field")
		}
		for _, u := range []*model.User{&u1, &u2, &u3, &u4} {
			dErr := ss.User().PermanentDelete(rctx, u.Id)
			require.NoError(t, dErr, "couldn't delete user")
		}
	}
}

// addOtherGroupUserValue gives userID a value in a user field outside the
// access_control group, so the user has a second UserAttributeView row.
func addOtherGroupUserValue(t *testing.T, ss store.Store, userID string) {
	t.Helper()

	group, err := ss.PropertyGroup().Register(&model.PropertyGroup{Name: "other_user_group", Version: model.PropertyGroupVersionV1})
	require.NoError(t, err)
	field, err := ss.PropertyField().Create(&model.PropertyField{
		GroupID:    group.ID,
		Name:       model.NewId(),
		Type:       model.PropertyFieldTypeText,
		ObjectType: model.PropertyFieldObjectTypeUser,
		TargetType: string(model.PropertyFieldTargetLevelSystem),
	})
	require.NoError(t, err)
	raw, err := json.Marshal("other_value")
	require.NoError(t, err)
	value, err := ss.PropertyValue().Create(&model.PropertyValue{
		TargetID:   userID,
		TargetType: model.PropertyValueTargetTypeUser,
		GroupID:    group.ID,
		FieldID:    field.ID,
		Value:      raw,
	})
	require.NoError(t, err)
	require.NoError(t, ss.Attributes().RefreshAttributes())

	t.Cleanup(func() {
		require.NoError(t, ss.PropertyValue().Delete(group.ID, value.ID))
		require.NoError(t, ss.PropertyField().Delete(group.ID, field.ID))
		require.NoError(t, ss.Attributes().RefreshAttributes())
	})
}

func testAttributesStoreRefresh(t *testing.T, rctx request.CTX, ss store.Store) {
	users, groupID, cleanup := createTestUsers(t, rctx, ss)
	t.Cleanup(cleanup)

	t.Run("Refresh attributes", func(t *testing.T) {
		err := ss.Attributes().RefreshAttributes()
		require.NoError(t, err, "couldn't refresh attributes")

		// Check if the attributes are set correctly
		for _, user := range users {
			subject, err := ss.Attributes().GetSubject(rctx, user.Id, groupID, model.PropertyFieldObjectTypeUser)
			require.NoError(t, err, "couldn't get subject")

			require.Equal(t, user.Id, subject.ID)
			require.Equal(t, "user", subject.Type)
		}
	})

	t.Run("Get non-existing subject", func(t *testing.T) {
		subject, err := ss.Attributes().GetSubject(rctx, "non-existing-id", groupID, model.PropertyFieldObjectTypeUser)
		require.Error(t, err, "expected error when getting non-existing subject")
		require.IsType(t, &store.ErrNotFound{}, err, "expected not found error")
		require.Nil(t, subject, "expected nil subject for non-existing ID")
	})
}

// testAttributesStoreGetChannelSubject verifies the per-object-type view split
// (migration 000223, which recreates both views 000216 introduced): a
// channel-scoped attribute is readable via
// GetSubject(..., "channel") from ChannelAttributeView, and is *not* visible
// through the user view — proving the two views filter by ObjectType.
func testAttributesStoreGetChannelSubject(t *testing.T, rctx request.CTX, ss store.Store) {
	group, err := ss.PropertyGroup().Register(&model.PropertyGroup{Name: model.NewId(), Version: model.PropertyGroupVersionV1})
	require.NoError(t, err)
	groupID := group.ID

	field, err := ss.PropertyField().Create(&model.PropertyField{
		GroupID:    groupID,
		Name:       "channel_prop",
		Type:       model.PropertyFieldTypeText,
		ObjectType: model.PropertyFieldObjectTypeChannel,
		TargetType: string(model.PropertyFieldTargetLevelSystem),
	})
	require.NoError(t, err)

	channelID := model.NewId()
	val, err := json.Marshal("channel_value")
	require.NoError(t, err)
	pv, err := ss.PropertyValue().Create(&model.PropertyValue{
		TargetID:   channelID,
		TargetType: model.PropertyValueTargetTypeChannel,
		GroupID:    groupID,
		FieldID:    field.ID,
		Value:      val,
	})
	require.NoError(t, err)

	t.Cleanup(func() {
		require.NoError(t, ss.PropertyValue().Delete(groupID, pv.ID))
		require.NoError(t, ss.PropertyField().Delete(groupID, field.ID))
	})

	require.NoError(t, ss.Attributes().RefreshAttributes())

	t.Run("channel view returns channel attributes", func(t *testing.T) {
		subject, err := ss.Attributes().GetSubject(rctx, channelID, groupID, model.PropertyFieldObjectTypeChannel)
		require.NoError(t, err)
		require.Equal(t, channelID, subject.ID)
		require.Equal(t, model.PropertyValueTargetTypeChannel, subject.Type)
		require.Equal(t, "channel_value", subject.Attributes["channel_prop"])
	})

	t.Run("user view does not see the channel row", func(t *testing.T) {
		subject, err := ss.Attributes().GetSubject(rctx, channelID, groupID, model.PropertyFieldObjectTypeUser)
		require.Error(t, err)
		require.IsType(t, &store.ErrNotFound{}, err)
		require.Nil(t, subject)
	})
}

// testAttributesStoreEmptyMultiselect pins the fail-closed contract for
// multiselect attributes: an empty multiselect is left out, never projected as an
// empty array or null. An empty array would satisfy a negated rule such as
// `tags != ["blue"]`, and so would null, while a target that never had the value
// is denied; leaving the key out makes both deny alike.
func testAttributesStoreEmptyMultiselect(t *testing.T, rctx request.CTX, ss store.Store) {
	group, err := ss.PropertyGroup().Register(&model.PropertyGroup{Name: model.NewId(), Version: model.PropertyGroupVersionV1})
	require.NoError(t, err)
	groupID := group.ID

	optID1, optID2 := model.NewId(), model.NewId()
	field, err := ss.PropertyField().Create(&model.PropertyField{
		GroupID: groupID,
		Name:    "tags",
		Type:    model.PropertyFieldTypeMultiselect,
		Attrs: map[string]any{"options": []any{
			map[string]any{"id": optID1, "name": "blue", "color": ""},
			map[string]any{"id": optID2, "name": "green", "color": ""},
		}},
		ObjectType: model.PropertyFieldObjectTypeChannel,
		TargetType: string(model.PropertyFieldTargetLevelSystem),
	})
	require.NoError(t, err)

	emptyChannelID := model.NewId()
	fullChannelID := model.NewId()

	emptyVal, err := json.Marshal([]string{})
	require.NoError(t, err)
	fullVal, err := json.Marshal([]string{optID1, optID2})
	require.NoError(t, err)

	pvEmpty, err := ss.PropertyValue().Create(&model.PropertyValue{
		TargetID:   emptyChannelID,
		TargetType: model.PropertyValueTargetTypeChannel,
		GroupID:    groupID,
		FieldID:    field.ID,
		Value:      emptyVal,
	})
	require.NoError(t, err)
	pvFull, err := ss.PropertyValue().Create(&model.PropertyValue{
		TargetID:   fullChannelID,
		TargetType: model.PropertyValueTargetTypeChannel,
		GroupID:    groupID,
		FieldID:    field.ID,
		Value:      fullVal,
	})
	require.NoError(t, err)

	t.Cleanup(func() {
		require.NoError(t, ss.PropertyValue().Delete(groupID, pvEmpty.ID))
		require.NoError(t, ss.PropertyValue().Delete(groupID, pvFull.ID))
		require.NoError(t, ss.PropertyField().Delete(groupID, field.ID))
	})

	require.NoError(t, ss.Attributes().RefreshAttributes())

	t.Run("empty multiselect is left out, as if never set", func(t *testing.T) {
		subject, err := ss.Attributes().GetSubject(rctx, emptyChannelID, groupID, model.PropertyFieldObjectTypeChannel)
		require.Error(t, err, "the channel holds nothing else, so it has no subject")
		require.IsType(t, &store.ErrNotFound{}, err)
		require.Nil(t, subject)
	})

	t.Run("populated multiselect resolves to option names", func(t *testing.T) {
		subject, err := ss.Attributes().GetSubject(rctx, fullChannelID, groupID, model.PropertyFieldObjectTypeChannel)
		require.NoError(t, err)
		require.ElementsMatch(t, []any{"blue", "green"}, subject.Attributes["tags"])
	})
}

// testAttributesStoreClearedValues pins that a cleared value (null, "" or []) of any type is left out
// like one never set, so a negated rule such as `Dept != "Eng"` denies a cleared user as it denies a
// new one.
func testAttributesStoreClearedValues(t *testing.T, rctx request.CTX, ss store.Store) {
	group, err := ss.PropertyGroup().Register(&model.PropertyGroup{Name: model.NewId(), Version: model.PropertyGroupVersionV1})
	require.NoError(t, err)
	groupID := group.ID

	option := model.NewId()
	newField := func(typ model.PropertyFieldType) *model.PropertyField {
		f := &model.PropertyField{
			GroupID:    groupID,
			Name:       "f_" + model.NewId(),
			Type:       typ,
			ObjectType: model.PropertyFieldObjectTypeUser,
			TargetType: string(model.PropertyFieldTargetLevelSystem),
		}
		if typ.SupportsOptions() {
			f.Attrs = map[string]any{"options": []any{map[string]any{"id": option, "name": "A"}}}
		}
		created, cErr := ss.PropertyField().Create(f)
		require.NoError(t, cErr)
		return created
	}
	keep := newField(model.PropertyFieldTypeText)
	fields := map[model.PropertyFieldType]*model.PropertyField{}
	for _, typ := range []model.PropertyFieldType{
		model.PropertyFieldTypeText, model.PropertyFieldTypeSelect, model.PropertyFieldTypeMultiselect,
		model.PropertyFieldTypeDate, model.PropertyFieldTypeNumber, model.PropertyFieldTypeGraph,
	} {
		fields[typ] = newField(typ)
	}

	set := func(targetID string, f *model.PropertyField, raw string) {
		_, cErr := ss.PropertyValue().Create(&model.PropertyValue{
			TargetID:   targetID,
			TargetType: model.PropertyValueTargetTypeUser,
			GroupID:    groupID,
			FieldID:    f.ID,
			Value:      json.RawMessage(raw),
		})
		require.NoError(t, cErr)
	}

	for _, cleared := range []string{"null", `""`, "[]"} {
		t.Run(cleared, func(t *testing.T) {
			userID := model.NewId()
			set(userID, keep, `"kept"`)
			for _, f := range fields {
				set(userID, f, cleared)
			}

			subject, gErr := ss.Attributes().GetSubject(rctx, userID, groupID, model.PropertyFieldObjectTypeUser)
			require.NoError(t, gErr)
			require.Equal(t, map[string]any{keep.Name: "kept"}, roundTrip(t, subject.Attributes))
		})
	}
}

// testAttributesStoreDeletedOptions pins migration 000246 (MM-71837): an attribute whose value names
// an option that is not live is left out of the views, so a deleted option cannot make a comparison
// pass, negated or not. Leaving it out rather than projecting what is left of the value costs the
// options a multiselect or graph still holds. A select or rank naming no live option is left out
// whatever its shape; an empty multiselect or graph is left out like any cleared value.
func testAttributesStoreDeletedOptions(t *testing.T, rctx request.CTX, ss store.Store, s SqlStore) {
	group, err := ss.PropertyGroup().Register(&model.PropertyGroup{Name: model.NewId(), Version: model.PropertyGroupVersionV1})
	require.NoError(t, err)
	groupID := group.ID

	newField := func(t *testing.T, fieldType model.PropertyFieldType, objectType string, linkedTo *model.PropertyField, options ...map[string]any) *model.PropertyField {
		t.Helper()
		field := &model.PropertyField{
			GroupID:    groupID,
			Name:       "f_" + model.NewId(),
			Type:       fieldType,
			ObjectType: objectType,
			TargetType: string(model.PropertyFieldTargetLevelSystem),
		}
		if len(options) > 0 {
			list := make([]any, len(options))
			for i, o := range options {
				list[i] = o
			}
			field.Attrs = map[string]any{"options": list}
		}
		if linkedTo != nil {
			field.LinkedFieldID = &linkedTo.ID
		}
		created, cErr := ss.PropertyField().Create(field)
		require.NoError(t, cErr)
		t.Cleanup(func() { require.NoError(t, ss.PropertyField().Delete(groupID, created.ID)) })
		return created
	}
	opt := func(name string, extra ...any) map[string]any {
		o := map[string]any{"id": model.NewId(), "name": name}
		for i := 0; i+1 < len(extra); i += 2 {
			o[extra[i].(string)] = extra[i+1]
		}
		return o
	}
	id := func(o map[string]any) string { return o["id"].(string) }
	set := func(t *testing.T, field *model.PropertyField, targetID string, value any) {
		t.Helper()
		raw, mErr := json.Marshal(value)
		require.NoError(t, mErr)
		pv, cErr := ss.PropertyValue().Create(&model.PropertyValue{
			TargetID:   targetID,
			TargetType: field.ObjectType,
			GroupID:    groupID,
			FieldID:    field.ID,
			Value:      raw,
		})
		require.NoError(t, cErr)
		t.Cleanup(func() { require.NoError(t, ss.PropertyValue().Delete(groupID, pv.ID)) })
	}
	deleteOptions := func(t *testing.T, field *model.PropertyField, options ...map[string]any) {
		t.Helper()
		current, gErr := ss.PropertyField().Get(rctx, groupID, field.ID)
		require.NoError(t, gErr)
		ids := make([]string, len(options))
		for i, o := range options {
			ids[i] = id(o)
		}
		require.NoError(t, ss.PropertyField().DeleteOptions(groupID, field.ID, current.UpdateAt, ids))
	}
	attributes := func(t *testing.T, targetID, objectType string) (map[string]any, bool) {
		t.Helper()
		subject, gErr := ss.Attributes().GetSubject(rctx, targetID, groupID, objectType)
		if gErr != nil {
			require.IsType(t, &store.ErrNotFound{}, gErr)
			return nil, false
		}
		return subject.Attributes, true
	}

	gone, kept := opt("gone"), opt("kept")
	selectField := newField(t, model.PropertyFieldTypeSelect, model.PropertyFieldObjectTypeUser, nil, gone, kept)
	// Option IDs are unique only within a field, so an unrelated field's live option can carry
	// gone's ID without keeping gone live.
	newField(t, model.PropertyFieldTypeSelect, model.PropertyFieldObjectTypeUser, nil, map[string]any{"id": id(gone), "name": "gone"})
	low, high := opt("Low", "rank", 1), opt("High", "rank", 2)
	rankField := newField(t, model.PropertyFieldTypeRank, model.PropertyFieldObjectTypeUser, nil, low, high)
	blue, green := opt("blue"), opt("green")
	multiField := newField(t, model.PropertyFieldTypeMultiselect, model.PropertyFieldObjectTypeUser, nil, blue, green)
	g1, g2, g3 := opt("g1"), opt("g2"), opt("g3")
	graphField := newField(t, model.PropertyFieldTypeGraph, model.PropertyFieldObjectTypeUser, nil, g1, g2, g3)
	textField := newField(t, model.PropertyFieldTypeText, model.PropertyFieldObjectTypeUser, nil)
	t1 := opt("t1")
	template := newField(t, model.PropertyFieldTypeSelect, model.PropertyFieldObjectTypeTemplate, nil, t1)
	linkedField := newField(t, model.PropertyFieldTypeSelect, model.PropertyFieldObjectTypeUser, template)
	channelGone, channelKept := opt("c_gone"), opt("c_kept")
	channelField := newField(t, model.PropertyFieldTypeSelect, model.PropertyFieldObjectTypeChannel, nil, channelGone, channelKept)

	heldSelect, heldRank, heldMulti, heldGraph := model.NewId(), model.NewId(), model.NewId(), model.NewId()
	heldNothing, heldLive, onlyDeleted, channelID := model.NewId(), model.NewId(), model.NewId(), model.NewId()

	set(t, selectField, heldSelect, id(gone))
	set(t, textField, heldSelect, "still here")
	set(t, rankField, heldRank, id(high))
	set(t, multiField, heldMulti, []string{id(blue), id(green)})
	set(t, graphField, heldGraph, []string{id(g1), id(g2)})
	set(t, multiField, heldNothing, []string{})
	set(t, graphField, heldNothing, []string{})
	set(t, selectField, heldLive, id(kept))
	set(t, multiField, heldLive, []string{id(blue)})
	set(t, graphField, heldLive, []string{id(g3)})
	set(t, linkedField, heldLive, id(t1))
	set(t, selectField, onlyDeleted, id(gone))
	set(t, channelField, channelID, id(channelGone))

	shapes := []struct {
		name  string
		field *model.PropertyField
		value any
	}{
		{"an empty select", selectField, ""},
		{"a null select", selectField, nil},
		{"a numeric select", selectField, 3},
		{"a select holding an array", selectField, []string{id(kept)}},
		{"a null rank", rankField, nil},
		{"a rank holding an array", rankField, []string{id(low)}},
	}
	shapeTargets := make([]string, len(shapes))
	for i, shape := range shapes {
		shapeTargets[i] = model.NewId()
		set(t, shape.field, shapeTargets[i], shape.value)
		set(t, textField, shapeTargets[i], "still here")
	}

	require.NoError(t, ss.Attributes().RefreshAttributes())
	requireProjectionMatchesViews(t, rctx, ss, s, groupID)
	before, ok := attributes(t, heldMulti, model.PropertyFieldObjectTypeUser)
	require.True(t, ok)
	require.ElementsMatch(t, []any{"blue", "green"}, before[multiField.Name])

	deleteOptions(t, selectField, gone)
	deleteOptions(t, rankField, high)
	deleteOptions(t, multiField, green)
	deleteOptions(t, graphField, g1, g2)
	deleteOptions(t, channelField, channelGone)
	require.NoError(t, ss.Attributes().RefreshAttributes())

	t.Run("the projection matches the attribute views", func(t *testing.T) {
		requireProjectionMatchesViews(t, rctx, ss, s, groupID)
	})

	t.Run("a deleted select is left out, and the subject keeps its other attributes", func(t *testing.T) {
		attrs, ok := attributes(t, heldSelect, model.PropertyFieldObjectTypeUser)
		require.True(t, ok)
		require.NotContains(t, attrs, selectField.Name)
		require.Equal(t, "still here", attrs[textField.Name])
	})

	t.Run("a deleted rank is left out", func(t *testing.T) {
		_, ok := attributes(t, heldRank, model.PropertyFieldObjectTypeUser)
		require.False(t, ok, "the subject held nothing else, so it should have no row")
	})

	t.Run("a multiselect that lost one of its two options is left out whole", func(t *testing.T) {
		_, ok := attributes(t, heldMulti, model.PropertyFieldObjectTypeUser)
		require.False(t, ok)
	})

	t.Run("a graph value whose options are all deleted is left out", func(t *testing.T) {
		_, ok := attributes(t, heldGraph, model.PropertyFieldObjectTypeUser)
		require.False(t, ok)
	})

	t.Run("a subject holding only a deleted option has no row", func(t *testing.T) {
		_, ok := attributes(t, onlyDeleted, model.PropertyFieldObjectTypeUser)
		require.False(t, ok)
	})

	t.Run("a select or rank naming no live option is left out whatever its shape", func(t *testing.T) {
		for i, s := range shapes {
			attrs, ok := attributes(t, shapeTargets[i], model.PropertyFieldObjectTypeUser)
			require.True(t, ok, s.name)
			require.NotContains(t, attrs, s.field.Name, s.name)
			require.Equal(t, "still here", attrs[textField.Name], s.name)
		}
	})

	t.Run("an empty multiselect or graph is left out", func(t *testing.T) {
		_, ok := attributes(t, heldNothing, model.PropertyFieldObjectTypeUser)
		require.False(t, ok, "the subject held nothing else, so it should have no row")
	})

	t.Run("live options project as before, a linked field's included", func(t *testing.T) {
		attrs, ok := attributes(t, heldLive, model.PropertyFieldObjectTypeUser)
		require.True(t, ok)
		require.Equal(t, "kept", attrs[selectField.Name])
		require.Equal(t, []any{"blue"}, attrs[multiField.Name])
		require.Equal(t, []any{id(g3)}, attrs[graphField.Name])
		require.Equal(t, "t1", attrs[linkedField.Name])
	})

	t.Run("a channel holding a deleted option is left out of the channel view", func(t *testing.T) {
		_, ok := attributes(t, channelID, model.PropertyFieldObjectTypeChannel)
		require.False(t, ok)
	})
}

func testAttributesStoreSearchUsers(t *testing.T, rctx request.CTX, ss store.Store, s SqlStore) {
	users, _, cleanup := createTestUsers(t, rctx, ss)
	t.Cleanup(cleanup)
	require.Len(t, users, 3, "expected 3 users")

	err := ss.Attributes().RefreshAttributes()
	require.NoError(t, err, "couldn't refresh attributes")

	t.Run("Search users without query", func(t *testing.T) {
		subjects, count, err := ss.Attributes().SearchUsers(rctx, model.SubjectSearchOptions{})
		require.NoError(t, err, "couldn't search users")
		require.Len(t, subjects, 4, "expected 4 users")
		require.Equal(t, int64(4), count, "expected count 4 users")
	})

	t.Run("Search users without query, limit by team", func(t *testing.T) {
		subjects, count, err := ss.Attributes().SearchUsers(rctx, model.SubjectSearchOptions{
			TeamID: testTeamID,
		})
		require.NoError(t, err, "couldn't search users")
		require.Len(t, subjects, 2, "expected 2 users")
		require.Equal(t, int64(2), count, "expected count 2 users")
	})

	t.Run("Search users with a random value query", func(t *testing.T) {
		subjects, count, err := ss.Attributes().SearchUsers(rctx, model.SubjectSearchOptions{
			Query: "Attributes ->> '$." + testPropertyA + "' = ?",
			Args:  []any{"random_value"},
		})
		require.NoError(t, err, "couldn't search users")
		require.Empty(t, subjects, "expected no users with the query")
		require.Equal(t, int64(0), count, "expected count 0 users")
	})

	t.Run("Search users with a valid value query", func(t *testing.T) {
		query := "Attributes ->> '" + testPropertyB + "' = $1::text"
		subjects, count, err := ss.Attributes().SearchUsers(rctx, model.SubjectSearchOptions{
			Query: query,
			Args:  []any{testPropertyValueB1},
		})
		require.NoError(t, err, "couldn't search users")
		require.Len(t, subjects, 1, "expected 1 user with the query")
		require.Equal(t, subjects[0].Id, users[0].Id, "expected user ID to match")
		require.Equal(t, int64(1), count, "expected count 1 user")
	})

	t.Run("Search users with a valid value query and limit", func(t *testing.T) {
		query := "Attributes ->> '" + testPropertyA + "' = $1::text"
		subjects, count, err := ss.Attributes().SearchUsers(rctx, model.SubjectSearchOptions{
			Query: query,
			Args:  []any{testPropertyValueA1},
			Limit: 1,
		})
		require.NoError(t, err, "couldn't search users")
		require.Len(t, subjects, 1, "expected 1 user with the query")
		if users[0].Id < users[2].Id {
			require.Equal(t, subjects[0].Id, users[0].Id, "expected user ID to match")
		} else {
			require.Equal(t, subjects[0].Id, users[2].Id, "expected user ID to match")
		}
		require.Equal(t, int64(2), count, "expected count 1 user")
	})

	t.Run("Search users with pagination", func(t *testing.T) {
		query := "Attributes ->> '" + testPropertyA + "' = $1::text"

		cursor := strings.Repeat("0", 26)
		for range 5 {
			subjects, count, err := ss.Attributes().SearchUsers(rctx, model.SubjectSearchOptions{
				Query: query,
				Args:  []any{testPropertyValueA1},
				Limit: 1,
				Cursor: model.SubjectCursor{
					TargetID: cursor,
				},
			})
			if len(subjects) == 0 {
				break
			}
			cursor = subjects[0].Id

			require.NoError(t, err, "couldn't search users")
			require.Len(t, subjects, 1, "expected 1 user with the query")
			require.Equal(t, int64(2), count, "expected count 2 user with the query")
		}
	})

	// Regression test: pagination must page on Users.Id, not the LEFT-JOINed
	// UserAttributeView.TargetID. A user with no custom-attribute row has a NULL
	// TargetID, so a "TargetID > cursor" predicate silently drops them from
	// every page. Native-only policies (e.g. user.verified) match exactly such
	// users, and the membership sync always seeds a cursor, so this manifested
	// as the sync adding zero members while the Test modal (no cursor) showed
	// the full set.
	t.Run("Search paginates users with no attribute row", func(t *testing.T) {
		// A fresh user with no custom attributes => no UserAttributeView row.
		u := model.User{Email: MakeEmail(), Username: model.NewUsername()}
		_, err := ss.User().Save(rctx, &u)
		require.NoError(t, err, "couldn't save attribute-less user")
		t.Cleanup(func() {
			require.NoError(t, ss.User().PermanentDelete(rctx, u.Id), "couldn't delete attribute-less user")
		})

		require.NoError(t, ss.Attributes().RefreshAttributes(), "couldn't refresh attributes")

		// Native-style predicate against the Users table; matches the user above
		// despite the missing UserAttributeView row.
		subjects, _, err := ss.Attributes().SearchUsers(rctx, model.SubjectSearchOptions{
			Query: "Users.Email = $1::text",
			Args:  []any{u.Email},
			Cursor: model.SubjectCursor{
				TargetID: strings.Repeat("0", 26),
			},
		})
		require.NoError(t, err, "couldn't search attribute-less user with cursor")
		require.Len(t, subjects, 1, "attribute-less user must be returned despite the pagination cursor")
		require.Equal(t, u.Id, subjects[0].Id, "expected the attribute-less user")
	})

	t.Run("Search ignores user attributes from other groups", func(t *testing.T) {
		addOtherGroupUserValue(t, ss, users[0].Id)

		subjects, count, err := ss.Attributes().SearchUsers(rctx, model.SubjectSearchOptions{})
		require.NoError(t, err)
		require.Len(t, subjects, 4, "a user with values in another group must be listed once")
		require.Equal(t, int64(4), count)

		subjects, count, err = ss.Attributes().SearchUsers(rctx, model.SubjectSearchOptions{
			Query: "Attributes ->> '" + testPropertyA + "' = $1::text",
			Args:  []any{testPropertyValueA1},
		})
		require.NoError(t, err)
		require.Len(t, subjects, 2)
		require.Equal(t, int64(2), count)
	})
}

func testAttributesStoreGetChannelMembersToRemove(t *testing.T, rctx request.CTX, ss store.Store, s SqlStore) {
	users, _, cleanup := createTestUsers(t, rctx, ss)
	t.Cleanup(cleanup)
	require.Len(t, users, 3, "expected 3 users")

	err := ss.Attributes().RefreshAttributes()
	require.NoError(t, err, "couldn't refresh attributes")

	ch, err := ss.Channel().Save(rctx, &model.Channel{
		Name:     "test-channel",
		TeamId:   testTeamID,
		Type:     model.ChannelTypePrivate,
		CreateAt: model.GetMillis(),
	}, 1000)
	require.NoError(t, err, "couldn't save channel")

	defaultNotifyProps := model.GetDefaultChannelNotifyProps()

	cm1, err := ss.Channel().SaveMember(rctx, &model.ChannelMember{
		ChannelId:   ch.Id,
		UserId:      users[0].Id,
		NotifyProps: defaultNotifyProps,
	})
	require.NoError(t, err, "couldn't save channel member for user 1")
	cm2, err := ss.Channel().SaveMember(rctx, &model.ChannelMember{
		ChannelId:   ch.Id,
		UserId:      users[1].Id,
		NotifyProps: defaultNotifyProps,
	})
	require.NoError(t, err, "couldn't save channel member for user 2")
	cm3, err := ss.Channel().SaveMember(rctx, &model.ChannelMember{
		ChannelId:   ch.Id,
		UserId:      users[2].Id,
		NotifyProps: defaultNotifyProps,
	})
	require.NoError(t, err, "couldn't save channel member for user 3")
	t.Cleanup(func() {
		dErr := ss.Channel().RemoveMember(rctx, cm1.ChannelId, cm1.UserId)
		require.NoError(t, dErr, "couldn't delete channel member for user 1")
		dErr = ss.Channel().RemoveMember(rctx, cm2.ChannelId, cm2.UserId)
		require.NoError(t, dErr, "couldn't delete channel member for user 2")
		dErr = ss.Channel().RemoveMember(rctx, cm3.ChannelId, cm3.UserId)
		require.NoError(t, dErr, "couldn't delete channel member for user 3")
		dErr = ss.Channel().Delete(ch.Id, model.GetMillis())
		require.NoError(t, dErr, "couldn't delete channel")
	})

	t.Run("Get channel members to remove single attribute", func(t *testing.T) {
		query := "Attributes ->> '" + testPropertyA + "' = $1::text" // Attributes ->> '$.Clearance' >= $1::text
		members, err := ss.Attributes().GetChannelMembersToRemove(rctx, ch.Id, model.SubjectSearchOptions{
			Query: query,
			Args:  []any{testPropertyValueA1},
		})
		require.NoError(t, err, "couldn't get channel members to remove")
		require.Len(t, members, 1, "expected 1 channel members to remove")
	})

	t.Run("Get channel members to remove multiple attribute", func(t *testing.T) {
		query := "Attributes ->> '" + testPropertyA + "' = $1::text AND Attributes ->> '" + testPropertyB + "' = $2::text"
		members, err := ss.Attributes().GetChannelMembersToRemove(rctx, ch.Id, model.SubjectSearchOptions{
			Query: query,
			Args:  []any{testPropertyValueA1, testPropertyValueB1},
		})
		require.NoError(t, err, "couldn't get channel members to remove")
		require.Len(t, members, 2, "expected 2 channel members to remove")
	})

	t.Run("Get channel members to remove with empty query", func(t *testing.T) {
		members, err := ss.Attributes().GetChannelMembersToRemove(rctx, ch.Id, model.SubjectSearchOptions{
			Query: "",
		})
		require.NoError(t, err, "couldn't get channel members to remove")
		require.Len(t, members, 3, "expected 3 channel members to remove")
	})

	t.Run("Get channel members for select type attribute", func(t *testing.T) {
		query := "Attributes ->> '" + testPropertyC + "' = $1::text"
		members, err := ss.Attributes().GetChannelMembersToRemove(rctx, ch.Id, model.SubjectSearchOptions{
			Query: query,
			Args:  []any{testPropertyValueC1},
		})
		require.NoError(t, err, "couldn't get channel members to remove")
		require.Len(t, members, 2, "expected 2 channel member to remove")
	})

	// Regression test: a native-attribute policy resolves against the Users
	// table (the query is joined to Users), and a member with no UserAttributeView
	// row who satisfies it must NOT be removed. Before the fix, native columns
	// failed to resolve (no Users join) and the "OR UserAttributeView.TargetID IS
	// NULL" clause removed attribute-less members outright.
	t.Run("native policy keeps members with no attribute row", func(t *testing.T) {
		extra := model.User{Email: MakeEmail(), Username: model.NewUsername()}
		_, err := ss.User().Save(rctx, &extra)
		require.NoError(t, err, "couldn't save attribute-less member")
		_, err = ss.Channel().SaveMember(rctx, &model.ChannelMember{
			ChannelId:   ch.Id,
			UserId:      extra.Id,
			NotifyProps: defaultNotifyProps,
		})
		require.NoError(t, err, "couldn't add attribute-less member")
		t.Cleanup(func() {
			require.NoError(t, ss.Channel().RemoveMember(rctx, ch.Id, extra.Id), "couldn't remove attribute-less member")
			require.NoError(t, ss.User().PermanentDelete(rctx, extra.Id), "couldn't delete attribute-less member")
		})

		require.NoError(t, ss.Attributes().RefreshAttributes(), "couldn't refresh attributes")

		// Native-style predicate satisfied by every active user, including the
		// attribute-less member.
		members, err := ss.Attributes().GetChannelMembersToRemove(rctx, ch.Id, model.SubjectSearchOptions{
			Query: "Users.DeleteAt = $1::bigint",
			Args:  []any{int64(0)},
		})
		require.NoError(t, err, "native removal query must not error")
		require.Empty(t, members, "members satisfying a native policy must not be removed, even without an attribute row")
	})

	t.Run("user attributes from other groups don't get a qualifying member removed", func(t *testing.T) {
		addOtherGroupUserValue(t, ss, users[0].Id)

		members, err := ss.Attributes().GetChannelMembersToRemove(rctx, ch.Id, model.SubjectSearchOptions{
			Query: "Attributes ->> '" + testPropertyA + "' = $1::text",
			Args:  []any{testPropertyValueA1},
		})
		require.NoError(t, err)
		require.Len(t, members, 1)
		require.Equal(t, users[1].Id, members[0].UserId)
	})
}

func testAttributesStoreGetTeamMembersToRemove(t *testing.T, rctx request.CTX, ss store.Store, s SqlStore) {
	users, _, cleanup := createTestUsers(t, rctx, ss)
	t.Cleanup(cleanup)
	require.Len(t, users, 3, "expected 3 users")

	err := ss.Attributes().RefreshAttributes()
	require.NoError(t, err, "couldn't refresh attributes")

	// Use a fresh team so membership is exactly the three users below,
	// independent of createTestUsers seeding members into testTeamID.
	teamID := model.NewId()
	for _, u := range users {
		_, nErr := ss.Team().SaveMember(rctx, &model.TeamMember{TeamId: teamID, UserId: u.Id}, 1000)
		require.NoError(t, nErr, "couldn't save team member")
	}
	t.Cleanup(func() {
		for _, u := range users {
			dErr := ss.Team().RemoveMember(rctx, teamID, u.Id)
			require.NoError(t, dErr, "couldn't delete team member")
		}
	})

	t.Run("Get team members to remove single attribute", func(t *testing.T) {
		query := "Attributes ->> '" + testPropertyA + "' = $1::text"
		members, err := ss.Attributes().GetTeamMembersToRemove(rctx, teamID, model.SubjectSearchOptions{
			Query: query,
			Args:  []any{testPropertyValueA1},
		})
		require.NoError(t, err, "couldn't get team members to remove")
		require.Len(t, members, 1, "expected 1 team member to remove")
	})

	t.Run("Get team members to remove multiple attribute", func(t *testing.T) {
		query := "Attributes ->> '" + testPropertyA + "' = $1::text AND Attributes ->> '" + testPropertyB + "' = $2::text"
		members, err := ss.Attributes().GetTeamMembersToRemove(rctx, teamID, model.SubjectSearchOptions{
			Query: query,
			Args:  []any{testPropertyValueA1, testPropertyValueB1},
		})
		require.NoError(t, err, "couldn't get team members to remove")
		require.Len(t, members, 2, "expected 2 team members to remove")
	})

	t.Run("Get team members to remove with empty query", func(t *testing.T) {
		members, err := ss.Attributes().GetTeamMembersToRemove(rctx, teamID, model.SubjectSearchOptions{
			Query: "",
		})
		require.NoError(t, err, "couldn't get team members to remove")
		require.Len(t, members, 3, "expected all 3 team members to remove")
	})

	t.Run("Get team members to remove honors limit and cursor", func(t *testing.T) {
		first, err := ss.Attributes().GetTeamMembersToRemove(rctx, teamID, model.SubjectSearchOptions{
			Limit: 1,
		})
		require.NoError(t, err, "couldn't get team members to remove")
		require.Len(t, first, 1, "expected the limit to cap results at 1")

		second, err := ss.Attributes().GetTeamMembersToRemove(rctx, teamID, model.SubjectSearchOptions{
			Limit: 10,
			Cursor: model.SubjectCursor{
				TargetID: first[0].UserId,
			},
		})
		require.NoError(t, err, "couldn't get team members to remove")
		require.Len(t, second, 2, "expected the remaining 2 members after the cursor")
		for _, m := range second {
			require.Greater(t, m.UserId, first[0].UserId, "cursor must exclude already-seen members")
		}
	})

	t.Run("Get team members to remove excludes soft-deleted members", func(t *testing.T) {
		// TeamMembers are soft-deleted, so a former member keeps a row with
		// DeleteAt != 0. Such rows must never be returned as removal candidates.
		removed := users[0]
		require.NoError(t, ss.Team().RemoveMember(rctx, teamID, removed.Id), "couldn't soft-delete team member")
		t.Cleanup(func() {
			_, nErr := ss.Team().SaveMember(rctx, &model.TeamMember{TeamId: teamID, UserId: removed.Id}, 1000)
			require.NoError(t, nErr, "couldn't restore team member")
		})

		members, err := ss.Attributes().GetTeamMembersToRemove(rctx, teamID, model.SubjectSearchOptions{})
		require.NoError(t, err, "couldn't get team members to remove")
		require.Len(t, members, 2, "soft-deleted member must be excluded")
		for _, m := range members {
			require.NotEqual(t, removed.Id, m.UserId, "soft-deleted member must not appear")
		}
	})

	// Regression test: a native-attribute policy resolves against the Users
	// table (the query is joined to Users), and a member with no UserAttributeView
	// row who satisfies it must NOT be removed. Before the fix, native columns
	// failed to resolve (no Users join) and the "OR UserAttributeView.TargetID IS
	// NULL" clause removed attribute-less members outright.
	t.Run("native policy keeps members with no attribute row", func(t *testing.T) {
		extra := model.User{Email: MakeEmail(), Username: model.NewUsername()}
		_, err := ss.User().Save(rctx, &extra)
		require.NoError(t, err, "couldn't save attribute-less member")
		_, nErr := ss.Team().SaveMember(rctx, &model.TeamMember{TeamId: teamID, UserId: extra.Id}, 1000)
		require.NoError(t, nErr, "couldn't add attribute-less member")
		t.Cleanup(func() {
			require.NoError(t, ss.Team().RemoveMember(rctx, teamID, extra.Id), "couldn't remove attribute-less member")
			require.NoError(t, ss.User().PermanentDelete(rctx, extra.Id), "couldn't delete attribute-less member")
		})

		require.NoError(t, ss.Attributes().RefreshAttributes(), "couldn't refresh attributes")

		// Native-style predicate satisfied by every active user, including the
		// attribute-less member.
		members, err := ss.Attributes().GetTeamMembersToRemove(rctx, teamID, model.SubjectSearchOptions{
			Query: "Users.DeleteAt = $1::bigint",
			Args:  []any{int64(0)},
		})
		require.NoError(t, err, "native removal query must not error")
		require.Empty(t, members, "members satisfying a native policy must not be removed, even without an attribute row")
	})

	t.Run("user attributes from other groups don't get a qualifying member removed", func(t *testing.T) {
		addOtherGroupUserValue(t, ss, users[0].Id)

		members, err := ss.Attributes().GetTeamMembersToRemove(rctx, teamID, model.SubjectSearchOptions{
			Query: "Attributes ->> '" + testPropertyA + "' = $1::text",
			Args:  []any{testPropertyValueA1},
		})
		require.NoError(t, err)
		require.Len(t, members, 1)
		require.Equal(t, users[1].Id, members[0].UserId)
	})
}

func testAttributesStoreSearchUsersBySubjectID(t *testing.T, rctx request.CTX, ss store.Store, s SqlStore) {
	users, _, cleanup := createTestUsers(t, rctx, ss)
	t.Cleanup(cleanup)
	require.Len(t, users, 3, "expected 3 users")

	err := ss.Attributes().RefreshAttributes()
	require.NoError(t, err, "couldn't refresh attributes")

	t.Run("Search users by specific SubjectID", func(t *testing.T) {
		// Test searching for the first user by their ID
		subjects, count, err := ss.Attributes().SearchUsers(rctx, model.SubjectSearchOptions{
			SubjectID: users[0].Id,
		})
		require.NoError(t, err, "couldn't search users by SubjectID")
		require.Len(t, subjects, 1, "expected 1 user")
		require.Equal(t, int64(1), count, "expected count 1")
		require.Equal(t, users[0].Id, subjects[0].Id, "expected the specific user")
	})

	t.Run("Search users by SubjectIDs with a term and an excluded channel counts without the exclusion", func(t *testing.T) {
		channel, err := ss.Channel().Save(rctx, &model.Channel{
			TeamId:      model.NewId(),
			DisplayName: "Excluded",
			Name:        "excluded-" + model.NewId(),
			Type:        model.ChannelTypeOpen,
		}, -1)
		require.NoError(t, err)
		_, err = ss.Channel().SaveMember(rctx, &model.ChannelMember{ChannelId: channel.Id, UserId: users[0].Id, NotifyProps: model.GetDefaultChannelNotifyProps()})
		require.NoError(t, err)

		ids := []string{users[0].Id, users[1].Id, users[2].Id}
		subjects, count, err := ss.Attributes().SearchUsers(rctx, model.SubjectSearchOptions{
			SubjectIDs:            ids,
			Term:                  users[0].Username,
			ExcludeChannelMembers: channel.Id,
		})
		require.NoError(t, err)
		require.Empty(t, subjects, "the only user matching the term is in the excluded channel")
		require.Equal(t, int64(1), count, "the count ignores the excluded channel")

		subjects, _, err = ss.Attributes().SearchUsers(rctx, model.SubjectSearchOptions{
			SubjectIDs:            ids,
			ExcludeChannelMembers: channel.Id,
			Cursor:                model.SubjectCursor{TargetID: users[1].Id},
		})
		require.NoError(t, err)
		var expected []string
		for _, id := range ids {
			if id != users[0].Id && id > users[1].Id {
				expected = append(expected, id)
			}
		}
		returned := make([]string, 0, len(subjects))
		for _, s := range subjects {
			returned = append(returned, s.Id)
		}
		require.ElementsMatch(t, expected, returned)
	})

	t.Run("Count users counts as search does, past the hydration chunk", func(t *testing.T) {
		ids := []string{users[0].Id, users[1].Id, users[2].Id}
		for range 1500 {
			ids = append(ids, model.NewId())
		}
		total, err := ss.Attributes().CountUsers(rctx, model.SubjectSearchOptions{SubjectIDs: ids})
		require.NoError(t, err)
		require.Equal(t, int64(3), total)

		_, want, err := ss.Attributes().SearchUsers(rctx, model.SubjectSearchOptions{SubjectIDs: ids[:3], Term: users[1].Username})
		require.NoError(t, err)
		total, err = ss.Attributes().CountUsers(rctx, model.SubjectSearchOptions{SubjectIDs: ids, Term: users[1].Username})
		require.NoError(t, err)
		require.Equal(t, want, total)
		require.Equal(t, int64(1), total)

		_, want, err = ss.Attributes().SearchUsers(rctx, model.SubjectSearchOptions{SubjectIDs: ids[:3], TeamID: testTeamID})
		require.NoError(t, err)
		total, err = ss.Attributes().CountUsers(rctx, model.SubjectSearchOptions{SubjectIDs: ids, TeamID: testTeamID})
		require.NoError(t, err)
		require.Equal(t, want, total)
		require.Positive(t, total)

		total, err = ss.Attributes().CountUsers(rctx, model.SubjectSearchOptions{SubjectIDs: ids, TeamID: model.NewId()})
		require.NoError(t, err)
		require.Zero(t, total)

		total, err = ss.Attributes().CountUsers(rctx, model.SubjectSearchOptions{})
		require.NoError(t, err)
		require.Zero(t, total)

		_, err = ss.Attributes().CountUsers(rctx, model.SubjectSearchOptions{SubjectIDs: ids, Query: "true"})
		require.Error(t, err)
	})

	t.Run("Count users excluding ids counts every other user", func(t *testing.T) {
		_, all, err := ss.Attributes().SearchUsers(rctx, model.SubjectSearchOptions{TeamID: testTeamID})
		require.NoError(t, err)
		require.Positive(t, all)
		total, err := ss.Attributes().CountUsers(rctx, model.SubjectSearchOptions{TeamID: testTeamID, ExcludeSubjectIDs: true})
		require.NoError(t, err)
		require.Equal(t, all, total, "excluding no one counts everyone the filters pass")

		ids := []string{users[0].Id, users[1].Id, users[2].Id, model.NewId()}
		_, named, err := ss.Attributes().SearchUsers(rctx, model.SubjectSearchOptions{SubjectIDs: ids, TeamID: testTeamID})
		require.NoError(t, err)
		total, err = ss.Attributes().CountUsers(rctx, model.SubjectSearchOptions{SubjectIDs: ids, TeamID: testTeamID, ExcludeSubjectIDs: true})
		require.NoError(t, err)
		require.Equal(t, all-named, total)

		_, _, err = ss.Attributes().SearchUsers(rctx, model.SubjectSearchOptions{SubjectIDs: ids, ExcludeSubjectIDs: true})
		require.Error(t, err, "search must not read an exclusion list as the users to return")
	})

	t.Run("Search users by non-existent SubjectID", func(t *testing.T) {
		// Test with a non-existent user ID
		nonExistentID := model.NewId()
		subjects, count, err := ss.Attributes().SearchUsers(rctx, model.SubjectSearchOptions{
			SubjectID: nonExistentID,
		})
		require.NoError(t, err, "couldn't search users by non-existent SubjectID")
		require.Len(t, subjects, 0, "expected 0 users for non-existent ID")
		require.Equal(t, int64(0), count, "expected count 0 for non-existent ID")
	})

	t.Run("Search users by SubjectID with query filter", func(t *testing.T) {
		// Test combining SubjectID with a query filter
		subjects, count, err := ss.Attributes().SearchUsers(rctx, model.SubjectSearchOptions{
			SubjectID: users[0].Id,
			Query:     "Attributes ->> '" + testPropertyA + "' = $1::text",
			Args:      []any{testPropertyValueA1},
		})
		require.NoError(t, err, "couldn't search users by SubjectID with query")
		require.Len(t, subjects, 1, "expected 1 user matching both SubjectID and query")
		require.Equal(t, int64(1), count, "expected count 1")
		require.Equal(t, users[0].Id, subjects[0].Id, "expected the specific user")
	})

	t.Run("Search users by SubjectID with non-matching query filter", func(t *testing.T) {
		// Test SubjectID with a query that doesn't match that user
		subjects, count, err := ss.Attributes().SearchUsers(rctx, model.SubjectSearchOptions{
			SubjectID: users[0].Id,
			Query:     "Attributes ->> '" + testPropertyA + "' = $1::text",
			Args:      []any{"non_matching_value"},
		})
		require.NoError(t, err, "couldn't search users by SubjectID with non-matching query")
		require.Len(t, subjects, 0, "expected 0 users when query doesn't match SubjectID")
		require.Equal(t, int64(0), count, "expected count 0")
	})

	// Regression test: a top-level OR in the CEL-derived query (e.g. produced
	// by "has any of [a, b]") used to bleed past the AND-joined SubjectID
	// clause because of SQL operator precedence (AND binds tighter than OR).
	// The expression must be wrapped in parentheses before it is added to
	// the WHERE clause; otherwise the SubjectID filter is silently bypassed
	// for the left-hand side of the OR. See ValidateExpressionAgainstRequester
	// callers (channel-admin "Test access rule" self-exclusion check).
	t.Run("Search users by SubjectID with top-level OR query does not bypass SubjectID filter", func(t *testing.T) {
		// users[0] (u1) has property_a = value_a1
		// users[1] (u2) has property_a = value_a2
		// users[2] (u3) has property_a = value_a1
		// The OR query matches all three; SubjectID must restrict the
		// result to a single user.
		query := "Attributes ->> '" + testPropertyA + "' = $1::text OR Attributes ->> '" + testPropertyA + "' = $2::text"

		for _, u := range users {
			subjects, count, err := ss.Attributes().SearchUsers(rctx, model.SubjectSearchOptions{
				Query:     query,
				Args:      []any{testPropertyValueA1, testPropertyValueA2},
				SubjectID: u.Id,
				Limit:     1,
			})
			require.NoError(t, err, "couldn't search users by SubjectID with top-level OR query")
			require.Len(t, subjects, 1, "expected exactly the requested SubjectID to be returned (subject_id=%s)", u.Id)
			require.Equal(t, u.Id, subjects[0].Id, "expected SubjectID filter to be honored despite top-level OR (subject_id=%s)", u.Id)
			require.Equal(t, int64(1), count, "expected count 1 when filtering by SubjectID with top-level OR query (subject_id=%s)", u.Id)
		}
	})

	// Regression test: same root cause as the SubjectID test above, but for
	// the implicit Users.DeleteAt = 0 filter. A top-level OR in the
	// CEL-derived query must not bleed past the AND-joined DeleteAt clause
	// and surface soft-deleted users.
	t.Run("Search users with top-level OR query does not surface soft-deleted users", func(t *testing.T) {
		// Soft-delete users[0]; revert at end of subtest.
		u := users[0]
		originalDeleteAt := u.DeleteAt
		u.DeleteAt = model.GetMillis()
		_, err := ss.User().Update(rctx, u, true)
		require.NoError(t, err, "couldn't soft-delete user")
		t.Cleanup(func() {
			u.DeleteAt = originalDeleteAt
			_, cErr := ss.User().Update(rctx, u, true)
			require.NoError(t, cErr, "couldn't restore user")
		})

		// users[0] (soft-deleted) and users[2] both have property_a = value_a1.
		// users[1] has property_a = value_a2. The OR query matches all three.
		// AllowInactive defaults to false, so users[0] must be excluded.
		query := "Attributes ->> '" + testPropertyA + "' = $1::text OR Attributes ->> '" + testPropertyA + "' = $2::text"
		subjects, count, err := ss.Attributes().SearchUsers(rctx, model.SubjectSearchOptions{
			Query: query,
			Args:  []any{testPropertyValueA1, testPropertyValueA2},
		})
		require.NoError(t, err, "couldn't search users with top-level OR query")
		require.Len(t, subjects, 2, "expected 2 active users (soft-deleted users[0] excluded)")
		require.Equal(t, int64(2), count, "expected count 2 active users")
		for _, s := range subjects {
			require.NotEqual(t, u.Id, s.Id, "soft-deleted user must not be surfaced by top-level OR query")
		}
	})
}

// requireProjectionMatchesViews checks GetSubjects against the 000246 materialized views for every
// target of the group, which must have been refreshed after the last write.
func requireProjectionMatchesViews(t *testing.T, rctx request.CTX, ss store.Store, s SqlStore, groupID string) {
	t.Helper()
	for objectType, view := range map[string]string{
		model.PropertyFieldObjectTypeUser:    "UserAttributeView",
		model.PropertyFieldObjectTypeChannel: "ChannelAttributeView",
	} {
		var rows []struct {
			TargetID   string
			Attributes []byte
		}
		require.NoError(t, s.GetMaster().Select(&rows, "SELECT TargetID, Attributes FROM "+view+" WHERE GroupID = $1 ORDER BY TargetID", groupID))
		want := make(map[string]map[string]any, len(rows))
		ids := make([]string, 0, len(rows))
		for _, row := range rows {
			var attrs map[string]any
			require.NoError(t, json.Unmarshal(row.Attributes, &attrs))
			// The views project a cleared value as null, "" or []; the projection leaves it out.
			for name, value := range attrs {
				if list, isList := value.([]any); value == nil || value == "" || isList && len(list) == 0 {
					delete(attrs, name)
				}
			}
			if len(attrs) == 0 {
				continue
			}
			want[row.TargetID] = attrs
			ids = append(ids, row.TargetID)
		}

		var all []*model.Subject
		for after, first := "", true; first || after != ""; first = false {
			page, next, err := ss.Attributes().GetSubjects(rctx, groupID, objectType, model.SubjectListOptions{AfterID: after, Limit: 2})
			require.NoError(t, err)
			all = append(all, page...)
			after = next
		}
		got := make(map[string]map[string]any, len(all))
		for _, subject := range all {
			got[subject.ID] = roundTrip(t, subject.Attributes)
		}
		require.Equal(t, want, got, view)

		if len(ids) > 0 {
			byID, _, err := ss.Attributes().GetSubjects(rctx, groupID, objectType, model.SubjectListOptions{IDs: append(ids, model.NewId())})
			require.NoError(t, err)
			require.Len(t, byID, len(ids), "an id with no attributes is omitted")
		}
	}
}

func roundTrip(t *testing.T, attrs map[string]any) map[string]any {
	t.Helper()
	raw, err := json.Marshal(attrs)
	require.NoError(t, err)
	var out map[string]any
	require.NoError(t, json.Unmarshal(raw, &out))
	return out
}

func testAttributesStoreGetAttributeChangesSince(t *testing.T, rctx request.CTX, ss store.Store) {
	group, err := ss.PropertyGroup().Register(&model.PropertyGroup{Name: model.NewId(), Version: model.PropertyGroupVersionV1})
	require.NoError(t, err)
	field, err := ss.PropertyField().Create(&model.PropertyField{
		GroupID:    group.ID,
		Name:       "f_" + model.NewId(),
		Type:       model.PropertyFieldTypeSelect,
		ObjectType: model.PropertyFieldObjectTypeUser,
		TargetType: string(model.PropertyFieldTargetLevelSystem),
		Attrs:      map[string]any{"options": []any{map[string]any{"id": model.NewId(), "name": "o"}}},
	})
	require.NoError(t, err)
	t.Cleanup(func() { _ = ss.PropertyField().Delete(group.ID, field.ID) })

	time.Sleep(2 * time.Millisecond)
	since := model.GetMillis()
	changes, err := ss.Attributes().GetAttributeChangesSince(rctx, group.ID, model.PropertyFieldObjectTypeUser, since)
	require.NoError(t, err)
	require.False(t, changes.All)
	require.Empty(t, changes.TargetIDs)

	target := model.NewId()
	value, err := ss.PropertyValue().Create(&model.PropertyValue{
		TargetID: target, TargetType: model.PropertyFieldObjectTypeUser, GroupID: group.ID, FieldID: field.ID, Value: json.RawMessage(`"x"`),
	})
	require.NoError(t, err)

	changes, err = ss.Attributes().GetAttributeChangesSince(rctx, group.ID, model.PropertyFieldObjectTypeUser, since)
	require.NoError(t, err)
	require.False(t, changes.All)
	require.Equal(t, []string{target}, changes.TargetIDs)

	channelChanges, err := ss.Attributes().GetAttributeChangesSince(rctx, group.ID, model.PropertyFieldObjectTypeChannel, since)
	require.NoError(t, err)
	require.Empty(t, channelChanges.TargetIDs, "a user value is not a channel change")

	time.Sleep(2 * time.Millisecond)
	afterWrite := model.GetMillis()
	require.NoError(t, ss.PropertyValue().Delete(group.ID, value.ID))
	changes, err = ss.Attributes().GetAttributeChangesSince(rctx, group.ID, model.PropertyFieldObjectTypeUser, afterWrite)
	require.NoError(t, err)
	require.Equal(t, []string{target}, changes.TargetIDs, "a delete is a change")

	cleared := model.NewId()
	_, err = ss.PropertyValue().Create(&model.PropertyValue{
		TargetID: cleared, TargetType: model.PropertyFieldObjectTypeUser, GroupID: group.ID, FieldID: field.ID, Value: json.RawMessage(`"x"`),
	})
	require.NoError(t, err)
	time.Sleep(2 * time.Millisecond)
	beforeClear := model.GetMillis()
	require.NoError(t, ss.PropertyValue().DeleteForTarget(group.ID, model.PropertyFieldObjectTypeUser, cleared))
	changes, err = ss.Attributes().GetAttributeChangesSince(rctx, group.ID, model.PropertyFieldObjectTypeUser, beforeClear)
	require.NoError(t, err)
	require.Equal(t, []string{cleared}, changes.TargetIDs, "deleting a target's values is a change")

	time.Sleep(2 * time.Millisecond)
	beforeSchema := model.GetMillis()
	current, err := ss.PropertyField().Get(rctx, group.ID, field.ID)
	require.NoError(t, err)
	require.NoError(t, ss.PropertyField().DeleteOptions(group.ID, field.ID, current.UpdateAt, []string{current.Attrs["options"].([]any)[0].(map[string]any)["id"].(string)}))
	changes, err = ss.Attributes().GetAttributeChangesSince(rctx, group.ID, model.PropertyFieldObjectTypeUser, beforeSchema)
	require.NoError(t, err)
	require.True(t, changes.All, "an option change can change every target")
}

func testAttributesStoreGetUserNatives(t *testing.T, rctx request.CTX, ss store.Store) {
	user, err := ss.User().Save(rctx, &model.User{Email: MakeEmail(), Username: model.NewUsername()})
	require.NoError(t, err)
	botUser, err := ss.User().Save(rctx, &model.User{Email: MakeEmail(), Username: model.NewUsername()})
	require.NoError(t, err)
	_, err = ss.Bot().Save(&model.Bot{UserId: botUser.Id, Username: botUser.Username, OwnerId: user.Id})
	require.NoError(t, err)
	t.Cleanup(func() {
		_ = ss.Bot().PermanentDelete(botUser.Id)
		_ = ss.User().PermanentDelete(rctx, botUser.Id)
		_ = ss.User().PermanentDelete(rctx, user.Id)
	})

	natives, err := ss.Attributes().GetUserNatives(rctx, model.UserNativesOptions{IDs: []string{user.Id, botUser.Id, model.NewId()}})
	require.NoError(t, err)
	require.Len(t, natives, 2)
	byID := map[string]*model.UserNatives{}
	for _, n := range natives {
		byID[n.ID] = n
	}
	require.Equal(t, user.Email, byID[user.Id].Email)
	require.False(t, byID[user.Id].IsBot)
	require.True(t, byID[botUser.Id].IsBot)

	empty, err := ss.Attributes().GetUserNatives(rctx, model.UserNativesOptions{IDs: []string{}})
	require.NoError(t, err)
	require.Empty(t, empty)

	recent, err := ss.Attributes().GetUserNatives(rctx, model.UserNativesOptions{UpdatedSince: user.UpdateAt})
	require.NoError(t, err)
	require.True(t, slices.ContainsFunc(recent, func(n *model.UserNatives) bool { return n.ID == user.Id }))

	var paged []string
	for after := ""; ; {
		page, err := ss.Attributes().GetUserNatives(rctx, model.UserNativesOptions{AfterID: after, Limit: 3})
		require.NoError(t, err)
		if len(page) == 0 {
			break
		}
		for _, n := range page {
			paged = append(paged, n.ID)
		}
		after = page[len(page)-1].ID
	}
	require.True(t, slices.IsSorted(paged))
	require.Contains(t, paged, user.Id)
	require.Contains(t, paged, botUser.Id)
}

func testAttributesStoreMembersPages(t *testing.T, rctx request.CTX, ss store.Store) {
	team, err := ss.Team().Save(&model.Team{DisplayName: "t", Name: NewTestID(), Type: model.TeamOpen})
	require.NoError(t, err)
	channel, err := ss.Channel().Save(rctx, &model.Channel{TeamId: team.Id, DisplayName: "c", Name: NewTestID(), Type: model.ChannelTypeOpen}, -1)
	require.NoError(t, err)

	var userIDs []string
	for range 5 {
		var u *model.User
		u, err = ss.User().Save(rctx, &model.User{Email: MakeEmail(), Username: model.NewUsername()})
		require.NoError(t, err)
		userIDs = append(userIDs, u.Id)
		_, err = ss.Team().SaveMember(rctx, &model.TeamMember{TeamId: team.Id, UserId: u.Id}, -1)
		require.NoError(t, err)
		_, err = ss.Channel().SaveMember(rctx, &model.ChannelMember{ChannelId: channel.Id, UserId: u.Id, NotifyProps: model.GetDefaultChannelNotifyProps()})
		require.NoError(t, err)
	}
	slices.Sort(userIDs)
	left, err := ss.Team().GetMember(rctx, team.Id, userIDs[0])
	require.NoError(t, err)
	left.DeleteAt = model.GetMillis()
	_, err = ss.Team().UpdateMember(rctx, left)
	require.NoError(t, err)

	var channelMembers []string
	for after := ""; ; {
		page, err := ss.Attributes().GetChannelMembersPage(rctx, channel.Id, after, 2)
		require.NoError(t, err)
		require.LessOrEqual(t, len(page), 2)
		if len(page) == 0 {
			break
		}
		for _, m := range page {
			channelMembers = append(channelMembers, m.UserId)
		}
		after = page[len(page)-1].UserId
	}
	require.Equal(t, userIDs, channelMembers)

	var teamMembers []string
	for after := ""; ; {
		page, err := ss.Attributes().GetTeamMembersPage(rctx, team.Id, after, 2)
		require.NoError(t, err)
		if len(page) == 0 {
			break
		}
		for _, m := range page {
			teamMembers = append(teamMembers, m.UserId)
		}
		after = page[len(page)-1].UserId
	}
	require.Equal(t, userIDs[1:], teamMembers, "a member who left the team is not paged")
}
