// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package app

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"text/template"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/public/plugin"
	"github.com/mattermost/mattermost/server/public/plugin/utils"
	"github.com/mattermost/mattermost/server/public/shared/i18n"
	"github.com/mattermost/mattermost/server/v8/channels/store"
	"github.com/mattermost/mattermost/server/v8/channels/testlib"
	"github.com/mattermost/mattermost/server/v8/channels/utils/fileutils"
	"github.com/mattermost/mattermost/server/v8/einterfaces"
	"github.com/mattermost/mattermost/server/v8/platform/services/remotecluster"
	"github.com/mattermost/mattermost/server/v8/platform/services/sharedchannel"
)

func setupSharedChannels(tb testing.TB) *TestHelper {
	return SetupConfig(tb, func(cfg *model.Config) {
		*cfg.ConnectedWorkspacesSettings.EnableRemoteClusterService = true
		*cfg.ConnectedWorkspacesSettings.EnableSharedChannels = true
		cfg.ClusterSettings.ClusterName = new("test-remote")
	})
}

// firstSharedChannelStatePostInOrderedPage walks pl.Order (same ordering as GetPostsPage:
// root posts by CreateAt DESC) instead of ranging over pl.Posts, which is nondeterministic.
func firstSharedChannelStatePostInOrderedPage(pl *model.PostList) *model.Post {
	if pl == nil {
		return nil
	}
	for _, id := range pl.Order {
		p := pl.Posts[id]
		if p != nil && p.Type == model.PostTypeSharedChannelState {
			return p
		}
	}
	return nil
}

func TestApp_CheckCanInviteToSharedChannel(t *testing.T) {
	mainHelper.Parallel(t)
	th := setupSharedChannels(t).InitBasic(t)

	channel1 := th.CreateChannel(t, th.BasicTeam)
	channel2 := th.CreateChannel(t, th.BasicTeam)
	channel3 := th.CreateChannel(t, th.BasicTeam)

	data := []struct {
		channelID string
		home      bool
		name      string
		remoteID  string
	}{
		{channelID: channel1.Id, home: true, name: "test_home", remoteID: ""},
		{channelID: channel2.Id, home: false, name: "test_remote", remoteID: model.NewId()},
	}

	for _, d := range data {
		sc := &model.SharedChannel{
			ChannelId: d.channelID,
			TeamId:    th.BasicTeam.Id,
			Home:      d.home,
			ShareName: d.name,
			CreatorId: th.BasicUser.Id,
			RemoteId:  d.remoteID,
		}
		_, err := th.App.ShareChannel(th.Context, sc)
		require.NoError(t, err)
	}

	t.Run("Test checkChannelNotShared: not yet shared channel", func(t *testing.T) {
		err := th.App.checkChannelNotShared(th.Context, channel3.Id)
		assert.NoError(t, err, "unshared channel should not error")
	})

	t.Run("Test checkChannelNotShared: already shared channel", func(t *testing.T) {
		err := th.App.checkChannelNotShared(th.Context, channel1.Id)
		assert.Error(t, err, "already shared channel should error")
	})

	t.Run("Test checkChannelNotShared: invalid channel", func(t *testing.T) {
		err := th.App.checkChannelNotShared(th.Context, model.NewId())
		assert.Error(t, err, "invalid channel should error")
	})

	t.Run("Test checkChannelIsShared: not yet shared channel", func(t *testing.T) {
		err := th.App.checkChannelIsShared(channel3.Id)
		assert.Error(t, err, "unshared channel should error")
	})

	t.Run("Test checkChannelIsShared: already shared channel", func(t *testing.T) {
		err := th.App.checkChannelIsShared(channel1.Id)
		assert.NoError(t, err, "already channel should not error")
	})

	t.Run("Test checkChannelIsShared: invalid channel", func(t *testing.T) {
		err := th.App.checkChannelIsShared(model.NewId())
		assert.Error(t, err, "invalid channel should error")
	})

	t.Run("Test CheckCanInviteToSharedChannel: Home shared channel", func(t *testing.T) {
		err := th.App.CheckCanInviteToSharedChannel(data[0].channelID)
		assert.NoError(t, err, "home channel should allow invites")
	})

	t.Run("Test CheckCanInviteToSharedChannel: Remote shared channel", func(t *testing.T) {
		err := th.App.CheckCanInviteToSharedChannel(data[1].channelID)
		assert.Error(t, err, "home channel should not allow invites")
	})

	t.Run("Test CheckCanInviteToSharedChannel: Invalid shared channel", func(t *testing.T) {
		err := th.App.CheckCanInviteToSharedChannel(model.NewId())
		assert.Error(t, err, "invalid channel should not allow invites")
	})
}

// TestApp_RemoteUnsharing tests the functionality where a shared channel is unshared on one side and triggers an unshare on the remote cluster.
// This test uses a self-referential approach where a server syncs with itself through real HTTP communication.
func TestApp_RemoteUnsharing(t *testing.T) {
	th := setupSharedChannels(t).InitBasic(t)

	ss := th.App.Srv().Store()

	// Get the shared channel service and cast to concrete type
	scsInterface := th.App.Srv().GetSharedChannelSyncService()
	service, ok := scsInterface.(*sharedchannel.Service)
	require.True(t, ok, "Expected sharedchannel.Service concrete type")

	// Ensure services are active
	err := service.Start()
	require.NoError(t, err)

	rcService := th.App.Srv().GetRemoteClusterService()
	if rcService != nil {
		_ = rcService.Start()
	}

	t.Run("remote-initiated unshare with single remote", func(t *testing.T) {
		EnsureCleanState(t, th, ss)

		var syncHandler *SelfReferentialSyncHandler

		// Create a test HTTP server that acts as the "remote" cluster
		testServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if syncHandler != nil {
				syncHandler.HandleRequest(w, r)
			} else {
				writeOKResponse(w)
			}
		}))
		defer testServer.Close()

		// Create a self-referential remote cluster
		selfCluster := &model.RemoteCluster{
			RemoteId:     model.NewId(),
			Name:         "test-remote",
			DisplayName:  "Test Remote",
			SiteURL:      testServer.URL,
			Token:        model.NewId(),
			CreateAt:     model.GetMillis(),
			LastPingAt:   model.GetMillis(),
			CreatorId:    th.BasicUser.Id,
			RemoteTeamId: model.NewId(),
		}
		selfCluster, err = ss.RemoteCluster().Save(selfCluster)
		require.NoError(t, err)

		// Initialize sync handler
		syncHandler = NewSelfReferentialSyncHandler(t, service, selfCluster)

		// Create a shared channel
		channel := th.CreateChannel(t, th.BasicTeam)
		sc := &model.SharedChannel{
			ChannelId:        channel.Id,
			TeamId:           channel.TeamId,
			Home:             true,
			ReadOnly:         false,
			ShareName:        channel.Name,
			ShareDisplayName: channel.DisplayName,
			SharePurpose:     channel.Purpose,
			ShareHeader:      channel.Header,
			CreatorId:        th.BasicUser.Id,
			RemoteId:         "",
		}

		_, err = th.App.ShareChannel(th.Context, sc)
		require.NoError(t, err)

		// Share the channel with the remote
		scr := &model.SharedChannelRemote{
			Id:                model.NewId(),
			ChannelId:         channel.Id,
			CreatorId:         th.BasicUser.Id,
			IsInviteAccepted:  true,
			IsInviteConfirmed: true,
			RemoteId:          selfCluster.RemoteId,
			LastPostUpdateAt:  model.GetMillis(),
		}
		_, err = ss.SharedChannel().SaveRemote(scr)
		require.NoError(t, err)

		// Get post count before "remote-initiated unshare"
		postsBeforeRemove, appErr := th.App.GetPostsPage(th.Context, model.GetPostsOptions{
			ChannelId: channel.Id,
			Page:      0,
			PerPage:   10,
		})
		require.Nil(t, appErr)
		postCountBefore := len(postsBeforeRemove.Posts)

		// Verify the channel is initially shared
		err = th.App.checkChannelIsShared(channel.Id)
		require.NoError(t, err, "Channel should be shared initially")

		// Step 1: Verify the channel is initially shared
		err = th.App.checkChannelIsShared(channel.Id)
		require.NoError(t, err, "Channel should be shared initially")

		// Step 2: Create a sync message that would be sent to the remote
		syncMsg := model.NewSyncMsg(channel.Id)
		syncMsg.Posts = []*model.Post{{
			Id:        model.NewId(),
			ChannelId: channel.Id,
			UserId:    th.BasicUser.Id,
			Message:   "Test message after remote unshare",
			CreateAt:  model.GetMillis(),
		}}

		// Step 3: Simulate receiving ErrChannelIsNotShared from the remote
		// This directly tests the error handling logic without async complexity
		service.HandleChannelNotSharedErrorForTesting(syncMsg, selfCluster)

		// Step 4: Verify the channel is no longer shared locally
		err = th.App.checkChannelIsShared(channel.Id)
		assert.Error(t, err, "Channel should no longer be shared after error handling")

		// Verify a system message was posted to inform users the channel is no longer shared
		postsAfterRemove, appErr := th.App.GetPostsPage(th.Context, model.GetPostsOptions{
			ChannelId: channel.Id,
			Page:      0,
			PerPage:   10,
		})
		require.Nil(t, appErr)

		// Expected: only one notification post when a remote is removed
		assert.Equal(t, postCountBefore+1, len(postsAfterRemove.Posts), "There should be one new post")

		// Find and verify the system message content
		systemPost := firstSharedChannelStatePostInOrderedPage(postsAfterRemove)
		require.NotNil(t, systemPost, "A system post should be created")
		assert.Equal(t, i18n.T("shared_channel.system_message.no_longer_shared", map[string]any{"WorkspaceName": "Test Remote"}), systemPost.Message)
		assert.Equal(t, model.SharedChannelStatePostValueUnshared, systemPost.GetProps()[model.PostPropsSharedChannelState])
		assert.Equal(t, "Test Remote", systemPost.GetProps()[model.PostPropsSharedChannelWorkspaceName])
	})

	t.Run("remote-initiated unshare with multiple remotes", func(t *testing.T) {
		EnsureCleanState(t, th, ss)

		var syncHandler1, syncHandler2 *SelfReferentialSyncHandler

		// Create test HTTP servers for both remotes
		testServer1 := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if syncHandler1 != nil {
				syncHandler1.HandleRequest(w, r)
			} else {
				writeOKResponse(w)
			}
		}))
		defer testServer1.Close()

		testServer2 := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if syncHandler2 != nil {
				syncHandler2.HandleRequest(w, r)
			} else {
				writeOKResponse(w)
			}
		}))
		defer testServer2.Close()

		// Create two self-referential remote clusters
		selfCluster1 := &model.RemoteCluster{
			RemoteId:     model.NewId(),
			Name:         "test-remote-1",
			DisplayName:  "Test Remote 1",
			SiteURL:      testServer1.URL,
			Token:        model.NewId(),
			CreateAt:     model.GetMillis(),
			LastPingAt:   model.GetMillis(),
			CreatorId:    th.BasicUser.Id,
			RemoteTeamId: model.NewId(),
		}
		selfCluster1, err = ss.RemoteCluster().Save(selfCluster1)
		require.NoError(t, err)

		selfCluster2 := &model.RemoteCluster{
			RemoteId:     model.NewId(),
			Name:         "test-remote-2",
			DisplayName:  "Test Remote 2",
			SiteURL:      testServer2.URL,
			Token:        model.NewId(),
			CreateAt:     model.GetMillis(),
			LastPingAt:   model.GetMillis(),
			CreatorId:    th.BasicUser.Id,
			RemoteTeamId: model.NewId(),
		}
		selfCluster2, err = ss.RemoteCluster().Save(selfCluster2)
		require.NoError(t, err)

		// Initialize sync handlers
		syncHandler1 = NewSelfReferentialSyncHandler(t, service, selfCluster1)
		syncHandler2 = NewSelfReferentialSyncHandler(t, service, selfCluster2)

		// Create a shared channel
		channel := th.CreateChannel(t, th.BasicTeam)
		sc := &model.SharedChannel{
			ChannelId:        channel.Id,
			TeamId:           channel.TeamId,
			Home:             true,
			ReadOnly:         false,
			ShareName:        channel.Name,
			ShareDisplayName: channel.DisplayName,
			SharePurpose:     channel.Purpose,
			ShareHeader:      channel.Header,
			CreatorId:        th.BasicUser.Id,
			RemoteId:         "",
		}

		_, err = th.App.ShareChannel(th.Context, sc)
		require.NoError(t, err)

		// Share the channel with both remotes
		scr1 := &model.SharedChannelRemote{
			Id:                model.NewId(),
			ChannelId:         channel.Id,
			CreatorId:         th.BasicUser.Id,
			IsInviteAccepted:  true,
			IsInviteConfirmed: true,
			RemoteId:          selfCluster1.RemoteId,
			LastPostUpdateAt:  model.GetMillis(),
		}
		_, err = ss.SharedChannel().SaveRemote(scr1)
		require.NoError(t, err)

		scr2 := &model.SharedChannelRemote{
			Id:                model.NewId(),
			ChannelId:         channel.Id,
			CreatorId:         th.BasicUser.Id,
			IsInviteAccepted:  true,
			IsInviteConfirmed: true,
			RemoteId:          selfCluster2.RemoteId,
			LastPostUpdateAt:  model.GetMillis(),
		}
		_, err = ss.SharedChannel().SaveRemote(scr2)
		require.NoError(t, err)

		// Verify the channel is shared with both remotes
		hasRemote1, err := ss.SharedChannel().HasRemote(channel.Id, selfCluster1.RemoteId)
		require.NoError(t, err)
		require.True(t, hasRemote1, "Channel should be shared with remote 1")

		hasRemote2, err := ss.SharedChannel().HasRemote(channel.Id, selfCluster2.RemoteId)
		require.NoError(t, err)
		require.True(t, hasRemote2, "Channel should be shared with remote 2")

		// Step 1: Verify the channel is initially shared with both remotes
		err = th.App.checkChannelIsShared(channel.Id)
		require.NoError(t, err, "Channel should be shared initially")

		// Step 2: Create a post in the channel to trigger sync activity
		post := &model.Post{
			ChannelId: channel.Id,
			UserId:    th.BasicUser.Id,
			Message:   "Test message after remote 1 unshare",
		}
		_, _, appErr := th.App.CreatePost(th.Context, post, channel, model.CreatePostFlags{})
		require.Nil(t, appErr)

		// Get post count after creating the test post but before "remote-initiated unshare"
		postsBeforeRemove, appErr := th.App.GetPostsPage(th.Context, model.GetPostsOptions{
			ChannelId: channel.Id,
			Page:      0,
			PerPage:   10,
		})
		require.Nil(t, appErr)
		postCountBefore := len(postsBeforeRemove.Posts)

		// Step 3: Create a sync message for remote 1
		syncMsg := model.NewSyncMsg(channel.Id)
		syncMsg.Posts = []*model.Post{{
			Id:        model.NewId(),
			ChannelId: channel.Id,
			UserId:    th.BasicUser.Id,
			Message:   "Test message after remote 1 unshare",
			CreateAt:  model.GetMillis(),
		}}

		// Step 4: Simulate remote 1 returning ErrChannelIsNotShared
		service.HandleChannelNotSharedErrorForTesting(syncMsg, selfCluster1)

		// Verify we now have only 1 remote (remote 2)
		remotes, err := ss.SharedChannel().GetRemotes(0, 10, model.SharedChannelRemoteFilterOpts{
			ChannelId: channel.Id,
		})
		require.NoError(t, err)
		require.Len(t, remotes, 1, "Expected 1 remote after removing remote 1")
		t.Logf("Number of remotes after unshare: %d", len(remotes))

		// The expected behavior is that only the specific remote should be removed,
		// with the channel remaining shared with other remotes.
		err = th.App.checkChannelIsShared(channel.Id)

		// The channel should still be shared with remote2, so this should pass
		assert.NoError(t, err, "Channel should still be shared with other remotes")

		// Verify remote 1 is no longer in shared channel
		hasRemote1After, err := ss.SharedChannel().HasRemote(channel.Id, selfCluster1.RemoteId)
		require.NoError(t, err)
		require.False(t, hasRemote1After, "Channel should no longer be shared with remote 1")

		// Check if remote 2 is still associated with the channel
		// Expected behavior: remote 2 should still be associated
		hasRemote2After, err := ss.SharedChannel().HasRemote(channel.Id, selfCluster2.RemoteId)
		require.NoError(t, err)
		assert.True(t, hasRemote2After, "Channel should still be shared with remote 2")

		// Verify a system message was posted about remote 1 unsharing
		postsAfterRemove, appErr := th.App.GetPostsPage(th.Context, model.GetPostsOptions{
			ChannelId: channel.Id,
			Page:      0,
			PerPage:   10,
		})
		require.Nil(t, appErr)

		// Expected: only one notification post when a remote is removed
		assert.Equal(t, postCountBefore+1, len(postsAfterRemove.Posts), "There should be one new post")

		// Find and verify the system message content
		systemPost := firstSharedChannelStatePostInOrderedPage(postsAfterRemove)
		require.NotNil(t, systemPost, "A system post should be created")
		assert.Equal(t, i18n.T("shared_channel.system_message.no_longer_shared", map[string]any{"WorkspaceName": "Test Remote 1"}), systemPost.Message)
		assert.Equal(t, model.SharedChannelStatePostValueUnshared, systemPost.GetProps()[model.PostPropsSharedChannelState])
		assert.Equal(t, "Test Remote 1", systemPost.GetProps()[model.PostPropsSharedChannelWorkspaceName])
	})
}

