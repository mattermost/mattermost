// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package api4

import (
	"context"
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/mattermost/mattermost/server/public/model"
)

func TestCommenterChannelMember(t *testing.T) {
	mainHelper.Parallel(t)
	th := SetupConfig(t, func(cfg *model.Config) {
		cfg.ServiceSettings.AllowSyncedDrafts = model.NewPointer(true)
		cfg.ServiceSettings.EnableCommands = model.NewPointer(true)
	}).InitBasic(t)
	allowFeatureFlagChanges(t, th)
	setReadOnlyChannelMembersFlag(th, true)

	setRestriction := func(t *testing.T, channelID string, user *model.User, restriction string, guest bool) {
		t.Helper()
		roles := &model.SchemeRoles{SchemeUser: !guest, SchemeRestriction: &restriction}
		_, err := th.SystemAdminClient.UpdateChannelMemberSchemeRoles(context.Background(), channelID, user.Id, roles)
		require.NoError(t, err)
	}

	newMemberClient := func(t *testing.T, channel *model.Channel) (*model.User, *model.Client4) {
		t.Helper()
		user := th.CreateUser(t)
		th.LinkUserToTeam(t, user, th.BasicTeam)
		th.AddUserToChannel(t, user, channel)
		client := th.CreateClient()
		_, _, err := client.Login(context.Background(), user.Email, user.Password)
		require.NoError(t, err)
		return user, client
	}

	t.Run("regular member", func(t *testing.T) {
		channel := th.CreatePublicChannel(t)
		user, client := newMemberClient(t, channel)

		rootPost, _, err := th.Client.CreatePost(context.Background(), &model.Post{ChannelId: channel.Id, Message: "root " + model.NewId()})
		require.NoError(t, err)
		ownRoot, _, err := client.CreatePost(context.Background(), &model.Post{ChannelId: channel.Id, Message: "own root " + model.NewId()})
		require.NoError(t, err)
		ownReply, _, err := client.CreatePost(context.Background(), &model.Post{ChannelId: channel.Id, RootId: rootPost.Id, Message: "own reply " + model.NewId()})
		require.NoError(t, err)
		deletableReply, _, err := client.CreatePost(context.Background(), &model.Post{ChannelId: channel.Id, RootId: rootPost.Id, Message: "own reply to delete " + model.NewId()})
		require.NoError(t, err)

		setRestriction(t, channel.Id, user, model.ChannelMemberRestrictionCommenter, false)

		member, _, err := client.GetChannelMember(context.Background(), channel.Id, user.Id, "")
		require.NoError(t, err)
		assert.Equal(t, model.ChannelMemberRestrictionCommenter, member.SchemeRestriction)
		assert.Equal(t, model.ChannelCommenterRoleId, member.Roles)

		t.Run("can reply in a thread", func(t *testing.T) {
			reply, resp, err := client.CreatePost(context.Background(), &model.Post{ChannelId: channel.Id, RootId: rootPost.Id, Message: "commenter reply"})
			require.NoError(t, err)
			CheckCreatedStatus(t, resp)
			assert.Equal(t, rootPost.Id, reply.RootId)
		})

		t.Run("cannot create a root post", func(t *testing.T) {
			_, resp, err := client.CreatePost(context.Background(), &model.Post{ChannelId: channel.Id, Message: "commenter root post"})
			require.Error(t, err)
			CheckForbiddenStatus(t, resp)
		})

		t.Run("cannot reply to a root from another channel", func(t *testing.T) {
			otherChannel := th.CreatePublicChannel(t)
			th.AddUserToChannel(t, user, otherChannel)
			otherRoot, _, err := th.Client.CreatePost(context.Background(), &model.Post{ChannelId: otherChannel.Id, Message: "other root " + model.NewId()})
			require.NoError(t, err)

			_, _, err = client.CreatePost(context.Background(), &model.Post{ChannelId: channel.Id, RootId: otherRoot.Id, Message: "cross-channel reply"})
			require.Error(t, err)
		})

		t.Run("cannot reply in a channel they cannot reply in", func(t *testing.T) {
			otherChannel := th.CreatePublicChannel(t)
			th.AddUserToChannel(t, user, otherChannel)
			setRestriction(t, otherChannel.Id, user, model.ChannelMemberRestrictionReadOnly, false)
			otherRoot, _, err := th.Client.CreatePost(context.Background(), &model.Post{ChannelId: otherChannel.Id, Message: "other root " + model.NewId()})
			require.NoError(t, err)

			_, resp, err := client.CreatePost(context.Background(), &model.Post{ChannelId: otherChannel.Id, RootId: otherRoot.Id, Message: "read-only reply"})
			require.Error(t, err)
			CheckForbiddenStatus(t, resp)
		})

		t.Run("cannot run slash commands", func(t *testing.T) {
			_, resp, err := client.ExecuteCommand(context.Background(), channel.Id, "/echo hi")
			require.Error(t, err)
			CheckForbiddenStatus(t, resp)
		})

		t.Run("can react", func(t *testing.T) {
			_, resp, err := client.SaveReaction(context.Background(), &model.Reaction{UserId: user.Id, PostId: rootPost.Id, EmojiName: "smile"})
			require.NoError(t, err)
			CheckOKStatus(t, resp)

			resp, err = client.DeleteReaction(context.Background(), &model.Reaction{UserId: user.Id, PostId: rootPost.Id, EmojiName: "smile"})
			require.NoError(t, err)
			CheckOKStatus(t, resp)
		})

		t.Run("cannot reply when channel moderation disables create posts for members", func(t *testing.T) {
			require.NoError(t, th.App.SetPhase2PermissionsMigrationStatus(true))
			createPosts := model.ChannelModeratedPermissions[0]
			th.PatchChannelModerationsForMembers(t, channel.Id, createPosts, false)

			_, resp, err := client.CreatePost(context.Background(), &model.Post{ChannelId: channel.Id, RootId: rootPost.Id, Message: "moderated reply"})
			require.Error(t, err)
			CheckForbiddenStatus(t, resp)

			th.PatchChannelModerationsForMembers(t, channel.Id, createPosts, true)
			_, _, err = client.CreatePost(context.Background(), &model.Post{ChannelId: channel.Id, RootId: rootPost.Id, Message: "unmoderated reply"})
			require.NoError(t, err)
		})

		t.Run("cannot react when channel moderation disables reactions for members", func(t *testing.T) {
			require.NoError(t, th.App.SetPhase2PermissionsMigrationStatus(true))
			reactions := model.ChannelModeratedPermissions[1]
			reaction := &model.Reaction{UserId: user.Id, PostId: rootPost.Id, EmojiName: "smile"}

			_, _, err := client.SaveReaction(context.Background(), reaction)
			require.NoError(t, err)

			th.PatchChannelModerationsForMembers(t, channel.Id, reactions, false)

			_, resp, err := client.SaveReaction(context.Background(), &model.Reaction{UserId: user.Id, PostId: rootPost.Id, EmojiName: "heart"})
			require.Error(t, err)
			CheckForbiddenStatus(t, resp)

			resp, err = client.DeleteReaction(context.Background(), reaction)
			require.Error(t, err)
			CheckForbiddenStatus(t, resp)

			th.PatchChannelModerationsForMembers(t, channel.Id, reactions, true)

			_, resp, err = client.SaveReaction(context.Background(), &model.Reaction{UserId: user.Id, PostId: rootPost.Id, EmojiName: "heart"})
			require.NoError(t, err)
			CheckOKStatus(t, resp)

			resp, err = client.DeleteReaction(context.Background(), reaction)
			require.NoError(t, err)
			CheckOKStatus(t, resp)
		})

		t.Run("can upload files", func(t *testing.T) {
			_, resp, err := client.UploadFile(context.Background(), []byte("commenter upload"), channel.Id, "commenter.txt")
			require.NoError(t, err)
			CheckCreatedStatus(t, resp)
		})

		t.Run("can edit their own reply", func(t *testing.T) {
			edited := "edited reply"
			patched, _, err := client.PatchPost(context.Background(), ownReply.Id, &model.PostPatch{Message: &edited})
			require.NoError(t, err)
			assert.Equal(t, edited, patched.Message)

			updated, _, err := client.UpdatePost(context.Background(), ownReply.Id, &model.Post{Id: ownReply.Id, ChannelId: channel.Id, RootId: rootPost.Id, Message: "updated reply"})
			require.NoError(t, err)
			assert.Equal(t, "updated reply", updated.Message)
		})

		t.Run("can delete their own reply", func(t *testing.T) {
			resp, err := client.DeletePost(context.Background(), deletableReply.Id)
			require.NoError(t, err)
			CheckOKStatus(t, resp)
		})

		t.Run("cannot edit a root post they wrote before", func(t *testing.T) {
			edited := "edited root"
			_, resp, err := client.PatchPost(context.Background(), ownRoot.Id, &model.PostPatch{Message: &edited})
			require.Error(t, err)
			CheckForbiddenStatus(t, resp)

			_, resp, err = client.UpdatePost(context.Background(), ownRoot.Id, &model.Post{Id: ownRoot.Id, ChannelId: channel.Id, Message: edited})
			require.Error(t, err)
			CheckForbiddenStatus(t, resp)
		})

		t.Run("cannot edit or delete others' posts", func(t *testing.T) {
			edited := "edited by commenter"
			_, resp, err := client.PatchPost(context.Background(), rootPost.Id, &model.PostPatch{Message: &edited})
			require.Error(t, err)
			CheckForbiddenStatus(t, resp)

			_, resp, err = client.UpdatePost(context.Background(), rootPost.Id, &model.Post{Id: rootPost.Id, ChannelId: channel.Id, Message: edited})
			require.Error(t, err)
			CheckForbiddenStatus(t, resp)

			resp, err = client.DeletePost(context.Background(), rootPost.Id)
			require.Error(t, err)
			CheckForbiddenStatus(t, resp)

			stored, appErr := th.App.GetSinglePost(th.Context, rootPost.Id, false)
			require.Nil(t, appErr)
			assert.Equal(t, rootPost.Message, stored.Message)
			assert.Zero(t, stored.DeleteAt)
		})

		t.Run("typing in a thread is allowed and typing in the channel is not", func(t *testing.T) {
			resp, err := client.PublishUserTyping(context.Background(), user.Id, model.TypingRequest{ChannelId: channel.Id, ParentId: rootPost.Id})
			require.NoError(t, err)
			CheckOKStatus(t, resp)

			resp, err = client.PublishUserTyping(context.Background(), user.Id, model.TypingRequest{ChannelId: channel.Id})
			require.Error(t, err)
			CheckForbiddenStatus(t, resp)
		})

		t.Run("drafts follow the same rule", func(t *testing.T) {
			_, resp, err := client.UpsertDraft(context.Background(), &model.Draft{UserId: user.Id, ChannelId: channel.Id, RootId: rootPost.Id, Message: "reply draft"})
			require.NoError(t, err)
			CheckCreatedStatus(t, resp)

			_, resp, err = client.UpsertDraft(context.Background(), &model.Draft{UserId: user.Id, ChannelId: channel.Id, Message: "root draft"})
			require.Error(t, err)
			CheckForbiddenStatus(t, resp)
		})

		t.Run("can read the channel and leave it", func(t *testing.T) {
			posts, resp, err := client.GetPostsForChannel(context.Background(), channel.Id, 0, 60, "", false, false)
			require.NoError(t, err)
			CheckOKStatus(t, resp)
			assert.Contains(t, posts.Posts, rootPost.Id)

			resp, err = client.RemoveUserFromChannel(context.Background(), channel.Id, user.Id)
			require.NoError(t, err)
			CheckOKStatus(t, resp)
		})
	})

	t.Run("cannot pin or unpin posts", func(t *testing.T) {
		channel := th.CreatePublicChannel(t)
		user, client := newMemberClient(t, channel)

		rootPost, _, err := th.Client.CreatePost(context.Background(), &model.Post{ChannelId: channel.Id, Message: "root " + model.NewId()})
		require.NoError(t, err)
		pinnedPost, _, err := th.Client.CreatePost(context.Background(), &model.Post{ChannelId: channel.Id, Message: "pinned " + model.NewId()})
		require.NoError(t, err)
		_, err = th.Client.PinPost(context.Background(), pinnedPost.Id)
		require.NoError(t, err)
		ownReply, _, err := client.CreatePost(context.Background(), &model.Post{ChannelId: channel.Id, RootId: rootPost.Id, Message: "own reply " + model.NewId()})
		require.NoError(t, err)

		setRestriction(t, channel.Id, user, model.ChannelMemberRestrictionCommenter, false)

		isPinned := func(postID string) bool {
			stored, appErr := th.App.GetSinglePost(th.Context, postID, false)
			require.Nil(t, appErr)
			return stored.IsPinned
		}

		t.Run("pin and unpin endpoints", func(t *testing.T) {
			resp, err := client.PinPost(context.Background(), rootPost.Id)
			require.Error(t, err)
			CheckForbiddenStatus(t, resp)
			assert.False(t, isPinned(rootPost.Id))

			resp, err = client.UnpinPost(context.Background(), pinnedPost.Id)
			require.Error(t, err)
			CheckForbiddenStatus(t, resp)
			assert.True(t, isPinned(pinnedPost.Id))
		})

		t.Run("patch with is_pinned", func(t *testing.T) {
			_, resp, err := client.PatchPost(context.Background(), ownReply.Id, &model.PostPatch{IsPinned: model.NewPointer(true)})
			require.Error(t, err)
			CheckForbiddenStatus(t, resp)
			assert.False(t, isPinned(ownReply.Id))

			edited := "edited reply"
			patched, _, err := client.PatchPost(context.Background(), ownReply.Id, &model.PostPatch{Message: &edited, IsPinned: model.NewPointer(false)})
			require.NoError(t, err)
			assert.Equal(t, edited, patched.Message)
		})

		t.Run("update with is_pinned", func(t *testing.T) {
			_, resp, err := client.UpdatePost(context.Background(), ownReply.Id, &model.Post{Id: ownReply.Id, ChannelId: channel.Id, RootId: rootPost.Id, Message: "updated reply", IsPinned: true})
			require.Error(t, err)
			CheckForbiddenStatus(t, resp)
			assert.False(t, isPinned(ownReply.Id))
		})

		t.Run("creating a pinned reply", func(t *testing.T) {
			_, resp, err := client.CreatePost(context.Background(), &model.Post{ChannelId: channel.Id, RootId: rootPost.Id, Message: "pinned reply", IsPinned: true})
			require.Error(t, err)
			CheckForbiddenStatus(t, resp)
		})

		t.Run("create_post through the team role allows pinning", func(t *testing.T) {
			_, appErr := th.App.UpdateTeamMemberRoles(th.Context, th.BasicTeam.Id, user.Id, model.TeamUserRoleId+" "+model.TeamPostAllRoleId)
			require.Nil(t, appErr)
			defer func() {
				_, appErr := th.App.UpdateTeamMemberRoles(th.Context, th.BasicTeam.Id, user.Id, model.TeamUserRoleId)
				require.Nil(t, appErr)
			}()

			resp, err := client.PinPost(context.Background(), rootPost.Id)
			require.NoError(t, err)
			CheckOKStatus(t, resp)
			assert.True(t, isPinned(rootPost.Id))

			resp, err = client.UnpinPost(context.Background(), rootPost.Id)
			require.NoError(t, err)
			CheckOKStatus(t, resp)
			assert.False(t, isPinned(rootPost.Id))
		})
	})

	t.Run("an unrestricted member can pin and unpin posts", func(t *testing.T) {
		channel := th.CreatePublicChannel(t)
		_, client := newMemberClient(t, channel)
		rootPost, _, err := th.Client.CreatePost(context.Background(), &model.Post{ChannelId: channel.Id, Message: "root " + model.NewId()})
		require.NoError(t, err)

		resp, err := client.PinPost(context.Background(), rootPost.Id)
		require.NoError(t, err)
		CheckOKStatus(t, resp)

		resp, err = client.UnpinPost(context.Background(), rootPost.Id)
		require.NoError(t, err)
		CheckOKStatus(t, resp)
	})

	t.Run("cannot manage the channel", func(t *testing.T) {
		channel := th.CreatePublicChannel(t)
		user, client := newMemberClient(t, channel)
		other := th.CreateUser(t)
		th.LinkUserToTeam(t, other, th.BasicTeam)
		setRestriction(t, channel.Id, user, model.ChannelMemberRestrictionCommenter, false)

		_, resp, err := client.AddChannelMember(context.Background(), channel.Id, other.Id)
		require.Error(t, err)
		CheckForbiddenStatus(t, resp)

		name := "renamed-" + model.NewId()
		_, resp, err = client.PatchChannel(context.Background(), channel.Id, &model.ChannelPatch{DisplayName: &name})
		require.Error(t, err)
		CheckForbiddenStatus(t, resp)
	})

	t.Run("clearing the restriction restores root posts", func(t *testing.T) {
		channel := th.CreatePublicChannel(t)
		user, client := newMemberClient(t, channel)
		setRestriction(t, channel.Id, user, model.ChannelMemberRestrictionCommenter, false)

		_, resp, err := client.CreatePost(context.Background(), &model.Post{ChannelId: channel.Id, Message: "blocked"})
		require.Error(t, err)
		CheckForbiddenStatus(t, resp)

		setRestriction(t, channel.Id, user, model.ChannelMemberRestrictionNone, false)

		_, _, err = client.CreatePost(context.Background(), &model.Post{ChannelId: channel.Id, Message: "allowed"})
		require.NoError(t, err)
	})

	t.Run("guest", func(t *testing.T) {
		enableGuestAccounts := *th.App.Config().GuestAccountsSettings.Enable
		th.App.UpdateConfig(func(cfg *model.Config) { *cfg.GuestAccountsSettings.Enable = true })
		th.App.Srv().SetLicense(model.NewTestLicense())
		defer func() {
			th.App.UpdateConfig(func(cfg *model.Config) { *cfg.GuestAccountsSettings.Enable = enableGuestAccounts })
			require.Nil(t, th.App.Srv().RemoveLicense())
		}()

		guest, guestClient := th.CreateGuestAndClient(t)
		channel := th.BasicChannel
		rootPost, _, err := th.Client.CreatePost(context.Background(), &model.Post{ChannelId: channel.Id, Message: "root " + model.NewId()})
		require.NoError(t, err)

		setRestriction(t, channel.Id, guest, model.ChannelMemberRestrictionCommenter, true)

		_, resp, err := guestClient.CreatePost(context.Background(), &model.Post{ChannelId: channel.Id, Message: "guest root"})
		require.Error(t, err)
		CheckForbiddenStatus(t, resp)

		_, _, err = guestClient.CreatePost(context.Background(), &model.Post{ChannelId: channel.Id, RootId: rootPost.Id, Message: "guest reply"})
		require.NoError(t, err)
	})
}

