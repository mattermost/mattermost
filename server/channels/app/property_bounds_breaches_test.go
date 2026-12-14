// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package app

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/mattermost/mattermost/server/public/model"
)

func TestSessionReadsContainedPostValues(t *testing.T) {
	mainHelper.Parallel(t)
	th := Setup(t).InitBasic(t)

	group, appErr := th.App.RegisterPropertyGroup(th.Context, &model.PropertyGroup{Name: "test_" + model.NewId(), Version: model.PropertyGroupVersionV3})
	require.Nil(t, appErr)
	ss := th.App.Srv().Store()
	channel := th.BasicChannel

	member := th.BasicUser2
	th.AddUserToChannel(t, member, channel)
	_, err := ss.Post().Save(th.Context, &model.Post{ChannelId: channel.Id, UserId: member.Id, Message: "authored by the member"})
	require.NoError(t, err)

	admin := th.CreateUser(t)
	th.LinkUserToTeam(t, admin, th.BasicTeam)
	th.AddUserToChannel(t, admin, channel)
	_, appErr = th.App.UpdateChannelMemberRoles(th.Context, channel.Id, admin.Id, "channel_user channel_admin")
	require.Nil(t, appErr)

	exempt := th.CreateUser(t)
	th.LinkUserToTeam(t, exempt, th.BasicTeam)
	th.AddUserToChannel(t, exempt, channel)

	// setup creates a template, a channel field linked to it, and a post field linked to it whose
	// parent rule reads the channel field, and returns the channel field. Masking, on the template,
	// applies to both linked fields, as on a real template.
	setup := func(t *testing.T, postRead model.PermissionLevel, grants []model.Grant, masking *model.Masking) *model.PropertyField {
		t.Helper()
		perms := func(valueRead model.PermissionLevel) *model.Permissions {
			return &model.Permissions{Restrictions: &model.Restrictions{
				Value:  model.ReadWrite{Read: valueRead, Write: model.PermissionLevelSysadmin},
				Option: model.ReadWrite{Read: model.PermissionLevelEveryone, Write: model.PermissionLevelSysadmin},
				Field:  model.WriteOnly{Write: model.PermissionLevelSysadmin},
			}}
		}
		create := func(f *model.PropertyField) *model.PropertyField {
			f.GroupID = group.ID
			f.TargetType = string(model.PropertyFieldTargetLevelSystem)
			f.Type = model.PropertyFieldTypeRank
			f.Name = f.ObjectType + " " + model.NewId()
			created, err := ss.PropertyField().Create(f)
			require.NoError(t, err)
			return created
		}
		templatePerms := perms(model.PermissionLevelEveryone)
		templatePerms.Masking = masking
		template := create(&model.PropertyField{
			ObjectType: model.PropertyFieldObjectTypeTemplate,
			Attrs: model.StringInterface{model.PropertyFieldAttributeOptions: []any{
				map[string]any{"id": "optlow", "name": "LOW", "rank": 1},
				map[string]any{"id": "opthigh", "name": "HIGH", "rank": 2},
			}},
			Permissions: templatePerms,
		})
		postPerms := perms(postRead)
		postPerms.Grants = grants
		create(&model.PropertyField{
			ObjectType:    model.PropertyFieldObjectTypePost,
			LinkedFieldID: &template.ID,
			Bounds:        model.PropertyBounds{{Operator: model.PropertyBoundsOperatorAtOrBelow, Reference: model.PropertyBoundsReferenceParent}},
			Permissions:   postPerms,
		})
		return create(&model.PropertyField{ObjectType: model.PropertyFieldObjectTypeChannel, LinkedFieldID: &template.ID, Permissions: perms(model.PermissionLevelEveryone)})
	}
	masking := &model.Masking{Except: []model.Identity{{Type: model.PropertyOwnerTypeUser, ID: exempt.Id}}}
	memberGrant := []model.Grant{{Identity: model.Identity{Type: model.PropertyOwnerTypeUser, ID: member.Id}, Allow: []string{model.PropertyActionValueRead}}}

	for name, tc := range map[string]struct {
		postRead model.PermissionLevel
		grants   []model.Grant
		masking  *model.Masking
		caller   *model.User
		want     bool
	}{
		"member tier admits a member":                            {model.PermissionLevelMember, nil, nil, member, true},
		"member tier, masked for the caller":                     {model.PermissionLevelMember, nil, masking, member, false},
		"member tier, masked but the caller is exempt":           {model.PermissionLevelMember, nil, masking, exempt, true},
		"admin tier admits a channel admin":                      {model.PermissionLevelAdmin, nil, nil, admin, true},
		"admin tier refuses a plain member":                      {model.PermissionLevelAdmin, nil, nil, member, false},
		"creator tier refuses an author who isn't channel admin": {model.PermissionLevelCreator, nil, nil, member, false},
		"sysadmin tier refuses a member":                         {model.PermissionLevelSysadmin, nil, nil, member, false},
		"sysadmin tier with a value.read grant to the member":    {model.PermissionLevelSysadmin, memberGrant, nil, member, true},
	} {
		t.Run(name, func(t *testing.T) {
			channelField := setup(t, tc.postRead, tc.grants, tc.masking)
			session := model.Session{UserId: tc.caller.Id, Roles: tc.caller.GetRawRoles()}
			got, err := th.App.SessionReadsContainedPostValues(th.Context, session, channelField, channel.Id)
			require.NoError(t, err)
			assert.Equal(t, tc.want, got)
		})
	}
}