func TestSyncMessageErrChannelNotSharedResponse(t *testing.T) {
	th := setupSharedChannels(t).InitBasic(t)

	// Setup: Create a shared channel and remote cluster
	ss := th.App.Srv().Store()

	// Get the shared channel service and cast to concrete type
	scsInterface := th.App.Srv().GetSharedChannelSyncService()
	service, ok := scsInterface.(*sharedchannel.Service)
	require.True(t, ok, "Expected sharedchannel.Service concrete type")

	channel := th.CreateChannel(t, th.BasicTeam)
	sc := &model.SharedChannel{
		ChannelId:        channel.Id,
		TeamId:           th.BasicTeam.Id,
		Home:             true,
		ShareName:        channel.Name,
		ShareDisplayName: channel.DisplayName,
		CreatorId:        th.BasicUser.Id,
		RemoteId:         "",
	}
	_, err := ss.SharedChannel().Save(sc)
	require.NoError(t, err)

	// Create a self-referential remote cluster
	selfCluster := &model.RemoteCluster{
		RemoteId:     model.NewId(),
		Name:         "test-remote",
		DisplayName:  "Test Remote",
		SiteURL:      "https://test.example.com",
		Token:        model.NewId(),
		CreateAt:     model.GetMillis(),
		LastPingAt:   model.GetMillis(),
		CreatorId:    th.BasicUser.Id,
		RemoteTeamId: model.NewId(),
	}
	selfCluster, err = ss.RemoteCluster().Save(selfCluster)
	require.NoError(t, err)

	// Create shared channel remote
	scr := &model.SharedChannelRemote{
		Id:                model.NewId(),
		ChannelId:         channel.Id,
		CreatorId:         th.BasicUser.Id,
		IsInviteAccepted:  true,
		IsInviteConfirmed: true,
		RemoteId:          selfCluster.RemoteId,
		LastPostCreateAt:  model.GetMillis(),
		LastPostUpdateAt:  model.GetMillis(),
	}
	_, err = ss.SharedChannel().SaveRemote(scr)
	require.NoError(t, err)

	// Verify channel is initially shared
	hasRemote, err := ss.SharedChannel().HasRemote(channel.Id, selfCluster.RemoteId)
	require.NoError(t, err)
	require.True(t, hasRemote, "Channel should be shared with remote initially")

	// Test: Simulate sync message callback receiving ErrChannelNotShared response
	syncMsg := model.NewSyncMsg(channel.Id)
	syncMsg.Posts = []*model.Post{{
		Id:        model.NewId(),
		ChannelId: channel.Id,
		UserId:    th.BasicUser.Id,
		Message:   "Test sync message",
		CreateAt:  model.GetMillis(),
	}}

	// Create a response that simulates the remote returning ErrChannelNotShared
	response := &remotecluster.Response{
		Status: "fail",
		Err:    "cannot process sync message; channel is no longer shared: " + channel.Id,
	}

	// Test the complete flow by simulating what happens in sendSyncMsgToRemote callback
	// This tests the fixed error detection logic that checks rcResp.Err
	var callbackTriggered bool
	mockCallback := func(_ /*rcMsg*/ model.RemoteClusterMsg, rc *model.RemoteCluster, rcResp *remotecluster.Response, _ /*errResp*/ error) {
		callbackTriggered = true

		// This simulates the fixed logic in sync_send_remote.go
		if rcResp != nil && !rcResp.IsSuccess() && strings.Contains(rcResp.Err, "channel is no longer shared") {
			service.HandleChannelNotSharedErrorForTesting(syncMsg, rc)
		}
	}

	// Trigger the callback with our mock response
	mockCallback(model.RemoteClusterMsg{}, selfCluster, response, nil)

	// Verify the callback was triggered
	require.True(t, callbackTriggered, "Callback should have been triggered")

	// Verify the channel is no longer shared with the remote
	hasRemoteAfter, err := ss.SharedChannel().HasRemote(channel.Id, selfCluster.RemoteId)
	require.NoError(t, err)
	require.False(t, hasRemoteAfter, "Channel should no longer be shared with remote after error")

	// Verify a system message was posted
	posts, appErr := th.App.GetPostsPage(th.Context, model.GetPostsOptions{
		ChannelId: channel.Id,
		Page:      0,
		PerPage:   10,
	})
	require.Nil(t, appErr)

	// Find the system message
	systemPost := firstSharedChannelStatePostInOrderedPage(posts)
	require.NotNil(t, systemPost, "System message should be posted when channel becomes unshared")
	assert.Equal(t, i18n.T("shared_channel.system_message.no_longer_shared", map[string]any{"WorkspaceName": "Test Remote"}), systemPost.Message)
	assert.Equal(t, model.SharedChannelStatePostValueUnshared, systemPost.GetProps()[model.PostPropsSharedChannelState])
	assert.Equal(t, "Test Remote", systemPost.GetProps()[model.PostPropsSharedChannelWorkspaceName])
}

func TestSharedChannelReceiveFiles(t *testing.T) {
	mainHelper.Parallel(t)
	th := setupSharedChannels(t).InitBasic(t)

	ss := th.App.Srv().Store()
	service, ok := th.App.Srv().GetSharedChannelSyncService().(*sharedchannel.Service)
	require.True(t, ok)

	testServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		writeOKResponse(w)
	}))
	defer testServer.Close()

	rc, err := ss.RemoteCluster().Save(&model.RemoteCluster{
		RemoteId:    model.NewId(),
		Name:        "file-edit-remote",
		SiteURL:     testServer.URL,
		CreateAt:    model.GetMillis(),
		LastPingAt:  model.GetMillis(),
		Token:       model.NewId(),
		CreatorId:   th.BasicUser.Id,
		RemoteToken: model.NewId(),
	})
	require.NoError(t, err)

	channel := th.CreateChannel(t, th.BasicTeam)
	_, err = th.App.ShareChannel(th.Context, &model.SharedChannel{
		ChannelId: channel.Id,
		TeamId:    th.BasicTeam.Id,
		Home:      true,
		ShareName: "file-edit-sync",
		CreatorId: th.BasicUser.Id,
	})
	require.NoError(t, err)
	_, err = ss.SharedChannel().SaveRemote(&model.SharedChannelRemote{
		Id:                model.NewId(),
		ChannelId:         channel.Id,
		CreatorId:         th.BasicUser.Id,
		RemoteId:          rc.RemoteId,
		IsInviteAccepted:  true,
		IsInviteConfirmed: true,
	})
	require.NoError(t, err)

	remoteUserID := model.NewId()
	remoteUser := &model.User{
		Id:       remoteUserID,
		Username: "remote" + remoteUserID[:8],
		Email:    "remote" + remoteUserID[:8] + "@example.com",
		Roles:    model.SystemUserRoleId,
	}

	receive := func(t *testing.T, syncMsg *model.SyncMsg) {
		t.Helper()
		payload, jsonErr := syncMsg.ToJSON()
		require.NoError(t, jsonErr)

		response := &remotecluster.Response{}
		require.NoError(t, service.OnReceiveSyncMessageForTesting(model.RemoteClusterMsg{
			Topic:   sharedchannel.TopicSync,
			Payload: payload,
		}, rc, response))

		var syncResp model.SyncResponse
		require.NoError(t, json.Unmarshal(response.Payload, &syncResp))
		require.Empty(t, syncResp.UserErrors)
		require.Empty(t, syncResp.PostErrors)
	}

	otherUserOfRemoteID := model.NewId()
	otherUserOfRemote := &model.User{
		Id:       otherUserOfRemoteID,
		Username: "remote" + otherUserOfRemoteID[:8],
		Email:    "remote" + otherUserOfRemoteID[:8] + "@example.com",
		Roles:    model.SystemUserRoleId,
	}

	syncUsers := model.NewSyncMsg(channel.Id)
	syncUsers.Users = map[string]*model.User{
		remoteUserID:        remoteUser.DeepCopy(),
		otherUserOfRemoteID: otherUserOfRemote.DeepCopy(),
	}
	receive(t, syncUsers)

	otherRemoteUser, err := ss.User().Save(th.Context, &model.User{
		Username: "otherremote" + model.NewId()[:8],
		Email:    "otherremote" + model.NewId()[:8] + "@example.com",
		RemoteId: new(model.NewId()),
	})
	require.NoError(t, err)

	otherChannel := th.CreateChannel(t, th.BasicTeam)

	// Mirrors the remote's upload: the file is saved unattached, created by the
	// uploading user and tagged with the remote that sent it.
	upload := func(t *testing.T, userID, remoteID, channelID string) *model.FileInfo {
		t.Helper()
		data := []byte("attachment added by edit")
		us, appErr := th.App.CreateUploadSession(th.Context, &model.UploadSession{
			Id:        model.NewId(),
			Type:      model.UploadTypeAttachment,
			UserId:    userID,
			ChannelId: channelID,
			Filename:  "edit.txt",
			FileSize:  int64(len(data)),
			RemoteId:  remoteID,
		})
		require.Nil(t, appErr)
		info, appErr := th.App.UploadData(th.Context, us, bytes.NewReader(data))
		require.Nil(t, appErr)
		require.Empty(t, info.PostId)
		return info
	}

	createRemotePost := func(t *testing.T, fileIDs ...string) *model.Post {
		t.Helper()
		now := model.GetMillis()
		post := &model.Post{
			Id:        model.NewId(),
			ChannelId: channel.Id,
			UserId:    remoteUserID,
			Message:   "original",
			FileIds:   fileIDs,
			CreateAt:  now,
			UpdateAt:  now,
		}
		syncMsg := model.NewSyncMsg(channel.Id)
		syncMsg.Users = map[string]*model.User{remoteUserID: remoteUser.DeepCopy()}
		syncMsg.Posts = []*model.Post{post.Clone()}
		receive(t, syncMsg)
		return post
	}

	editRemotePost := func(t *testing.T, post *model.Post, userID string, fileIDs ...string) {
		t.Helper()
		edited := post.Clone()
		edited.UserId = userID
		edited.Message = post.Message + " edited"
		edited.FileIds = fileIDs
		edited.EditAt = model.GetMillis()
		edited.UpdateAt = edited.EditAt
		syncMsg := model.NewSyncMsg(channel.Id)
		syncMsg.Posts = []*model.Post{edited}
		receive(t, syncMsg)
	}

	assertNotAttached := func(t *testing.T, postID string, info *model.FileInfo) {
		t.Helper()
		saved, appErr := th.App.GetSinglePost(th.Context, postID, false)
		require.Nil(t, appErr)
		assert.NotContains(t, saved.FileIds, info.Id)

		savedInfo, appErr := th.App.GetFileInfo(th.Context, info.Id)
		require.Nil(t, appErr)
		assert.Equal(t, info.PostId, savedInfo.PostId)
		assert.Equal(t, info.ChannelId, savedInfo.ChannelId)
	}

	receiveUploadCreate := func(t *testing.T, userID string) (string, error) {
		t.Helper()
		sessionID := model.NewId()
		payload, jsonErr := json.Marshal(&model.UploadSession{
			Id:        sessionID,
			Type:      model.UploadTypeAttachment,
			UserId:    userID,
			ChannelId: channel.Id,
			Filename:  "upload.txt",
			FileSize:  10,
			ReqFileId: model.NewId(),
		})
		require.NoError(t, jsonErr)
		return sessionID, service.OnReceiveUploadCreateForTesting(model.NewRemoteClusterMsg(sharedchannel.TopicUploadCreate, payload), rc, &remotecluster.Response{})
	}

	t.Run("upload session for a user of the remote is created", func(t *testing.T) {
		sessionID, err := receiveUploadCreate(t, remoteUserID)
		require.NoError(t, err)

		saved, err := ss.UploadSession().Get(th.Context, sessionID)
		require.NoError(t, err)
		assert.Equal(t, remoteUserID, saved.UserId)
		assert.Equal(t, rc.RemoteId, saved.RemoteId)
	})

	rejectedUsers := map[string]string{
		"a local user":                   th.BasicUser.Id,
		"a user of a different remote":   otherRemoteUser.Id,
		"a user that does not exist yet": model.NewId(),
	}
	for name, userID := range rejectedUsers {
		t.Run("upload session for "+name+" is rejected", func(t *testing.T) {
			sessionID, err := receiveUploadCreate(t, userID)
			require.Error(t, err)

			_, err = ss.UploadSession().Get(th.Context, sessionID)
			var nfErr *store.ErrNotFound
			require.ErrorAs(t, err, &nfErr)
		})
	}

	t.Run("a remote post keeps ids of files that have not arrived yet", func(t *testing.T) {
		info := upload(t, remoteUserID, rc.RemoteId, channel.Id)
		pendingID := model.NewId()

		post := createRemotePost(t, info.Id, pendingID)

		saved, appErr := th.App.GetSinglePost(th.Context, post.Id, false)
		require.Nil(t, appErr)
		assert.ElementsMatch(t, model.StringArray{info.Id, pendingID}, saved.FileIds)
	})

	t.Run("file uploaded by the remote is attached when the post is created", func(t *testing.T) {
		info := upload(t, remoteUserID, rc.RemoteId, channel.Id)

		post := createRemotePost(t, info.Id)

		saved, appErr := th.App.GetSinglePost(th.Context, post.Id, false)
		require.Nil(t, appErr)
		assert.Equal(t, model.StringArray{info.Id}, saved.FileIds)

		savedInfo, appErr := th.App.GetFileInfo(th.Context, info.Id)
		require.Nil(t, appErr)
		assert.Equal(t, post.Id, savedInfo.PostId)
	})

	foreignFiles := map[string]func(t *testing.T) *model.FileInfo{
		"a file uploaded with no user": func(t *testing.T) *model.FileInfo {
			info, appErr := th.App.UploadFile(th.Context, []byte("plugin file"), channel.Id, "nouser.txt")
			require.Nil(t, appErr)
			require.Equal(t, "nouser", info.CreatorId)
			return info
		},
		"a file uploaded by a different remote": func(t *testing.T) *model.FileInfo {
			return upload(t, remoteUserID, model.NewId(), channel.Id)
		},
		"a file uploaded to a different channel": func(t *testing.T) *model.FileInfo {
			return upload(t, remoteUserID, rc.RemoteId, otherChannel.Id)
		},
		"a file uploaded for a different user of the remote": func(t *testing.T) *model.FileInfo {
			return upload(t, otherUserOfRemote.Id, rc.RemoteId, channel.Id)
		},
		"a file attached to another post": func(t *testing.T) *model.FileInfo {
			info := upload(t, remoteUserID, rc.RemoteId, channel.Id)
			createRemotePost(t, info.Id)
			attached, appErr := th.App.GetFileInfo(th.Context, info.Id)
			require.Nil(t, appErr)
			require.NotEmpty(t, attached.PostId)
			return attached
		},
	}
	// Each post also lists a file the remote may attach, which must be kept.
	assertOnlyOwnFileAttached := func(t *testing.T, postID string, own, foreign *model.FileInfo) {
		t.Helper()
		assertNotAttached(t, postID, foreign)

		saved, appErr := th.App.GetSinglePost(th.Context, postID, false)
		require.Nil(t, appErr)
		assert.Equal(t, model.StringArray{own.Id}, saved.FileIds)

		ownInfo, appErr := th.App.GetFileInfo(th.Context, own.Id)
		require.Nil(t, appErr)
		assert.Equal(t, postID, ownInfo.PostId)
	}

	for name, newFile := range foreignFiles {
		t.Run("a remote post cannot be created with "+name, func(t *testing.T) {
			own := upload(t, remoteUserID, rc.RemoteId, channel.Id)
			foreign := newFile(t)

			post := createRemotePost(t, own.Id, foreign.Id)

			assertOnlyOwnFileAttached(t, post.Id, own, foreign)
		})

		t.Run("a remote edit cannot attach "+name, func(t *testing.T) {
			own := upload(t, remoteUserID, rc.RemoteId, channel.Id)
			post := createRemotePost(t, own.Id)
			foreign := newFile(t)

			editRemotePost(t, post, remoteUserID, own.Id, foreign.Id)

			assertOnlyOwnFileAttached(t, post.Id, own, foreign)
		})
	}

	t.Run("file added by a remote edit is attached to the post", func(t *testing.T) {
		post := createRemotePost(t)
		info := upload(t, remoteUserID, rc.RemoteId, channel.Id)

		editRemotePost(t, post, remoteUserID, info.Id)

		saved, appErr := th.App.GetSinglePost(th.Context, post.Id, false)
		require.Nil(t, appErr)
		assert.Equal(t, "original edited", saved.Message)
		assert.Equal(t, model.StringArray{info.Id}, saved.FileIds)

		savedInfo, appErr := th.App.GetFileInfo(th.Context, info.Id)
		require.Nil(t, appErr)
		assert.Equal(t, post.Id, savedInfo.PostId)

		post.Message = saved.Message
		editRemotePost(t, post, remoteUserID, info.Id)

		saved, appErr = th.App.GetSinglePost(th.Context, post.Id, false)
		require.Nil(t, appErr)
		assert.Equal(t, "original edited edited", saved.Message)
		assert.Equal(t, model.StringArray{info.Id}, saved.FileIds)

		savedInfo, appErr = th.App.GetFileInfo(th.Context, info.Id)
		require.Nil(t, appErr)
		assert.Equal(t, post.Id, savedInfo.PostId)
		assert.Zero(t, savedInfo.DeleteAt)
	})

	t.Run("a remote edit keeps a file already on the post", func(t *testing.T) {
		post := createRemotePost(t)
		info := upload(t, otherUserOfRemote.Id, rc.RemoteId, channel.Id)
		require.NoError(t, ss.FileInfo().AttachToPost(th.Context, info.Id, post.Id, channel.Id, otherUserOfRemote.Id))
		stored, err := ss.Post().GetSingle(th.Context, post.Id, false)
		require.NoError(t, err)
		stored.FileIds = model.StringArray{info.Id}
		_, err = ss.Post().Overwrite(th.Context, stored)
		require.NoError(t, err)

		editRemotePost(t, post, remoteUserID, info.Id)

		saved, appErr := th.App.GetSinglePost(th.Context, post.Id, false)
		require.Nil(t, appErr)
		assert.Equal(t, "original edited", saved.Message)
		assert.Equal(t, model.StringArray{info.Id}, saved.FileIds)

		infos, err := ss.FileInfo().GetByIds([]string{info.Id}, true, false, true)
		require.NoError(t, err)
		require.Len(t, infos, 1)
		assert.Equal(t, post.Id, infos[0].PostId)
		assert.Zero(t, infos[0].DeleteAt)
	})

	t.Run("a remote edit cannot attach a local user's file by claiming that user", func(t *testing.T) {
		post := createRemotePost(t)
		localInfo := upload(t, th.BasicUser.Id, "", channel.Id)

		editRemotePost(t, post, th.BasicUser.Id, localInfo.Id)

		saved, appErr := th.App.GetSinglePost(th.Context, post.Id, false)
		require.Nil(t, appErr)
		assert.Empty(t, saved.FileIds)

		savedInfo, appErr := th.App.GetFileInfo(th.Context, localInfo.Id)
		require.Nil(t, appErr)
		assert.Empty(t, savedInfo.PostId)
	})
}