func TestCommenterScheduledPosts(t *testing.T) {
	mainHelper.Parallel(t)
	th := SetupConfig(t, func(cfg *model.Config) {
		cfg.ServiceSettings.ScheduledPosts = model.NewPointer(true)
	}).InitBasic(t)
	th.App.Srv().SetLicense(model.NewTestLicenseSKU(model.LicenseShortSkuProfessional))
	allowFeatureFlagChanges(t, th)
	setReadOnlyChannelMembersFlag(th, true)

	channel := th.CreatePublicChannel(t)
	user := th.CreateUser(t)
	th.LinkUserToTeam(t, user, th.BasicTeam)
	th.AddUserToChannel(t, user, channel)
	client := th.CreateClient()
	_, _, err := client.Login(context.Background(), user.Email, user.Password)
	require.NoError(t, err)

	rootPost, _, err := th.Client.CreatePost(context.Background(), &model.Post{ChannelId: channel.Id, Message: "root " + model.NewId()})
	require.NoError(t, err)

	restriction := model.ChannelMemberRestrictionCommenter
	_, err = th.SystemAdminClient.UpdateChannelMemberSchemeRoles(context.Background(), channel.Id, user.Id, &model.SchemeRoles{SchemeUser: true, SchemeRestriction: &restriction})
	require.NoError(t, err)

	scheduled := func(rootID string) *model.ScheduledPost {
		return &model.ScheduledPost{
			Draft: model.Draft{
				CreateAt:  model.GetMillis(),
				UserId:    user.Id,
				ChannelId: channel.Id,
				RootId:    rootID,
				Message:   "scheduled",
			},
			ScheduledAt: model.GetMillis() + 100000,
		}
	}

	t.Run("a scheduled reply can be created and rescheduled", func(t *testing.T) {
		created, resp, err := client.CreateScheduledPost(context.Background(), scheduled(rootPost.Id))
		require.NoError(t, err)
		CheckCreatedStatus(t, resp)

		created.ScheduledAt = model.GetMillis() + 200000
		_, _, err = client.UpdateScheduledPost(context.Background(), created)
		require.NoError(t, err)
	})

	t.Run("a scheduled root post is refused", func(t *testing.T) {
		_, resp, err := client.CreateScheduledPost(context.Background(), scheduled(""))
		require.Error(t, err)
		CheckForbiddenStatus(t, resp)
	})

	t.Run("a scheduled reply is refused for a read-only member", func(t *testing.T) {
		readOnly := model.ChannelMemberRestrictionReadOnly
		_, err := th.SystemAdminClient.UpdateChannelMemberSchemeRoles(context.Background(), channel.Id, user.Id, &model.SchemeRoles{SchemeUser: true, SchemeRestriction: &readOnly})
		require.NoError(t, err)
		defer func() {
			_, restoreErr := th.SystemAdminClient.UpdateChannelMemberSchemeRoles(context.Background(), channel.Id, user.Id, &model.SchemeRoles{SchemeUser: true, SchemeRestriction: &restriction})
			require.NoError(t, restoreErr)
		}()

		_, resp, err := client.CreateScheduledPost(context.Background(), scheduled(rootPost.Id))
		require.Error(t, err)
		CheckForbiddenStatus(t, resp)
	})
}

