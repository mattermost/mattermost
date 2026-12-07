// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package app

import (
	"net/http"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/mattermost/mattermost/server/public/model"
)

func TestUpdateChannelMemberRolesCommenter(t *testing.T) {
	mainHelper.Parallel(t)
	th := SetupConfig(t, func(cfg *model.Config) {
		cfg.FeatureFlags.ReadOnlyChannelMembers = true
	}).InitBasic(t)

	newMember := func(t *testing.T, guest bool) *model.User {
		t.Helper()
		user := th.CreateUserOrGuest(t, guest)
		th.LinkUserToTeam(t, user, th.BasicTeam)
		th.AddUserToChannel(t, user, th.BasicChannel)
		return user
	}

	t.Run("user and commenter tokens", func(t *testing.T) {
		user := newMember(t, false)

		member, appErr := th.App.UpdateChannelMemberRoles(th.Context, th.BasicChannel.Id, user.Id, "channel_user channel_commenter")
		require.Nil(t, appErr)
		assert.Equal(t, model.ChannelMemberRestrictionCommenter, member.SchemeRestriction)
		assert.True(t, member.SchemeUser)
		assert.False(t, member.SchemeAdmin)
		assert.Equal(t, model.ChannelCommenterRoleId, member.Roles)
		assert.Empty(t, member.ExplicitRoles)

		stored, appErr := th.App.GetChannelMember(th.Context, th.BasicChannel.Id, user.Id)
		require.Nil(t, appErr)
		assert.NotContains(t, strings.Fields(stored.ExplicitRoles), model.ChannelCommenterRoleId)
		assert.Equal(t, model.ChannelCommenterRoleId, stored.Roles)
	})

	t.Run("commenter token alone keeps the member a user", func(t *testing.T) {
		user := newMember(t, false)

		member, appErr := th.App.UpdateChannelMemberRoles(th.Context, th.BasicChannel.Id, user.Id, "channel_commenter")
		require.Nil(t, appErr)
		assert.Equal(t, model.ChannelMemberRestrictionCommenter, member.SchemeRestriction)
		assert.True(t, member.SchemeUser)
		assert.Equal(t, model.ChannelCommenterRoleId, member.Roles)
	})

	t.Run("commenter with other explicit roles", func(t *testing.T) {
		user := newMember(t, false)
		roleName := "custom" + model.NewId()
		_, appErr := th.App.CreateRole(&model.Role{Name: roleName, DisplayName: roleName, Description: roleName})
		require.Nil(t, appErr)

		member, appErr := th.App.UpdateChannelMemberRoles(th.Context, th.BasicChannel.Id, user.Id, "channel_commenter "+roleName)
		require.Nil(t, appErr)
		assert.Equal(t, model.ChannelMemberRestrictionCommenter, member.SchemeRestriction)
		assert.Equal(t, roleName, member.ExplicitRoles)
		assert.ElementsMatch(t, []string{model.ChannelCommenterRoleId, roleName}, strings.Fields(member.Roles))
	})

	t.Run("commenter with admin is rejected", func(t *testing.T) {
		user := newMember(t, false)

		for _, roles := range []string{"channel_commenter channel_admin", "channel_user channel_admin channel_commenter"} {
			_, appErr := th.App.UpdateChannelMemberRoles(th.Context, th.BasicChannel.Id, user.Id, roles)
			require.NotNil(t, appErr)
			assert.Equal(t, "api.channel.update_channel_member_roles.read_only_and_admin.app_error", appErr.Id)
			assert.Equal(t, http.StatusBadRequest, appErr.StatusCode)
		}

		member, appErr := th.App.GetChannelMember(th.Context, th.BasicChannel.Id, user.Id)
		require.Nil(t, appErr)
		assert.Equal(t, model.ChannelMemberRestrictionNone, member.SchemeRestriction)
		assert.False(t, member.SchemeAdmin)
	})

	t.Run("commenter with read-only is rejected", func(t *testing.T) {
		user := newMember(t, false)

		for _, roles := range []string{"channel_commenter channel_read_only", "channel_read_only channel_commenter"} {
			_, appErr := th.App.UpdateChannelMemberRoles(th.Context, th.BasicChannel.Id, user.Id, roles)
			require.NotNil(t, appErr, roles)
			assert.Equal(t, "api.channel.update_channel_member_roles.multiple_restrictions.app_error", appErr.Id)
			assert.Equal(t, http.StatusBadRequest, appErr.StatusCode)
		}

		member, appErr := th.App.GetChannelMember(th.Context, th.BasicChannel.Id, user.Id)
		require.Nil(t, appErr)
		assert.Equal(t, model.ChannelMemberRestrictionNone, member.SchemeRestriction)
	})

	t.Run("switching between read-only and commenter", func(t *testing.T) {
		user := newMember(t, false)

		member, appErr := th.App.UpdateChannelMemberRoles(th.Context, th.BasicChannel.Id, user.Id, "channel_read_only")
		require.Nil(t, appErr)
		assert.Equal(t, model.ChannelMemberRestrictionReadOnly, member.SchemeRestriction)

		member, appErr = th.App.UpdateChannelMemberRoles(th.Context, th.BasicChannel.Id, user.Id, "channel_commenter")
		require.Nil(t, appErr)
		assert.Equal(t, model.ChannelMemberRestrictionCommenter, member.SchemeRestriction)
		assert.Equal(t, model.ChannelCommenterRoleId, member.Roles)
	})

	t.Run("omitting the token clears the commenter restriction", func(t *testing.T) {
		user := newMember(t, false)

		_, appErr := th.App.UpdateChannelMemberRoles(th.Context, th.BasicChannel.Id, user.Id, "channel_user channel_commenter")
		require.Nil(t, appErr)

		member, appErr := th.App.UpdateChannelMemberRoles(th.Context, th.BasicChannel.Id, user.Id, "channel_user")
		require.Nil(t, appErr)
		assert.Equal(t, model.ChannelMemberRestrictionNone, member.SchemeRestriction)
		assert.Equal(t, model.ChannelUserRoleId, member.Roles)
	})

	t.Run("promoting a commenter to admin clears the restriction", func(t *testing.T) {
		user := newMember(t, false)

		_, appErr := th.App.UpdateChannelMemberRoles(th.Context, th.BasicChannel.Id, user.Id, "channel_commenter")
		require.Nil(t, appErr)

		member, appErr := th.App.UpdateChannelMemberRoles(th.Context, th.BasicChannel.Id, user.Id, "channel_user channel_admin")
		require.Nil(t, appErr)
		assert.Equal(t, model.ChannelMemberRestrictionNone, member.SchemeRestriction)
		assert.True(t, member.SchemeAdmin)
		assert.NotContains(t, strings.Fields(member.Roles), model.ChannelCommenterRoleId)
	})

	t.Run("guest keeps the guest scheme", func(t *testing.T) {
		guest := newMember(t, true)

		member, appErr := th.App.UpdateChannelMemberRoles(th.Context, th.BasicChannel.Id, guest.Id, "channel_commenter")
		require.Nil(t, appErr)
		assert.Equal(t, model.ChannelMemberRestrictionCommenter, member.SchemeRestriction)
		assert.True(t, member.SchemeGuest)
		assert.False(t, member.SchemeUser)
		assert.Equal(t, model.ChannelCommenterRoleId, member.Roles)

		_, appErr = th.App.UpdateChannelMemberRoles(th.Context, th.BasicChannel.Id, guest.Id, "channel_user channel_commenter")
		require.NotNil(t, appErr)
		assert.Equal(t, "api.channel.update_channel_member_roles.changing_guest_role.app_error", appErr.Id)

		member, appErr = th.App.UpdateChannelMemberRoles(th.Context, th.BasicChannel.Id, guest.Id, "channel_guest")
		require.Nil(t, appErr)
		assert.Equal(t, model.ChannelMemberRestrictionNone, member.SchemeRestriction)
		assert.True(t, member.SchemeGuest)
	})

	t.Run("direct and group channels are rejected", func(t *testing.T) {
		dm, appErr := th.App.GetOrCreateDirectChannel(th.Context, th.BasicUser.Id, th.BasicUser2.Id)
		require.Nil(t, appErr)

		_, appErr = th.App.UpdateChannelMemberRoles(th.Context, dm.Id, th.BasicUser2.Id, "channel_user channel_commenter")
		require.NotNil(t, appErr)
		assert.Equal(t, "api.channel.update_channel_member_roles.read_only_direct.app_error", appErr.Id)
		assert.Equal(t, http.StatusBadRequest, appErr.StatusCode)
	})

	t.Run("bulk import path accepts the token without a base role", func(t *testing.T) {
		user := newMember(t, false)

		member, _, appErr := th.App.updateChannelMemberRolesInternal(th.Context, th.BasicChannel.Id, user.Id, "channel_commenter", true)
		require.Nil(t, appErr)
		assert.Equal(t, model.ChannelMemberRestrictionCommenter, member.SchemeRestriction)
		assert.True(t, member.SchemeUser)
	})
}