type handlerRecordingCluster struct {
	testlib.FakeClusterInterface
	handlers map[model.ClusterEvent]einterfaces.ClusterMessageHandler
}

func (c *handlerRecordingCluster) RegisterClusterMessageHandler(event model.ClusterEvent, h einterfaces.ClusterMessageHandler) {
	c.handlers[event] = h
}

func TestSharedChannelSyncFromFollowerNode(t *testing.T) {
	mainHelper.Parallel(t)
	th := setupSharedChannels(t).InitBasic(t)

	service, ok := th.Server.GetSharedChannelSyncService().(*sharedchannel.Service)
	require.True(t, ok)
	require.True(t, service.Active())

	testCluster := &handlerRecordingCluster{handlers: map[model.ClusterEvent]einterfaces.ClusterMessageHandler{}}
	th.Server.Platform().SetCluster(testCluster)
	th.Server.registerClusterHandlers()
	th.App.Srv().SetLicense(model.NewTestLicenseSKU(model.LicenseShortSkuProfessional, "cluster"))
	th.App.UpdateConfig(func(cfg *model.Config) { *cfg.ClusterSettings.Enable = true })
	th.Server.InvokeClusterLeaderChangedListeners()
	require.False(t, th.Server.IsLeader())
	require.Eventually(t, func() bool { return !service.Active() }, 5*time.Second, 10*time.Millisecond)

	rc, err := th.App.Srv().Store().RemoteCluster().Save(&model.RemoteCluster{
		Name:      "remote",
		SiteURL:   "http://example.com",
		Token:     model.NewId(),
		CreatorId: th.BasicUser.Id,
	})
	require.NoError(t, err)
	_, err = th.App.Srv().Store().SharedChannel().SaveUser(&model.SharedChannelUser{
		UserId:    th.BasicUser.Id,
		RemoteId:  rc.RemoteId,
		ChannelId: th.BasicChannel.Id,
	})
	require.NoError(t, err)

	type forwardedTask struct {
		ChannelID string `json:"channel_id"`
		RemoteID  string `json:"remote_id"`
	}
	forwarded := func() []*model.ClusterMessage {
		return testCluster.SelectMessages(func(msg *model.ClusterMessage) bool {
			return msg.Event == model.ClusterEventSharedChannelSyncTask
		})
	}

	_, appErr := th.App.PatchUser(th.Context, th.BasicUser.Id, &model.UserPatch{FirstName: new("Renamed")}, false)
	require.Nil(t, appErr)
	require.Eventually(t, func() bool { return len(forwarded()) == 1 }, 10*time.Second, 50*time.Millisecond,
		"a profile change on a follower must be sent to the leader")
	var task forwardedTask
	require.NoError(t, json.Unmarshal(forwarded()[0].Data, &task))
	assert.Equal(t, th.BasicChannel.Id, task.ChannelID)
	assert.Equal(t, rc.RemoteId, task.RemoteID)

	require.NoError(t, th.App.SyncSharedChannel(th.BasicChannel.Id), "plugins run on every node, so a follower must accept a forced sync")
	require.Eventually(t, func() bool { return len(forwarded()) == 2 }, 10*time.Second, 50*time.Millisecond)
	task = forwardedTask{}
	require.NoError(t, json.Unmarshal(forwarded()[1].Data, &task))
	assert.Equal(t, th.BasicChannel.Id, task.ChannelID)
	assert.Empty(t, task.RemoteID)
	assert.False(t, service.HasPendingTasksForTesting())

	handler := testCluster.handlers[model.ClusterEventSharedChannelSyncTask]
	require.NotNil(t, handler)
	handler(forwarded()[0])
	assert.False(t, service.HasPendingTasksForTesting(), "only the leader queues a received task")

	th.App.UpdateConfig(func(cfg *model.Config) { *cfg.ClusterSettings.Enable = false })
	th.Server.InvokeClusterLeaderChangedListeners()
	require.Eventually(t, service.Active, 5*time.Second, 10*time.Millisecond)

	require.False(t, service.HasPendingTasksForTesting())
	handler(forwarded()[0])
	require.Eventually(t, service.HasPendingTasksForTesting, 5*time.Second, 10*time.Millisecond,
		"the leader must queue the received task, which stays queued for retry since the remote is offline")
}

// TestUninviteRemoteFromChannel_OnlyRemovesRequestedRemote verifies that when a channel has multiple
// remotes (including unconfirmed), uninviting one remote only removes that remote and does not
// trigger unshare. This guards the IncludeUnconfirmed fix in unshareChannelIfNoActiveRemotes.
func TestUninviteRemoteFromChannel_OnlyRemovesRequestedRemote(t *testing.T) {
	mainHelper.Parallel(t)
	th := setupSharedChannels(t).InitBasic(t)
	ss := th.App.Srv().Store()

	t.Run("uninvite one of two remotes (one confirmed, one unconfirmed) leaves channel shared and other remote present", func(t *testing.T) {
		channel := th.CreateChannel(t, th.BasicTeam)
		sc := &model.SharedChannel{
			ChannelId:        channel.Id,
			TeamId:           channel.TeamId,
			Home:             true,
			ShareName:        channel.Name,
			ShareDisplayName: channel.DisplayName,
			CreatorId:        th.BasicUser.Id,
			RemoteId:         "",
		}
		_, err := th.App.ShareChannel(th.Context, sc)
		require.NoError(t, err)

		rc1 := &model.RemoteCluster{
			RemoteId:     model.NewId(),
			Name:         "remote-1",
			DisplayName:  "Remote 1",
			SiteURL:      "https://r1.example.com",
			Token:        model.NewId(),
			CreateAt:     model.GetMillis(),
			LastPingAt:   model.GetMillis(),
			CreatorId:    th.BasicUser.Id,
			RemoteTeamId: model.NewId(),
		}
		rc1, err = ss.RemoteCluster().Save(rc1)
		require.NoError(t, err)

		rc2 := &model.RemoteCluster{
			RemoteId:     model.NewId(),
			Name:         "remote-2",
			DisplayName:  "Remote 2",
			SiteURL:      "https://r2.example.com",
			Token:        model.NewId(),
			CreateAt:     model.GetMillis(),
			LastPingAt:   model.GetMillis(),
			CreatorId:    th.BasicUser.Id,
			RemoteTeamId: model.NewId(),
		}
		rc2, err = ss.RemoteCluster().Save(rc2)
		require.NoError(t, err)

		// Remote 1: confirmed
		scr1 := &model.SharedChannelRemote{
			Id:                model.NewId(),
			ChannelId:         channel.Id,
			CreatorId:         th.BasicUser.Id,
			IsInviteAccepted:  true,
			IsInviteConfirmed: true,
			RemoteId:          rc1.RemoteId,
			LastPostUpdateAt:  model.GetMillis(),
		}
		_, err = ss.SharedChannel().SaveRemote(scr1)
		require.NoError(t, err)

		// Remote 2: unconfirmed (would be ignored by GetRemotes when IncludeUnconfirmed is false)
		scr2 := &model.SharedChannelRemote{
			Id:                model.NewId(),
			ChannelId:         channel.Id,
			CreatorId:         th.BasicUser.Id,
			IsInviteAccepted:  false,
			IsInviteConfirmed: false,
			RemoteId:          rc2.RemoteId,
			LastPostUpdateAt:  model.GetMillis(),
		}
		_, err = ss.SharedChannel().SaveRemote(scr2)
		require.NoError(t, err)

		// Uninvite the confirmed remote (remote 1)
		err = th.App.UninviteRemoteFromChannel(channel.Id, rc1.RemoteId)
		require.NoError(t, err)

		// Channel must still be shared (unshareChannelIfNoActiveRemotes must not have run)
		err = th.App.checkChannelIsShared(channel.Id)
		require.NoError(t, err, "Channel should still be shared when an unconfirmed remote remains")

		// Remote 1 must be gone (soft-deleted)
		has1, err := ss.SharedChannel().HasRemote(channel.Id, rc1.RemoteId)
		require.NoError(t, err)
		require.False(t, has1, "Uninvited remote should no longer be present")

		// Remote 2 (unconfirmed) must still be present
		has2, err := ss.SharedChannel().HasRemote(channel.Id, rc2.RemoteId)
		require.NoError(t, err)
		require.True(t, has2, "Other remote (unconfirmed) should still be present")

		// Uninvite posts a shared-channel state system message with the uninvited remote's display name
		postsPage, appErr := th.App.GetPostsPage(th.Context, model.GetPostsOptions{
			ChannelId: channel.Id,
			Page:      0,
			PerPage:   20,
		})
		require.Nil(t, appErr)
		uninvitePost := firstSharedChannelStatePostInOrderedPage(postsPage)
		require.NotNil(t, uninvitePost, "expected a system_shared_chan_state post after uninvite")
		assert.Equal(t, channel.Id, uninvitePost.ChannelId)
		assert.Equal(t, model.SharedChannelStatePostValueUnshared, uninvitePost.GetProps()[model.PostPropsSharedChannelState])
		assert.Equal(t, rc1.DisplayName, uninvitePost.GetProps()[model.PostPropsSharedChannelWorkspaceName])
		assert.Equal(t, i18n.T("shared_channel.system_message.no_longer_shared", map[string]any{"WorkspaceName": rc1.DisplayName}), uninvitePost.Message)
	})

	t.Run("uninvite one of two confirmed remotes leaves channel shared and other remote present", func(t *testing.T) {
		channel := th.CreateChannel(t, th.BasicTeam)
		sc := &model.SharedChannel{
			ChannelId:        channel.Id,
			TeamId:           channel.TeamId,
			Home:             true,
			ShareName:        channel.Name,
			ShareDisplayName: channel.DisplayName,
			CreatorId:        th.BasicUser.Id,
			RemoteId:         "",
		}
		_, err := th.App.ShareChannel(th.Context, sc)
		require.NoError(t, err)

		rc1 := &model.RemoteCluster{
			RemoteId:     model.NewId(),
			Name:         "remote-a",
			DisplayName:  "Remote A",
			SiteURL:      "https://ra.example.com",
			Token:        model.NewId(),
			CreateAt:     model.GetMillis(),
			LastPingAt:   model.GetMillis(),
			CreatorId:    th.BasicUser.Id,
			RemoteTeamId: model.NewId(),
		}
		rc1, err = ss.RemoteCluster().Save(rc1)
		require.NoError(t, err)

		rc2 := &model.RemoteCluster{
			RemoteId:     model.NewId(),
			Name:         "remote-b",
			DisplayName:  "Remote B",
			SiteURL:      "https://rb.example.com",
			Token:        model.NewId(),
			CreateAt:     model.GetMillis(),
			LastPingAt:   model.GetMillis(),
			CreatorId:    th.BasicUser.Id,
			RemoteTeamId: model.NewId(),
		}
		rc2, err = ss.RemoteCluster().Save(rc2)
		require.NoError(t, err)

		scr1 := &model.SharedChannelRemote{
			Id:                model.NewId(),
			ChannelId:         channel.Id,
			CreatorId:         th.BasicUser.Id,
			IsInviteAccepted:  true,
			IsInviteConfirmed: true,
			RemoteId:          rc1.RemoteId,
			LastPostUpdateAt:  model.GetMillis(),
		}
		_, err = ss.SharedChannel().SaveRemote(scr1)
		require.NoError(t, err)

		scr2 := &model.SharedChannelRemote{
			Id:                model.NewId(),
			ChannelId:         channel.Id,
			CreatorId:         th.BasicUser.Id,
			IsInviteAccepted:  true,
			IsInviteConfirmed: true,
			RemoteId:          rc2.RemoteId,
			LastPostUpdateAt:  model.GetMillis(),
		}
		_, err = ss.SharedChannel().SaveRemote(scr2)
		require.NoError(t, err)

		err = th.App.UninviteRemoteFromChannel(channel.Id, rc1.RemoteId)
		require.NoError(t, err)

		err = th.App.checkChannelIsShared(channel.Id)
		require.NoError(t, err, "Channel should still be shared with the other remote")

		has1, err := ss.SharedChannel().HasRemote(channel.Id, rc1.RemoteId)
		require.NoError(t, err)
		require.False(t, has1, "Uninvited remote should no longer be present")

		has2, err := ss.SharedChannel().HasRemote(channel.Id, rc2.RemoteId)
		require.NoError(t, err)
		require.True(t, has2, "Other remote should still be present")
	})

	t.Run("uninvite the only non-deleted remote (other is already deleted) unshares the channel", func(t *testing.T) {
		channel := th.CreateChannel(t, th.BasicTeam)
		sc := &model.SharedChannel{
			ChannelId:        channel.Id,
			TeamId:           channel.TeamId,
			Home:             true,
			ShareName:        channel.Name,
			ShareDisplayName: channel.DisplayName,
			CreatorId:        th.BasicUser.Id,
			RemoteId:         "",
		}
		_, err := th.App.ShareChannel(th.Context, sc)
		require.NoError(t, err)

		rc1 := &model.RemoteCluster{
			RemoteId:     model.NewId(),
			Name:         "remote-deleted",
			DisplayName:  "Remote Deleted",
			SiteURL:      "https://rd.example.com",
			Token:        model.NewId(),
			CreateAt:     model.GetMillis(),
			LastPingAt:   model.GetMillis(),
			CreatorId:    th.BasicUser.Id,
			RemoteTeamId: model.NewId(),
		}
		rc1, err = ss.RemoteCluster().Save(rc1)
		require.NoError(t, err)

		rc2 := &model.RemoteCluster{
			RemoteId:     model.NewId(),
			Name:         "remote-active",
			DisplayName:  "Remote Active",
			SiteURL:      "https://ra.example.com",
			Token:        model.NewId(),
			CreateAt:     model.GetMillis(),
			LastPingAt:   model.GetMillis(),
			CreatorId:    th.BasicUser.Id,
			RemoteTeamId: model.NewId(),
		}
		rc2, err = ss.RemoteCluster().Save(rc2)
		require.NoError(t, err)

		scr1 := &model.SharedChannelRemote{
			Id:                model.NewId(),
			ChannelId:         channel.Id,
			CreatorId:         th.BasicUser.Id,
			IsInviteAccepted:  true,
			IsInviteConfirmed: true,
			RemoteId:          rc1.RemoteId,
			LastPostUpdateAt:  model.GetMillis(),
		}
		_, err = ss.SharedChannel().SaveRemote(scr1)
		require.NoError(t, err)

		scr2 := &model.SharedChannelRemote{
			Id:                model.NewId(),
			ChannelId:         channel.Id,
			CreatorId:         th.BasicUser.Id,
			IsInviteAccepted:  true,
			IsInviteConfirmed: true,
			RemoteId:          rc2.RemoteId,
			LastPostUpdateAt:  model.GetMillis(),
		}
		_, err = ss.SharedChannel().SaveRemote(scr2)
		require.NoError(t, err)

		// Soft-delete the first remote so only one active remote remains
		_, err = ss.SharedChannel().DeleteRemote(scr1.Id)
		require.NoError(t, err)

		// Channel is still shared (one active remote)
		err = th.App.checkChannelIsShared(channel.Id)
		require.NoError(t, err, "Channel should still be shared with the active remote")

		// Uninvite the only remaining active remote
		err = th.App.UninviteRemoteFromChannel(channel.Id, rc2.RemoteId)
		require.NoError(t, err)

		// Channel must now be unshared (no remaining non-deleted remotes)
		err = th.App.checkChannelIsShared(channel.Id)
		require.Error(t, err, "Channel should be unshared after removing the last active remote")
		require.True(t, errors.Is(err, model.ErrChannelNotShared), "Error should be ErrChannelNotShared")
	})
}