func TestPatchCommenterRole(t *testing.T) {
	mainHelper.Parallel(t)
	th := Setup(t)

	commenterRole, appErr := th.App.GetRoleByName(th.Context, model.ChannelCommenterRoleId)
	require.Nil(t, appErr)
	originalPermissions := append([]string{}, commenterRole.Permissions...)

	patch := &model.RolePatch{
		Permissions: &[]string{model.PermissionReadChannel.Id, model.PermissionReadChannelContent.Id, model.PermissionCreatePost.Id},
	}

	th.TestForSystemAdminAndLocal(t, func(t *testing.T, client *model.Client4) {
		_, resp, err := client.PatchRole(context.Background(), commenterRole.Id, patch)
		require.Error(t, err)
		CheckForbiddenStatus(t, resp)

		_, resp, err = client.PatchRole(context.Background(), commenterRole.Id, &model.RolePatch{Permissions: &originalPermissions})
		require.Error(t, err)
		CheckForbiddenStatus(t, resp)
	})

	_, resp, err := th.Client.PatchRole(context.Background(), commenterRole.Id, patch)
	require.Error(t, err)
	CheckForbiddenStatus(t, resp)

	reloaded, appErr := th.App.GetRoleByName(th.Context, model.ChannelCommenterRoleId)
	require.Nil(t, appErr)
	require.ElementsMatch(t, originalPermissions, reloaded.Permissions)
}