func TestUpdateChannelMemberRolesCommenterFeatureFlagOff(t *testing.T) {
	mainHelper.Parallel(t)
	th := Setup(t).InitBasic(t)
	require.False(t, th.App.Config().FeatureFlags.ReadOnlyChannelMembers)
	th.AddUserToChannel(t, th.BasicUser2, th.BasicChannel)

	_, appErr := th.App.UpdateChannelMemberRoles(th.Context, th.BasicChannel.Id, th.BasicUser2.Id, "channel_user channel_commenter")
	require.NotNil(t, appErr)
	assert.Equal(t, "api.channel.update_channel_member_roles.read_only_disabled.app_error", appErr.Id)
	assert.Equal(t, http.StatusForbidden, appErr.StatusCode)

	_, appErr = th.App.UpdateChannelMemberSchemeRoles(th.Context, th.BasicChannel.Id, th.BasicUser2.Id, &model.SchemeRoles{SchemeUser: true, SchemeRestriction: new(model.ChannelMemberRestrictionCommenter)})
	require.NotNil(t, appErr)
	assert.Equal(t, "api.channel.update_channel_member_roles.read_only_disabled.app_error", appErr.Id)
	assert.Equal(t, http.StatusForbidden, appErr.StatusCode)

	member, appErr := th.App.GetChannelMember(th.Context, th.BasicChannel.Id, th.BasicUser2.Id)
	require.Nil(t, appErr)
	assert.Equal(t, model.ChannelMemberRestrictionNone, member.SchemeRestriction)

	member.SchemeRestriction = model.ChannelMemberRestrictionCommenter
	_, appErr = th.App.updateChannelMember(th.Context, member)
	require.Nil(t, appErr)

	member, appErr = th.App.UpdateChannelMemberSchemeRoles(th.Context, th.BasicChannel.Id, th.BasicUser2.Id, &model.SchemeRoles{SchemeUser: true, SchemeRestriction: new(model.ChannelMemberRestrictionNone)})
	require.Nil(t, appErr)
	assert.Equal(t, model.ChannelMemberRestrictionNone, member.SchemeRestriction)
}