// TestTransformMentionsOnReceive provides comprehensive unit testing for the mention transformation logic
// using explicit mentionTransforms. This tests ONLY the receiver-side transformation logic
// without requiring complex end-to-end cross-cluster setup.
func TestTransformMentionsOnReceive(t *testing.T) {
	mainHelper.Parallel(t)
	th := setupSharedChannels(t).InitBasic(t)

	// Setup shared channel
	sharedChannel := th.CreateChannel(t, th.BasicTeam)
	sc := &model.SharedChannel{
		ChannelId: sharedChannel.Id,
		TeamId:    th.BasicTeam.Id,
		Home:      true,
		ShareName: "testchannel",
		CreatorId: th.BasicUser.Id,
	}
	_, err := th.App.ShareChannel(th.Context, sc)
	require.NoError(t, err)

	// Setup remote cluster representing the sender
	remoteCluster := &model.RemoteCluster{
		RemoteId:    model.NewId(),
		Name:        "remote1",
		DisplayName: "Remote 1",
		SiteURL:     "http://remote1.example.com",
		Token:       model.NewId(),
		CreatorId:   th.BasicUser.Id,
		CreateAt:    model.GetMillis(),
		LastPingAt:  model.GetMillis(),
	}
	savedRemoteCluster, appErr := th.App.AddRemoteCluster(remoteCluster)
	require.Nil(t, appErr)

	// Get shared channel service
	scs := th.App.Srv().Platform().GetSharedChannelService()
	require.NotNil(t, scs)
	concreteScs, ok := scs.(*sharedchannel.Service)
	require.True(t, ok)

	// Helper to create test users
	createUser := func(username string, remoteId *string) *model.User {
		user := th.CreateUser(t)
		if remoteId != nil {
			user = th.SetUserRemoteID(t, user.Id, *remoteId)
		}
		user.Username = username
		var appErr *model.AppError
		user, appErr = th.App.UpdateUser(th.Context, user, false)
		require.Nil(t, appErr)
		th.LinkUserToTeam(t, user, th.BasicTeam)
		th.AddUserToChannel(t, user, sharedChannel)
		return user
	}

	// Helper to test transformation
	testTransformation := func(originalMessage string, mentionTransforms map[string]string, expectedMessage string, description string) {
		post := &model.Post{
			Id:        model.NewId(),
			ChannelId: sharedChannel.Id,
			UserId:    th.BasicUser.Id,
			Message:   originalMessage,
		}

		t.Logf("Testing: %s", description)
		t.Logf("  Original: %s", originalMessage)
		t.Logf("  Transforms: %v", mentionTransforms)

		// Call the transformation function directly
		concreteScs.TransformMentionsOnReceiveForTesting(th.Context, post, sharedChannel, savedRemoteCluster, mentionTransforms)

		t.Logf("  Result: %s", post.Message)
		t.Logf("  Expected: %s", expectedMessage)

		require.Equal(t, expectedMessage, post.Message, description)
	}

	t.Run("Scenario 1.1: Remote mentions local user (simple mention)", func(t *testing.T) {
		// Create remote user that was synced to receiver
		remoteUser := createUser("admin:remote1", &savedRemoteCluster.RemoteId)

		// Scenario: remote1 mentions "@admin" (their local user) → sent to receiver
		// mentionTransforms["admin"] = remote1AdminUserId
		mentionTransforms := map[string]string{
			"admin": remoteUser.Id,
		}

		testTransformation(
			"Hello @admin, can you help?",
			mentionTransforms,
			"Hello @admin:remote1, can you help?", // Use synced username
			"Simple mention of synced remote user should use synced username",
		)
	})

	t.Run("Scenario 1.2: Remote mentions local user (different username)", func(t *testing.T) {
		// Create remote user that was synced to receiver
		remoteUser := createUser("user:remote1", &savedRemoteCluster.RemoteId)

		mentionTransforms := map[string]string{
			"user": remoteUser.Id,
		}

		testTransformation(
			"Hello @user, can you help?",
			mentionTransforms,
			"Hello @user:remote1, can you help?",
			"Simple mention of different synced remote user should use synced username",
		)
	})

	t.Run("Scenario 2.1: Remote mentions with colon (local user)", func(t *testing.T) {
		// Create local user on receiver
		localUser := createUser("admin", nil)

		// Scenario: remote2 mentions "@admin:remote1" → sent to remote1
		// mentionTransforms["admin:remote1"] = remote1AdminUserId
		mentionTransforms := map[string]string{
			"admin:remote1": localUser.Id,
		}

		testTransformation(
			"Hello @admin:remote1, can you help?",
			mentionTransforms,
			"Hello @admin, can you help?", // Strip suffix for local user
			"Colon mention of local user should strip cluster suffix",
		)
	})

	t.Run("Scenario 2.2: Remote mentions with colon (different local user)", func(t *testing.T) {
		// Create local user on receiver
		localUser := createUser("user", nil)

		mentionTransforms := map[string]string{
			"user:remote1": localUser.Id,
		}

		testTransformation(
			"Hello @user:remote1, can you help?",
			mentionTransforms,
			"Hello @user, can you help?",
			"Colon mention of different local user should strip cluster suffix",
		)
	})

	t.Run("Scenario A1: Name clash - remote user mention, local user exists", func(t *testing.T) {
		// Create local user with same name
		_ = createUser("alice", nil) // Create name clash scenario
		// Create remote user that was synced
		remoteUser := createUser("alice:remote1", &savedRemoteCluster.RemoteId)

		// When remote1 mentions "@alice" (their local user), receiver gets explicit transform
		mentionTransforms := map[string]string{
			"alice": remoteUser.Id, // Points to synced remote user, not local user
		}

		testTransformation(
			"Hello @alice, can you help?",
			mentionTransforms,
			"Hello @alice:remote1, can you help?",
			"Matrix A1: Remote user mention with local name clash should add cluster suffix",
		)
	})

	t.Run("Scenario A2: Same user - previously synced", func(t *testing.T) {
		// Create user that was synced from sender
		syncedUser := createUser("bob:remote1", &savedRemoteCluster.RemoteId)

		mentionTransforms := map[string]string{
			"bob": syncedUser.Id,
		}

		testTransformation(
			"Hello @bob, can you help?",
			mentionTransforms,
			"Hello @bob:remote1, can you help?",
			"Matrix A2: Previously synced user should display synced username",
		)
	})

	t.Run("Scenario A3: No user exists on receiver", func(t *testing.T) {
		// Use non-existent user ID
		nonExistentUserId := model.NewId()

		mentionTransforms := map[string]string{
			"charlie": nonExistentUserId,
		}

		testTransformation(
			"Hello @charlie, can you help?",
			mentionTransforms,
			"Hello @charlie:remote1, can you help?",
			"Matrix A3: Unknown user should get cluster suffix",
		)
	})

	t.Run("Scenario B1: User exists on origin with same ID", func(t *testing.T) {
		// Create local user (representing user on their home cluster)
		localUser := createUser("dave", nil)

		// Remote mentions "@dave:remote1" pointing to local user ID
		mentionTransforms := map[string]string{
			"dave:remote1": localUser.Id,
		}

		testTransformation(
			"Hello @dave:remote1, can you help?",
			mentionTransforms,
			"Hello @dave, can you help?",
			"Matrix B1: Remote mention of local user should strip cluster suffix",
		)
	})

	t.Run("Scenario B2: User does not exist on origin", func(t *testing.T) {
		// Use non-existent user ID
		nonExistentUserId := model.NewId()

		mentionTransforms := map[string]string{
			"eve:remote1": nonExistentUserId,
		}

		testTransformation(
			"Hello @eve:remote1, can you help?",
			mentionTransforms,
			"Hello @eve:remote1, can you help?",
			"Matrix B2: Unknown colon mention should remain unchanged",
		)
	})

	t.Run("Empty mentionTransforms", func(t *testing.T) {
		// No transforms provided
		mentionTransforms := map[string]string{}

		testTransformation(
			"Hello @anyone, can you help?",
			mentionTransforms,
			"Hello @anyone, can you help?",
			"Message without transforms should remain unchanged",
		)
	})

	t.Run("Mixed scenarios in single message", func(t *testing.T) {
		// Setup users
		localUser := createUser("frank", nil)
		remoteUser := createUser("george:remote1", &savedRemoteCluster.RemoteId)

		// Multiple transforms in one message
		mentionTransforms := map[string]string{
			"frank:remote1": localUser.Id,  // Colon mention → strip suffix
			"george":        remoteUser.Id, // Simple mention → use synced username
		}

		testTransformation(
			"Hello @frank:remote1 and @george, let's collaborate!",
			mentionTransforms,
			"Hello @frank and @george:remote1, let's collaborate!",
			"Mixed mention types should transform correctly",
		)
	})

	t.Run("Colon mention of remote user", func(t *testing.T) {
		// Create remote user that was synced
		remoteUser := createUser("guest:remote1", &savedRemoteCluster.RemoteId)

		// Colon mention pointing to remote user (edge case)
		mentionTransforms := map[string]string{
			"guest:remote1": remoteUser.Id,
		}

		testTransformation(
			"Hello @guest:remote1, welcome!",
			mentionTransforms,
			"Hello @guest:remote1, welcome!",
			"Colon mention of remote user should use synced username",
		)
	})

	t.Run("Performance: Large message with many mentions", func(t *testing.T) {
		// Create users for performance test
		user1 := createUser("user1:remote1", &savedRemoteCluster.RemoteId)
		user2 := createUser("user2:remote1", &savedRemoteCluster.RemoteId)
		user3 := createUser("user3:remote1", &savedRemoteCluster.RemoteId)

		mentionTransforms := map[string]string{
			"user1": user1.Id,
			"user2": user2.Id,
			"user3": user3.Id,
		}

		testTransformation(
			"Meeting with @user1, @user2, and @user3 about @user1's proposal. @user2 will present, @user3 will take notes.",
			mentionTransforms,
			"Meeting with @user1:remote1, @user2:remote1, and @user3:remote1 about @user1:remote1's proposal. @user2:remote1 will present, @user3:remote1 will take notes.",
			"Multiple mentions should transform efficiently",
		)
	})
}

// registerPluginRemoteForTest registers a plugin as a shared channel remote and returns
// the remote cluster. It also shares the given channel and invites the remote to it.
func registerPluginRemoteForTest(t *testing.T, th *TestHelper, pluginID string, channel *model.Channel) *model.RemoteCluster {
	t.Helper()

	remoteID, err := th.App.RegisterPluginForSharedChannels(th.Context, model.RegisterPluginOpts{
		Displayname: "test-plugin-remote",
		PluginID:    pluginID,
		CreatorID:   th.BasicUser.Id,
		SiteURL:     "plugin://" + pluginID,
	})
	require.NoError(t, err)

	sc := &model.SharedChannel{
		ChannelId:        channel.Id,
		TeamId:           channel.TeamId,
		Home:             true,
		ShareName:        channel.Name,
		ShareDisplayName: channel.DisplayName,
		CreatorId:        th.BasicUser.Id,
	}
	_, err = th.App.ShareChannel(th.Context, sc)
	require.NoError(t, err)

	err = th.App.InviteRemoteToChannel(channel.Id, remoteID, th.BasicUser.Id, false)
	require.NoError(t, err)

	rc, err := th.App.Srv().Store().RemoteCluster().Get(remoteID, false)
	require.NoError(t, err)
	return rc
}