func TestCommenterChannelDefaultRestriction(t *testing.T) {
	mainHelper.Parallel(t)
	th := Setup(t).InitBasic(t)
	allowFeatureFlagChanges(t, th)
	setReadOnlyChannelMembersFlag(th, true)

	commenter := model.ChannelMemberRestrictionCommenter

	t.Run("create channel accepts the commenter default and applies it to joiners", func(t *testing.T) {
		channel, resp, err := th.SystemAdminClient.CreateChannel(context.Background(), &model.Channel{
			TeamId:                  th.BasicTeam.Id,
			Name:                    GenerateTestChannelName(),
			DisplayName:             "commenter default",
			Type:                    model.ChannelTypeOpen,
			DefaultUserRestriction:  commenter,
			DefaultGuestRestriction: commenter,
		})
		require.NoError(t, err)
		CheckCreatedStatus(t, resp)
		assert.Equal(t, commenter, channel.DefaultUserRestriction)
		assert.Equal(t, commenter, channel.DefaultGuestRestriction)

		user := th.CreateUser(t)
		th.LinkUserToTeam(t, user, th.BasicTeam)
		_, _, err = th.SystemAdminClient.AddChannelMember(context.Background(), channel.Id, user.Id)
		require.NoError(t, err)

		member, _, err := th.SystemAdminClient.GetChannelMember(context.Background(), channel.Id, user.Id, "")
		require.NoError(t, err)
		assert.Equal(t, commenter, member.SchemeRestriction)
		assert.Equal(t, model.ChannelCommenterRoleId, member.Roles)
	})

	t.Run("patch channel accepts the commenter default and rejects unknown values", func(t *testing.T) {
		channel := th.CreatePublicChannel(t)

		patched, _, err := th.SystemAdminClient.PatchChannel(context.Background(), channel.Id, &model.ChannelPatch{DefaultUserRestriction: &commenter})
		require.NoError(t, err)
		assert.Equal(t, commenter, patched.DefaultUserRestriction)

		unknown := "writer"
		_, resp, err := th.SystemAdminClient.PatchChannel(context.Background(), channel.Id, &model.ChannelPatch{DefaultUserRestriction: &unknown})
		require.Error(t, err)
		CheckBadRequestStatus(t, resp)
	})
}