func TestUpdateChannelMemberSchemeRolesCommenter(t *testing.T) {
	mainHelper.Parallel(t)
	th := SetupConfig(t, func(cfg *model.Config) {
		cfg.FeatureFlags.ReadOnlyChannelMembers = true
	}).InitBasic(t)

	user := th.CreateUser(t)
	th.LinkUserToTeam(t, user, th.BasicTeam)
	th.AddUserToChannel(t, user, th.BasicChannel)
	guest := th.CreateGuest(t)
	th.LinkUserToTeam(t, guest, th.BasicTeam)
	th.AddUserToChannel(t, guest, th.BasicChannel)

	t.Run("a user becomes a commenter and keeps the user scheme", func(t *testing.T) {
		member, appErr := th.App.UpdateChannelMemberSchemeRoles(th.Context, th.BasicChannel.Id, user.Id, &model.SchemeRoles{SchemeUser: true, SchemeRestriction: new(model.ChannelMemberRestrictionCommenter)})
		require.Nil(t, appErr)
		assert.Equal(t, model.ChannelMemberRestrictionCommenter, member.SchemeRestriction)
		assert.True(t, member.SchemeUser)
		assert.False(t, member.SchemeAdmin)
		assert.Equal(t, model.ChannelCommenterRoleId, member.Roles)
		assert.Empty(t, member.ExplicitRoles)
	})

	t.Run("omitting the restriction keeps it", func(t *testing.T) {
		member, appErr := th.App.UpdateChannelMemberSchemeRoles(th.Context, th.BasicChannel.Id, user.Id, &model.SchemeRoles{SchemeUser: true})
		require.Nil(t, appErr)
		assert.Equal(t, model.ChannelMemberRestrictionCommenter, member.SchemeRestriction)
	})

	t.Run("a commenter can be made read-only and back", func(t *testing.T) {
		member, appErr := th.App.UpdateChannelMemberSchemeRoles(th.Context, th.BasicChannel.Id, user.Id, &model.SchemeRoles{SchemeUser: true, SchemeRestriction: new(model.ChannelMemberRestrictionReadOnly)})
		require.Nil(t, appErr)
		assert.Equal(t, model.ChannelReadOnlyRoleId, member.Roles)

		member, appErr = th.App.UpdateChannelMemberSchemeRoles(th.Context, th.BasicChannel.Id, user.Id, &model.SchemeRoles{SchemeUser: true, SchemeRestriction: new(model.ChannelMemberRestrictionCommenter)})
		require.Nil(t, appErr)
		assert.Equal(t, model.ChannelCommenterRoleId, member.Roles)
	})

	t.Run("a commenter cannot also be an admin", func(t *testing.T) {
		_, appErr := th.App.UpdateChannelMemberSchemeRoles(th.Context, th.BasicChannel.Id, user.Id, &model.SchemeRoles{SchemeUser: true, SchemeAdmin: true, SchemeRestriction: new(model.ChannelMemberRestrictionCommenter)})
		require.NotNil(t, appErr)
		assert.Equal(t, "api.channel.update_channel_member_roles.read_only_and_admin.app_error", appErr.Id)
		assert.Equal(t, http.StatusBadRequest, appErr.StatusCode)
	})

	t.Run("an unknown restriction is rejected", func(t *testing.T) {
		_, appErr := th.App.UpdateChannelMemberSchemeRoles(th.Context, th.BasicChannel.Id, user.Id, &model.SchemeRoles{SchemeUser: true, SchemeRestriction: new("Commenter")})
		require.NotNil(t, appErr)
		assert.Equal(t, "api.channel.update_channel_member_roles.restriction_invalid.app_error", appErr.Id)
	})

	t.Run("promoting a commenter to admin clears the restriction", func(t *testing.T) {
		member, promoted, err := th.App.updateChannelMemberSchemeRoles(th.Context, th.BasicChannel.Id, user.Id, &model.SchemeRoles{SchemeUser: true, SchemeAdmin: true})
		require.NoError(t, err)
		assert.True(t, promoted)
		assert.Equal(t, model.ChannelMemberRestrictionNone, member.SchemeRestriction)
		assert.True(t, member.SchemeAdmin)
	})

	t.Run("a guest can change only the restriction", func(t *testing.T) {
		member, appErr := th.App.UpdateChannelMemberSchemeRoles(th.Context, th.BasicChannel.Id, guest.Id, &model.SchemeRoles{SchemeRestriction: new(model.ChannelMemberRestrictionCommenter)})
		require.Nil(t, appErr)
		assert.True(t, member.SchemeGuest)
		assert.Equal(t, model.ChannelMemberRestrictionCommenter, member.SchemeRestriction)
		assert.Equal(t, model.ChannelCommenterRoleId, member.Roles)

		_, appErr = th.App.UpdateChannelMemberSchemeRoles(th.Context, th.BasicChannel.Id, guest.Id, &model.SchemeRoles{SchemeUser: true, SchemeRestriction: new(model.ChannelMemberRestrictionCommenter)})
		require.NotNil(t, appErr)
		assert.Equal(t, "api.channel.update_channel_member_roles.guest.app_error", appErr.Id)

		member, appErr = th.App.UpdateChannelMemberSchemeRoles(th.Context, th.BasicChannel.Id, guest.Id, &model.SchemeRoles{SchemeRestriction: new(model.ChannelMemberRestrictionNone)})
		require.Nil(t, appErr)
		assert.Equal(t, model.ChannelGuestRoleId, member.Roles)
	})

	t.Run("direct messages are rejected", func(t *testing.T) {
		dm, appErr := th.App.GetOrCreateDirectChannel(th.Context, th.BasicUser.Id, th.BasicUser2.Id)
		require.Nil(t, appErr)

		_, appErr = th.App.UpdateChannelMemberSchemeRoles(th.Context, dm.Id, th.BasicUser2.Id, &model.SchemeRoles{SchemeUser: true, SchemeRestriction: new(model.ChannelMemberRestrictionCommenter)})
		require.NotNil(t, appErr)
		assert.Equal(t, "api.channel.update_channel_member_roles.read_only_direct.app_error", appErr.Id)
	})
}