func TestPluginAPIReceiveSharedChannelSyncMsg(t *testing.T) {
	th := setupSharedChannels(t).InitBasic(t)

	channel := th.CreateChannel(t, th.BasicTeam)
	pluginID := "com.test.sync-plugin"
	rc := registerPluginRemoteForTest(t, th, pluginID, channel)

	api := NewPluginAPI(th.App, th.Context, &model.Manifest{Id: pluginID})

	t.Run("nil msg returns error", func(t *testing.T) {
		_, err := api.ReceiveSharedChannelSyncMsg(rc.RemoteId, nil)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "must not be nil")
	})

	t.Run("unknown remoteID returns error", func(t *testing.T) {
		msg := model.NewSyncMsg(channel.Id)
		_, err := api.ReceiveSharedChannelSyncMsg(model.NewId(), msg)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "not found")
	})

	t.Run("remoteID belonging to different plugin returns error", func(t *testing.T) {
		otherPluginID := "com.other.plugin"
		otherChannel := th.CreateChannel(t, th.BasicTeam)
		otherRC := registerPluginRemoteForTest(t, th, otherPluginID, otherChannel)
		msg := model.NewSyncMsg(channel.Id)
		_, err := api.ReceiveSharedChannelSyncMsg(otherRC.RemoteId, msg)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "does not belong to plugin")
	})

	t.Run("channel not shared with remote returns error", func(t *testing.T) {
		otherChannel := th.CreateChannel(t, th.BasicTeam)
		msg := model.NewSyncMsg(otherChannel.Id)
		_, err := api.ReceiveSharedChannelSyncMsg(rc.RemoteId, msg)
		require.Error(t, err)
	})

	t.Run("syncs a user and verifies it exists in the database", func(t *testing.T) {
		userID := model.NewId()
		username := "synced-user-" + model.NewId()[:8]
		email := model.NewId() + "@remote.test"

		msg := model.NewSyncMsg(channel.Id)
		msg.Users = map[string]*model.User{
			userID: {
				Id:       userID,
				Username: username,
				Email:    email,
				RemoteId: new(rc.RemoteId),
			},
		}

		resp, err := api.ReceiveSharedChannelSyncMsg(rc.RemoteId, msg)
		require.NoError(t, err)
		assert.Contains(t, resp.UsersSyncd, userID)
		assert.Empty(t, resp.UserErrors)

		// Verify the user was actually created in the database
		user, appErr := th.App.GetUser(th.Context, userID)
		require.Nil(t, appErr)
		assert.Contains(t, user.Username, username) // username gets ":remotename" appended by sync
		assert.Equal(t, rc.RemoteId, user.GetRemoteID())
	})

	t.Run("syncs a post and verifies it exists in the database", func(t *testing.T) {
		// First sync a user who will author the post
		userID := model.NewId()
		msg := model.NewSyncMsg(channel.Id)
		msg.Users = map[string]*model.User{
			userID: {
				Id:       userID,
				Username: "post-author-" + model.NewId()[:8],
				Email:    model.NewId() + "@remote.test",
				RemoteId: new(rc.RemoteId),
			},
		}
		_, err := api.ReceiveSharedChannelSyncMsg(rc.RemoteId, msg)
		require.NoError(t, err)

		// Now sync a post from that user
		postID := model.NewId()
		postMsg := model.NewSyncMsg(channel.Id)
		postMsg.Posts = []*model.Post{
			{
				Id:        postID,
				ChannelId: channel.Id,
				UserId:    userID,
				Message:   "hello from the plugin remote",
				CreateAt:  model.GetMillis(),
				RemoteId:  new(rc.RemoteId),
			},
		}

		resp, err := api.ReceiveSharedChannelSyncMsg(rc.RemoteId, postMsg)
		require.NoError(t, err)
		assert.Empty(t, resp.PostErrors)

		// Verify the post exists in the database
		post, appErr := th.App.GetSinglePost(th.Context, postID, false)
		require.Nil(t, appErr)
		assert.Equal(t, "hello from the plugin remote", post.Message)
		assert.Equal(t, channel.Id, post.ChannelId)
		assert.Equal(t, userID, post.UserId)
	})
}

func TestPluginAPIGetSharedChannelCursor(t *testing.T) {
	th := setupSharedChannels(t).InitBasic(t)

	channel := th.CreateChannel(t, th.BasicTeam)
	pluginID := "com.test.cursor-plugin"
	rc := registerPluginRemoteForTest(t, th, pluginID, channel)

	api := NewPluginAPI(th.App, th.Context, &model.Manifest{Id: pluginID})

	// The plugin remote is never pinged in tests, so its invites stay pending until confirmed here.
	confirmInvite := func(t *testing.T, channelID string) {
		t.Helper()
		src, err := th.App.Srv().Store().SharedChannel().GetRemoteByIds(channelID, rc.RemoteId)
		require.NoError(t, err)
		src.IsInviteConfirmed = true
		_, err = th.App.Srv().Store().SharedChannel().UpdateRemote(src)
		require.NoError(t, err)
	}
	confirmInvite(t, channel.Id)

	t.Run("reads back the cursor written by UpdateSharedChannelCursor", func(t *testing.T) {
		cursor := model.GetPostsSinceForSyncCursor{
			LastPostUpdateAt: 1000,
			LastPostUpdateID: model.NewId(),
			LastPostCreateAt: 2000,
			LastPostCreateID: model.NewId(),
		}
		require.NoError(t, api.UpdateSharedChannelCursor(channel.Id, rc.RemoteId, cursor))

		got, err := api.GetSharedChannelCursor(channel.Id, rc.RemoteId)
		require.NoError(t, err)
		assert.Equal(t, cursor, got)

		rewound := model.GetPostsSinceForSyncCursor{
			LastPostUpdateAt: 1,
			LastPostUpdateID: model.NewId(),
			LastPostCreateAt: 2,
			LastPostCreateID: model.NewId(),
		}
		require.NoError(t, api.UpdateSharedChannelCursor(channel.Id, rc.RemoteId, rewound))

		got, err = api.GetSharedChannelCursor(channel.Id, rc.RemoteId)
		require.NoError(t, err)
		assert.Equal(t, rewound, got)
	})

	t.Run("unknown remoteID returns error", func(t *testing.T) {
		_, err := api.GetSharedChannelCursor(channel.Id, model.NewId())
		require.Error(t, err)
		assert.Contains(t, err.Error(), "cannot fetch remote")
	})

	t.Run("channel not shared with remote returns error", func(t *testing.T) {
		otherChannel := th.CreateChannel(t, th.BasicTeam)
		_, err := api.GetSharedChannelCursor(otherChannel.Id, rc.RemoteId)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "cannot fetch shared channel remote")
	})

	t.Run("remoteID belonging to different plugin returns error", func(t *testing.T) {
		otherChannel := th.CreateChannel(t, th.BasicTeam)
		otherRC := registerPluginRemoteForTest(t, th, "com.test.other-cursor-plugin", otherChannel)
		_, err := api.GetSharedChannelCursor(otherChannel.Id, otherRC.RemoteId)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "does not belong to plugin")
	})

	t.Run("channel no longer shared with remote returns error", func(t *testing.T) {
		uninvitedChannel := th.CreateChannel(t, th.BasicTeam)
		registerPluginRemoteForTest(t, th, pluginID, uninvitedChannel)
		src, err := th.App.Srv().Store().SharedChannel().GetRemoteByIds(uninvitedChannel.Id, rc.RemoteId)
		require.NoError(t, err)
		_, err = th.App.Srv().Store().SharedChannel().DeleteRemote(src.Id)
		require.NoError(t, err)

		_, err = api.GetSharedChannelCursor(uninvitedChannel.Id, rc.RemoteId)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "no longer shared")
	})

	t.Run("unconfirmed invite returns error until confirmed", func(t *testing.T) {
		pendingChannel := th.CreateChannel(t, th.BasicTeam)
		registerPluginRemoteForTest(t, th, pluginID, pendingChannel)

		_, err := api.GetSharedChannelCursor(pendingChannel.Id, rc.RemoteId)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "not yet confirmed")

		confirmInvite(t, pendingChannel.Id)
		cursor := model.GetPostsSinceForSyncCursor{
			LastPostUpdateAt: 5000,
			LastPostUpdateID: model.NewId(),
			LastPostCreateAt: 6000,
			LastPostCreateID: model.NewId(),
		}
		require.NoError(t, api.UpdateSharedChannelCursor(pendingChannel.Id, rc.RemoteId, cursor))

		got, err := api.GetSharedChannelCursor(pendingChannel.Id, rc.RemoteId)
		require.NoError(t, err)
		assert.Equal(t, cursor, got)
	})

	t.Run("permanently deleted channel returns error", func(t *testing.T) {
		deletedChannel := th.CreateChannel(t, th.BasicTeam)
		registerPluginRemoteForTest(t, th, pluginID, deletedChannel)
		require.Nil(t, th.App.PermanentDeleteChannel(th.Context, deletedChannel))

		_, err := api.GetSharedChannelCursor(deletedChannel.Id, rc.RemoteId)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "cannot fetch shared channel remote")
	})

	t.Run("archived channel returns cursor", func(t *testing.T) {
		archivedChannel := th.CreateChannel(t, th.BasicTeam)
		registerPluginRemoteForTest(t, th, pluginID, archivedChannel)
		confirmInvite(t, archivedChannel.Id)

		cursor := model.GetPostsSinceForSyncCursor{
			LastPostUpdateAt: 3000,
			LastPostUpdateID: model.NewId(),
			LastPostCreateAt: 4000,
			LastPostCreateID: model.NewId(),
		}
		require.NoError(t, api.UpdateSharedChannelCursor(archivedChannel.Id, rc.RemoteId, cursor))

		require.Nil(t, th.App.DeleteChannel(th.Context, archivedChannel, ""))

		got, err := api.GetSharedChannelCursor(archivedChannel.Id, rc.RemoteId)
		require.NoError(t, err)
		assert.Equal(t, cursor, got)
	})

	t.Run("deleted remote returns error", func(t *testing.T) {
		deletedPluginID := "com.test.deleted-cursor-plugin"
		deletedChannel := th.CreateChannel(t, th.BasicTeam)
		deletedRC := registerPluginRemoteForTest(t, th, deletedPluginID, deletedChannel)
		_, err := th.App.Srv().Store().RemoteCluster().Delete(deletedRC.RemoteId)
		require.NoError(t, err)

		deletedAPI := NewPluginAPI(th.App, th.Context, &model.Manifest{Id: deletedPluginID})
		_, err = deletedAPI.GetSharedChannelCursor(deletedChannel.Id, deletedRC.RemoteId)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "cannot fetch remote")
	})
}

func TestPluginAPIReceiveSharedChannelReactionSyncMsg(t *testing.T) {
	th := setupSharedChannels(t).InitBasic(t)

	channel := th.CreateChannel(t, th.BasicTeam)
	pluginID := "com.test.reaction-sync-plugin"
	rc := registerPluginRemoteForTest(t, th, pluginID, channel)
	api := NewPluginAPI(th.App, th.Context, &model.Manifest{Id: pluginID})
	reactionStore := th.App.Srv().Store().Reaction()

	remoteUserID := model.NewId()
	userMsg := model.NewSyncMsg(channel.Id)
	userMsg.Users = map[string]*model.User{
		remoteUserID: {
			Id:       remoteUserID,
			Username: "reactor-" + model.NewId()[:8],
			Email:    model.NewId() + "@remote.test",
			RemoteId: new(rc.RemoteId),
		},
	}
	_, err := api.ReceiveSharedChannelSyncMsg(rc.RemoteId, userMsg)
	require.NoError(t, err)

	post := th.CreatePost(t, channel)

	syncReaction := func(t *testing.T, userID, emojiName string, deleteAt int64) {
		t.Helper()
		msg := model.NewSyncMsg(channel.Id)
		msg.Reactions = []*model.Reaction{{
			UserId:    userID,
			PostId:    post.Id,
			EmojiName: emojiName,
			CreateAt:  model.GetMillis(),
			DeleteAt:  deleteAt,
		}}
		_, err := api.ReceiveSharedChannelSyncMsg(rc.RemoteId, msg)
		require.NoError(t, err)
	}

	isActive := func(t *testing.T, userID, emojiName string) bool {
		t.Helper()
		reactions, err := reactionStore.GetForPost(post.Id, false)
		require.NoError(t, err)
		for _, r := range reactions {
			if r.UserId == userID && r.EmojiName == emojiName {
				return true
			}
		}
		return false
	}

	// Reactions the sender would include when syncing this channel back to the remote.
	sentBackToRemote := func(t *testing.T, emojiName string) bool {
		t.Helper()
		reactions, err := reactionStore.GetForPostSince(post.Id, 0, rc.RemoteId, true)
		require.NoError(t, err)
		for _, r := range reactions {
			if r.EmojiName == emojiName {
				return true
			}
		}
		return false
	}

	requireNotStored := func(t *testing.T, userID, emojiName string) {
		t.Helper()
		_, err := reactionStore.GetSingle(userID, post.Id, rc.RemoteId, emojiName)
		var nfErr *store.ErrNotFound
		require.ErrorAs(t, err, &nfErr)
	}

	t.Run("re-sent active reaction stays active and is not rewritten", func(t *testing.T) {
		syncReaction(t, remoteUserID, "thumbsup", 0)
		first, err := reactionStore.GetSingle(remoteUserID, post.Id, rc.RemoteId, "thumbsup")
		require.NoError(t, err)

		syncReaction(t, remoteUserID, "thumbsup", 0)

		assert.True(t, isActive(t, remoteUserID, "thumbsup"))
		second, err := reactionStore.GetSingle(remoteUserID, post.Id, rc.RemoteId, "thumbsup")
		require.NoError(t, err)
		assert.Equal(t, first.UpdateAt, second.UpdateAt)
	})

	t.Run("removed reaction the receiver never had is not created", func(t *testing.T) {
		syncReaction(t, remoteUserID, "heart", model.GetMillis())

		assert.False(t, isActive(t, remoteUserID, "heart"))
		requireNotStored(t, remoteUserID, "heart")
		assert.False(t, sentBackToRemote(t, "heart"))
	})

	t.Run("removal keeps the remote's ID so it is not sent back", func(t *testing.T) {
		syncReaction(t, remoteUserID, "smile", 0)
		syncReaction(t, remoteUserID, "smile", model.GetMillis())

		assert.False(t, isActive(t, remoteUserID, "smile"))
		deleted, err := reactionStore.GetSingle(remoteUserID, post.Id, rc.RemoteId, "smile")
		require.NoError(t, err)
		assert.NotZero(t, deleted.DeleteAt)
		assert.False(t, sentBackToRemote(t, "smile"))
	})

	t.Run("re-sent removal stays removed", func(t *testing.T) {
		syncReaction(t, remoteUserID, "tada", 0)
		syncReaction(t, remoteUserID, "tada", model.GetMillis())
		first, err := reactionStore.GetSingle(remoteUserID, post.Id, rc.RemoteId, "tada")
		require.NoError(t, err)

		syncReaction(t, remoteUserID, "tada", model.GetMillis())

		assert.False(t, isActive(t, remoteUserID, "tada"))
		assert.False(t, sentBackToRemote(t, "tada"))
		second, err := reactionStore.GetSingle(remoteUserID, post.Id, rc.RemoteId, "tada")
		require.NoError(t, err)
		assert.Equal(t, first.UpdateAt, second.UpdateAt)
		assert.Equal(t, first.DeleteAt, second.DeleteAt)
	})

	t.Run("reaction re-added after removal is active", func(t *testing.T) {
		syncReaction(t, remoteUserID, "rocket", 0)
		syncReaction(t, remoteUserID, "rocket", model.GetMillis())
		syncReaction(t, remoteUserID, "rocket", 0)

		assert.True(t, isActive(t, remoteUserID, "rocket"))
		assert.False(t, sentBackToRemote(t, "rocket"))
	})

	t.Run("reaction removed without the remote's ID is revived by an active sync", func(t *testing.T) {
		syncReaction(t, remoteUserID, "eyes", 0)
		require.True(t, isActive(t, remoteUserID, "eyes"))
		_, err := reactionStore.Delete(&model.Reaction{UserId: remoteUserID, PostId: post.Id, EmojiName: "eyes"})
		require.NoError(t, err)
		require.False(t, isActive(t, remoteUserID, "eyes"))

		syncReaction(t, remoteUserID, "eyes", 0)

		assert.True(t, isActive(t, remoteUserID, "eyes"))
		revived, err := reactionStore.GetSingle(remoteUserID, post.Id, rc.RemoteId, "eyes")
		require.NoError(t, err)
		assert.Zero(t, revived.DeleteAt)
	})

	t.Run("removal of a reaction removed without the remote's ID is ignored", func(t *testing.T) {
		syncReaction(t, remoteUserID, "fire", 0)
		require.True(t, isActive(t, remoteUserID, "fire"))
		_, err := reactionStore.Delete(&model.Reaction{UserId: remoteUserID, PostId: post.Id, EmojiName: "fire"})
		require.NoError(t, err)

		syncReaction(t, remoteUserID, "fire", model.GetMillis())

		assert.False(t, isActive(t, remoteUserID, "fire"))
		requireNotStored(t, remoteUserID, "fire")
	})

	t.Run("reaction from a user not belonging to the remote is rejected", func(t *testing.T) {
		syncReaction(t, th.BasicUser.Id, "wave", 0)

		assert.False(t, isActive(t, th.BasicUser.Id, "wave"))
		requireNotStored(t, th.BasicUser.Id, "wave")
	})

	t.Run("removal cannot delete a local user's reaction", func(t *testing.T) {
		_, appErr := th.App.SaveReactionForPost(th.Context, &model.Reaction{UserId: th.BasicUser.Id, PostId: post.Id, EmojiName: "star"})
		require.Nil(t, appErr)

		syncReaction(t, th.BasicUser.Id, "star", model.GetMillis())

		assert.True(t, isActive(t, th.BasicUser.Id, "star"))
		local, err := reactionStore.GetSingle(th.BasicUser.Id, post.Id, "", "star")
		require.NoError(t, err)
		assert.Empty(t, local.GetRemoteID())
	})
}