func TestChannelWriteAccessGatesCommenterReply(t *testing.T) {
	setup := func(t *testing.T, allow bool) *channelWriteAccessFixture {
		f, _ := setupChannelWriteAccessAPI(t, allow)
		allowFeatureFlagChanges(t, f.th)
		setReadOnlyChannelMembersFlag(f.th, true)

		restriction := model.ChannelMemberRestrictionCommenter
		_, appErr := f.th.App.UpdateChannelMemberSchemeRoles(f.th.Context, f.th.BasicChannel.Id, f.th.BasicUser.Id, &model.SchemeRoles{SchemeUser: true, SchemeRestriction: &restriction})
		require.Nil(t, appErr)
		return f
	}

	t.Run("a denying policy refuses the commenter's reply", func(t *testing.T) {
		f := setup(t, false)

		_, resp, err := f.th.Client.CreatePost(context.Background(), &model.Post{ChannelId: f.th.BasicChannel.Id, RootId: f.post.Id, Message: "reply"})
		require.Error(t, err)
		require.Equal(t, http.StatusForbidden, resp.StatusCode)
		appErr, ok := err.(*model.AppError)
		require.True(t, ok)
		assert.Equal(t, abacWriteDeniedErrorID, appErr.Id)
	})

	t.Run("an allowing policy lets the reply through and still refuses root posts", func(t *testing.T) {
		f := setup(t, true)

		_, _, err := f.th.Client.CreatePost(context.Background(), &model.Post{ChannelId: f.th.BasicChannel.Id, RootId: f.post.Id, Message: "reply"})
		require.NoError(t, err)

		_, resp, err := f.th.Client.CreatePost(context.Background(), &model.Post{ChannelId: f.th.BasicChannel.Id, Message: "root"})
		require.Error(t, err)
		require.Equal(t, http.StatusForbidden, resp.StatusCode)
	})
}