func TestChannelCommenterPermissions(t *testing.T) {
	mainHelper.Parallel(t)
	th := SetupConfig(t, func(cfg *model.Config) {
		cfg.FeatureFlags.ReadOnlyChannelMembers = true
	}).InitBasic(t)

	user := th.CreateUser(t)
	th.LinkUserToTeam(t, user, th.BasicTeam)
	th.AddUserToChannel(t, user, th.BasicChannel)
	_, appErr := th.App.UpdateChannelMemberSchemeRoles(th.Context, th.BasicChannel.Id, user.Id, &model.SchemeRoles{SchemeUser: true, SchemeRestriction: new(model.ChannelMemberRestrictionCommenter)})
	require.Nil(t, appErr)

	has := func(permission *model.Permission) bool {
		ok, _ := th.App.HasPermissionToChannel(th.Context, user.Id, th.BasicChannel.Id, permission)
		return ok
	}

	for _, permission := range []*model.Permission{
		model.PermissionReadChannel,
		model.PermissionReadChannelContent,
		model.PermissionCreatePostReply,
		model.PermissionAddReaction,
		model.PermissionRemoveReaction,
		model.PermissionUploadFile,
		model.PermissionEditPost,
		model.PermissionEditFileAttachment,
		model.PermissionDeletePost,
	} {
		assert.True(t, has(permission), permission.Id)
	}

	for _, permission := range []*model.Permission{
		model.PermissionCreatePost,
		model.PermissionEditOthersPosts,
		model.PermissionDeleteOthersPosts,
		model.PermissionUseChannelMentions,
		model.PermissionManagePublicChannelMembers,
		model.PermissionManagePublicChannelProperties,
	} {
		assert.False(t, has(permission), permission.Id)
	}

	t.Run("create_post_reply is not granted to regular members", func(t *testing.T) {
		ok, _ := th.App.HasPermissionToChannel(th.Context, th.BasicUser.Id, th.BasicChannel.Id, model.PermissionCreatePostReply)
		assert.False(t, ok)
	})
}