func TestPluginAPIReceiveSharedChannelAcknowledgementSyncMsg(t *testing.T) {
	th := setupSharedChannels(t).InitBasic(t)

	channel := th.CreateChannel(t, th.BasicTeam)
	pluginID := "com.test.acknowledgement-sync-plugin"
	rc := registerPluginRemoteForTest(t, th, pluginID, channel)
	api := NewPluginAPI(th.App, th.Context, &model.Manifest{Id: pluginID})
	ackStore := th.App.Srv().Store().PostAcknowledgement()

	remoteUserID := model.NewId()
	userMsg := model.NewSyncMsg(channel.Id)
	userMsg.Users = map[string]*model.User{
		remoteUserID: {
			Id:       remoteUserID,
			Username: "acker-" + model.NewId()[:8],
			Email:    model.NewId() + "@remote.test",
			RemoteId: new(rc.RemoteId),
		},
	}
	_, err := api.ReceiveSharedChannelSyncMsg(rc.RemoteId, userMsg)
	require.NoError(t, err)

	syncAck := func(t *testing.T, userID, postID string, acknowledgedAt int64) model.SyncResponse {
		t.Helper()
		msg := model.NewSyncMsg(channel.Id)
		msg.Acknowledgements = []*model.PostAcknowledgement{{
			UserId:         userID,
			PostId:         postID,
			ChannelId:      channel.Id,
			AcknowledgedAt: acknowledgedAt,
		}}
		resp, err := api.ReceiveSharedChannelSyncMsg(rc.RemoteId, msg)
		require.NoError(t, err)
		return resp
	}

	isActive := func(t *testing.T, userID, postID string) bool {
		t.Helper()
		acks, err := ackStore.GetForPost(postID)
		require.NoError(t, err)
		for _, a := range acks {
			if a.UserId == userID {
				return true
			}
		}
		return false
	}

	// Acknowledgements the sender would include when syncing this channel back to the remote.
	sentBackToRemote := func(t *testing.T, postID string) bool {
		t.Helper()
		acks, err := ackStore.GetForPostSince(postID, 0, rc.RemoteId, true)
		require.NoError(t, err)
		return len(acks) > 0
	}

	t.Run("re-sent active acknowledgement is not rewritten", func(t *testing.T) {
		post := th.CreatePost(t, channel)
		firstAckAt := model.GetMillis() - 1000
		syncAck(t, remoteUserID, post.Id, firstAckAt)

		resp := syncAck(t, remoteUserID, post.Id, model.GetMillis())

		assert.Empty(t, resp.AcknowledgementErrors)
		assert.True(t, isActive(t, remoteUserID, post.Id))
		stored, err := ackStore.GetSingle(remoteUserID, post.Id, rc.RemoteId)
		require.NoError(t, err)
		assert.Equal(t, firstAckAt, stored.AcknowledgedAt)
	})

	t.Run("removed acknowledgement the receiver never had is not created", func(t *testing.T) {
		post := th.CreatePost(t, channel)

		resp := syncAck(t, remoteUserID, post.Id, 0)

		assert.Empty(t, resp.AcknowledgementErrors)
		assert.False(t, isActive(t, remoteUserID, post.Id))
		_, err := ackStore.GetSingle(remoteUserID, post.Id, rc.RemoteId)
		var nfErr *store.ErrNotFound
		require.ErrorAs(t, err, &nfErr)
	})

	t.Run("removal withdraws an active acknowledgement", func(t *testing.T) {
		post := th.CreatePost(t, channel)
		syncAck(t, remoteUserID, post.Id, model.GetMillis())
		require.True(t, isActive(t, remoteUserID, post.Id))

		resp := syncAck(t, remoteUserID, post.Id, 0)

		assert.Empty(t, resp.AcknowledgementErrors)
		assert.False(t, isActive(t, remoteUserID, post.Id))
		withdrawn, err := ackStore.GetSingle(remoteUserID, post.Id, rc.RemoteId)
		require.NoError(t, err)
		assert.Zero(t, withdrawn.AcknowledgedAt)
		assert.False(t, sentBackToRemote(t, post.Id))
	})

	t.Run("re-sent removal of a withdrawn acknowledgement is a no-op", func(t *testing.T) {
		post := th.CreatePost(t, channel)
		syncAck(t, remoteUserID, post.Id, model.GetMillis())
		syncAck(t, remoteUserID, post.Id, 0)
		before, err := th.App.Srv().Store().Post().GetSingle(th.Context, post.Id, false)
		require.NoError(t, err)

		resp := syncAck(t, remoteUserID, post.Id, 0)

		assert.Empty(t, resp.AcknowledgementErrors)
		withdrawn, err := ackStore.GetSingle(remoteUserID, post.Id, rc.RemoteId)
		require.NoError(t, err)
		assert.Zero(t, withdrawn.AcknowledgedAt)
		after, err := th.App.Srv().Store().Post().GetSingle(th.Context, post.Id, false)
		require.NoError(t, err)
		assert.Equal(t, before.UpdateAt, after.UpdateAt)
	})

	t.Run("acknowledgement re-sent after removal is active again", func(t *testing.T) {
		post := th.CreatePost(t, channel)
		syncAck(t, remoteUserID, post.Id, model.GetMillis()-1000)
		syncAck(t, remoteUserID, post.Id, 0)
		require.False(t, isActive(t, remoteUserID, post.Id))

		reAckAt := model.GetMillis()
		resp := syncAck(t, remoteUserID, post.Id, reAckAt)

		assert.Empty(t, resp.AcknowledgementErrors)
		assert.True(t, isActive(t, remoteUserID, post.Id))
		stored, err := ackStore.GetSingle(remoteUserID, post.Id, rc.RemoteId)
		require.NoError(t, err)
		assert.Equal(t, reAckAt, stored.AcknowledgedAt)
		assert.False(t, sentBackToRemote(t, post.Id))
	})

	t.Run("acknowledgement from a user not belonging to the remote is rejected", func(t *testing.T) {
		post := th.CreatePost(t, channel)

		resp := syncAck(t, th.BasicUser.Id, post.Id, model.GetMillis())

		assert.Equal(t, []string{post.Id}, resp.AcknowledgementErrors)
		assert.False(t, isActive(t, th.BasicUser.Id, post.Id))
	})

	t.Run("removal cannot withdraw a local user's acknowledgement", func(t *testing.T) {
		post := th.CreatePost(t, channel)
		_, appErr := th.App.SaveAcknowledgementForPost(th.Context, post.Id, th.BasicUser.Id)
		require.Nil(t, appErr)

		syncAck(t, th.BasicUser.Id, post.Id, 0)

		assert.True(t, isActive(t, th.BasicUser.Id, post.Id))
	})
}

func TestPluginAPIReceiveSharedChannelAttachmentSyncMsg(t *testing.T) {
	th := setupSharedChannels(t).InitBasic(t)

	channel := th.CreateChannel(t, th.BasicTeam)
	pluginID := "com.test.attachment-plugin"
	rc := registerPluginRemoteForTest(t, th, pluginID, channel)

	api := NewPluginAPI(th.App, th.Context, &model.Manifest{Id: pluginID})

	t.Run("unknown remoteID returns error", func(t *testing.T) {
		fi := &model.FileInfo{Name: "test.txt", Size: 4, CreatorId: th.BasicUser.Id}
		_, err := api.ReceiveSharedChannelAttachmentSyncMsg(model.NewId(), channel.Id, fi, bytes.NewReader([]byte("data")))
		require.Error(t, err)
		assert.Contains(t, err.Error(), "not found")
	})

	t.Run("remoteID belonging to different plugin returns error", func(t *testing.T) {
		otherPluginID := "com.other.attachment-plugin"
		otherChannel := th.CreateChannel(t, th.BasicTeam)
		otherRC := registerPluginRemoteForTest(t, th, otherPluginID, otherChannel)
		fi := &model.FileInfo{Name: "test.txt", Size: 4, CreatorId: th.BasicUser.Id}
		_, err := api.ReceiveSharedChannelAttachmentSyncMsg(otherRC.RemoteId, channel.Id, fi, bytes.NewReader([]byte("data")))
		require.Error(t, err)
		assert.Contains(t, err.Error(), "does not belong to plugin")
	})

	t.Run("channel not shared with remote returns error", func(t *testing.T) {
		otherChannel := th.CreateChannel(t, th.BasicTeam)
		fi := &model.FileInfo{Name: "test.txt", Size: 4, CreatorId: th.BasicUser.Id}
		_, err := api.ReceiveSharedChannelAttachmentSyncMsg(rc.RemoteId, otherChannel.Id, fi, bytes.NewReader([]byte("data")))
		require.Error(t, err)
		assert.Contains(t, err.Error(), "not shared")
	})

	t.Run("nil FileInfo returns error", func(t *testing.T) {
		_, err := api.ReceiveSharedChannelAttachmentSyncMsg(rc.RemoteId, channel.Id, nil, bytes.NewReader([]byte("data")))
		require.Error(t, err)
		assert.Contains(t, err.Error(), "FileInfo is required")
	})

	t.Run("nil data returns error", func(t *testing.T) {
		fi := &model.FileInfo{Name: "test.txt", Size: 4, CreatorId: th.BasicUser.Id}
		_, err := api.ReceiveSharedChannelAttachmentSyncMsg(rc.RemoteId, channel.Id, fi, nil)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "File data is required")
	})

	t.Run("empty CreatorId returns error", func(t *testing.T) {
		fi := &model.FileInfo{Name: "test.txt", Size: 4}
		_, err := api.ReceiveSharedChannelAttachmentSyncMsg(rc.RemoteId, channel.Id, fi, bytes.NewReader([]byte("data")))
		require.Error(t, err)
		assert.Contains(t, err.Error(), "CreatorId is required")
	})

	t.Run("empty Name returns error", func(t *testing.T) {
		fi := &model.FileInfo{Size: 4, CreatorId: th.BasicUser.Id}
		_, err := api.ReceiveSharedChannelAttachmentSyncMsg(rc.RemoteId, channel.Id, fi, bytes.NewReader([]byte("data")))
		require.Error(t, err)
		assert.Contains(t, err.Error(), "Name is required")
	})

	t.Run("local user as creator returns error", func(t *testing.T) {
		fi := &model.FileInfo{Name: "test.txt", Size: 4, CreatorId: th.BasicUser.Id}
		_, err := api.ReceiveSharedChannelAttachmentSyncMsg(rc.RemoteId, channel.Id, fi, bytes.NewReader([]byte("data")))
		require.Error(t, err)
		assert.Contains(t, err.Error(), "does not belong to remote")
	})

	t.Run("syncs an attachment and verifies FileInfo and SharedChannelAttachment in database", func(t *testing.T) {
		// Create a remote user belonging to this plugin's remote
		remoteUser := &model.User{
			Email:    model.NewId() + "@remote.test",
			Username: "remote-attach-" + model.NewId()[:8],
			Password: model.NewTestPassword(),
			RemoteId: new(rc.RemoteId),
		}
		remoteUser, appErr := th.App.CreateUser(th.Context, remoteUser)
		require.Nil(t, appErr)

		// The sender-side file ID must be preserved on the receiving server so the
		// post's FileIds (which reference the sender ID) resolve to the saved file.
		senderFileID := model.NewId()
		fi := &model.FileInfo{
			Id:        senderFileID,
			CreatorId: remoteUser.Id,
			Name:      "hello.txt",
			Size:      13,
		}

		saved, err := api.ReceiveSharedChannelAttachmentSyncMsg(rc.RemoteId, channel.Id, fi, bytes.NewReader([]byte("hello, world!")))
		require.NoError(t, err)
		require.NotNil(t, saved)
		assert.Equal(t, senderFileID, saved.Id, "saved FileInfo must keep the sender's file ID")
		assert.Equal(t, rc.RemoteId, *saved.RemoteId)

		// Verify the FileInfo was persisted with a server-constructed path
		storedFI, appErr := th.App.GetFileInfo(th.Context, saved.Id)
		require.Nil(t, appErr)
		assert.Equal(t, senderFileID, storedFI.Id)
		assert.Equal(t, "hello.txt", storedFI.Name)
		assert.NotEmpty(t, storedFI.Path)
		assert.Contains(t, storedFI.Path, "hello.txt")
		assert.Equal(t, rc.RemoteId, *storedFI.RemoteId)

		// Verify SharedChannelAttachment record was created for cursor tracking
		sca, scaErr := th.App.Srv().Store().SharedChannel().GetAttachment(saved.Id, rc.RemoteId)
		require.NoError(t, scaErr)
		assert.Equal(t, saved.Id, sca.FileId)
		assert.Equal(t, rc.RemoteId, sca.RemoteId)
	})
}