func TestChannelCommenterPermissionsChannelModeration(t *testing.T) {
	mainHelper.Parallel(t)
	th := SetupConfig(t, func(cfg *model.Config) {
		cfg.FeatureFlags.ReadOnlyChannelMembers = true
	}).InitBasic(t)
	require.NoError(t, th.App.SetPhase2PermissionsMigrationStatus(true))

	newCommenter := func(t *testing.T, guest bool) (*model.User, *model.Channel) {
		t.Helper()
		channel := th.CreateChannel(t, th.BasicTeam)
		user := th.CreateUserOrGuest(t, guest)
		th.LinkUserToTeam(t, user, th.BasicTeam)
		th.AddUserToChannel(t, user, channel)
		_, appErr := th.App.UpdateChannelMemberSchemeRoles(th.Context, channel.Id, user.Id, &model.SchemeRoles{SchemeUser: !guest, SchemeRestriction: new(model.ChannelMemberRestrictionCommenter)})
		require.Nil(t, appErr)
		return user, channel
	}

	moderate := func(t *testing.T, channel *model.Channel, name string, members, guests bool) {
		t.Helper()
		_, appErr := th.App.PatchChannelModerationsForChannel(th.Context, channel.DeepCopy(), []*model.ChannelModerationPatch{{
			Name:  &name,
			Roles: &model.ChannelModeratedRolesPatch{Members: &members, Guests: &guests},
		}})
		require.Nil(t, appErr)
	}

	has := func(t *testing.T, user *model.User, channel *model.Channel, permission *model.Permission) bool {
		t.Helper()
		session := model.Session{UserId: user.Id}
		sessionOK, _ := th.App.SessionHasPermissionToChannel(th.Context, session, channel.Id, permission)
		rbacOK, _ := th.App.SessionHasPermissionToChannelRBACOnly(th.Context, session, channel.Id, permission)
		appOK, _ := th.App.HasPermissionToChannel(th.Context, user.Id, channel.Id, permission)
		require.Equal(t, sessionOK, appOK, permission.Id)
		require.Equal(t, rbacOK, appOK, permission.Id)
		return appOK
	}

	t.Run("without moderation a commenter can reply and react", func(t *testing.T) {
		user, channel := newCommenter(t, false)

		assert.True(t, has(t, user, channel, model.PermissionCreatePostReply))
		assert.True(t, has(t, user, channel, model.PermissionAddReaction))
		assert.True(t, has(t, user, channel, model.PermissionRemoveReaction))
	})

	t.Run("disabling create posts for members denies replies", func(t *testing.T) {
		user, channel := newCommenter(t, false)
		moderate(t, channel, model.ChannelModeratedPermissions[0], false, true)

		assert.False(t, has(t, user, channel, model.PermissionCreatePostReply))
		assert.True(t, has(t, user, channel, model.PermissionAddReaction))
		assert.True(t, has(t, user, channel, model.PermissionRemoveReaction))
		assert.True(t, has(t, user, channel, model.PermissionReadChannelContent))
		assert.True(t, has(t, user, channel, model.PermissionEditPost))
	})

	t.Run("disabling reactions for members denies reacting", func(t *testing.T) {
		user, channel := newCommenter(t, false)
		moderate(t, channel, model.ChannelModeratedPermissions[1], false, true)

		assert.False(t, has(t, user, channel, model.PermissionAddReaction))
		assert.False(t, has(t, user, channel, model.PermissionRemoveReaction))
		assert.True(t, has(t, user, channel, model.PermissionCreatePostReply))
	})

	t.Run("re-enabling create posts restores replies", func(t *testing.T) {
		user, channel := newCommenter(t, false)
		moderate(t, channel, model.ChannelModeratedPermissions[0], false, true)
		require.False(t, has(t, user, channel, model.PermissionCreatePostReply))

		moderate(t, channel, model.ChannelModeratedPermissions[0], true, true)
		assert.True(t, has(t, user, channel, model.PermissionCreatePostReply))
	})

	t.Run("guest commenter follows the guest moderation", func(t *testing.T) {
		guest, channel := newCommenter(t, true)
		assert.True(t, has(t, guest, channel, model.PermissionCreatePostReply))

		moderate(t, channel, model.ChannelModeratedPermissions[0], true, false)
		assert.False(t, has(t, guest, channel, model.PermissionCreatePostReply))
		assert.True(t, has(t, guest, channel, model.PermissionAddReaction))

		guest, channel = newCommenter(t, true)
		moderate(t, channel, model.ChannelModeratedPermissions[0], false, true)
		assert.True(t, has(t, guest, channel, model.PermissionCreatePostReply))
	})

	t.Run("an explicit channel role granting create post reply still allows replies", func(t *testing.T) {
		user, channel := newCommenter(t, false)
		moderate(t, channel, model.ChannelModeratedPermissions[0], false, true)
		require.False(t, has(t, user, channel, model.PermissionCreatePostReply))

		roleName := "custom" + model.NewId()
		_, appErr := th.App.CreateRole(&model.Role{Name: roleName, DisplayName: roleName, Description: roleName, Permissions: []string{model.PermissionCreatePostReply.Id}})
		require.Nil(t, appErr)
		_, appErr = th.App.UpdateChannelMemberRoles(th.Context, channel.Id, user.Id, model.ChannelCommenterRoleId+" "+roleName)
		require.Nil(t, appErr)

		assert.True(t, has(t, user, channel, model.PermissionCreatePostReply))
	})

	t.Run("a system admin commenter keeps replying and reacting", func(t *testing.T) {
		channel := th.CreateChannel(t, th.BasicTeam)
		th.LinkUserToTeam(t, th.SystemAdminUser, th.BasicTeam)
		th.AddUserToChannel(t, th.SystemAdminUser, channel)
		_, appErr := th.App.UpdateChannelMemberSchemeRoles(th.Context, channel.Id, th.SystemAdminUser.Id, &model.SchemeRoles{SchemeUser: true, SchemeRestriction: new(model.ChannelMemberRestrictionCommenter)})
		require.Nil(t, appErr)
		moderate(t, channel, model.ChannelModeratedPermissions[0], false, false)
		moderate(t, channel, model.ChannelModeratedPermissions[1], false, false)

		session := model.Session{UserId: th.SystemAdminUser.Id, Roles: model.SystemUserRoleId + " " + model.SystemAdminRoleId}
		for _, permission := range []*model.Permission{model.PermissionCreatePostReply, model.PermissionAddReaction, model.PermissionRemoveReaction} {
			ok, _ := th.App.SessionHasPermissionToChannel(th.Context, session, channel.Id, permission)
			assert.True(t, ok, permission.Id)
			ok, _ = th.App.HasPermissionToChannel(th.Context, th.SystemAdminUser.Id, channel.Id, permission)
			assert.True(t, ok, permission.Id)
		}
	})

	t.Run("lookup failures deny the commenter grant", func(t *testing.T) {
		user, channel := newCommenter(t, false)

		assert.False(t, th.App.commenterModerationAllows(th.Context, user.Id, model.NewId(), model.PermissionCreatePost.Id))
		assert.False(t, th.App.commenterModerationAllows(th.Context, model.NewId(), channel.Id, model.PermissionCreatePost.Id))
		assert.True(t, th.App.commenterModerationAllows(th.Context, user.Id, channel.Id, model.PermissionCreatePost.Id))
	})
}

func TestUserCreatePostPermissionCheckWithApp(t *testing.T) {
	mainHelper.Parallel(t)
	th := SetupConfig(t, func(cfg *model.Config) {
		cfg.FeatureFlags.ReadOnlyChannelMembers = true
	}).InitBasic(t)

	setRestriction := func(t *testing.T, restriction string) *model.User {
		t.Helper()
		user := th.CreateUser(t)
		th.LinkUserToTeam(t, user, th.BasicTeam)
		th.AddUserToChannel(t, user, th.BasicChannel)
		_, appErr := th.App.UpdateChannelMemberSchemeRoles(th.Context, th.BasicChannel.Id, user.Id, &model.SchemeRoles{SchemeUser: true, SchemeRestriction: &restriction})
		require.Nil(t, appErr)
		return user
	}

	rootID := model.NewId()

	t.Run("regular member can post roots and replies", func(t *testing.T) {
		assert.Nil(t, userCreatePostPermissionCheckWithApp(th.Context, th.App, th.BasicUser.Id, th.BasicChannel.Id, ""))
		assert.Nil(t, userCreatePostPermissionCheckWithApp(th.Context, th.App, th.BasicUser.Id, th.BasicChannel.Id, rootID))
	})

	t.Run("commenter can only reply", func(t *testing.T) {
		user := setRestriction(t, model.ChannelMemberRestrictionCommenter)

		appErr := userCreatePostPermissionCheckWithApp(th.Context, th.App, user.Id, th.BasicChannel.Id, "")
		require.NotNil(t, appErr)
		assert.Equal(t, http.StatusForbidden, appErr.StatusCode)
		assert.Nil(t, userCreatePostPermissionCheckWithApp(th.Context, th.App, user.Id, th.BasicChannel.Id, rootID))
	})

	t.Run("read-only member can do neither", func(t *testing.T) {
		user := setRestriction(t, model.ChannelMemberRestrictionReadOnly)

		assert.NotNil(t, userCreatePostPermissionCheckWithApp(th.Context, th.App, user.Id, th.BasicChannel.Id, ""))
		assert.NotNil(t, userCreatePostPermissionCheckWithApp(th.Context, th.App, user.Id, th.BasicChannel.Id, rootID))
	})

	t.Run("commenter outside the channel cannot reply", func(t *testing.T) {
		channel := th.CreatePrivateChannel(t, th.BasicTeam)
		user := setRestriction(t, model.ChannelMemberRestrictionCommenter)

		assert.NotNil(t, userCreatePostPermissionCheckWithApp(th.Context, th.App, user.Id, channel.Id, rootID))
	})
}