// TestPluginAPIReceiveSharedChannelAttachmentSyncMsgOrderTolerance covers MM-68705:
// the file-receive API must produce the same end state regardless of whether the
// post or the file arrives first, and must be idempotent against re-delivery.
func TestPluginAPIReceiveSharedChannelAttachmentSyncMsgOrderTolerance(t *testing.T) {
	th := setupSharedChannels(t).InitBasic(t)

	channel := th.CreateChannel(t, th.BasicTeam)
	pluginID := "com.test.attachment-order-plugin"
	rc := registerPluginRemoteForTest(t, th, pluginID, channel)

	api := NewPluginAPI(th.App, th.Context, &model.Manifest{Id: pluginID})

	// createRemoteUser builds a user owned by rc and inserts it directly so the
	// test does not depend on a prior user-sync call ordering.
	createRemoteUser := func(t *testing.T) *model.User {
		t.Helper()
		u := &model.User{
			Email:    model.NewId() + "@remote.test",
			Username: "remote-order-" + model.NewId()[:8],
			Password: model.NewTestPassword(),
			RemoteId: model.NewPointer(rc.RemoteId),
		}
		u, appErr := th.App.CreateUser(th.Context, u)
		require.Nil(t, appErr)
		return u
	}

	// syncPostWithFileIds sends a post via ReceiveSharedChannelSyncMsg with the
	// given fileIDs preset on Post.FileIds. CreatePost on the receiving side
	// will strip any fileID whose FileInfo does not yet exist.
	syncPostWithFileIds := func(t *testing.T, postID, userID string, fileIDs []string) {
		t.Helper()
		msg := model.NewSyncMsg(channel.Id)
		msg.Posts = []*model.Post{
			{
				Id:        postID,
				ChannelId: channel.Id,
				UserId:    userID,
				Message:   "post with attachments",
				FileIds:   fileIDs,
				CreateAt:  model.GetMillis(),
				RemoteId:  model.NewPointer(rc.RemoteId),
			},
		}
		resp, err := api.ReceiveSharedChannelSyncMsg(rc.RemoteId, msg)
		require.NoError(t, err)
		assert.Empty(t, resp.PostErrors)
	}

	t.Run("post-then-file ordering binds correctly", func(t *testing.T) {
		user := createRemoteUser(t)
		postID := model.NewId()
		fileID := model.NewId()

		// Post arrives first carrying FileIds=[fileID]; FileInfo does not
		// exist yet, but the remote-origin path preserves FileIds.
		syncPostWithFileIds(t, postID, user.Id, []string{fileID})

		preFile, appErr := th.App.GetSinglePost(th.Context, postID, false)
		require.Nil(t, appErr)
		assert.Contains(t, preFile.FileIds, fileID, "remote-origin posts must preserve unmatched FileIds")

		fi := &model.FileInfo{
			Id:        fileID,
			CreatorId: user.Id,
			PostId:    postID,
			Name:      "attach.txt",
			Size:      4,
		}
		saved, err := api.ReceiveSharedChannelAttachmentSyncMsg(rc.RemoteId, channel.Id, fi, bytes.NewReader([]byte("data")))
		require.NoError(t, err)
		require.NotNil(t, saved)

		post, appErr := th.App.GetSinglePost(th.Context, postID, false)
		require.Nil(t, appErr)
		assert.Contains(t, post.FileIds, fileID)

		storedFI, appErr := th.App.GetFileInfo(th.Context, fileID)
		require.Nil(t, appErr)
		assert.Equal(t, postID, storedFI.PostId)
		assert.Equal(t, channel.Id, storedFI.ChannelId)
	})

	t.Run("post-then-file ordering does not bind a file sent to a different channel", func(t *testing.T) {
		user := createRemoteUser(t)
		postID := model.NewId()
		fileID := model.NewId()
		syncPostWithFileIds(t, postID, user.Id, []string{fileID})

		otherChannel := th.CreateChannel(t, th.BasicTeam)
		_, shareErr := th.App.ShareChannel(th.Context, &model.SharedChannel{
			ChannelId:        otherChannel.Id,
			TeamId:           otherChannel.TeamId,
			Home:             true,
			ShareName:        otherChannel.Name,
			ShareDisplayName: otherChannel.DisplayName,
			CreatorId:        th.BasicUser.Id,
		})
		require.NoError(t, shareErr)
		require.NoError(t, th.App.InviteRemoteToChannel(otherChannel.Id, rc.RemoteId, th.BasicUser.Id, false))

		fi := &model.FileInfo{Id: fileID, CreatorId: user.Id, PostId: postID, Name: "attach.txt", Size: 4}
		_, err := api.ReceiveSharedChannelAttachmentSyncMsg(rc.RemoteId, otherChannel.Id, fi, bytes.NewReader([]byte("data")))
		require.NoError(t, err)

		storedFI, appErr := th.App.GetFileInfo(th.Context, fileID)
		require.Nil(t, appErr)
		assert.Empty(t, storedFI.PostId)
		assert.Equal(t, otherChannel.Id, storedFI.ChannelId)
	})

	t.Run("post-then-file ordering does not bind a file created by a different user", func(t *testing.T) {
		author := createRemoteUser(t)
		otherUser := createRemoteUser(t)
		postID := model.NewId()
		fileID := model.NewId()
		syncPostWithFileIds(t, postID, author.Id, []string{fileID})

		fi := &model.FileInfo{Id: fileID, CreatorId: otherUser.Id, PostId: postID, Name: "attach.txt", Size: 4}
		_, err := api.ReceiveSharedChannelAttachmentSyncMsg(rc.RemoteId, channel.Id, fi, bytes.NewReader([]byte("data")))
		require.NoError(t, err)

		storedFI, appErr := th.App.GetFileInfo(th.Context, fileID)
		require.Nil(t, appErr)
		assert.Empty(t, storedFI.PostId)
		assert.Equal(t, otherUser.Id, storedFI.CreatorId)
	})

	t.Run("file-then-post ordering binds correctly", func(t *testing.T) {
		user := createRemoteUser(t)
		postID := model.NewId()
		fileID := model.NewId()

		// File arrives first. The post is not present yet, so the file is
		// left unbound; the post-receive path checks it and binds it.
		fi := &model.FileInfo{
			Id:        fileID,
			CreatorId: user.Id,
			PostId:    postID,
			Name:      "attach.txt",
			Size:      4,
		}
		saved, err := api.ReceiveSharedChannelAttachmentSyncMsg(rc.RemoteId, channel.Id, fi, bytes.NewReader([]byte("data")))
		require.NoError(t, err)
		require.NotNil(t, saved)

		syncPostWithFileIds(t, postID, user.Id, []string{fileID})

		post, appErr := th.App.GetSinglePost(th.Context, postID, false)
		require.Nil(t, appErr)
		assert.Contains(t, post.FileIds, fileID)

		storedFI, appErr := th.App.GetFileInfo(th.Context, fileID)
		require.Nil(t, appErr)
		assert.Equal(t, postID, storedFI.PostId)
		assert.Equal(t, channel.Id, storedFI.ChannelId)
	})

	t.Run("repeated receive returns existing FileInfo without duplicate", func(t *testing.T) {
		user := createRemoteUser(t)
		fileID := model.NewId()
		fi := &model.FileInfo{
			Id:        fileID,
			CreatorId: user.Id,
			Name:      "retry.txt",
			Size:      4,
		}

		first, err := api.ReceiveSharedChannelAttachmentSyncMsg(rc.RemoteId, channel.Id, fi, bytes.NewReader([]byte("data")))
		require.NoError(t, err)
		require.NotNil(t, first)

		// Re-deliver with the same id, channel, and creator: must not error
		// and must return the same FileInfo (no duplicate row, no new
		// upload session).
		second, err := api.ReceiveSharedChannelAttachmentSyncMsg(rc.RemoteId, channel.Id, fi, bytes.NewReader([]byte("data")))
		require.NoError(t, err)
		require.NotNil(t, second)
		assert.Equal(t, first.Id, second.Id)
		assert.Equal(t, first.Path, second.Path, "re-delivery must not produce a new server-side path")
	})

	t.Run("repeated receive with mismatched channel rejects", func(t *testing.T) {
		user := createRemoteUser(t)
		fileID := model.NewId()
		fi := &model.FileInfo{
			Id:        fileID,
			CreatorId: user.Id,
			Name:      "mismatch.txt",
			Size:      4,
		}

		_, err := api.ReceiveSharedChannelAttachmentSyncMsg(rc.RemoteId, channel.Id, fi, bytes.NewReader([]byte("data")))
		require.NoError(t, err)

		// Share a second channel with the same remote and replay the same
		// file id under the new channel; idempotency check must reject it.
		otherChannel := th.CreateChannel(t, th.BasicTeam)
		otherSC := &model.SharedChannel{
			ChannelId:        otherChannel.Id,
			TeamId:           otherChannel.TeamId,
			Home:             true,
			ShareName:        otherChannel.Name,
			ShareDisplayName: otherChannel.DisplayName,
			CreatorId:        th.BasicUser.Id,
		}
		_, shareErr := th.App.ShareChannel(th.Context, otherSC)
		require.NoError(t, shareErr)
		require.NoError(t, th.App.InviteRemoteToChannel(otherChannel.Id, rc.RemoteId, th.BasicUser.Id, false))

		_, err = api.ReceiveSharedChannelAttachmentSyncMsg(rc.RemoteId, otherChannel.Id, fi, bytes.NewReader([]byte("data")))
		require.Error(t, err)
		assert.Contains(t, err.Error(), "different channel/creator")
	})

	t.Run("repeated receive with mismatched creator rejects", func(t *testing.T) {
		userA := createRemoteUser(t)
		userB := createRemoteUser(t)
		fileID := model.NewId()
		fi := &model.FileInfo{
			Id:        fileID,
			CreatorId: userA.Id,
			Name:      "mismatch.txt",
			Size:      4,
		}

		_, err := api.ReceiveSharedChannelAttachmentSyncMsg(rc.RemoteId, channel.Id, fi, bytes.NewReader([]byte("data")))
		require.NoError(t, err)

		fi.CreatorId = userB.Id
		_, err = api.ReceiveSharedChannelAttachmentSyncMsg(rc.RemoteId, channel.Id, fi, bytes.NewReader([]byte("data")))
		require.Error(t, err)
		assert.Contains(t, err.Error(), "different channel/creator")
	})

	t.Run("empty PostId is a lazy-bind no-op", func(t *testing.T) {
		user := createRemoteUser(t)
		fileID := model.NewId()
		fi := &model.FileInfo{
			Id:        fileID,
			CreatorId: user.Id,
			Name:      "free.txt",
			Size:      4,
		}

		saved, err := api.ReceiveSharedChannelAttachmentSyncMsg(rc.RemoteId, channel.Id, fi, bytes.NewReader([]byte("data")))
		require.NoError(t, err)
		require.NotNil(t, saved)

		storedFI, appErr := th.App.GetFileInfo(th.Context, fileID)
		require.Nil(t, appErr)
		assert.Empty(t, storedFI.PostId, "FileInfo must not be bound to any post when fi.PostId is empty")
	})

	t.Run("concurrent post and multi-file delivery converges", func(t *testing.T) {
		// Plugin transports (e.g. NATS post stream + JetStream object store)
		// deliver post-receive and file-receive on independent goroutines.
		// A barrier-synchronised launch exercises the genuinely concurrent
		// case: post.Save, attachFilesToPost, UploadData, and the lazy-bind
		// can all interleave. The end state must still be: Post.FileIds
		// contains every file id, and every FileInfo has PostId/ChannelId
		// set. Run with -race to catch unsafe sharing.
		const fanOut = 4
		user := createRemoteUser(t)
		postID := model.NewId()
		fileIDs := make([]string, fanOut)
		for i := range fileIDs {
			fileIDs[i] = model.NewId()
		}

		var wg sync.WaitGroup
		start := make(chan struct{})
		errs := make(chan error, fanOut+1)

		wg.Go(func() {
			<-start
			msg := model.NewSyncMsg(channel.Id)
			msg.Posts = []*model.Post{
				{
					Id:        postID,
					ChannelId: channel.Id,
					UserId:    user.Id,
					Message:   "post with attachments",
					FileIds:   fileIDs,
					CreateAt:  model.GetMillis(),
					RemoteId:  model.NewPointer(rc.RemoteId),
				},
			}
			resp, syncErr := api.ReceiveSharedChannelSyncMsg(rc.RemoteId, msg)
			if syncErr != nil {
				errs <- syncErr
				return
			}
			if len(resp.PostErrors) > 0 {
				errs <- fmt.Errorf("post sync returned errors: %v", resp.PostErrors)
			}
		})

		for _, fid := range fileIDs {
			wg.Go(func() {
				<-start
				fi := &model.FileInfo{
					Id:        fid,
					CreatorId: user.Id,
					PostId:    postID,
					Name:      "concurrent.txt",
					Size:      4,
				}
				if _, err := api.ReceiveSharedChannelAttachmentSyncMsg(rc.RemoteId, channel.Id, fi, bytes.NewReader([]byte("data"))); err != nil {
					errs <- err
				}
			})
		}

		close(start)
		wg.Wait()
		close(errs)
		for err := range errs {
			require.NoError(t, err)
		}

		post, appErr := th.App.GetSinglePost(th.Context, postID, false)
		require.Nil(t, appErr)
		for _, fid := range fileIDs {
			assert.Contains(t, post.FileIds, fid, "Post.FileIds must contain every file id after concurrent delivery")
			fi, appErr := th.App.GetFileInfo(th.Context, fid)
			require.Nil(t, appErr)
			assert.Equal(t, postID, fi.PostId, "FileInfo.PostId must reference the post")
			assert.Equal(t, channel.Id, fi.ChannelId, "FileInfo.ChannelId must reference the channel")
		}
	})

	t.Run("post-then-file ordering publishes post_edited so clients refresh", func(t *testing.T) {
		// In post-then-file ordering, the initial posted event carries an
		// empty metadata.files (the FileInfo did not exist yet). The
		// file-receive path's lazy-bind must publish a post_edited event
		// after the bind so connected clients re-render with the new
		// attachment without a channel reload.
		messages, closeWS := connectFakeWebSocket(t, th, th.BasicUser.Id, "",
			[]model.WebsocketEventType{model.WebsocketEventPostEdited})
		defer closeWS()

		user := createRemoteUser(t)
		postID := model.NewId()
		fileID := model.NewId()

		syncPostWithFileIds(t, postID, user.Id, []string{fileID})

		fi := &model.FileInfo{
			Id:        fileID,
			CreatorId: user.Id,
			PostId:    postID,
			Name:      "ws.txt",
			Size:      4,
		}
		_, err := api.ReceiveSharedChannelAttachmentSyncMsg(rc.RemoteId, channel.Id, fi, bytes.NewReader([]byte("data")))
		require.NoError(t, err)

		select {
		case ev := <-messages:
			require.Equal(t, model.WebsocketEventPostEdited, ev.EventType())
			postJSON, ok := ev.GetData()["post"].(string)
			require.True(t, ok, "post_edited payload must include serialised post")
			var broadcastPost model.Post
			require.NoError(t, json.Unmarshal([]byte(postJSON), &broadcastPost))
			assert.Equal(t, postID, broadcastPost.Id)
			require.NotNil(t, broadcastPost.Metadata, "broadcast post must include metadata")
			fileIDsInBroadcast := make([]string, 0, len(broadcastPost.Metadata.Files))
			for _, f := range broadcastPost.Metadata.Files {
				fileIDsInBroadcast = append(fileIDsInBroadcast, f.Id)
			}
			assert.Contains(t, fileIDsInBroadcast, fileID,
				"post_edited broadcast must surface the now-resolvable attachment to clients")
		case <-time.After(5 * time.Second):
			require.FailNow(t, "did not receive post_edited event within 5s after attachment lazy-bind")
		}
	})

	t.Run("file-then-post ordering does not publish post_edited from lazy-bind", func(t *testing.T) {
		// When the file arrives first, the post does not exist when the
		// lazy-bind runs, so there is no post to broadcast. The eventual
		// post arrival publishes a posted event with correct metadata; the
		// lazy-bind must stay quiet to avoid a spurious post_edited for a
		// post that has never been seen by any client.
		messages, closeWS := connectFakeWebSocket(t, th, th.BasicUser.Id, "",
			[]model.WebsocketEventType{model.WebsocketEventPostEdited})
		defer closeWS()

		user := createRemoteUser(t)
		postID := model.NewId()
		fileID := model.NewId()

		fi := &model.FileInfo{
			Id:        fileID,
			CreatorId: user.Id,
			PostId:    postID,
			Name:      "ws.txt",
			Size:      4,
		}
		_, err := api.ReceiveSharedChannelAttachmentSyncMsg(rc.RemoteId, channel.Id, fi, bytes.NewReader([]byte("data")))
		require.NoError(t, err)

		select {
		case ev := <-messages:
			require.FailNowf(t, "unexpected event",
				"did not expect a post_edited event from lazy-bind when post is absent, got: %v", ev.EventType())
		case <-time.After(500 * time.Millisecond):
			// Expected: no event.
		}
	})
}

func TestPluginAPIReceiveSharedChannelProfileImageSyncMsg(t *testing.T) {
	th := setupSharedChannels(t).InitBasic(t)

	channel := th.CreateChannel(t, th.BasicTeam)
	pluginID := "com.test.profile-image-plugin"
	rc := registerPluginRemoteForTest(t, th, pluginID, channel)

	api := NewPluginAPI(th.App, th.Context, &model.Manifest{Id: pluginID})

	t.Run("unknown remoteID returns error", func(t *testing.T) {
		err := api.ReceiveSharedChannelProfileImageSyncMsg(model.NewId(), th.BasicUser.Id, []byte("img"))
		require.Error(t, err)
		assert.Contains(t, err.Error(), "not found")
	})

	t.Run("remoteID belonging to different plugin returns error", func(t *testing.T) {
		otherPluginID := "com.other.profile-plugin"
		otherChannel := th.CreateChannel(t, th.BasicTeam)
		otherRC := registerPluginRemoteForTest(t, th, otherPluginID, otherChannel)
		err := api.ReceiveSharedChannelProfileImageSyncMsg(otherRC.RemoteId, th.BasicUser.Id, []byte("img"))
		require.Error(t, err)
		assert.Contains(t, err.Error(), "does not belong to plugin")
	})

	t.Run("nonexistent user returns error", func(t *testing.T) {
		err := api.ReceiveSharedChannelProfileImageSyncMsg(rc.RemoteId, model.NewId(), []byte("img"))
		require.Error(t, err)
		assert.Contains(t, err.Error(), "not found")
	})

	t.Run("local user (wrong RemoteId) returns error", func(t *testing.T) {
		err := api.ReceiveSharedChannelProfileImageSyncMsg(rc.RemoteId, th.BasicUser.Id, []byte("img"))
		require.Error(t, err)
		assert.Contains(t, err.Error(), "does not belong to remote")
	})

	t.Run("syncs profile image and verifies it was saved", func(t *testing.T) {
		// Create a remote user belonging to this plugin's remote
		remoteUser := &model.User{
			Email:    model.NewId() + "@remote.test",
			Username: "remote-img-" + model.NewId()[:8],
			Password: model.NewTestPassword(),
			RemoteId: new(rc.RemoteId),
		}
		remoteUser, appErr := th.App.CreateUser(th.Context, remoteUser)
		require.Nil(t, appErr)

		lastPictureBefore := remoteUser.LastPictureUpdate

		// Capture profile image before sync (default/empty for new user)
		preImgBytes, _, appErr := th.App.GetProfileImage(remoteUser)
		require.Nil(t, appErr)

		pngData, err := os.ReadFile("tests/test.png")
		require.NoError(t, err, "Failed to load tests/test.png")

		err = api.ReceiveSharedChannelProfileImageSyncMsg(rc.RemoteId, remoteUser.Id, pngData)
		require.NoError(t, err)

		// Verify the user's LastPictureUpdate was bumped
		updatedUser, appErr := th.App.GetUser(th.Context, remoteUser.Id)
		require.Nil(t, appErr)
		assert.Greater(t, updatedUser.LastPictureUpdate, lastPictureBefore)

		// Verify the image bytes changed and are non-empty
		postImgBytes, _, appErr := th.App.GetProfileImage(updatedUser)
		require.Nil(t, appErr)
		assert.NotEmpty(t, postImgBytes)
		assert.NotEqual(t, preImgBytes, postImgBytes, "profile image should differ after sync")
	})
}

// inactiveSharedChannelService simulates a cluster follower node, where the
// shared channel service exists but is not active.
type inactiveSharedChannelService struct {
	SharedChannelServiceIFace
}

func (inactiveSharedChannelService) Active() bool {
	return false
}

func TestPluginAPIReceiveSharedChannelOnInactiveService(t *testing.T) {
	th := setupSharedChannels(t).InitBasic(t)

	channel := th.CreateChannel(t, th.BasicTeam)
	pluginID := "com.test.inactive-service-plugin"
	rc := registerPluginRemoteForTest(t, th, pluginID, channel)

	remoteUser, appErr := th.App.CreateUser(th.Context, &model.User{
		Email:    model.NewId() + "@remote.test",
		Username: "remote-inactive-" + model.NewId()[:8],
		Password: model.NewTestPassword(),
		RemoteId: new(rc.RemoteId),
	})
	require.Nil(t, appErr)

	pngData, err := os.ReadFile("tests/test.png")
	require.NoError(t, err, "Failed to load tests/test.png")

	scService := th.Server.GetSharedChannelSyncService()
	require.NotNil(t, scService)
	require.True(t, scService.Active())

	inactive := inactiveSharedChannelService{SharedChannelServiceIFace: scService}
	th.Server.SetSharedChannelSyncService(inactive)
	t.Cleanup(func() {
		th.Server.SetSharedChannelSyncService(scService)
	})
	require.False(t, th.Server.GetSharedChannelSyncService().Active())

	api := NewPluginAPI(th.App, th.Context, &model.Manifest{Id: pluginID})

	newFileInfo := func() *model.FileInfo {
		return &model.FileInfo{Id: model.NewId(), Name: "follower.txt", Size: 4, CreatorId: remoteUser.Id}
	}

	t.Run("sync msg succeeds", func(t *testing.T) {
		userID := model.NewId()
		msg := model.NewSyncMsg(channel.Id)
		msg.Users = map[string]*model.User{
			userID: {
				Id:       userID,
				Username: "follower-user-" + model.NewId()[:8],
				Email:    model.NewId() + "@remote.test",
				RemoteId: new(rc.RemoteId),
			},
		}

		resp, err := api.ReceiveSharedChannelSyncMsg(rc.RemoteId, msg)
		require.NoError(t, err)
		assert.Contains(t, resp.UsersSyncd, userID)
		assert.Empty(t, resp.UserErrors)

		user, appErr := th.App.GetUser(th.Context, userID)
		require.Nil(t, appErr)
		assert.Equal(t, rc.RemoteId, user.GetRemoteID())
	})

	t.Run("attachment succeeds", func(t *testing.T) {
		fi := newFileInfo()
		saved, err := api.ReceiveSharedChannelAttachmentSyncMsg(rc.RemoteId, channel.Id, fi, bytes.NewReader([]byte("data")))
		require.NoError(t, err)
		require.NotNil(t, saved)
		assert.Equal(t, fi.Id, saved.Id)

		storedFI, appErr := th.App.GetFileInfo(th.Context, fi.Id)
		require.Nil(t, appErr)
		assert.Equal(t, rc.RemoteId, *storedFI.RemoteId)
	})

	t.Run("profile image succeeds", func(t *testing.T) {
		err := api.ReceiveSharedChannelProfileImageSyncMsg(rc.RemoteId, remoteUser.Id, pngData)
		require.NoError(t, err)

		updatedUser, appErr := th.App.GetUser(th.Context, remoteUser.Id)
		require.Nil(t, appErr)
		assert.Greater(t, updatedUser.LastPictureUpdate, remoteUser.LastPictureUpdate)
	})

	t.Run("nil service returns service disabled error", func(t *testing.T) {
		th.Server.SetSharedChannelSyncService(nil)
		defer th.Server.SetSharedChannelSyncService(inactive)

		requireServiceDisabled := func(t *testing.T, err error) {
			t.Helper()
			require.Error(t, err)
			var appErr *model.AppError
			require.True(t, errors.As(err, &appErr))
			assert.Equal(t, "api.command_share.service_disabled", appErr.Id)
		}

		_, err := api.ReceiveSharedChannelSyncMsg(rc.RemoteId, model.NewSyncMsg(channel.Id))
		requireServiceDisabled(t, err)

		_, err = api.ReceiveSharedChannelAttachmentSyncMsg(rc.RemoteId, channel.Id, newFileInfo(), bytes.NewReader([]byte("data")))
		requireServiceDisabled(t, err)

		err = api.ReceiveSharedChannelProfileImageSyncMsg(rc.RemoteId, remoteUser.Id, pngData)
		requireServiceDisabled(t, err)
	})
}

func TestSharedChannelDMCreatedOnFollowerSyncsFirstPost(t *testing.T) {
	th := setupSharedChannels(t).InitBasic(t)
	th.App.UpdateConfig(func(cfg *model.Config) { cfg.FeatureFlags.EnableSharedChannelsDMs = true })

	tearDown, pluginIDs, activationErrors := SetAppEnvironmentWithPlugins(t, []string{`
		package main

		import (
			"github.com/mattermost/mattermost/server/public/model"
			"github.com/mattermost/mattermost/server/public/plugin"
		)

		type MyPlugin struct {
			plugin.MattermostPlugin
		}

		func (p *MyPlugin) OnSharedChannelsPing(rc *model.RemoteCluster) bool {
			return true
		}

		func (p *MyPlugin) OnSharedChannelsSyncMsg(msg *model.SyncMsg, rc *model.RemoteCluster) (model.SyncResponse, error) {
			var resp model.SyncResponse
			for _, post := range msg.Posts {
				if appErr := p.API.KVSet(post.Id, []byte(post.Message)); appErr != nil {
					return resp, appErr
				}
				resp.PostsLastUpdateAt = max(resp.PostsLastUpdateAt, post.UpdateAt)
			}
			return resp, nil
		}

		func main() {
			plugin.ClientMain(&MyPlugin{})
		}
	`}, th.App, th.NewPluginAPI)
	defer tearDown()
	require.NoError(t, activationErrors[0])
	pluginID := pluginIDs[0]

	remoteID, err := th.App.RegisterPluginForSharedChannels(th.Context, model.RegisterPluginOpts{
		Displayname: "dm-plugin-remote",
		PluginID:    pluginID,
		CreatorID:   th.BasicUser.Id,
		SiteURL:     "plugin://" + pluginID,
	})
	require.NoError(t, err)
	require.NoError(t, th.App.Srv().Store().RemoteCluster().SetLastPingAt(remoteID))

	remoteUser, appErr := th.App.CreateUser(th.Context, &model.User{
		Email:    model.NewId() + "@remote.test",
		Username: "remote-dm-" + model.NewId()[:8],
		Password: model.NewTestPassword(),
		RemoteId: new(remoteID),
	})
	require.Nil(t, appErr)

	// The DM and its first post are created on a follower, where the shared channel service is inactive.
	scService := th.Server.GetSharedChannelSyncService()
	th.Server.SetSharedChannelSyncService(inactiveSharedChannelService{SharedChannelServiceIFace: scService})
	dm, appErr := th.App.GetOrCreateDirectChannel(th.Context, th.BasicUser.Id, remoteUser.Id)
	require.Nil(t, appErr)
	require.True(t, dm.IsShared())
	post, _, appErr := th.App.CreatePost(th.Context, &model.Post{
		ChannelId: dm.Id,
		UserId:    th.BasicUser.Id,
		Message:   "first post of the DM",
	}, dm, model.CreatePostFlags{})
	require.Nil(t, appErr)
	th.Server.SetSharedChannelSyncService(scService)

	// The leader handles the forwarded direct_added event after the post was created.
	require.Eventually(t, func() bool { return model.GetMillis() > post.CreateAt }, time.Second, time.Millisecond)
	event := model.NewWebSocketEvent(model.WebsocketEventDirectAdded, "", dm.Id, "", nil, "")
	event.Add("creator_id", th.BasicUser.Id)
	event.Add("teammate_id", remoteUser.Id)
	th.Server.Platform().SharedChannelSyncHandler(event, false)

	require.EventuallyWithT(t, func(c *assert.CollectT) {
		value, err := th.App.GetPluginKey(pluginID, post.Id)
		assert.NoError(c, err)
		assert.Equal(c, post.Message, string(value))
	}, 10*time.Second, 100*time.Millisecond, "the first post of the DM was not synced to the plugin remote")
}

// activatePluginFromTemplate compiles a Go plugin from a .go.tmpl template file located
// in the tests/ directory, executes the template with the provided data, activates it in
// a real plugin environment with full RPC, and returns the environment. The plugin's
// OnActivate hook runs through the real apiRPCClient → gob → apiRPCServer → PluginAPI
// path. If OnActivate returns an error, the test fails.
func activatePluginFromTemplate(t *testing.T, th *TestHelper, pluginID, templateFile string, data any) *plugin.Environment {
	t.Helper()

	testsDir, found := fileutils.FindDir("tests")
	require.True(t, found, "tests directory not found")

	tmplPath := filepath.Join(testsDir, templateFile)
	tmplBytes, err := os.ReadFile(tmplPath)
	require.NoError(t, err, "failed to read plugin template %s", tmplPath)

	tmpl, err := template.New(filepath.Base(templateFile)).Parse(string(tmplBytes))
	require.NoError(t, err, "failed to parse plugin template")

	var buf strings.Builder
	err = tmpl.Execute(&buf, data)
	require.NoError(t, err, "failed to execute plugin template")

	pluginDir := t.TempDir()
	webappPluginDir := t.TempDir()

	newPluginAPI := func(manifest *model.Manifest) plugin.API {
		return th.App.NewPluginAPI(th.Context, manifest)
	}
	env, err := plugin.NewEnvironment(newPluginAPI, NewDriverImpl(th.App.Srv()), pluginDir, webappPluginDir, th.App.Log(), nil)
	require.NoError(t, err)

	th.App.ch.SetPluginsEnvironment(env)

	backend := filepath.Join(pluginDir, pluginID, "backend.exe")
	utils.CompileGo(t, buf.String(), backend)

	manifestJSON := `{"id": "` + pluginID + `", "server": {"executable": "backend.exe"}}`
	err = os.WriteFile(filepath.Join(pluginDir, pluginID, "plugin.json"), []byte(manifestJSON), 0600)
	require.NoError(t, err)

	manifest, activated, reterr := env.Activate(pluginID)
	require.NoError(t, reterr, "plugin OnActivate failed")
	require.NotNil(t, manifest)
	require.True(t, activated)

	t.Cleanup(func() {
		env.Shutdown()
	})

	return env
}

func TestPluginRPCSharedChannelSync(t *testing.T) {
	th := setupSharedChannels(t).InitBasic(t)

	// Pre-setup: create and share a channel, register the plugin as a remote, invite it
	channel := th.CreateChannel(t, th.BasicTeam)
	pluginID := "testplugin"
	rc := registerPluginRemoteForTest(t, th, pluginID, channel)

	// IDs the plugin will use to create content
	syncUserID := model.NewId()
	syncPostID := model.NewId()

	// Compile and activate plugin from template — OnActivate runs through full RPC
	activatePluginFromTemplate(t, th, pluginID, "shared_channel_sync_plugin_test.go.tmpl", struct {
		ChannelID  string
		RemoteID   string
		SyncUserID string
		SyncPostID string
	}{
		ChannelID:  channel.Id,
		RemoteID:   rc.RemoteId,
		SyncUserID: syncUserID,
		SyncPostID: syncPostID,
	})

	// --- Post-activation verification: check everything landed in the DB ---

	// Verify synced user
	user, appErr := th.App.GetUser(th.Context, syncUserID)
	require.Nil(t, appErr, "synced user should exist in DB")
	assert.Contains(t, user.Username, "rpc-synced-user")
	assert.Equal(t, rc.RemoteId, user.GetRemoteID())

	// Verify synced post
	post, appErr := th.App.GetSinglePost(th.Context, syncPostID, false)
	require.Nil(t, appErr, "synced post should exist in DB")
	assert.Equal(t, "hello from plugin over RPC", post.Message)
	assert.Equal(t, channel.Id, post.ChannelId)
	assert.Equal(t, syncUserID, post.UserId)

	// The attachment was verified inside the plugin's OnActivate (it would have returned
	// an error if ReceiveSharedChannelAttachmentSyncMsg failed). The file ID is assigned
	// server-side by the upload session, so we can't look it up by a pre-known ID here.
	// The direct PluginAPI test (TestPluginAPIReceiveSharedChannelAttachmentSyncMsg) does
	// the detailed DB verification for attachment persistence.

	// Verify profile image was saved for the synced user
	updatedUser, err := th.App.Srv().Store().User().Get(th.Context, syncUserID)
	require.NoError(t, err)
	assert.Greater(t, updatedUser.LastPictureUpdate, int64(0), "LastPictureUpdate should be set after profile image sync")

	imgBytes, _, appErr := th.App.GetProfileImage(updatedUser)
	require.Nil(t, appErr)
	assert.NotEmpty(t, imgBytes, "profile image bytes should be readable")
}