func TestCreatePostReplyRootValidation(t *testing.T) {
	mainHelper.Parallel(t)
	th := SetupConfig(t, func(cfg *model.Config) {
		cfg.FeatureFlags.ReadOnlyChannelMembers = true
	}).InitBasic(t)

	user := th.CreateUser(t)
	th.LinkUserToTeam(t, user, th.BasicTeam)
	th.AddUserToChannel(t, user, th.BasicChannel)
	otherChannel := th.CreateChannel(t, th.BasicTeam)
	th.AddUserToChannel(t, user, otherChannel)

	rootInBasic := th.CreatePost(t, th.BasicChannel)
	rootInOther := th.CreatePost(t, otherChannel)

	t.Run("a reply whose root is in another channel is rejected", func(t *testing.T) {
		_, _, appErr := th.App.CreatePost(th.Context, &model.Post{UserId: user.Id, ChannelId: th.BasicChannel.Id, RootId: rootInOther.Id, Message: "cross-channel"}, th.BasicChannel, model.CreatePostFlags{})
		require.NotNil(t, appErr)
		assert.Equal(t, "api.post.create_post.channel_root_id.app_error", appErr.Id)
	})

	t.Run("a reply whose root is itself a reply is rejected", func(t *testing.T) {
		reply, _, appErr := th.App.CreatePost(th.Context, &model.Post{UserId: user.Id, ChannelId: th.BasicChannel.Id, RootId: rootInBasic.Id, Message: "reply"}, th.BasicChannel, model.CreatePostFlags{})
		require.Nil(t, appErr)

		_, _, appErr = th.App.CreatePost(th.Context, &model.Post{UserId: user.Id, ChannelId: th.BasicChannel.Id, RootId: reply.Id, Message: "nested"}, th.BasicChannel, model.CreatePostFlags{})
		require.NotNil(t, appErr)
		assert.Equal(t, "api.post.create_post.root_id.app_error", appErr.Id)
		assert.Equal(t, http.StatusBadRequest, appErr.StatusCode)
	})
}

func TestAddUserToChannelDefaultCommenter(t *testing.T) {
	mainHelper.Parallel(t)
	th := Setup(t).InitBasic(t)

	newChannel := func(t *testing.T, userRestriction, guestRestriction string) *model.Channel {
		t.Helper()
		channel := th.CreateChannel(t, th.BasicTeam)
		channel.DefaultUserRestriction = userRestriction
		channel.DefaultGuestRestriction = guestRestriction
		updated, appErr := th.App.UpdateChannel(th.Context, channel)
		require.Nil(t, appErr)
		return updated
	}

	newUser := func(t *testing.T, guest bool) *model.User {
		t.Helper()
		user := th.CreateUserOrGuest(t, guest)
		th.LinkUserToTeam(t, user, th.BasicTeam)
		return user
	}

	requireCommenter := func(t *testing.T, channelID string, user *model.User, expected bool) *model.ChannelMember {
		t.Helper()
		member, appErr := th.App.GetChannelMember(th.Context, channelID, user.Id)
		require.Nil(t, appErr)
		if expected {
			assert.Equal(t, model.ChannelMemberRestrictionCommenter, member.SchemeRestriction)
			assert.Equal(t, model.ChannelCommenterRoleId, member.Roles)
		} else {
			assert.Equal(t, model.ChannelMemberRestrictionNone, member.SchemeRestriction)
		}
		return member
	}

	t.Run("user joining becomes a commenter", func(t *testing.T) {
		channel := newChannel(t, model.ChannelMemberRestrictionCommenter, model.ChannelMemberRestrictionNone)
		user := newUser(t, false)

		require.Nil(t, th.App.JoinChannel(th.Context, channel, user.Id))

		member := requireCommenter(t, channel.Id, user, true)
		assert.True(t, member.SchemeUser)
		assert.False(t, member.SchemeAdmin)
	})

	t.Run("user added by someone else becomes a commenter", func(t *testing.T) {
		channel := newChannel(t, model.ChannelMemberRestrictionCommenter, model.ChannelMemberRestrictionNone)
		user := newUser(t, false)

		_, appErr := th.App.AddChannelMember(th.Context, user.Id, channel, ChannelMemberOpts{UserRequestorID: th.BasicUser.Id})
		require.Nil(t, appErr)

		requireCommenter(t, channel.Id, user, true)
	})

	t.Run("guest default is independent of the user default", func(t *testing.T) {
		channel := newChannel(t, model.ChannelMemberRestrictionReadOnly, model.ChannelMemberRestrictionCommenter)
		guest := newUser(t, true)
		user := newUser(t, false)

		_, appErr := th.App.AddUserToChannel(th.Context, guest, channel, false)
		require.Nil(t, appErr)
		member := requireCommenter(t, channel.Id, guest, true)
		assert.True(t, member.SchemeGuest)

		_, appErr = th.App.AddUserToChannel(th.Context, user, channel, false)
		require.Nil(t, appErr)
		userMember, appErr := th.App.GetChannelMember(th.Context, channel.Id, user.Id)
		require.Nil(t, appErr)
		assert.Equal(t, model.ChannelMemberRestrictionReadOnly, userMember.SchemeRestriction)
	})

	t.Run("leaving and rejoining keeps the commenter default", func(t *testing.T) {
		channel := newChannel(t, model.ChannelMemberRestrictionCommenter, model.ChannelMemberRestrictionNone)
		user := newUser(t, false)

		require.Nil(t, th.App.JoinChannel(th.Context, channel, user.Id))
		requireCommenter(t, channel.Id, user, true)

		require.Nil(t, th.App.LeaveChannel(th.Context, channel.Id, user.Id))
		require.Nil(t, th.App.JoinChannel(th.Context, channel, user.Id))
		requireCommenter(t, channel.Id, user, true)
	})

	t.Run("a group-synced channel admin is not restricted", func(t *testing.T) {
		channel := newChannel(t, model.ChannelMemberRestrictionCommenter, model.ChannelMemberRestrictionNone)
		admin := newUser(t, false)

		group := th.CreateGroup(t)
		_, appErr := th.App.UpsertGroupMember(group.Id, admin.Id)
		require.Nil(t, appErr)
		_, appErr = th.App.UpsertGroupSyncable(&model.GroupSyncable{
			SyncableId:  channel.Id,
			Type:        model.GroupSyncableTypeChannel,
			GroupId:     group.Id,
			SchemeAdmin: true,
		})
		require.Nil(t, appErr)

		require.Nil(t, th.App.JoinChannel(th.Context, channel, admin.Id))
		member, appErr := th.App.GetChannelMember(th.Context, channel.Id, admin.Id)
		require.Nil(t, appErr)
		assert.True(t, member.SchemeAdmin)
		assert.Equal(t, model.ChannelMemberRestrictionNone, member.SchemeRestriction)
	})

	t.Run("applies to the default channels joined with the team", func(t *testing.T) {
		townSquare, nErr := th.App.Srv().Store().Channel().GetByName(th.BasicTeam.Id, model.DefaultChannelName, false)
		require.NoError(t, nErr)
		townSquare.DefaultUserRestriction = model.ChannelMemberRestrictionCommenter
		townSquare.DefaultGuestRestriction = model.ChannelMemberRestrictionCommenter
		_, appErr := th.App.UpdateChannel(th.Context, townSquare)
		require.Nil(t, appErr)

		user := th.CreateUser(t)
		guest := th.CreateGuest(t)
		for _, u := range []*model.User{user, guest} {
			require.Nil(t, th.App.JoinDefaultChannels(th.Context, th.BasicTeam.Id, u, false, ""))
			requireCommenter(t, townSquare.Id, u, true)
		}

		admin := th.CreateUser(t)
		require.Nil(t, th.App.JoinDefaultChannels(th.Context, th.BasicTeam.Id, admin, true, ""))
		requireCommenter(t, townSquare.Id, admin, false)
	})
}

func TestCanPostScheduledPostCommenter(t *testing.T) {
	mainHelper.Parallel(t)
	th := SetupConfig(t, func(cfg *model.Config) {
		cfg.FeatureFlags.ReadOnlyChannelMembers = true
	}).InitBasic(t)

	user := th.CreateUser(t)
	th.LinkUserToTeam(t, user, th.BasicTeam)
	th.AddUserToChannel(t, user, th.BasicChannel)
	root := th.CreatePost(t, th.BasicChannel)

	scheduled := func(rootID string) *model.ScheduledPost {
		return &model.ScheduledPost{
			Draft: model.Draft{
				UserId:    user.Id,
				ChannelId: th.BasicChannel.Id,
				RootId:    rootID,
				Message:   "scheduled",
			},
			ScheduledAt: model.GetMillis(),
		}
	}

	setRestriction := func(t *testing.T, restriction string) {
		t.Helper()
		_, appErr := th.App.UpdateChannelMemberSchemeRoles(th.Context, th.BasicChannel.Id, user.Id, &model.SchemeRoles{SchemeUser: true, SchemeRestriction: &restriction})
		require.Nil(t, appErr)
	}

	t.Run("a commenter's scheduled reply is sent and a scheduled root post is refused", func(t *testing.T) {
		setRestriction(t, model.ChannelMemberRestrictionCommenter)

		code, err := th.App.canPostScheduledPost(th.Context, scheduled(root.Id), th.BasicChannel)
		require.NoError(t, err)
		assert.Empty(t, code)

		code, err = th.App.canPostScheduledPost(th.Context, scheduled(""), th.BasicChannel)
		require.NoError(t, err)
		assert.Equal(t, model.ScheduledPostErrorCodeNoChannelPermission, code)
	})

	t.Run("a read-only member's scheduled reply is refused", func(t *testing.T) {
		setRestriction(t, model.ChannelMemberRestrictionReadOnly)

		code, err := th.App.canPostScheduledPost(th.Context, scheduled(root.Id), th.BasicChannel)
		require.NoError(t, err)
		assert.Equal(t, model.ScheduledPostErrorCodeNoChannelPermission, code)
	})

	t.Run("an unrestricted member can send both", func(t *testing.T) {
		setRestriction(t, model.ChannelMemberRestrictionNone)

		for _, rootID := range []string{"", root.Id} {
			code, err := th.App.canPostScheduledPost(th.Context, scheduled(rootID), th.BasicChannel)
			require.NoError(t, err)
			assert.Empty(t, code)
		}
	})
}
