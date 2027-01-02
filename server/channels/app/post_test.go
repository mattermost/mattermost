// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package app

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/public/plugin"
	"github.com/mattermost/mattermost/server/public/plugin/plugintest"
	"github.com/mattermost/mattermost/server/public/plugin/plugintest/mock"
	"github.com/mattermost/mattermost/server/public/shared/mlog"
	"github.com/mattermost/mattermost/server/public/shared/request"
	"github.com/mattermost/mattermost/server/v8/channels/app/platform"
	"github.com/mattermost/mattermost/server/v8/channels/store"
	"github.com/mattermost/mattermost/server/v8/channels/store/sqlstore"
	storemocks "github.com/mattermost/mattermost/server/v8/channels/store/storetest/mocks"
	"github.com/mattermost/mattermost/server/v8/channels/testlib"
	eMocks "github.com/mattermost/mattermost/server/v8/einterfaces/mocks"
	"github.com/mattermost/mattermost/server/v8/platform/services/imageproxy"
	"github.com/mattermost/mattermost/server/v8/platform/services/searchengine/mocks"
)

func enableBoRFeature(th *TestHelper) {
	th.App.Srv().SetLicense(model.NewTestLicenseSKU(model.LicenseShortSkuEnterpriseAdvanced))
	th.App.UpdateConfig(func(cfg *model.Config) {
		cfg.ServiceSettings.EnableBurnOnRead = new(true)
	})
}

func TestSupplementTranslationUpdatedPosts(t *testing.T) {
	th := Setup(t).InitBasic(t)
	th.Context.Session().UserId = th.BasicUser.Id

	setupTranslationSupplement := func(t *testing.T, available bool, lang string, langErr *model.AppError) {
		t.Helper()
		mockAT := &eMocks.AutoTranslationInterface{}
		mockAT.On("IsFeatureAvailable").Return(available)
		if available {
			mockAT.On("GetUserLanguage", th.BasicUser.Id, th.BasicChannel.Id).Return(lang, langErr)
		}
		original := th.Server.AutoTranslation
		th.Server.AutoTranslation = mockAT
		t.Cleanup(func() { th.Server.AutoTranslation = original })
	}

	saveTestTranslation := func(postID, lang, text string) {
		t.Helper()
		require.NoError(t, th.App.Srv().Store().AutoTranslation().Save(&model.Translation{
			ObjectID:   postID,
			ObjectType: model.TranslationObjectTypePost,
			ChannelID:  th.BasicChannel.Id,
			Lang:       lang,
			Provider:   "test",
			Type:       model.TranslationTypeString,
			Text:       text,
			State:      model.TranslationStateReady,
		}))
	}

	root := th.CreatePost(t, th.BasicChannel)
	reply := th.CreatePostReply(t, root)
	deleted := th.CreatePost(t, th.BasicChannel)
	inList := th.CreatePost(t, th.BasicChannel)
	saveTestTranslation(root.Id, "es", "hola")
	saveTestTranslation(reply.Id, "es", "respuesta")
	saveTestTranslation(deleted.Id, "es", "borrado")
	saveTestTranslation(inList.Id, "es", "ya")
	saveTestTranslation(root.Id, "fr", "bonjour")
	_, appErr := th.App.DeletePost(th.Context, deleted.Id, th.BasicUser.Id)
	require.Nil(t, appErr)

	newList := func() *model.PostList {
		pl := model.NewPostList()
		pl.AddPost(inList)
		pl.AddOrder(inList.Id)
		return pl
	}

	t.Run("feature unavailable leaves list untouched", func(t *testing.T) {
		setupTranslationSupplement(t, false, "", nil)
		pl := newList()
		th.App.supplementWithTranslationUpdatedPosts(th.Context, pl, th.BasicChannel.Id, 0, false)
		assert.Len(t, pl.Posts, 1)
	})

	t.Run("nil auto translation leaves list untouched", func(t *testing.T) {
		original := th.Server.AutoTranslation
		th.Server.AutoTranslation = nil
		t.Cleanup(func() { th.Server.AutoTranslation = original })
		pl := newList()
		th.App.supplementWithTranslationUpdatedPosts(th.Context, pl, th.BasicChannel.Id, 0, false)
		assert.Len(t, pl.Posts, 1)
	})

	t.Run("language lookup error leaves list untouched", func(t *testing.T) {
		setupTranslationSupplement(t, true, "es", model.NewAppError("x", "x", nil, "", http.StatusInternalServerError))
		pl := newList()
		th.App.supplementWithTranslationUpdatedPosts(th.Context, pl, th.BasicChannel.Id, 0, false)
		assert.Len(t, pl.Posts, 1)
	})

	t.Run("empty user language leaves list untouched", func(t *testing.T) {
		setupTranslationSupplement(t, true, "", nil)
		pl := newList()
		th.App.supplementWithTranslationUpdatedPosts(th.Context, pl, th.BasicChannel.Id, 0, false)
		assert.Len(t, pl.Posts, 1)
	})

	t.Run("adds updated posts to Posts but not Order", func(t *testing.T) {
		setupTranslationSupplement(t, true, "es", nil)
		pl := newList()
		th.App.supplementWithTranslationUpdatedPosts(th.Context, pl, th.BasicChannel.Id, 0, false)

		assert.Len(t, pl.Posts, 3)
		assert.Equal(t, []string{inList.Id}, pl.Order)
		require.Contains(t, pl.Posts, root.Id)
		require.Contains(t, pl.Posts, reply.Id)
		assert.NotContains(t, pl.Posts, deleted.Id)
		// existing entry is not replaced
		assert.Same(t, inList, pl.Posts[inList.Id])
		assert.Empty(t, inList.Metadata.Translations)

		tr := pl.Posts[root.Id].Metadata.Translations
		require.Len(t, tr, 1)
		require.Contains(t, tr, "es")
		assert.Equal(t, "hola", tr["es"].Text)
		assert.Equal(t, string(model.TranslationStateReady), tr["es"].State)
		assert.Equal(t, "respuesta", pl.Posts[reply.Id].Metadata.Translations["es"].Text)
	})

	t.Run("collapsed threads skips replies", func(t *testing.T) {
		setupTranslationSupplement(t, true, "es", nil)
		pl := newList()
		th.App.supplementWithTranslationUpdatedPosts(th.Context, pl, th.BasicChannel.Id, 0, true)
		assert.Contains(t, pl.Posts, root.Id)
		assert.NotContains(t, pl.Posts, reply.Id)
		assert.NotContains(t, pl.Posts, deleted.Id)
	})

	t.Run("uses the user's language", func(t *testing.T) {
		setupTranslationSupplement(t, true, "fr", nil)
		pl := newList()
		th.App.supplementWithTranslationUpdatedPosts(th.Context, pl, th.BasicChannel.Id, 0, false)
		assert.Len(t, pl.Posts, 2)
		assert.Equal(t, "bonjour", pl.Posts[root.Id].Metadata.Translations["fr"].Text)
	})

	t.Run("translations older than since are ignored", func(t *testing.T) {
		setupTranslationSupplement(t, true, "es", nil)
		pl := newList()
		th.App.supplementWithTranslationUpdatedPosts(th.Context, pl, th.BasicChannel.Id, model.GetMillis()+60000, false)
		assert.Len(t, pl.Posts, 1)
	})

	t.Run("nothing missing leaves list untouched", func(t *testing.T) {
		setupTranslationSupplement(t, true, "es", nil)
		pl := model.NewPostList()
		for _, p := range []*model.Post{root, reply, deleted, inList} {
			pl.AddPost(p)
		}
		th.App.supplementWithTranslationUpdatedPosts(th.Context, pl, th.BasicChannel.Id, 0, false)
		assert.Len(t, pl.Posts, 4)
		assert.Empty(t, pl.Posts[root.Id].Metadata.Translations)
	})
}

func makePendingPostId(user *model.User) string {
	return fmt.Sprintf("%s:%s", user.Id, strconv.FormatInt(model.GetMillis(), 10))
}

func TestCreatePostDeduplicate(t *testing.T) {
	th := Setup(t).InitBasic(t)

	t.Run("duplicate create post is idempotent", func(t *testing.T) {
		session := &model.Session{
			UserId: th.BasicUser.Id,
		}
		session, err := th.App.CreateSession(th.Context, session)
		require.Nil(t, err)

		pendingPostId := makePendingPostId(th.BasicUser)

		post, _, err := th.App.CreatePostAsUser(th.Context.WithSession(session), &model.Post{
			UserId:        th.BasicUser.Id,
			ChannelId:     th.BasicChannel.Id,
			Message:       "message",
			PendingPostId: pendingPostId,
		}, session.Id, true)
		require.Nil(t, err)
		require.Equal(t, "message", post.Message)

		duplicatePost, _, err := th.App.CreatePostAsUser(th.Context.WithSession(session), &model.Post{
			UserId:        th.BasicUser.Id,
			ChannelId:     th.BasicChannel.Id,
			Message:       "message",
			PendingPostId: pendingPostId,
		}, session.Id, true)
		require.Nil(t, err)
		require.Equal(t, post.Id, duplicatePost.Id, "should have returned previously created post id")
		require.Equal(t, "message", duplicatePost.Message)
	})

	t.Run("post rejected by plugin leaves cache ready for non-deduplicated try", func(t *testing.T) {
		setupPluginAPITest(t, `
			package main

			import (
				"github.com/mattermost/mattermost/server/public/plugin"
				"github.com/mattermost/mattermost/server/public/model"
			)

			type MyPlugin struct {
				plugin.MattermostPlugin
				allow bool
			}

			func (p *MyPlugin) MessageWillBePosted(c *plugin.Context, post *model.Post) (*model.Post, string) {
				if !p.allow {
					p.allow = true
					return nil, "rejected"
				}

				return nil, ""
			}

			func main() {
				plugin.ClientMain(&MyPlugin{})
			}
		`, `{"id": "testrejectfirstpost", "server": {"executable": "backend.exe"}}`, "testrejectfirstpost", th.App, th.Context)

		session := &model.Session{
			UserId: th.BasicUser.Id,
		}
		session, err := th.App.CreateSession(th.Context, session)
		require.Nil(t, err)

		pendingPostId := makePendingPostId(th.BasicUser)

		post, _, err := th.App.CreatePostAsUser(th.Context.WithSession(session), &model.Post{
			UserId:        th.BasicUser.Id,
			ChannelId:     th.BasicChannel.Id,
			Message:       "message",
			PendingPostId: pendingPostId,
		}, session.Id, true)
		require.NotNil(t, err)
		require.Equal(t, "Post rejected by plugin. rejected", err.Id)
		require.Nil(t, post)

		duplicatePost, _, err := th.App.CreatePostAsUser(th.Context.WithSession(session), &model.Post{
			UserId:        th.BasicUser.Id,
			ChannelId:     th.BasicChannel.Id,
			Message:       "message",
			PendingPostId: pendingPostId,
		}, session.Id, true)
		require.Nil(t, err)
		require.Equal(t, "message", duplicatePost.Message)
	})

	t.Run("slow posting after cache entry blocks duplicate request", func(t *testing.T) {
		setupPluginAPITest(t, `
			package main

			import (
				"github.com/mattermost/mattermost/server/public/plugin"
				"github.com/mattermost/mattermost/server/public/model"
				"time"
			)

			type MyPlugin struct {
				plugin.MattermostPlugin
				instant bool
			}

			func (p *MyPlugin) MessageWillBePosted(c *plugin.Context, post *model.Post) (*model.Post, string) {
				if !p.instant {
					p.instant = true
					time.Sleep(3 * time.Second)
				}

				return nil, ""
			}

			func main() {
				plugin.ClientMain(&MyPlugin{})
			}
		`, `{"id": "testdelayfirstpost", "server": {"executable": "backend.exe"}}`, "testdelayfirstpost", th.App, th.Context)

		session := &model.Session{
			UserId: th.BasicUser.Id,
		}
		session, err := th.App.CreateSession(th.Context, session)
		require.Nil(t, err)

		var post *model.Post
		pendingPostId := makePendingPostId(th.BasicUser)

		wg := sync.WaitGroup{}

		// Launch a goroutine to make the first CreatePost call that will get delayed
		// by the plugin above.
		wg.Go(func() {
			var appErr *model.AppError
			post, _, appErr = th.App.CreatePostAsUser(th.Context.WithSession(session), &model.Post{
				UserId:        th.BasicUser.Id,
				ChannelId:     th.BasicChannel.Id,
				Message:       "plugin delayed",
				PendingPostId: pendingPostId,
			}, session.Id, true)
			require.Nil(t, appErr)
			require.Equal(t, post.Message, "plugin delayed")
		})

		// Give the goroutine above a chance to start and get delayed by the plugin.
		time.Sleep(2 * time.Second)

		// Try creating a duplicate post
		duplicatePost, _, err := th.App.CreatePostAsUser(th.Context.WithSession(session), &model.Post{
			UserId:        th.BasicUser.Id,
			ChannelId:     th.BasicChannel.Id,
			Message:       "plugin delayed",
			PendingPostId: pendingPostId,
		}, session.Id, true)
		require.NotNil(t, err)
		require.Equal(t, "api.post.deduplicate_create_post.pending", err.Id)
		require.Nil(t, duplicatePost)

		// Wait for the first CreatePost to finish to ensure assertions are made.
		wg.Wait()
	})

	t.Run("duplicate create post after cache expires is not idempotent", func(t *testing.T) {
		originalCacheTTL := pendingPostIDsCacheTTL
		pendingPostIDsCacheTTL = time.Second
		t.Cleanup(func() {
			pendingPostIDsCacheTTL = originalCacheTTL
		})

		session := &model.Session{
			UserId: th.BasicUser.Id,
		}
		session, err := th.App.CreateSession(th.Context, session)
		require.Nil(t, err)

		pendingPostId := makePendingPostId(th.BasicUser)

		post, _, err := th.App.CreatePostAsUser(th.Context.WithSession(session), &model.Post{
			UserId:        th.BasicUser.Id,
			ChannelId:     th.BasicChannel.Id,
			Message:       "message",
			PendingPostId: pendingPostId,
		}, session.Id, true)
		require.Nil(t, err)
		require.Equal(t, "message", post.Message)

		time.Sleep(pendingPostIDsCacheTTL)

		duplicatePost, _, err := th.App.CreatePostAsUser(th.Context.WithSession(session), &model.Post{
			UserId:        th.BasicUser.Id,
			ChannelId:     th.BasicChannel.Id,
			Message:       "message",
			PendingPostId: pendingPostId,
		}, session.Id, true)
		require.Nil(t, err)
		require.NotEqual(t, post.Id, duplicatePost.Id, "should have created new post id")
		require.Equal(t, "message", duplicatePost.Message)
	})

	t.Run("Permissison to post required to resolve from pending post cache", func(t *testing.T) {
		sessionBasicUser := &model.Session{
			UserId: th.BasicUser.Id,
		}
		sessionBasicUser, err := th.App.CreateSession(th.Context, sessionBasicUser)
		require.Nil(t, err)

		sessionBasicUser2 := &model.Session{
			UserId: th.BasicUser2.Id,
		}
		sessionBasicUser2, err = th.App.CreateSession(th.Context, sessionBasicUser2)
		require.Nil(t, err)

		pendingPostId := makePendingPostId(th.BasicUser)

		privateChannel := th.CreatePrivateChannel(t, th.BasicTeam)
		th.AddUserToChannel(t, th.BasicUser, privateChannel)

		post, _, err := th.App.CreatePostAsUser(th.Context.WithSession(sessionBasicUser), &model.Post{
			UserId:        th.BasicUser.Id,
			ChannelId:     privateChannel.Id,
			Message:       "message",
			PendingPostId: pendingPostId,
		}, sessionBasicUser.Id, true)
		require.Nil(t, err)
		require.Equal(t, "message", post.Message)

		postAsDifferentUser, _, err := th.App.CreatePostAsUser(th.Context.WithSession(sessionBasicUser2), &model.Post{
			UserId:        th.BasicUser2.Id,
			ChannelId:     th.BasicChannel.Id,
			Message:       "message2",
			PendingPostId: pendingPostId,
		}, sessionBasicUser2.Id, true)
		require.Nil(t, err)
		require.NotEqual(t, post.Id, postAsDifferentUser.Id, "should have created new post id")
		require.Equal(t, "message2", postAsDifferentUser.Message)

		// Both posts should exist unchanged
		actualPost, err := th.App.GetSinglePost(th.Context, post.Id, false)
		require.Nil(t, err)
		assert.Equal(t, "message", actualPost.Message)
		assert.Equal(t, privateChannel.Id, actualPost.ChannelId)

		actualPostAsDifferentUser, err := th.App.GetSinglePost(th.Context, postAsDifferentUser.Id, false)
		require.Nil(t, err)
		assert.Equal(t, "message2", actualPostAsDifferentUser.Message)
		assert.Equal(t, th.BasicChannel.Id, actualPostAsDifferentUser.ChannelId)
	})
}

func TestAttachFilesToPost(t *testing.T) {
	mainHelper.Parallel(t)
	t.Run("should attach files", func(t *testing.T) {
		th := Setup(t).InitBasic(t)

		info1, err := th.App.Srv().Store().FileInfo().Save(th.Context,
			&model.FileInfo{
				CreatorId: th.BasicUser.Id,
				Path:      "path.txt",
			})
		require.NoError(t, err)

		info2, err := th.App.Srv().Store().FileInfo().Save(th.Context,
			&model.FileInfo{
				CreatorId: th.BasicUser.Id,
				Path:      "path.txt",
			})
		require.NoError(t, err)

		post := th.BasicPost
		post.FileIds = []string{info1.Id, info2.Id}

		attachedFiles, appErr := th.App.attachFilesToPost(th.Context, post, post.FileIds)
		assert.Nil(t, appErr)
		assert.Len(t, attachedFiles, 2)
		assert.Contains(t, attachedFiles, info1.Id)
		assert.Contains(t, attachedFiles, info2.Id)

		infos, appErr := th.App.GetFileInfosForPost(th.Context, post, false, false)
		assert.Nil(t, appErr)
		assert.Len(t, infos, 2)
	})

	t.Run("should return only successfully attached files after failing to add files", func(t *testing.T) {
		th := Setup(t).InitBasic(t)

		info1, err := th.App.Srv().Store().FileInfo().Save(th.Context,
			&model.FileInfo{
				CreatorId: th.BasicUser.Id,
				Path:      "path.txt",
				PostId:    model.NewId(),
			})
		require.NoError(t, err)

		info2, err := th.App.Srv().Store().FileInfo().Save(th.Context,
			&model.FileInfo{
				CreatorId: th.BasicUser.Id,
				Path:      "path.txt",
			})
		require.NoError(t, err)

		post := th.BasicPost
		post.FileIds = []string{info1.Id, info2.Id}

		attachedFiles, appErr := th.App.attachFilesToPost(th.Context, post, post.FileIds)
		assert.Nil(t, appErr)
		assert.Len(t, attachedFiles, 1)
		assert.Contains(t, attachedFiles, info2.Id)

		infos, appErr := th.App.GetFileInfosForPost(th.Context, post, false, false)
		assert.Nil(t, appErr)
		assert.Len(t, infos, 1)
		assert.Equal(t, info2.Id, infos[0].Id)

		updated, appErr := th.App.GetSinglePost(th.Context, post.Id, false)
		require.Nil(t, appErr)
		assert.Len(t, updated.FileIds, 1)
		assert.Contains(t, updated.FileIds, info2.Id)
	})
}

func TestUpdatePostEditAt(t *testing.T) {
	mainHelper.Parallel(t)
	th := Setup(t).InitBasic(t)

	post := th.BasicPost.Clone()

	post.IsPinned = true
	saved, isMemberForPreviews, err := th.App.UpdatePost(th.Context, post, &model.UpdatePostOptions{SafeUpdate: true})
	require.Nil(t, err)
	assert.Equal(t, saved.EditAt, post.EditAt, "shouldn't have updated post.EditAt when pinning post")
	assert.True(t, isMemberForPreviews)
	post = saved.Clone()

	time.Sleep(time.Millisecond * 100)

	post.Message = model.NewId()
	saved, isMemberForPreviews, err = th.App.UpdatePost(th.Context, post, &model.UpdatePostOptions{SafeUpdate: true})
	require.Nil(t, err)
	assert.NotEqual(t, saved.EditAt, post.EditAt, "should have updated post.EditAt when updating post message")
	assert.True(t, isMemberForPreviews)
	time.Sleep(time.Millisecond * 200)
}

func TestUpdatePostTimeLimit(t *testing.T) {
	mainHelper.Parallel(t)
	th := Setup(t).InitBasic(t)

	post := th.BasicPost.Clone()

	th.App.Srv().SetLicense(model.NewTestLicense())

	th.App.UpdateConfig(func(cfg *model.Config) {
		*cfg.ServiceSettings.PostEditTimeLimit = -1
	})
	_, _, err := th.App.UpdatePost(th.Context, post, &model.UpdatePostOptions{SafeUpdate: true})
	require.Nil(t, err)

	th.App.UpdateConfig(func(cfg *model.Config) {
		*cfg.ServiceSettings.PostEditTimeLimit = 1000000000
	})
	post.Message = model.NewId()

	_, _, err = th.App.UpdatePost(th.Context, post, &model.UpdatePostOptions{SafeUpdate: true})
	require.Nil(t, err, "should allow you to edit the post")

	th.App.UpdateConfig(func(cfg *model.Config) {
		*cfg.ServiceSettings.PostEditTimeLimit = 1
	})
	post.Message = model.NewId()
	_, _, err = th.App.UpdatePost(th.Context, post, &model.UpdatePostOptions{SafeUpdate: true})
	require.Nil(t, err, "should allow you to edit an old post because the time check is applied above in the call hierarchy")

	th.App.UpdateConfig(func(cfg *model.Config) {
		*cfg.ServiceSettings.PostEditTimeLimit = -1
	})
}

func TestUpdatePostInArchivedChannel(t *testing.T) {
	mainHelper.Parallel(t)
	th := Setup(t).InitBasic(t)

	archivedChannel := th.CreateChannel(t, th.BasicTeam)
	post := th.CreatePost(t, archivedChannel)
	appErr := th.App.DeleteChannel(th.Context, archivedChannel, "")
	require.Nil(t, appErr)

	_, _, err := th.App.UpdatePost(th.Context, post, &model.UpdatePostOptions{SafeUpdate: true})
	require.NotNil(t, err)
	require.Equal(t, "api.post.update_post.can_not_update_post_in_deleted.error", err.Id)
}

func TestPostReplyToPostWhereRootPosterLeftChannel(t *testing.T) {
	mainHelper.Parallel(t)
	// This test ensures that when replying to a root post made by a user who has since left the channel, the reply
	// post completes successfully. This is a regression test for PLT-6523.
	th := Setup(t).InitBasic(t)

	channel := th.BasicChannel
	userInChannel := th.BasicUser2
	userNotInChannel := th.BasicUser
	rootPost := th.BasicPost

	_, err := th.App.AddUserToChannel(th.Context, userInChannel, channel, false)
	require.Nil(t, err)

	err = th.App.RemoveUserFromChannel(th.Context, userNotInChannel.Id, "", channel)
	require.Nil(t, err)
	replyPost := model.Post{
		Message:       "asd",
		ChannelId:     channel.Id,
		RootId:        rootPost.Id,
		PendingPostId: model.NewId() + ":" + fmt.Sprint(model.GetMillis()),
		UserId:        userInChannel.Id,
		CreateAt:      0,
	}

	_, _, err = th.App.CreatePostAsUser(th.Context, &replyPost, "", true)
	require.Nil(t, err)
}

func TestPostAttachPostToChildPost(t *testing.T) {
	mainHelper.Parallel(t)
	th := Setup(t).InitBasic(t)

	channel := th.BasicChannel
	user := th.BasicUser
	rootPost := th.BasicPost

	replyPost1 := model.Post{
		Message:       "reply one",
		ChannelId:     channel.Id,
		RootId:        rootPost.Id,
		PendingPostId: model.NewId() + ":" + fmt.Sprint(model.GetMillis()),
		UserId:        user.Id,
		CreateAt:      0,
	}

	res1, _, err := th.App.CreatePostAsUser(th.Context, &replyPost1, "", true)
	require.Nil(t, err)

	replyPost2 := model.Post{
		Message:       "reply two",
		ChannelId:     channel.Id,
		RootId:        res1.Id,
		PendingPostId: model.NewId() + ":" + fmt.Sprint(model.GetMillis()),
		UserId:        user.Id,
		CreateAt:      0,
	}

	_, _, err = th.App.CreatePostAsUser(th.Context, &replyPost2, "", true)
	assert.Equalf(t, err.StatusCode, http.StatusBadRequest, "Expected BadRequest error, got %v", err)

	replyPost3 := model.Post{
		Message:       "reply three",
		ChannelId:     channel.Id,
		RootId:        rootPost.Id,
		PendingPostId: model.NewId() + ":" + fmt.Sprint(model.GetMillis()),
		UserId:        user.Id,
		CreateAt:      0,
	}

	_, _, err = th.App.CreatePostAsUser(th.Context, &replyPost3, "", true)
	assert.Nil(t, err)
}

func TestUpdatePostPluginHooks(t *testing.T) {
	mainHelper.Parallel(t)
	th := Setup(t).InitBasic(t)

	t.Run("Should stop processing at first reject", func(t *testing.T) {
		setupMultiPluginAPITest(t, []string{
			`
				package main

				import (
					"github.com/mattermost/mattermost/server/public/plugin"
					"github.com/mattermost/mattermost/server/public/model"
				)

				type MyPlugin struct {
					plugin.MattermostPlugin
				}

				func (p *MyPlugin) MessageWillBeUpdated(c *plugin.Context, newPost, oldPost *model.Post) (*model.Post, string) {
					return nil, "rejected"
				}

				func main() {
					plugin.ClientMain(&MyPlugin{})
				}
			`,
			`
				package main

				import (
					"github.com/mattermost/mattermost/server/public/plugin"
					"github.com/mattermost/mattermost/server/public/model"
				)

				type MyPlugin struct {
					plugin.MattermostPlugin
				}

				func (p *MyPlugin) MessageWillBeUpdated(c *plugin.Context, newPost, oldPost *model.Post) (*model.Post, string) {
					if (newPost == nil) {
						return nil, "nil post"
					}
					newPost.Message = newPost.Message + "fromplugin"
					return newPost, ""
				}

				func main() {
					plugin.ClientMain(&MyPlugin{})
				}
			`,
		}, []string{
			`{"id": "testrejectfirstpost", "server": {"executable": "backend.exe"}}`,
			`{"id": "testupdatepost", "server": {"executable": "backend.exe"}}`,
		}, []string{
			"testrejectfirstpost", "testupdatepost",
		}, true, th.App, th.Context)

		pendingPostId := makePendingPostId(th.BasicUser)
		post, _, err := th.App.CreatePostAsUser(th.Context, &model.Post{
			UserId:        th.BasicUser.Id,
			ChannelId:     th.BasicChannel.Id,
			Message:       "message",
			PendingPostId: pendingPostId,
		}, "", true)
		require.Nil(t, err)

		post.Message = "new message"
		updatedPost, _, err := th.App.UpdatePost(th.Context, post, nil)
		require.Nil(t, updatedPost)
		require.NotNil(t, err)
		require.Equal(t, "Post rejected by plugin. rejected", err.Id)
	})

	t.Run("Should update", func(t *testing.T) {
		setupMultiPluginAPITest(t, []string{
			`
				package main

				import (
					"github.com/mattermost/mattermost/server/public/plugin"
					"github.com/mattermost/mattermost/server/public/model"
				)

				type MyPlugin struct {
					plugin.MattermostPlugin
				}

				func (p *MyPlugin) MessageWillBeUpdated(c *plugin.Context, newPost, oldPost *model.Post) (*model.Post, string) {
					newPost.Message = newPost.Message + " 1"
					return newPost, ""
				}

				func main() {
					plugin.ClientMain(&MyPlugin{})
				}
			`,
			`
				package main

				import (
					"github.com/mattermost/mattermost/server/public/plugin"
					"github.com/mattermost/mattermost/server/public/model"
				)

				type MyPlugin struct {
					plugin.MattermostPlugin
				}

				func (p *MyPlugin) MessageWillBeUpdated(c *plugin.Context, newPost, oldPost *model.Post) (*model.Post, string) {
					newPost.Message = "2 " + newPost.Message
					return newPost, ""
				}

				func main() {
					plugin.ClientMain(&MyPlugin{})
				}
			`,
		}, []string{
			`{"id": "testaddone", "server": {"executable": "backend.exe"}}`,
			`{"id": "testaddtwo", "server": {"executable": "backend.exe"}}`,
		}, []string{
			"testaddone", "testaddtwo",
		}, true, th.App, th.Context)

		pendingPostId := makePendingPostId(th.BasicUser)
		post, _, err := th.App.CreatePostAsUser(th.Context, &model.Post{
			UserId:        th.BasicUser.Id,
			ChannelId:     th.BasicChannel.Id,
			Message:       "message",
			PendingPostId: pendingPostId,
		}, "", true)
		require.Nil(t, err)

		post.Message = "new message"
		updatedPost, isMemberForPreviews, err := th.App.UpdatePost(th.Context, post, nil)
		require.True(t, isMemberForPreviews)
		require.Nil(t, err)
		require.NotNil(t, updatedPost)
		require.Equal(t, "2 new message 1", updatedPost.Message)
	})
}

func TestPostChannelMentions(t *testing.T) {
	mainHelper.Parallel(t)
	th := Setup(t).InitBasic(t)

	channel := th.BasicChannel
	user := th.BasicUser

	// Create context with session for the user to properly test sanitization
	ctx := th.Context.WithSession(&model.Session{UserId: user.Id})

	channelToMention, err := th.App.CreateChannel(th.Context, &model.Channel{
		DisplayName: "Mention Test",
		Name:        "mention-test",
		Type:        model.ChannelTypeOpen,
		TeamId:      th.BasicTeam.Id,
	}, false)
	require.Nil(t, err)
	defer func() {
		appErr := th.App.PermanentDeleteChannel(th.Context, channelToMention)
		require.Nil(t, appErr)
	}()
	channelToMention2, err := th.App.CreateChannel(th.Context, &model.Channel{
		DisplayName: "Mention Test2",
		Name:        "mention-test2",
		Type:        model.ChannelTypeOpen,
		TeamId:      th.BasicTeam.Id,
	}, false)
	require.Nil(t, err)
	defer func() {
		appErr := th.App.PermanentDeleteChannel(th.Context, channelToMention2)
		require.Nil(t, appErr)
	}()

	_, err = th.App.AddUserToChannel(th.Context, user, channel, false)
	require.Nil(t, err)

	post := &model.Post{
		Message:       fmt.Sprintf("hello, ~%v!", channelToMention.Name),
		ChannelId:     channel.Id,
		PendingPostId: model.NewId() + ":" + fmt.Sprint(model.GetMillis()),
		UserId:        user.Id,
		CreateAt:      0,
	}

	post, _, err = th.App.CreatePostAsUser(ctx, post, "", true)
	require.Nil(t, err)
	assert.Equal(t, map[string]any{
		"mention-test": map[string]any{
			"display_name": "Mention Test",
			"team_name":    th.BasicTeam.Name,
		},
	}, post.GetProp(model.PostPropsChannelMentions))

	post.Message = fmt.Sprintf("goodbye, ~%v!", channelToMention2.Name)
	result, isMemberForPreviews, err := th.App.UpdatePost(ctx, post, nil)
	require.True(t, isMemberForPreviews)
	require.Nil(t, err)
	assert.Equal(t, map[string]any{
		"mention-test2": map[string]any{
			"display_name": "Mention Test2",
			"team_name":    th.BasicTeam.Name,
		},
	}, result.GetProp(model.PostPropsChannelMentions))

	result.Message = "no more mentions!"
	result, isMemberForPreviews, err = th.App.UpdatePost(ctx, result, nil)
	require.True(t, isMemberForPreviews)
	require.Nil(t, err)
	assert.Nil(t, result.GetProp(model.PostPropsChannelMentions))
}

// TestFillInPostPropsChannelMentionResolution locks in the author-side persistence of the
// channel_mentions prop after FillInPostProps switched from HasPermissionToReadChannel to
// HasPermissionToResolveChannelMention. The post author is the subject of every case.
func TestFillInPostPropsChannelMentionResolution(t *testing.T) {
	mainHelper.Parallel(t)
	th := Setup(t).InitBasic(t)

	// Author is a member of BasicTeam (and BasicChannel) but NOT of the referenced channels below.
	author := th.BasicUser
	postChannel := th.BasicChannel

	// Public channel on the author's team where the author is NOT a member.
	// Created with membership=false so the creator is not added as a member.
	publicNonMember, err := th.App.CreateChannel(th.Context, &model.Channel{
		DisplayName: "Public Non-Member",
		Name:        "public-non-member-" + model.NewId(),
		Type:        model.ChannelTypeOpen,
		TeamId:      th.BasicTeam.Id,
	}, false)
	require.Nil(t, err)

	// Private channel on the author's team where the author is NOT a member.
	privateNonMember, err := th.App.CreateChannel(th.Context, &model.Channel{
		DisplayName: "Private Non-Member",
		Name:        "private-non-member-" + model.NewId(),
		Type:        model.ChannelTypePrivate,
		TeamId:      th.BasicTeam.Id,
	}, false)
	require.Nil(t, err)

	// Public channel on the author's team where the author IS a member.
	publicMember, err := th.App.CreateChannel(th.Context, &model.Channel{
		DisplayName: "Public Member",
		Name:        "public-member-" + model.NewId(),
		Type:        model.ChannelTypeOpen,
		TeamId:      th.BasicTeam.Id,
	}, false)
	require.Nil(t, err)
	_, err = th.App.AddUserToChannel(th.Context, author, publicMember, false)
	require.Nil(t, err)

	// A second team the author does NOT belong to, with a public channel on it. The post used for
	// the cross-team case lives on this team so that GetChannelsByNames (scoped to the post's team)
	// actually resolves the channel and the permission check is what drops it.
	otherTeam := th.CreateTeam(t)
	otherTeamPublic, err := th.App.CreateChannel(th.Context, &model.Channel{
		DisplayName: "Other Team Public",
		Name:        "other-team-public-" + model.NewId(),
		Type:        model.ChannelTypeOpen,
		TeamId:      otherTeam.Id,
	}, false)
	require.Nil(t, err)
	otherTeamPostChannel, err := th.App.CreateChannel(th.Context, &model.Channel{
		DisplayName: "Other Team Post Channel",
		Name:        "other-team-post-" + model.NewId(),
		Type:        model.ChannelTypeOpen,
		TeamId:      otherTeam.Id,
	}, false)
	require.Nil(t, err)

	setCompliance := func(enabled bool) {
		th.App.UpdateConfig(func(c *model.Config) {
			c.ComplianceSettings.Enable = model.NewPointer(enabled)
		})
	}

	// resolve runs FillInPostProps for a post authored by `author` mentioning the given channels in
	// `inChannel`, and returns the persisted channel_mentions map (or nil).
	resolve := func(t *testing.T, inChannel *model.Channel, mentioned ...*model.Channel) map[string]any {
		t.Helper()
		var builder strings.Builder
		builder.WriteString("hello")
		for _, m := range mentioned {
			fmt.Fprintf(&builder, " ~%s", m.Name)
		}
		message := builder.String()
		post := &model.Post{
			Message:   message,
			ChannelId: inChannel.Id,
			UserId:    author.Id,
		}
		appErr := th.App.FillInPostProps(th.Context, post, inChannel)
		require.Nil(t, appErr)

		prop := post.GetProp(model.PostPropsChannelMentions)
		if prop == nil {
			return nil
		}
		mentions, ok := prop.(map[string]any)
		require.True(t, ok)
		return mentions
	}

	assertResolved := func(t *testing.T, mentions map[string]any, channel *model.Channel, teamName string) {
		t.Helper()
		require.Contains(t, mentions, channel.Name)
		entry, ok := mentions[channel.Name].(map[string]any)
		require.True(t, ok)
		assert.Equal(t, channel.DisplayName, entry["display_name"])
		assert.Equal(t, teamName, entry["team_name"])
	}

	t.Run("public channel, author is a team member but not a channel member, compliance ON => persisted", func(t *testing.T) {
		setCompliance(true)
		defer setCompliance(false)

		mentions := resolve(t, postChannel, publicNonMember)
		require.NotNil(t, mentions, "channel_mentions prop must be persisted under compliance")
		assertResolved(t, mentions, publicNonMember, th.BasicTeam.Name)
	})

	t.Run("public channel, author is a team member but not a channel member, compliance OFF => persisted", func(t *testing.T) {
		setCompliance(false)

		mentions := resolve(t, postChannel, publicNonMember)
		require.NotNil(t, mentions)
		assertResolved(t, mentions, publicNonMember, th.BasicTeam.Name)
	})

	t.Run("public channel on a team the author does not belong to => not persisted", func(t *testing.T) {
		setCompliance(false)

		mentions := resolve(t, otherTeamPostChannel, otherTeamPublic)
		assert.Nil(t, mentions)
	})

	t.Run("private channel the author is not a member of => not persisted", func(t *testing.T) {
		setCompliance(false)

		mentions := resolve(t, postChannel, privateNonMember)
		assert.Nil(t, mentions)
	})

	t.Run("channel the author is a member of => persisted", func(t *testing.T) {
		setCompliance(true)
		defer setCompliance(false)

		mentions := resolve(t, postChannel, publicMember)
		require.NotNil(t, mentions)
		assertResolved(t, mentions, publicMember, th.BasicTeam.Name)
	})

	t.Run("mixed mentions resolve per-channel boundary", func(t *testing.T) {
		setCompliance(true)
		defer setCompliance(false)

		mentions := resolve(t, postChannel, publicNonMember, privateNonMember, publicMember)
		require.NotNil(t, mentions)
		assertResolved(t, mentions, publicNonMember, th.BasicTeam.Name)
		assertResolved(t, mentions, publicMember, th.BasicTeam.Name)
		assert.NotContains(t, mentions, privateNonMember.Name)
	})
}

func TestImageProxy(t *testing.T) {
	mainHelper.Parallel(t)
	th := SetupWithStoreMock(t)

	mockStore := th.App.Srv().Store().(*storemocks.Store)
	mockUserStore := storemocks.UserStore{}
	mockUserStore.On("Count", mock.Anything).Return(int64(10), nil)
	mockPostStore := storemocks.PostStore{}
	mockPostStore.On("GetMaxPostSize").Return(model.PostMessageMaxBytesV2, nil)
	mockSystemStore := storemocks.SystemStore{}
	mockSystemStore.On("GetByName", "UpgradedFromTE").Return(&model.System{Name: "UpgradedFromTE", Value: "false"}, nil)
	mockSystemStore.On("GetByName", "InstallationDate").Return(&model.System{Name: "InstallationDate", Value: "10"}, nil)
	mockSystemStore.On("GetByName", "FirstServerRunTimestamp").Return(&model.System{Name: "FirstServerRunTimestamp", Value: "10"}, nil)

	mockStore.On("User").Return(&mockUserStore)
	mockStore.On("Post").Return(&mockPostStore)
	mockStore.On("System").Return(&mockSystemStore)
	mockStore.On("GetDBSchemaVersion").Return(1, nil)

	th.App.UpdateConfig(func(cfg *model.Config) {
		*cfg.ServiceSettings.SiteURL = "http://mymattermost.com"
	})

	th.App.ch.imageProxy = imageproxy.MakeImageProxy(th.Server.platform, th.Server.HTTPService(), th.Server.Log())

	for name, tc := range map[string]struct {
		ProxyType              string
		ImageURL               string
		ProxiedImageURL        string
		ProxiedRemovedImageURL string
	}{
		"local": {
			ProxyType:              model.ImageProxyTypeLocal,
			ImageURL:               "http://mydomain.com/myimage",
			ProxiedRemovedImageURL: "http://mydomain.com/myimage",
			ProxiedImageURL:        "http://mymattermost.com/api/v4/image?url=http%3A%2F%2Fmydomain.com%2Fmyimage",
		},
		"local_SameSite": {
			ProxyType:              model.ImageProxyTypeLocal,
			ImageURL:               "http://mymattermost.com/myimage",
			ProxiedRemovedImageURL: "http://mymattermost.com/myimage",
			ProxiedImageURL:        "http://mymattermost.com/myimage",
		},
		"local_PathOnly": {
			ProxyType:              model.ImageProxyTypeLocal,
			ImageURL:               "/myimage",
			ProxiedRemovedImageURL: "http://mymattermost.com/myimage",
			ProxiedImageURL:        "http://mymattermost.com/myimage",
		},
		"local_EmptyImageURL": {
			ProxyType:              model.ImageProxyTypeLocal,
			ImageURL:               "",
			ProxiedRemovedImageURL: "",
			ProxiedImageURL:        "",
		},
	} {
		t.Run(name, func(t *testing.T) {
			th.App.UpdateConfig(func(cfg *model.Config) {
				cfg.ImageProxySettings.Enable = new(true)
				cfg.ImageProxySettings.ImageProxyType = new(tc.ProxyType)
			})

			post := &model.Post{
				Id:      model.NewId(),
				Message: "![foo](" + tc.ImageURL + ")",
			}

			list := model.NewPostList()
			list.Posts[post.Id] = post

			assert.Equal(t, "![foo]("+tc.ProxiedImageURL+")", th.App.PostWithProxyAddedToImageURLs(post).Message)

			assert.Equal(t, "![foo]("+tc.ImageURL+")", th.App.PostWithProxyRemovedFromImageURLs(post).Message)
			post.Message = "![foo](" + tc.ProxiedImageURL + ")"
			assert.Equal(t, "![foo]("+tc.ProxiedRemovedImageURL+")", th.App.PostWithProxyRemovedFromImageURLs(post).Message)

			if tc.ImageURL != "" {
				post.Message = "![foo](" + tc.ImageURL + " =500x200)"
				assert.Equal(t, "![foo]("+tc.ProxiedImageURL+" =500x200)", th.App.PostWithProxyAddedToImageURLs(post).Message)
				assert.Equal(t, "![foo]("+tc.ImageURL+" =500x200)", th.App.PostWithProxyRemovedFromImageURLs(post).Message)
				post.Message = "![foo](" + tc.ProxiedImageURL + " =500x200)"
				assert.Equal(t, "![foo]("+tc.ProxiedRemovedImageURL+" =500x200)", th.App.PostWithProxyRemovedFromImageURLs(post).Message)
			}
		})
	}
}

func TestDeletePostWithFileAttachments(t *testing.T) {
	mainHelper.Parallel(t)
	th := Setup(t).InitBasic(t)

	// Create a post with a file attachment.
	teamID := th.BasicTeam.Id
	channelID := th.BasicChannel.Id
	userID := th.BasicUser.Id
	filename := "test"
	data := []byte("abcd")

	info1, err := th.App.DoUploadFile(th.Context, time.Date(2007, 2, 4, 1, 2, 3, 4, time.Local), teamID, channelID, userID, filename, data, true)
	require.Nil(t, err)
	defer func() {
		err := th.App.Srv().Store().FileInfo().PermanentDelete(th.Context, info1.Id)
		require.NoError(t, err)
		appErr := th.App.RemoveFile(info1.Path)
		require.Nil(t, appErr)
	}()

	post := &model.Post{
		Message:       "asd",
		ChannelId:     channelID,
		PendingPostId: model.NewId() + ":" + fmt.Sprint(model.GetMillis()),
		UserId:        userID,
		CreateAt:      0,
		FileIds:       []string{info1.Id},
	}

	post, _, err = th.App.CreatePost(th.Context, post, th.BasicChannel, model.CreatePostFlags{SetOnline: true})
	assert.Nil(t, err)

	// Delete the post.
	_, err = th.App.DeletePost(th.Context, post.Id, userID)
	assert.Nil(t, err)

	// Wait for the cleanup routine to finish.
	time.Sleep(time.Millisecond * 100)

	// Check that the file can no longer be reached.
	_, err = th.App.GetFileInfo(th.Context, info1.Id)
	assert.NotNil(t, err)
}

func TestDeletePostWithRestrictedDM(t *testing.T) {
	mainHelper.Parallel(t)
	t.Run("cannot delete post in restricted DM", func(t *testing.T) {
		mainHelper.Parallel(t)
		th := Setup(t).InitBasic(t)

		th.App.UpdateConfig(func(cfg *model.Config) {
			*cfg.TeamSettings.RestrictDirectMessage = model.DirectMessageTeam
		})

		// Create a DM channel between two users who don't share a team
		dmChannel := th.CreateDmChannel(t, th.BasicUser2)

		// Ensure the two users do not share a team
		teams, err := th.App.GetTeamsForUser(th.BasicUser.Id)
		require.Nil(t, err)
		for _, team := range teams {
			teamErr := th.App.RemoveUserFromTeam(th.Context, team.Id, th.BasicUser.Id, th.SystemAdminUser.Id)
			require.Nil(t, teamErr)
		}
		teams, err = th.App.GetTeamsForUser(th.BasicUser2.Id)
		require.Nil(t, err)
		for _, team := range teams {
			teamErr := th.App.RemoveUserFromTeam(th.Context, team.Id, th.BasicUser2.Id, th.SystemAdminUser.Id)
			require.Nil(t, teamErr)
		}

		// Create separate teams for each user
		team1 := th.CreateTeam(t)
		team2 := th.CreateTeam(t)
		th.LinkUserToTeam(t, th.BasicUser, team1)
		th.LinkUserToTeam(t, th.BasicUser2, team2)

		// Create a post in the DM channel
		post := &model.Post{
			UserId:    th.BasicUser.Id,
			ChannelId: dmChannel.Id,
			Message:   "test post",
		}
		post, _, err = th.App.CreatePost(th.Context, post, dmChannel, model.CreatePostFlags{})
		require.Nil(t, err)

		// Try to delete the post
		_, appErr := th.App.DeletePost(th.Context, post.Id, th.BasicUser.Id)
		require.NotNil(t, appErr)
		require.Equal(t, "api.post.delete_post.can_not_delete_from_restricted_dm.error", appErr.Id)
		require.Equal(t, http.StatusBadRequest, appErr.StatusCode)

		// Reset config
		th.App.UpdateConfig(func(cfg *model.Config) {
			*cfg.TeamSettings.RestrictDirectMessage = model.DirectMessageAny
		})
	})
}

func TestDeletePostInArchivedChannel(t *testing.T) {
	mainHelper.Parallel(t)
	th := Setup(t).InitBasic(t)

	archivedChannel := th.CreateChannel(t, th.BasicTeam)
	post := th.CreatePost(t, archivedChannel)
	appErr := th.App.DeleteChannel(th.Context, archivedChannel, "")
	require.Nil(t, appErr)

	_, err := th.App.DeletePost(th.Context, post.Id, "")
	require.NotNil(t, err)
	require.Equal(t, "api.post.delete_post.can_not_delete_post_in_deleted.error", err.Id)
}

func TestDeletePostDeletesPersistentNotification(t *testing.T) {
	mainHelper.Parallel(t)
	th := Setup(t).InitBasic(t)

	th.App.Srv().SetLicense(getLicWithSkuShortName(model.LicenseShortSkuProfessional))
	th.App.UpdateConfig(func(cfg *model.Config) {
		*cfg.ServiceSettings.PostPriority = true
		*cfg.ServiceSettings.AllowPersistentNotifications = true
	})

	_, appErr := th.App.AddUserToChannel(th.Context, th.BasicUser2, th.BasicChannel, false)
	require.Nil(t, appErr)

	t.Run("should delete persistent notification for root post", func(t *testing.T) {
		post := &model.Post{
			UserId:    th.BasicUser.Id,
			ChannelId: th.BasicChannel.Id,
			Message:   "urgent " + "@" + th.BasicUser2.Username,
			Metadata: &model.PostMetadata{
				Priority: &model.PostPriority{
					Priority:                model.NewPointer(model.PostPriorityUrgent),
					PersistentNotifications: new(true),
				},
			},
		}
		post, _, appErr := th.App.CreatePost(th.Context, post, th.BasicChannel, model.CreatePostFlags{})
		require.Nil(t, appErr)
		require.Empty(t, post.RootId, "test post must be a root post")

		// Verify persistent notification exists
		pn, err := th.App.Srv().Store().PostPersistentNotification().GetSingle(post.Id)
		require.NoError(t, err)
		require.NotNil(t, pn)

		// Delete the post (soft delete)
		_, appErr = th.App.DeletePost(th.Context, post.Id, th.BasicUser.Id)
		require.Nil(t, appErr)

		// Verify persistent notification was deleted
		_, err = th.App.Srv().Store().PostPersistentNotification().GetSingle(post.Id)
		var nfErr *store.ErrNotFound
		require.Error(t, err)
		require.ErrorAs(t, err, &nfErr)
	})
}

func TestCreatePost(t *testing.T) {
	// This test is intentionally not parallel: two subtests below call t.Setenv
	// to pin MM_FEATUREFLAGS_EnableSharedChannelsDMs, which Go disallows under a
	// parallel ancestor.
	t.Run("call PreparePostForClient before returning", func(t *testing.T) {
		mainHelper.Parallel(t)
		th := Setup(t).InitBasic(t)

		th.App.UpdateConfig(func(cfg *model.Config) {
			*cfg.ServiceSettings.SiteURL = "http://mymattermost.com"
			*cfg.ImageProxySettings.Enable = true
			*cfg.ImageProxySettings.ImageProxyType = "local"
		})

		th.App.ch.imageProxy = imageproxy.MakeImageProxy(th.Server.platform, th.Server.HTTPService(), th.Server.Log())

		imageURL := "http://mydomain.com/myimage"
		proxiedImageURL := "http://mymattermost.com/api/v4/image?url=http%3A%2F%2Fmydomain.com%2Fmyimage"

		post := &model.Post{
			ChannelId: th.BasicChannel.Id,
			Message:   "![image](" + imageURL + ")",
			UserId:    th.BasicUser.Id,
		}

		rpost, _, err := th.App.CreatePost(th.Context, post, th.BasicChannel, model.CreatePostFlags{SetOnline: true})
		require.Nil(t, err)
		assert.Equal(t, "![image]("+proxiedImageURL+")", rpost.Message)
	})

	t.Run("Sets prop MENTION_HIGHLIGHT_DISABLED when it should", func(t *testing.T) {
		mainHelper.Parallel(t)
		th := Setup(t).InitBasic(t)

		th.AddUserToChannel(t, th.BasicUser, th.BasicChannel)

		t.Run("Does not set prop when user has USE_CHANNEL_MENTIONS", func(t *testing.T) {
			postWithNoMention := &model.Post{
				ChannelId: th.BasicChannel.Id,
				Message:   "This post does not have mentions",
				UserId:    th.BasicUser.Id,
			}
			rpost, _, err := th.App.CreatePost(th.Context, postWithNoMention, th.BasicChannel, model.CreatePostFlags{SetOnline: true})
			require.Nil(t, err)
			assert.Equal(t, rpost.GetProps(), model.StringInterface{})

			postWithMention := &model.Post{
				ChannelId: th.BasicChannel.Id,
				Message:   "This post has @here mention @all",
				UserId:    th.BasicUser.Id,
			}
			rpost, _, err = th.App.CreatePost(th.Context, postWithMention, th.BasicChannel, model.CreatePostFlags{SetOnline: true})
			require.Nil(t, err)
			assert.Equal(t, rpost.GetProps(), model.StringInterface{})
		})

		t.Run("Sets prop when post has mentions and user does not have USE_CHANNEL_MENTIONS", func(t *testing.T) {
			th.RemovePermissionFromRole(t, model.PermissionUseChannelMentions.Id, model.ChannelUserRoleId)
			th.RemovePermissionFromRole(t, model.PermissionUseChannelMentions.Id, model.ChannelAdminRoleId)

			postWithNoMention := &model.Post{
				ChannelId: th.BasicChannel.Id,
				Message:   "This post does not have mentions",
				UserId:    th.BasicUser.Id,
			}
			rpost, _, err := th.App.CreatePost(th.Context, postWithNoMention, th.BasicChannel, model.CreatePostFlags{SetOnline: true})
			require.Nil(t, err)
			assert.Equal(t, rpost.GetProps(), model.StringInterface{})

			postWithMention := &model.Post{
				ChannelId: th.BasicChannel.Id,
				Message:   "This post has @here mention @all",
				UserId:    th.BasicUser.Id,
			}
			rpost, _, err = th.App.CreatePost(th.Context, postWithMention, th.BasicChannel, model.CreatePostFlags{SetOnline: true})
			require.Nil(t, err)
			assert.Equal(t, rpost.GetProp(model.PostPropsMentionHighlightDisabled), true)

			th.AddPermissionToRole(t, model.PermissionUseChannelMentions.Id, model.ChannelUserRoleId)
			th.AddPermissionToRole(t, model.PermissionUseChannelMentions.Id, model.ChannelAdminRoleId)
		})
	})

	t.Run("Sets PostPropsPreviewedPost when a permalink is the first link", func(t *testing.T) {
		mainHelper.Parallel(t)
		th := Setup(t).InitBasic(t)

		th.AddUserToChannel(t, th.BasicUser, th.BasicChannel)

		referencedPost := &model.Post{
			ChannelId: th.BasicChannel.Id,
			Message:   "hello world",
			UserId:    th.BasicUser.Id,
		}

		th.App.UpdateConfig(func(cfg *model.Config) {
			*cfg.ServiceSettings.SiteURL = "http://mymattermost.com"
		})

		th.Context.Session().UserId = th.BasicUser.Id

		referencedPost, _, err := th.App.CreatePost(th.Context, referencedPost, th.BasicChannel, model.CreatePostFlags{})
		require.Nil(t, err)

		permalink := fmt.Sprintf("%s/%s/pl/%s", *th.App.Config().ServiceSettings.SiteURL, th.BasicTeam.Name, referencedPost.Id)

		channelForPreview := th.CreateChannel(t, th.BasicTeam)
		previewPost := &model.Post{
			ChannelId: channelForPreview.Id,
			Message:   permalink,
			UserId:    th.BasicUser.Id,
		}

		previewPost, _, err = th.App.CreatePost(th.Context, previewPost, channelForPreview, model.CreatePostFlags{})
		require.Nil(t, err)

		assert.Equal(t, previewPost.GetProps(), model.StringInterface{"previewed_post": referencedPost.Id})
	})

	t.Run("creates a single record for a permalink preview post", func(t *testing.T) {
		mainHelper.Parallel(t)
		th := Setup(t).InitBasic(t)

		channelForPreview := th.CreateChannel(t, th.BasicTeam)

		referencedPost := &model.Post{
			ChannelId: th.BasicChannel.Id,
			Message:   "hello world",
			UserId:    th.BasicUser.Id,
		}
		referencedPost, _, err := th.App.CreatePost(th.Context, referencedPost, th.BasicChannel, model.CreatePostFlags{})
		require.Nil(t, err)

		th.App.UpdateConfig(func(cfg *model.Config) {
			*cfg.ServiceSettings.SiteURL = "http://foobar.com"
			*cfg.ServiceSettings.EnablePermalinkPreviews = true
		})

		permalink := fmt.Sprintf("%s/%s/pl/%s", *th.App.Config().ServiceSettings.SiteURL, th.BasicTeam.Name, referencedPost.Id)

		previewPost := &model.Post{
			ChannelId: channelForPreview.Id,
			Message:   permalink,
			UserId:    th.BasicUser.Id,
		}

		previewPost, _, err = th.App.CreatePost(th.Context, previewPost, channelForPreview, model.CreatePostFlags{})
		require.Nil(t, err)

		sqlStore := th.GetSqlStore()
		sql := fmt.Sprintf("select count(*) from Posts where Id = '%[1]s' or OriginalId = '%[1]s';", previewPost.Id)
		var val int64
		err2 := sqlStore.GetMaster().Get(&val, sql)
		require.NoError(t, err2)

		require.EqualValues(t, int64(1), val)
	})

	t.Run("sanitizes post metadata appropriately", func(t *testing.T) {
		mainHelper.Parallel(t)
		th := Setup(t).InitBasic(t)

		th.App.UpdateConfig(func(cfg *model.Config) {
			*cfg.ServiceSettings.SiteURL = "http://mymattermost.com"
		})

		th.AddUserToChannel(t, th.BasicUser, th.BasicChannel)

		user1 := th.CreateUser(t)
		user2 := th.CreateUser(t)
		directChannel, err := th.App.createDirectChannel(th.Context, user1.Id, user2.Id)
		require.Nil(t, err)

		th.Context.Session().UserId = th.BasicUser.Id

		testCases := []struct {
			Description string
			Channel     *model.Channel
			Author      string
			Length      int
		}{
			{
				Description: "removes metadata from post for members who cannot read channel",
				Channel:     directChannel,
				Author:      user1.Id,
				Length:      0,
			},
			{
				Description: "does not remove metadata from post for members who can read channel",
				Channel:     th.BasicChannel,
				Author:      th.BasicUser.Id,
				Length:      1,
			},
		}

		for _, testCase := range testCases {
			t.Run(testCase.Description, func(t *testing.T) {
				referencedPost := &model.Post{
					ChannelId: testCase.Channel.Id,
					Message:   "hello world",
					UserId:    testCase.Author,
				}
				referencedPost, _, err = th.App.CreatePost(th.Context, referencedPost, testCase.Channel, model.CreatePostFlags{})
				require.Nil(t, err)

				permalink := fmt.Sprintf("%s/%s/pl/%s", *th.App.Config().ServiceSettings.SiteURL, th.BasicTeam.Name, referencedPost.Id)
				previewPost := &model.Post{
					ChannelId: th.BasicChannel.Id,
					Message:   permalink,
					UserId:    th.BasicUser.Id,
				}

				previewPost, _, err = th.App.CreatePost(th.Context, previewPost, th.BasicChannel, model.CreatePostFlags{})
				require.Nil(t, err)

				require.Len(t, previewPost.Metadata.Embeds, testCase.Length)
			})
		}
	})

	t.Run("Should not allow to create posts on shared DMs", func(t *testing.T) {
		// The env override is reapplied on every config Set, so UpdateConfig cannot
		// pin the flag; t.Setenv is the only safe way (and requires no parallel ancestor).
		t.Setenv("MM_FEATUREFLAGS_EnableSharedChannelsDMs", "false")

		th := setupSharedChannels(t).InitBasic(t)

		user1 := th.CreateUser(t)
		user2 := th.CreateUser(t)
		dm, appErr := th.App.createDirectChannel(th.Context, user1.Id, user2.Id)
		require.Nil(t, appErr)
		require.NotNil(t, dm)

		// we can't create direct channels with remote users, so we
		// have to force the channel to be shared through the store to
		// simulate preexisting shared DMs
		sc := &model.SharedChannel{
			ChannelId: dm.Id,
			Type:      dm.Type,
			Home:      true,
			ShareName: "shareddm",
			CreatorId: user1.Id,
			RemoteId:  model.NewId(),
		}
		_, scErr := th.Server.Store().SharedChannel().Save(sc)
		require.NoError(t, scErr)

		// and we update the channel to mark it as shared
		dm.Shared = new(true)
		_, err := th.Server.Store().Channel().Update(th.Context, dm)
		require.NoError(t, err)

		newPost := &model.Post{
			ChannelId: dm.Id,
			Message:   "hello world",
			UserId:    user1.Id,
		}
		createdPost, _, appErr := th.App.CreatePost(th.Context, newPost, dm, model.CreatePostFlags{})
		require.NotNil(t, appErr)
		require.Nil(t, createdPost)
	})

	t.Run("Should not allow to create posts on shared GMs", func(t *testing.T) {
		// The env override is reapplied on every config Set, so UpdateConfig cannot
		// pin the flag; t.Setenv is the only safe way (and requires no parallel ancestor).
		t.Setenv("MM_FEATUREFLAGS_EnableSharedChannelsDMs", "false")

		th := setupSharedChannels(t).InitBasic(t)

		user1 := th.CreateUser(t)
		user2 := th.CreateUser(t)
		user3 := th.CreateUser(t)
		gm, appErr := th.App.createGroupChannel(th.Context, []string{user1.Id, user2.Id, user3.Id}, user1.Id)
		require.Nil(t, appErr)
		require.NotNil(t, gm)

		// we can't create group channels with remote users, so we
		// have to force the channel to be shared through the store to
		// simulate preexisting shared GMs
		sc := &model.SharedChannel{
			ChannelId: gm.Id,
			Type:      gm.Type,
			Home:      true,
			ShareName: "sharedgm",
			CreatorId: user1.Id,
			RemoteId:  model.NewId(),
		}
		_, err := th.Server.Store().SharedChannel().Save(sc)
		require.NoError(t, err)

		// and we update the channel to mark it as shared
		gm.Shared = new(true)
		_, err = th.Server.Store().Channel().Update(th.Context, gm)
		require.NoError(t, err)

		newPost := &model.Post{
			ChannelId: gm.Id,
			Message:   "hello world",
			UserId:    user1.Id,
		}
		createdPost, _, appErr := th.App.CreatePost(th.Context, newPost, gm, model.CreatePostFlags{})
		require.NotNil(t, appErr)
		require.Nil(t, createdPost)
	})

	t.Run("MM-40016 should not panic with `concurrent map read and map write`", func(t *testing.T) {
		mainHelper.Parallel(t)
		th := Setup(t).InitBasic(t)

		// The 1000 goroutines below would otherwise each grab their own connection (up to the
		// pool cap of 100) and exhaust Postgres' max_connections, which is shared with every
		// other test running in parallel.
		masterDB := th.SQLStore.GetInternalMasterDB()
		originalMaxOpenConns := masterDB.Stats().MaxOpenConnections
		masterDB.SetMaxOpenConns(10)
		t.Cleanup(func() { masterDB.SetMaxOpenConns(originalMaxOpenConns) })

		channelForPreview := th.CreateChannel(t, th.BasicTeam)

		for range 20 {
			user := th.CreateUser(t)
			th.LinkUserToTeam(t, user, th.BasicTeam)
			th.AddUserToChannel(t, user, channelForPreview)
		}

		referencedPost := &model.Post{
			ChannelId: th.BasicChannel.Id,
			Message:   "hello world",
			UserId:    th.BasicUser.Id,
		}
		referencedPost, _, err := th.App.CreatePost(th.Context, referencedPost, th.BasicChannel, model.CreatePostFlags{})
		require.Nil(t, err)

		th.App.UpdateConfig(func(cfg *model.Config) {
			*cfg.ServiceSettings.SiteURL = "http://example.com"
			*cfg.ServiceSettings.EnablePermalinkPreviews = true
		})

		permalink := fmt.Sprintf("%s/%s/pl/%s", *th.App.Config().ServiceSettings.SiteURL, th.BasicTeam.Name, referencedPost.Id)

		previewPost := &model.Post{
			ChannelId: channelForPreview.Id,
			Message:   permalink,
			UserId:    th.BasicUser.Id,
		}

		previewPost, _, err = th.App.CreatePost(th.Context, previewPost, channelForPreview, model.CreatePostFlags{})
		require.Nil(t, err)

		n := 1000
		var wg sync.WaitGroup
		wg.Add(n)
		for range n {
			go func() {
				defer wg.Done()
				post := previewPost.Clone()
				_, _, appErr := th.App.UpdatePost(th.Context, post, nil)
				require.Nil(t, appErr)
			}()
		}

		wg.Wait()
	})

	t.Run("should sanitize the force notifications prop if the flag is not set", func(t *testing.T) {
		mainHelper.Parallel(t)
		th := Setup(t).InitBasic(t)

		th.AddUserToChannel(t, th.BasicUser, th.BasicChannel)

		postToCreate := &model.Post{
			ChannelId: th.BasicChannel.Id,
			Message:   "hello world",
			UserId:    th.BasicUser.Id,
		}
		postToCreate.AddProp(model.PostPropsForceNotification, model.NewId())
		createdPost, _, err := th.App.CreatePost(th.Context, postToCreate, th.BasicChannel, model.CreatePostFlags{})
		require.Nil(t, err)
		require.Empty(t, createdPost.GetProp(model.PostPropsForceNotification))
	})

	t.Run("should add the force notifications prop if the flag is set", func(t *testing.T) {
		mainHelper.Parallel(t)
		th := Setup(t).InitBasic(t)

		th.AddUserToChannel(t, th.BasicUser, th.BasicChannel)

		postToCreate := &model.Post{
			ChannelId: th.BasicChannel.Id,
			Message:   "hello world",
			UserId:    th.BasicUser.Id,
		}
		createdPost, _, err := th.App.CreatePost(th.Context, postToCreate, th.BasicChannel, model.CreatePostFlags{ForceNotification: true})
		require.Nil(t, err)
		require.NotEmpty(t, createdPost.GetProp(model.PostPropsForceNotification))
	})

	t.Run("should reject silent notification from a human user", func(t *testing.T) {
		mainHelper.Parallel(t)
		th := Setup(t).InitBasic(t)

		th.AddUserToChannel(t, th.BasicUser, th.BasicChannel)

		postToCreate := &model.Post{
			ChannelId: th.BasicChannel.Id,
			Message:   "hello world",
			UserId:    th.BasicUser.Id,
		}
		_, _, err := th.App.CreatePost(th.Context, postToCreate, th.BasicChannel, model.CreatePostFlags{SilentNotification: true})
		require.NotNil(t, err)
		require.Equal(t, "api.post.create_post.silent_notification.app_error", err.Id)
		require.Equal(t, http.StatusForbidden, err.StatusCode)
	})

	t.Run("should preserve silent notification on non-SafeUpdate edit", func(t *testing.T) {
		mainHelper.Parallel(t)
		th := Setup(t).InitBasic(t)

		bot := th.CreateBot(t)
		botUser, appErr := th.App.GetUser(th.Context, bot.UserId)
		require.Nil(t, appErr)
		th.LinkUserToTeam(t, botUser, th.BasicTeam)
		_, appErr = th.App.AddUserToChannel(th.Context, botUser, th.BasicChannel, false)
		require.Nil(t, appErr)

		createdPost, _, err := th.App.CreatePost(th.Context, &model.Post{
			ChannelId: th.BasicChannel.Id,
			Message:   "silent before edit",
			UserId:    bot.UserId,
		}, th.BasicChannel, model.CreatePostFlags{SilentNotification: true})
		require.Nil(t, err)
		require.True(t, createdPost.HasSilentNotification())

		createdPost.Message = "silent after edit"
		createdPost.DelProp(model.PostPropsSilentNotification)
		updatedPost, _, err := th.App.UpdatePost(th.Context, createdPost, nil)
		require.Nil(t, err)
		require.True(t, updatedPost.HasSilentNotification())
	})

	t.Run("should preserve from_webhook on non-SafeUpdate edit", func(t *testing.T) {
		mainHelper.Parallel(t)
		th := Setup(t).InitBasic(t)

		createdPost, _, err := th.App.CreatePost(th.Context, &model.Post{
			ChannelId: th.BasicChannel.Id,
			Message:   "webhook before edit",
			UserId:    th.BasicUser.Id,
		}, th.BasicChannel, model.CreatePostFlags{SilentNotification: true, FromIncomingWebhook: true})
		require.Nil(t, err)
		require.Equal(t, "true", createdPost.GetProp(model.PostPropsFromWebhook))

		createdPost.Message = "webhook after edit"
		createdPost.DelProp(model.PostPropsFromWebhook)
		updatedPost, _, err := th.App.UpdatePost(th.Context, createdPost, nil)
		require.Nil(t, err)
		require.Equal(t, "true", updatedPost.GetProp(model.PostPropsFromWebhook))
	})

	t.Run("should preserve from_bot on non-SafeUpdate edit", func(t *testing.T) {
		mainHelper.Parallel(t)
		th := Setup(t).InitBasic(t)

		bot := th.CreateBot(t)
		botUser, appErr := th.App.GetUser(th.Context, bot.UserId)
		require.Nil(t, appErr)
		th.LinkUserToTeam(t, botUser, th.BasicTeam)
		_, appErr = th.App.AddUserToChannel(th.Context, botUser, th.BasicChannel, false)
		require.Nil(t, appErr)

		createdPost, _, err := th.App.CreatePost(th.Context, &model.Post{
			ChannelId: th.BasicChannel.Id,
			Message:   "bot before edit",
			UserId:    bot.UserId,
		}, th.BasicChannel, model.CreatePostFlags{SilentNotification: true})
		require.Nil(t, err)
		require.Equal(t, "true", createdPost.GetProp(model.PostPropsFromBot))

		createdPost.Message = "bot after edit"
		createdPost.DelProp(model.PostPropsFromBot)
		updatedPost, _, err := th.App.UpdatePost(th.Context, createdPost, nil)
		require.Nil(t, err)
		require.Equal(t, "true", updatedPost.GetProp(model.PostPropsFromBot))
	})

	t.Run("v12: federated update propagates a remotely-cleared identity override", func(t *testing.T) {
		// Federated posts skip identity-prop stripping in SanitizeProps, so
		// receivedUpdatedPost.GetProps() already is the remote's complete,
		// authoritative state. PreserveIdentityPropsFrom must not run for these
		// posts, or a prop the origin cluster cleared would be silently
		// resurrected from the stale local copy.
		mainHelper.Parallel(t)
		th := Setup(t).InitBasic(t)

		remoteID := "remote-cluster-1"
		original := &model.Post{
			ChannelId: th.BasicChannel.Id,
			Message:   "synced message",
			UserId:    th.BasicUser.Id,
			RemoteId:  &remoteID,
			Props: model.StringInterface{
				model.PostPropsOverrideUsername: "RemoteBot",
			},
		}
		savedPost, nErr := th.App.Srv().Store().Post().Save(th.Context, original)
		require.NoError(t, nErr)
		require.Equal(t, "RemoteBot", savedPost.GetProp(model.PostPropsOverrideUsername))

		// The remote cluster's sync now sends the post without
		// override_username — it was cleared upstream.
		synced := savedPost.Clone()
		synced.Message = "synced message edited"
		synced.DelProp(model.PostPropsOverrideUsername)

		updated, _, appErr := th.App.UpdatePost(th.Context, synced, &model.UpdatePostOptions{AllowIdentityPropsUpdate: true})
		require.Nil(t, appErr)
		assert.Nil(t, updated.GetProp(model.PostPropsOverrideUsername), "federated update must propagate the remote's cleared override, not resurrect the stale local value")
	})

	t.Run("v12: RemoteId alone does not skip identity preservation without AllowIdentityPropsUpdate", func(t *testing.T) {
		// Regression test: a post can carry a non-empty RemoteId without the
		// caller being the trusted federation-sync path — e.g. PatchPost
		// fetches the stored post (with its real RemoteId) and never clears
		// it the way SanitizeInput does for the plain update endpoint. If the
		// federated-skip check only looked at RemoteId, a caller that never
		// opted into AllowIdentityPropsUpdate could still forge
		// override_username into an already-synced post's Props and have it
		// survive, since SanitizeProps also exempts federated posts from
		// stripping. Preservation must still run whenever the caller hasn't
		// been granted AllowIdentityPropsUpdate, federated or not.
		mainHelper.Parallel(t)
		th := Setup(t).InitBasic(t)

		remoteID := "remote-cluster-1"
		original := &model.Post{
			ChannelId: th.BasicChannel.Id,
			Message:   "synced message",
			UserId:    th.BasicUser.Id,
			RemoteId:  &remoteID,
			Props: model.StringInterface{
				model.PostPropsOverrideUsername: "RemoteBot",
			},
		}
		savedPost, nErr := th.App.Srv().Store().Post().Save(th.Context, original)
		require.NoError(t, nErr)

		// Simulates a local caller (e.g. PatchPost) editing an already-synced
		// post without going through federation receive: RemoteId survives on
		// the object handed to UpdatePost, but AllowIdentityPropsUpdate is not
		// set, and the payload attempts to forge a new override_username.
		forged := savedPost.Clone()
		forged.Message = "edited locally"
		forged.AddProp(model.PostPropsOverrideUsername, "ForgedName")

		updated, _, appErr := th.App.UpdatePost(th.Context, forged, &model.UpdatePostOptions{SafeUpdate: false})
		require.Nil(t, appErr)
		assert.Equal(t, "RemoteBot", updated.GetProp(model.PostPropsOverrideUsername), "without AllowIdentityPropsUpdate, a RemoteId-bearing post must still have its identity props preserved from the prior post, not overwritten by the caller's payload")
	})

	t.Run("v12: forged RemoteId on a post with no prior override cannot inject a new one", func(t *testing.T) {
		// Deeper variant of the test above: PreserveIdentityPropsFrom only
		// RESTORES a value oldPost already had — it never clears a forged one
		// that SetProps just introduced. So if oldPost has no pre-existing
		// override, the previous test's protection (restore the old value)
		// does nothing, and the real defense has to be that SanitizeProps
		// itself strips the forged prop in the first place. That only happens
		// if RemoteId is cleared before SanitizeProps runs for callers lacking
		// AllowIdentityPropsUpdate — e.g. an interactive-action response
		// decoded straight from an integration's JSON body, which can carry
		// an attacker-supplied remote_id with no SanitizeInput() to clear it.
		mainHelper.Parallel(t)
		th := Setup(t).InitBasic(t)

		createdPost, _, err := th.App.CreatePost(th.Context, &model.Post{
			ChannelId: th.BasicChannel.Id,
			Message:   "plain message",
			UserId:    th.BasicUser.Id,
		}, th.BasicChannel, model.CreatePostFlags{})
		require.Nil(t, err)
		require.Nil(t, createdPost.GetProp(model.PostPropsOverrideUsername), "sanity: no pre-existing override to preserve")

		forgedRemoteID := "attacker-forged-remote-id"
		forged := createdPost.Clone()
		forged.Message = "edited via action response"
		forged.RemoteId = &forgedRemoteID
		forged.AddProp(model.PostPropsFromWebhook, "true")
		forged.AddProp(model.PostPropsOverrideUsername, "CEO")

		updated, _, appErr := th.App.UpdatePost(th.Context, forged, &model.UpdatePostOptions{SafeUpdate: false, AllowMmBlocksActionsUpdate: true})
		require.Nil(t, appErr)
		assert.Nil(t, updated.GetProp(model.PostPropsOverrideUsername), "a caller without AllowIdentityPropsUpdate must not be able to inject a new override by forging RemoteId, even when the original post had none to restore")
		assert.Nil(t, updated.GetProp(model.PostPropsFromWebhook), "forged from_webhook must not survive either")
	})

	t.Run("v12: non-federated AllowIdentityPropsUpdate still preserves an omitted override", func(t *testing.T) {
		// Contrast with the federated case above: a non-federated caller
		// (PluginAPI.UpdatePost) that doesn't include override_username on its
		// post at all must not have it wiped — SanitizeProps already stripped
		// it from receivedUpdatedPost, so preservation from oldPost is the only
		// thing standing between "caller didn't touch this field" and
		// "caller's edit silently erased the bot's identity." Uses
		// FromIncomingWebhook to set up the fixture post with an override,
		// since FromPlugin no longer re-injects one at create time (see "v12:
		// override_* stripped for FromPlugin flag" below) — this test is about
		// UpdatePost's preservation behavior, not about which flag created it.
		mainHelper.Parallel(t)
		th := Setup(t).InitBasic(t)

		createdPost, _, err := th.App.CreatePost(th.Context, &model.Post{
			ChannelId: th.BasicChannel.Id,
			Message:   "webhook message",
			UserId:    th.BasicUser.Id,
		}, th.BasicChannel, model.CreatePostFlags{FromIncomingWebhook: true, OverrideUsername: "WebhookBot"})
		require.Nil(t, err)
		require.Equal(t, "WebhookBot", createdPost.GetProp(model.PostPropsOverrideUsername))

		edit := createdPost.Clone()
		edit.Message = "webhook message edited"
		edit.DelProp(model.PostPropsOverrideUsername)

		updated, _, appErr := th.App.UpdatePost(th.Context, edit, &model.UpdatePostOptions{AllowIdentityPropsUpdate: true})
		require.Nil(t, appErr)
		assert.Equal(t, "WebhookBot", updated.GetProp(model.PostPropsOverrideUsername), "non-federated caller omitting the prop must not wipe the existing override")
	})

	t.Run("should not promote post to silent via edit payload", func(t *testing.T) {
		mainHelper.Parallel(t)
		th := Setup(t).InitBasic(t)

		createdPost, _, err := th.App.CreatePost(th.Context, &model.Post{
			ChannelId: th.BasicChannel.Id,
			Message:   "normal post",
			UserId:    th.BasicUser.Id,
		}, th.BasicChannel, model.CreatePostFlags{})
		require.Nil(t, err)
		require.False(t, createdPost.HasSilentNotification())

		createdPost.Message = "edited post"
		createdPost.AddProp(model.PostPropsSilentNotification, true)
		updatedPost, _, err := th.App.UpdatePost(th.Context, createdPost, nil)
		require.Nil(t, err)
		require.False(t, updatedPost.HasSilentNotification())
	})

	t.Run("should not preserve force notification on non-SafeUpdate edit", func(t *testing.T) {
		mainHelper.Parallel(t)
		th := Setup(t).InitBasic(t)

		th.AddUserToChannel(t, th.BasicUser, th.BasicChannel)

		createdPost, _, err := th.App.CreatePost(th.Context, &model.Post{
			ChannelId: th.BasicChannel.Id,
			Message:   "forced before edit",
			UserId:    th.BasicUser.Id,
		}, th.BasicChannel, model.CreatePostFlags{ForceNotification: true})
		require.Nil(t, err)
		require.True(t, createdPost.HasForceNotification())

		createdPost.Message = "forced after edit"
		createdPost.AddProp(model.PostPropsForceNotification, model.NewId())
		updatedPost, _, err := th.App.UpdatePost(th.Context, createdPost, nil)
		require.Nil(t, err)
		require.False(t, updatedPost.HasForceNotification())
	})

	t.Run("should add silent notification prop for OAuth app posts", func(t *testing.T) {
		mainHelper.Parallel(t)
		th := Setup(t).InitBasic(t)

		session := *th.Context.Session()
		session.IsOAuth = true
		oauthCtx := th.Context.WithSession(&session)

		createdPost, _, err := th.App.CreatePost(oauthCtx, &model.Post{
			ChannelId: th.BasicChannel.Id,
			Message:   "oauth silent",
			UserId:    th.BasicUser.Id,
		}, th.BasicChannel, model.CreatePostFlags{SilentNotification: true})
		require.Nil(t, err)
		require.True(t, createdPost.HasSilentNotification())
	})

	t.Run("should add silent notification prop for incoming webhook flag", func(t *testing.T) {
		mainHelper.Parallel(t)
		th := Setup(t).InitBasic(t)

		createdPost, _, err := th.App.CreatePost(th.Context, &model.Post{
			ChannelId: th.BasicChannel.Id,
			Message:   "webhook silent",
			UserId:    th.BasicUser.Id,
		}, th.BasicChannel, model.CreatePostFlags{SilentNotification: true, FromIncomingWebhook: true})
		require.Nil(t, err)
		require.True(t, createdPost.HasSilentNotification())
		require.Equal(t, "true", createdPost.GetProp(model.PostPropsFromWebhook))
	})

	t.Run("should add silent notification prop for plugin posts", func(t *testing.T) {
		mainHelper.Parallel(t)
		th := Setup(t).InitBasic(t)

		createdPost, _, err := th.App.CreatePost(th.Context, &model.Post{
			ChannelId: th.BasicChannel.Id,
			Message:   "plugin silent",
			UserId:    th.BasicUser.Id,
		}, th.BasicChannel, model.CreatePostFlags{SilentNotification: true, FromPlugin: true})
		require.Nil(t, err)
		require.True(t, createdPost.HasSilentNotification())
		require.Equal(t, "true", createdPost.GetProp(model.PostPropsFromPlugin))
	})

	t.Run("should strip forged notification-policy props from human payload", func(t *testing.T) {
		// silent_notification and force_notification are authorization-load-bearing
		// (they change notification delivery for everyone in the channel) and must
		// be stripped from non-integration callers regardless of hardened-mode
		// setting. The from_* identity markers are stripped by default in v12
		// (see the "v12:" tests below) — hardened mode no longer plays any role
		// in prop stripping; it only controls auth/error scrubbing.
		mainHelper.Parallel(t)
		th := Setup(t).InitBasic(t)

		th.AddUserToChannel(t, th.BasicUser, th.BasicChannel)

		createdPost, _, err := th.App.CreatePost(th.Context, &model.Post{
			ChannelId: th.BasicChannel.Id,
			Message:   "forged integration props",
			UserId:    th.BasicUser.Id,
			Props: model.StringInterface{
				model.PostPropsSilentNotification: true,
				model.PostPropsForceNotification:  "forged-id",
			},
		}, th.BasicChannel, model.CreatePostFlags{})
		require.Nil(t, err)
		require.Empty(t, createdPost.GetProp(model.PostPropsSilentNotification))
		require.Empty(t, createdPost.GetProp(model.PostPropsForceNotification))
	})

	t.Run("v12: override_* stripped from regular user post.Props", func(t *testing.T) {
		mainHelper.Parallel(t)
		th := Setup(t).InitBasic(t)
		th.AddUserToChannel(t, th.BasicUser, th.BasicChannel)

		createdPost, _, err := th.App.CreatePost(th.Context, &model.Post{
			ChannelId: th.BasicChannel.Id,
			Message:   "forged identity",
			UserId:    th.BasicUser.Id,
			Props: model.StringInterface{
				model.PostPropsOverrideUsername:   "Boss",
				model.PostPropsOverrideIconURL:    "http://attacker/icon.png",
				model.PostPropsOverrideIconEmoji:  ":imposter:",
				model.PostPropsWebhookDisplayName: "ForgedHook",
				model.PostPropsFromWebhook:        "true",
			},
		}, th.BasicChannel, model.CreatePostFlags{})
		require.Nil(t, err)

		require.Nil(t, createdPost.GetProp(model.PostPropsOverrideUsername))
		require.Nil(t, createdPost.GetProp(model.PostPropsOverrideIconURL))
		require.Nil(t, createdPost.GetProp(model.PostPropsOverrideIconEmoji))
		require.Nil(t, createdPost.GetProp(model.PostPropsWebhookDisplayName))
		require.Nil(t, createdPost.GetProp(model.PostPropsFromWebhook))
	})

	t.Run("v12: override_* stripped for PAT user session", func(t *testing.T) {
		// PAT-holding humans are deliberately excluded from isIntegrationPostAuthor —
		// this is the core of the impersonation closure. A regular user with a PAT
		// must NOT be able to forge override_username via post.Props.
		mainHelper.Parallel(t)
		th := Setup(t).InitBasic(t)
		th.AddUserToChannel(t, th.BasicUser, th.BasicChannel)

		session := *th.Context.Session()
		session.IsOAuth = false
		session.AddProp(model.SessionPropIsBot, "")
		session.Props[model.SessionPropType] = model.SessionTypeUserAccessToken
		patCtx := th.Context.WithSession(&session)

		createdPost, _, err := th.App.CreatePost(patCtx, &model.Post{
			ChannelId: th.BasicChannel.Id,
			Message:   "PAT impersonation attempt",
			UserId:    th.BasicUser.Id,
			Props: model.StringInterface{
				model.PostPropsOverrideUsername: "CEO",
				model.PostPropsOverrideIconURL:  "http://example.com/ceo.png",
				model.PostPropsFromWebhook:      "true",
			},
		}, th.BasicChannel, model.CreatePostFlags{})
		require.Nil(t, err)

		require.Nil(t, createdPost.GetProp(model.PostPropsOverrideUsername))
		require.Nil(t, createdPost.GetProp(model.PostPropsOverrideIconURL))
		require.Nil(t, createdPost.GetProp(model.PostPropsFromWebhook))
	})

	t.Run("v12: override_* stripped for bot user posting directly (no webhook/plugin flag)", func(t *testing.T) {
		// Override display has been an incoming-webhook-specific feature since
		// its 2015 introduction (paired with from_webhook and a "BOT" badge) —
		// every render path still gates on from_webhook alone. A bot account
		// already has its own account-level username/icon; re-injecting a
		// per-post override here would just resurrect the from_webhook +
		// override_username forgery idiom via a bot session instead of a
		// forged prop, so isIntegrationPostAuthor's broader scope must not
		// extend to this block.
		mainHelper.Parallel(t)
		th := Setup(t).InitBasic(t)

		bot := th.CreateBot(t)
		botUser, appErr := th.App.GetUser(th.Context, bot.UserId)
		require.Nil(t, appErr)
		th.LinkUserToTeam(t, botUser, th.BasicTeam)
		_, appErr = th.App.AddUserToChannel(th.Context, botUser, th.BasicChannel, false)
		require.Nil(t, appErr)

		createdPost, _, err := th.App.CreatePost(th.Context, &model.Post{
			ChannelId: th.BasicChannel.Id,
			Message:   "bot override via props",
			UserId:    bot.UserId,
			Props: model.StringInterface{
				model.PostPropsOverrideUsername:  "BotName",
				model.PostPropsOverrideIconURL:   "http://bot/icon.png",
				model.PostPropsOverrideIconEmoji: ":bot:",
			},
		}, th.BasicChannel, model.CreatePostFlags{})
		require.Nil(t, err)

		require.Nil(t, createdPost.GetProp(model.PostPropsOverrideUsername))
		require.Nil(t, createdPost.GetProp(model.PostPropsOverrideIconURL))
		require.Nil(t, createdPost.GetProp(model.PostPropsOverrideIconEmoji))
	})

	t.Run("v12: override_* stripped for OAuth-app session posting directly (no webhook/plugin flag)", func(t *testing.T) {
		mainHelper.Parallel(t)
		th := Setup(t).InitBasic(t)

		session := *th.Context.Session()
		session.IsOAuth = true
		oauthCtx := th.Context.WithSession(&session)

		createdPost, _, err := th.App.CreatePost(oauthCtx, &model.Post{
			ChannelId: th.BasicChannel.Id,
			Message:   "oauth override via props",
			UserId:    th.BasicUser.Id,
			Props: model.StringInterface{
				model.PostPropsOverrideUsername: "OAuthBot",
				model.PostPropsOverrideIconURL:  "http://oauth/icon.png",
			},
		}, th.BasicChannel, model.CreatePostFlags{})
		require.Nil(t, err)

		require.Nil(t, createdPost.GetProp(model.PostPropsOverrideUsername))
		require.Nil(t, createdPost.GetProp(model.PostPropsOverrideIconURL))
	})

	t.Run("v12: override_* stripped for FromPlugin flag (no render path honors it)", func(t *testing.T) {
		// Like bot/OAuth-authored posts, plugin-authored overrides are never
		// re-injected: no render path (GetSenderName, user_profile.tsx,
		// post_profile_picture.tsx, avatar.tsx, commented_on.tsx) checks
		// from_plugin, only from_webhook. Re-injecting here would store an
		// override that never displays anywhere, and plugins typically run as
		// their own bot account with account-level identity already
		// configured in System Console. from_plugin itself still gets set —
		// it's used elsewhere (e.g. silent_notification authority) — only the
		// display-identity re-injection is scoped out.
		mainHelper.Parallel(t)
		th := Setup(t).InitBasic(t)
		th.AddUserToChannel(t, th.BasicUser, th.BasicChannel)

		createdPost, _, err := th.App.CreatePost(th.Context, &model.Post{
			ChannelId: th.BasicChannel.Id,
			Message:   "plugin override",
			UserId:    th.BasicUser.Id,
		}, th.BasicChannel, model.CreatePostFlags{
			FromPlugin:        true,
			OverrideUsername:  "PluginBot",
			OverrideIconURL:   "http://plugin/icon.png",
			OverrideIconEmoji: ":plugin:",
		})
		require.Nil(t, err)

		require.Equal(t, "true", createdPost.GetProp(model.PostPropsFromPlugin))
		require.Nil(t, createdPost.GetProp(model.PostPropsOverrideUsername))
		require.Nil(t, createdPost.GetProp(model.PostPropsOverrideIconURL))
		require.Nil(t, createdPost.GetProp(model.PostPropsOverrideIconEmoji))
	})

	t.Run("v12: CreatePostFlags override values beat post.Props capture", func(t *testing.T) {
		// Trusted server entry points (webhook.go, command.go, plugin_api.go) set
		// the override values via CreatePostFlags from authoritative sources
		// (hook.Username, command.Username). The flag must win over any value the
		// caller also left on post.Props.
		mainHelper.Parallel(t)
		th := Setup(t).InitBasic(t)
		th.AddUserToChannel(t, th.BasicUser, th.BasicChannel)

		createdPost, _, err := th.App.CreatePost(th.Context, &model.Post{
			ChannelId: th.BasicChannel.Id,
			Message:   "flag precedence",
			UserId:    th.BasicUser.Id,
			Props: model.StringInterface{
				model.PostPropsOverrideUsername: "FromProps",
				model.PostPropsOverrideIconURL:  "http://props/icon.png",
			},
		}, th.BasicChannel, model.CreatePostFlags{
			FromIncomingWebhook: true,
			OverrideUsername:    "FromFlag",
			OverrideIconURL:     "http://flag/icon.png",
		})
		require.Nil(t, err)

		require.Equal(t, "FromFlag", createdPost.GetProp(model.PostPropsOverrideUsername))
		require.Equal(t, "http://flag/icon.png", createdPost.GetProp(model.PostPropsOverrideIconURL))
	})

	t.Run("force notification wins over silent", func(t *testing.T) {
		mainHelper.Parallel(t)
		th := Setup(t).InitBasic(t)

		bot := th.CreateBot(t)
		botUser, appErr := th.App.GetUser(th.Context, bot.UserId)
		require.Nil(t, appErr)
		th.LinkUserToTeam(t, botUser, th.BasicTeam)
		_, appErr = th.App.AddUserToChannel(th.Context, botUser, th.BasicChannel, false)
		require.Nil(t, appErr)

		createdPost, _, err := th.App.CreatePost(th.Context, &model.Post{
			ChannelId: th.BasicChannel.Id,
			Message:   "forced notify",
			UserId:    bot.UserId,
		}, th.BasicChannel, model.CreatePostFlags{SilentNotification: true, ForceNotification: true})
		require.Nil(t, err)
		require.True(t, createdPost.HasSilentNotification())
		require.False(t, createdPost.IsNotificationSuppressed())
	})

	t.Run("should add silent notification prop for bot posts", func(t *testing.T) {
		mainHelper.Parallel(t)
		th := Setup(t).InitBasic(t)

		bot := th.CreateBot(t)
		botUser, appErr := th.App.GetUser(th.Context, bot.UserId)
		require.Nil(t, appErr)
		th.LinkUserToTeam(t, botUser, th.BasicTeam)
		_, appErr = th.App.AddUserToChannel(th.Context, botUser, th.BasicChannel, false)
		require.Nil(t, appErr)

		postToCreate := &model.Post{
			ChannelId: th.BasicChannel.Id,
			Message:   "silent status",
			UserId:    bot.UserId,
		}
		createdPost, _, err := th.App.CreatePost(th.Context, postToCreate, th.BasicChannel, model.CreatePostFlags{SilentNotification: true})
		require.Nil(t, err)
		require.True(t, createdPost.HasSilentNotification())
		require.True(t, createdPost.IsNotificationSuppressed())
	})

	t.Run("should reject silent notification with persistent notifications", func(t *testing.T) {
		mainHelper.Parallel(t)
		th := Setup(t).InitBasic(t)

		th.App.UpdateConfig(func(cfg *model.Config) {
			*cfg.ServiceSettings.PostPriority = true
			*cfg.ServiceSettings.AllowPersistentNotifications = true
		})

		bot := th.CreateBot(t)
		botUser, appErr := th.App.GetUser(th.Context, bot.UserId)
		require.Nil(t, appErr)
		th.LinkUserToTeam(t, botUser, th.BasicTeam)
		_, appErr = th.App.AddUserToChannel(th.Context, botUser, th.BasicChannel, false)
		require.Nil(t, appErr)
		_, appErr = th.App.AddUserToChannel(th.Context, th.BasicUser2, th.BasicChannel, false)
		require.Nil(t, appErr)

		_, _, err := th.App.CreatePost(th.Context, &model.Post{
			ChannelId: th.BasicChannel.Id,
			Message:   "silent persistent @" + th.BasicUser2.Username,
			UserId:    bot.UserId,
			Metadata: &model.PostMetadata{
				Priority: &model.PostPriority{
					Priority:                model.NewPointer(model.PostPriorityUrgent),
					PersistentNotifications: model.NewPointer(true),
				},
			},
		}, th.BasicChannel, model.CreatePostFlags{SilentNotification: true})
		require.NotNil(t, err)
		require.Equal(t, "api.post.create_post.silent_persistent_notification.app_error", err.Id)
	})

	t.Run("silent notification does not increase DM unread", func(t *testing.T) {
		mainHelper.Parallel(t)
		th := Setup(t).InitBasic(t)

		bot := th.CreateBot(t)
		botUser, appErr := th.App.GetUser(th.Context, bot.UserId)
		require.Nil(t, appErr)

		dm, appErr := th.App.createDirectChannel(th.Context, botUser.Id, th.BasicUser2.Id)
		require.Nil(t, appErr)

		_, appErr = th.App.MarkChannelsAsViewed(th.Context, []string{dm.Id}, th.BasicUser2.Id, "", false, false)
		require.Nil(t, appErr)

		unreadBefore, appErr := th.App.GetChannelUnread(th.Context, dm.Id, th.BasicUser2.Id)
		require.Nil(t, appErr)

		_, _, appErr = th.App.CreatePost(th.Context, &model.Post{
			ChannelId: dm.Id,
			Message:   "silent dm",
			UserId:    botUser.Id,
		}, dm, model.CreatePostFlags{SilentNotification: true})
		require.Nil(t, appErr)

		unreadAfter, appErr := th.App.GetChannelUnread(th.Context, dm.Id, th.BasicUser2.Id)
		require.Nil(t, appErr)
		require.Equal(t, unreadBefore.MsgCount, unreadAfter.MsgCount)
	})

	t.Run("silent notification does not increase GM unread", func(t *testing.T) {
		mainHelper.Parallel(t)
		th := Setup(t).InitBasic(t)

		bot := th.CreateBot(t)
		botUser, appErr := th.App.GetUser(th.Context, bot.UserId)
		require.Nil(t, appErr)
		_, _, appErr = th.App.AddUserToTeam(th.Context, th.BasicTeam.Id, botUser.Id, "")
		require.Nil(t, appErr)

		gm, appErr := th.App.createGroupChannel(th.Context, []string{th.BasicUser.Id, th.BasicUser2.Id, botUser.Id}, th.BasicUser.Id)
		require.Nil(t, appErr)

		_, appErr = th.App.MarkChannelsAsViewed(th.Context, []string{gm.Id}, th.BasicUser2.Id, "", false, false)
		require.Nil(t, appErr)

		unreadBefore, appErr := th.App.GetChannelUnread(th.Context, gm.Id, th.BasicUser2.Id)
		require.Nil(t, appErr)

		_, _, appErr = th.App.CreatePost(th.Context, &model.Post{
			ChannelId: gm.Id,
			Message:   "silent gm",
			UserId:    botUser.Id,
		}, gm, model.CreatePostFlags{SilentNotification: true})
		require.Nil(t, appErr)

		unreadAfter, appErr := th.App.GetChannelUnread(th.Context, gm.Id, th.BasicUser2.Id)
		require.Nil(t, appErr)
		require.Equal(t, unreadBefore.MsgCount, unreadAfter.MsgCount)
	})

	t.Run("silent notification does not increase channel unread", func(t *testing.T) {
		mainHelper.Parallel(t)
		th := Setup(t).InitBasic(t)

		th.AddUserToChannel(t, th.BasicUser2, th.BasicChannel)
		bot := th.CreateBot(t)
		botUser, appErr := th.App.GetUser(th.Context, bot.UserId)
		require.Nil(t, appErr)
		th.LinkUserToTeam(t, botUser, th.BasicTeam)
		_, appErr = th.App.AddUserToChannel(th.Context, botUser, th.BasicChannel, false)
		require.Nil(t, appErr)

		_, _, appErr = th.App.CreatePost(th.Context, &model.Post{
			ChannelId: th.BasicChannel.Id,
			Message:   "baseline",
			UserId:    th.BasicUser.Id,
		}, th.BasicChannel, model.CreatePostFlags{})
		require.Nil(t, appErr)

		_, appErr = th.App.MarkChannelsAsViewed(th.Context, []string{th.BasicChannel.Id}, th.BasicUser2.Id, "", false, false)
		require.Nil(t, appErr)

		unreadBefore, appErr := th.App.GetChannelUnread(th.Context, th.BasicChannel.Id, th.BasicUser2.Id)
		require.Nil(t, appErr)

		_, _, appErr = th.App.CreatePost(th.Context, &model.Post{
			ChannelId: th.BasicChannel.Id,
			Message:   "silent update",
			UserId:    bot.UserId,
		}, th.BasicChannel, model.CreatePostFlags{SilentNotification: true})
		require.Nil(t, appErr)

		unreadAfter, appErr := th.App.GetChannelUnread(th.Context, th.BasicChannel.Id, th.BasicUser2.Id)
		require.Nil(t, appErr)
		require.Equal(t, unreadBefore.MsgCount, unreadAfter.MsgCount)
	})

	t.Run("Should remove post file IDs for burn on read posts", func(t *testing.T) {
		th := Setup(t).InitBasic(t)

		// Enable BurnOnRead feature flag
		th.App.UpdateConfig(func(cfg *model.Config) { cfg.FeatureFlags.BurnOnRead = true })
		enableBoRFeature(th)

		post := &model.Post{
			ChannelId: th.BasicChannel.Id,
			UserId:    th.BasicUser.Id,
			Message:   "hello world",
			Type:      model.PostTypeBurnOnRead,
			FileIds:   []string{model.NewId()},
		}

		createdPost, _, appErr := th.App.CreatePost(th.Context, post, th.BasicChannel, model.CreatePostFlags{})
		require.Nil(t, appErr)
		require.Empty(t, createdPost.FileIds)
	})

	t.Run("should reject burn-on-read posts in shared channels", func(t *testing.T) {
		os.Setenv("MM_FEATUREFLAGS_BURNONREAD", "true")
		t.Cleanup(func() {
			os.Unsetenv("MM_FEATUREFLAGS_BURNONREAD")
		})
		th := setupSharedChannels(t).InitBasic(t)
		enableBoRFeature(th)

		channel := th.CreateChannel(t, th.BasicTeam)

		sc := &model.SharedChannel{
			ChannelId: channel.Id,
			TeamId:    th.BasicTeam.Id,
			Type:      channel.Type,
			Home:      true,
			ShareName: "shared-bor-test",
			CreatorId: th.BasicUser.Id,
			RemoteId:  model.NewId(),
		}
		_, scErr := th.Server.Store().SharedChannel().Save(sc)
		require.NoError(t, scErr)

		channel.Shared = new(true)
		_, err := th.Server.Store().Channel().Update(th.Context, channel)
		require.NoError(t, err)

		post := &model.Post{
			ChannelId: channel.Id,
			UserId:    th.BasicUser.Id,
			Message:   "burn-on-read in shared channel",
			Type:      model.PostTypeBurnOnRead,
		}

		createdPost, _, appErr := th.App.CreatePost(th.Context, post, channel, model.CreatePostFlags{SetOnline: true})
		require.NotNil(t, appErr)
		require.Nil(t, createdPost)
		require.Equal(t, "api.post.fill_in_post_props.burn_on_read.shared_channel.app_error", appErr.Id)
		require.Equal(t, http.StatusBadRequest, appErr.StatusCode)
	})

	t.Run("should allow burn-on-read posts in non-shared channels", func(t *testing.T) {
		os.Setenv("MM_FEATUREFLAGS_BURNONREAD", "true")
		t.Cleanup(func() {
			os.Unsetenv("MM_FEATUREFLAGS_BURNONREAD")
		})
		th := Setup(t).InitBasic(t)
		enableBoRFeature(th)

		channel := th.CreateChannel(t, th.BasicTeam)
		require.False(t, channel.IsShared())

		post := &model.Post{
			ChannelId: channel.Id,
			UserId:    th.BasicUser.Id,
			Message:   "burn-on-read in non-shared channel",
			Type:      model.PostTypeBurnOnRead,
		}

		createdPost, _, appErr := th.App.CreatePost(th.Context, post, channel, model.CreatePostFlags{SetOnline: true})
		require.Nil(t, appErr)
		require.NotNil(t, createdPost)
		require.Equal(t, model.PostTypeBurnOnRead, createdPost.Type)
	})
}

func TestPatchPost(t *testing.T) {
	mainHelper.Parallel(t)
	t.Run("call PreparePostForClient before returning", func(t *testing.T) {
		mainHelper.Parallel(t)
		th := Setup(t).InitBasic(t)

		th.App.UpdateConfig(func(cfg *model.Config) {
			*cfg.ServiceSettings.SiteURL = "http://mymattermost.com"
			*cfg.ImageProxySettings.Enable = true
			*cfg.ImageProxySettings.ImageProxyType = "local"
		})

		th.App.ch.imageProxy = imageproxy.MakeImageProxy(th.Server.platform, th.Server.HTTPService(), th.Server.Log())

		imageURL := "http://mydomain.com/myimage"
		proxiedImageURL := "http://mymattermost.com/api/v4/image?url=http%3A%2F%2Fmydomain.com%2Fmyimage"

		post := &model.Post{
			ChannelId: th.BasicChannel.Id,
			Message:   "![image](http://mydomain/anotherimage)",
			UserId:    th.BasicUser.Id,
		}

		rpost, _, err := th.App.CreatePost(th.Context, post, th.BasicChannel, model.CreatePostFlags{SetOnline: true})
		require.Nil(t, err)
		assert.NotEqual(t, "![image]("+proxiedImageURL+")", rpost.Message)

		patch := &model.PostPatch{
			Message: new("![image](" + imageURL + ")"),
		}

		rpost, _, err = th.App.PatchPost(th.Context, rpost.Id, patch, nil)
		require.Nil(t, err)
		assert.Equal(t, "![image]("+proxiedImageURL+")", rpost.Message)
	})

	t.Run("Sets Prop MENTION_HIGHLIGHT_DISABLED when it should", func(t *testing.T) {
		mainHelper.Parallel(t)
		th := Setup(t).InitBasic(t)

		th.AddUserToChannel(t, th.BasicUser, th.BasicChannel)

		post := &model.Post{
			ChannelId: th.BasicChannel.Id,
			Message:   "This post does not have mentions",
			UserId:    th.BasicUser.Id,
		}

		rpost, _, err := th.App.CreatePost(th.Context, post, th.BasicChannel, model.CreatePostFlags{SetOnline: true})
		require.Nil(t, err)

		t.Run("Does not set prop when user has USE_CHANNEL_MENTIONS", func(t *testing.T) {
			patchWithNoMention := &model.PostPatch{Message: new("This patch has no channel mention")}

			rpost, _, err = th.App.PatchPost(th.Context, rpost.Id, patchWithNoMention, nil)
			require.Nil(t, err)
			assert.Equal(t, rpost.GetProps(), model.StringInterface{})

			patchWithMention := &model.PostPatch{Message: new("This patch has a mention now @here")}

			rpost, _, err = th.App.PatchPost(th.Context, rpost.Id, patchWithMention, nil)
			require.Nil(t, err)
			assert.Equal(t, rpost.GetProps(), model.StringInterface{})
		})

		t.Run("Sets prop when user does not have USE_CHANNEL_MENTIONS", func(t *testing.T) {
			th.RemovePermissionFromRole(t, model.PermissionUseChannelMentions.Id, model.ChannelUserRoleId)
			th.RemovePermissionFromRole(t, model.PermissionUseChannelMentions.Id, model.ChannelAdminRoleId)

			patchWithNoMention := &model.PostPatch{Message: new("This patch still does not have a mention")}
			rpost, _, err = th.App.PatchPost(th.Context, rpost.Id, patchWithNoMention, nil)
			require.Nil(t, err)
			assert.Equal(t, rpost.GetProps(), model.StringInterface{})

			patchWithMention := &model.PostPatch{Message: new("This patch has a mention now @here")}

			rpost, _, err = th.App.PatchPost(th.Context, rpost.Id, patchWithMention, nil)
			require.Nil(t, err)
			assert.Equal(t, rpost.GetProp(model.PostPropsMentionHighlightDisabled), true)

			th.AddPermissionToRole(t, model.PermissionUseChannelMentions.Id, model.ChannelUserRoleId)
			th.AddPermissionToRole(t, model.PermissionUseChannelMentions.Id, model.ChannelAdminRoleId)
		})
	})

	t.Run("removing link preview from burn-on-read post keeps content out of the Posts row", func(t *testing.T) {
		mainHelper.Parallel(t)
		th := Setup(t).InitBasic(t)
		th.App.UpdateConfig(func(cfg *model.Config) { cfg.FeatureFlags.BurnOnRead = true })
		enableBoRFeature(th)

		fileInfo, appErr := th.App.UploadFile(th.Context, []byte("data"), th.BasicChannel.Id, "test.txt")
		require.Nil(t, appErr)

		authorCtx := th.Context.WithSession(&model.Session{UserId: th.BasicUser.Id})
		post, _, appErr := th.App.CreatePost(authorCtx, &model.Post{
			ChannelId: th.BasicChannel.Id,
			UserId:    th.BasicUser.Id,
			Message:   "burn on read https://example.com",
			Type:      model.PostTypeBurnOnRead,
			FileIds:   []string{fileInfo.Id},
		}, th.BasicChannel, model.CreatePostFlags{})
		require.Nil(t, appErr)

		patch := &model.PostPatch{Props: &model.StringInterface{
			model.PostPropsRemoveLinkPreview: "true",
			model.PostPropsExpireAt:          int64(1),
		}}
		patchedPost, _, appErr := th.App.PatchPost(authorCtx, post.Id, patch, nil)
		require.Nil(t, appErr)
		assert.Equal(t, "burn on read https://example.com", patchedPost.Message)
		assert.Equal(t, model.StringArray{fileInfo.Id}, patchedPost.FileIds)
		assert.Equal(t, "true", patchedPost.GetProp(model.PostPropsRemoveLinkPreview))

		storedPost, err := th.App.Srv().Store().Post().GetSingle(th.Context, post.Id, false)
		require.NoError(t, err)
		assert.Empty(t, storedPost.Message)
		assert.Empty(t, storedPost.FileIds)
		assert.Equal(t, "true", storedPost.GetProp(model.PostPropsRemoveLinkPreview))
		assert.EqualValues(t, post.GetProp(model.PostPropsExpireAt), storedPost.GetProp(model.PostPropsExpireAt))
		assert.EqualValues(t, post.GetProp(model.PostPropsReadDurationSeconds), storedPost.GetProp(model.PostPropsReadDurationSeconds))

		tmpPost, err := th.App.Srv().Store().TemporaryPost().Get(th.Context, post.Id, false)
		require.NoError(t, err)
		assert.Equal(t, "burn on read https://example.com", tmpPost.Message)
		assert.Equal(t, model.StringArray{fileInfo.Id}, tmpPost.FileIDs)
	})

	t.Run("cannot patch post in restricted DM", func(t *testing.T) {
		mainHelper.Parallel(t)
		th := Setup(t).InitBasic(t)

		th.App.UpdateConfig(func(cfg *model.Config) {
			*cfg.TeamSettings.RestrictDirectMessage = model.DirectMessageTeam
		})

		// Create a DM channel between two users who don't share a team
		dmChannel := th.CreateDmChannel(t, th.BasicUser2)

		// Ensure the two users do not share a team
		teams, err := th.App.GetTeamsForUser(th.BasicUser.Id)
		require.Nil(t, err)
		for _, team := range teams {
			teamErr := th.App.RemoveUserFromTeam(th.Context, team.Id, th.BasicUser.Id, th.SystemAdminUser.Id)
			require.Nil(t, teamErr)
		}
		teams, err = th.App.GetTeamsForUser(th.BasicUser2.Id)
		require.Nil(t, err)
		for _, team := range teams {
			teamErr := th.App.RemoveUserFromTeam(th.Context, team.Id, th.BasicUser2.Id, th.SystemAdminUser.Id)
			require.Nil(t, teamErr)
		}

		// Create separate teams for each user
		team1 := th.CreateTeam(t)
		team2 := th.CreateTeam(t)
		th.LinkUserToTeam(t, th.BasicUser, team1)
		th.LinkUserToTeam(t, th.BasicUser2, team2)

		// Create a post in the DM channel
		post := &model.Post{
			UserId:    th.BasicUser.Id,
			ChannelId: dmChannel.Id,
			Message:   "test post",
		}
		post, _, err = th.App.CreatePost(th.Context, post, dmChannel, model.CreatePostFlags{})
		require.Nil(t, err)

		// Try to patch the post
		patch := &model.PostPatch{
			Message: new("updated message"),
		}
		_, _, appErr := th.App.PatchPost(th.Context, post.Id, patch, model.DefaultUpdatePostOptions())
		require.NotNil(t, appErr)
		require.Equal(t, "api.post.patch_post.can_not_update_post_in_restricted_dm.error", appErr.Id)
		require.Equal(t, http.StatusBadRequest, appErr.StatusCode)

		// Reset config
		th.App.UpdateConfig(func(cfg *model.Config) {
			*cfg.TeamSettings.RestrictDirectMessage = model.DirectMessageAny
		})
	})
}

func TestCreatePostAsUser(t *testing.T) {
	mainHelper.Parallel(t)
	t.Run("marks channel as viewed for regular user", func(t *testing.T) {
		mainHelper.Parallel(t)
		th := Setup(t).InitBasic(t)

		post := &model.Post{
			ChannelId: th.BasicChannel.Id,
			Message:   "test",
			UserId:    th.BasicUser.Id,
		}

		channelMemberBefore, err := th.App.Srv().Store().Channel().GetMember(th.Context, th.BasicChannel.Id, th.BasicUser.Id)
		require.NoError(t, err)

		time.Sleep(1 * time.Millisecond)
		_, _, appErr := th.App.CreatePostAsUser(th.Context, post, "", true)
		require.Nil(t, appErr)

		channelMemberAfter, err := th.App.Srv().Store().Channel().GetMember(th.Context, th.BasicChannel.Id, th.BasicUser.Id)
		require.NoError(t, err)

		require.Greater(t, channelMemberAfter.LastViewedAt, channelMemberBefore.LastViewedAt)
	})

	t.Run("does not mark channel as viewed for webhook from user", func(t *testing.T) {
		mainHelper.Parallel(t)
		th := Setup(t).InitBasic(t)

		post := &model.Post{
			ChannelId: th.BasicChannel.Id,
			Message:   "test",
			UserId:    th.BasicUser.Id,
		}

		channelMemberBefore, err := th.App.Srv().Store().Channel().GetMember(th.Context, th.BasicChannel.Id, th.BasicUser.Id)
		require.NoError(t, err)

		time.Sleep(1 * time.Millisecond)
		// from_webhook is now server-set via FromIncomingWebhook flag, not client-supplied Props.
		// Route through CreatePostAsUserWithFlags so the "skip view-marking for webhook" branch
		// (post.go) is actually exercised — CreatePost alone never touches LastViewedAt.
		createdPost, _, appErr := th.App.CreatePostAsUserWithFlags(th.Context, post, "", model.CreatePostFlags{
			SetOnline:           true,
			FromIncomingWebhook: true,
		})
		require.Nil(t, appErr)
		require.Equal(t, "true", createdPost.GetProp(model.PostPropsFromWebhook))

		channelMemberAfter, err := th.App.Srv().Store().Channel().GetMember(th.Context, th.BasicChannel.Id, th.BasicUser.Id)
		require.NoError(t, err)

		require.Equal(t, channelMemberAfter.LastViewedAt, channelMemberBefore.LastViewedAt)
	})

	t.Run("does not mark channel as viewed for bot user in channel", func(t *testing.T) {
		mainHelper.Parallel(t)
		th := Setup(t).InitBasic(t)

		bot := th.CreateBot(t)

		botUser, appErr := th.App.GetUser(th.Context, bot.UserId)
		require.Nil(t, appErr)

		th.LinkUserToTeam(t, botUser, th.BasicTeam)
		th.AddUserToChannel(t, botUser, th.BasicChannel)

		post := &model.Post{
			ChannelId: th.BasicChannel.Id,
			Message:   "test",
			UserId:    bot.UserId,
		}

		channelMemberBefore, err := th.App.Srv().Store().Channel().GetMember(th.Context, th.BasicChannel.Id, th.BasicUser.Id)
		require.NoError(t, err)

		time.Sleep(1 * time.Millisecond)
		_, _, appErr = th.App.CreatePostAsUser(th.Context, post, "", true)
		require.Nil(t, appErr)

		channelMemberAfter, err := th.App.Srv().Store().Channel().GetMember(th.Context, th.BasicChannel.Id, th.BasicUser.Id)
		require.NoError(t, err)

		require.Equal(t, channelMemberAfter.LastViewedAt, channelMemberBefore.LastViewedAt)
	})

	t.Run("does not log warning for bot user not in channel", func(t *testing.T) {
		mainHelper.Parallel(t)
		th := Setup(t).InitBasic(t)

		bot := th.CreateBot(t)

		botUser, appErr := th.App.GetUser(th.Context, bot.UserId)
		require.Nil(t, appErr)

		th.LinkUserToTeam(t, botUser, th.BasicTeam)

		post := &model.Post{
			ChannelId: th.BasicChannel.Id,
			Message:   "test",
			UserId:    bot.UserId,
		}

		_, _, appErr = th.App.CreatePostAsUser(th.Context, post, "", true)
		require.Nil(t, appErr)

		require.NoError(t, th.TestLogger.Flush())

		testlib.AssertNoLog(t, th.LogBuffer, mlog.LvlWarn.Name, "Failed to get membership")
	})

	t.Run("marks channel as viewed for reply post when CRT is off", func(t *testing.T) {
		mainHelper.Parallel(t)
		th := Setup(t).InitBasic(t)

		th.App.UpdateConfig(func(cfg *model.Config) {
			*cfg.ServiceSettings.CollapsedThreads = model.CollapsedThreadsDefaultOff
		})

		post := &model.Post{
			ChannelId: th.BasicChannel.Id,
			Message:   "test",
			UserId:    th.BasicUser2.Id,
		}
		rootPost, _, appErr := th.App.CreatePostAsUser(th.Context, post, "", true)
		require.Nil(t, appErr)

		channelMemberBefore, err := th.App.Srv().Store().Channel().GetMember(th.Context, th.BasicChannel.Id, th.BasicUser.Id)
		require.NoError(t, err)

		time.Sleep(1 * time.Millisecond)
		replyPost := &model.Post{
			ChannelId: th.BasicChannel.Id,
			Message:   "test reply",
			UserId:    th.BasicUser.Id,
			RootId:    rootPost.Id,
		}
		_, _, appErr = th.App.CreatePostAsUser(th.Context, replyPost, "", true)
		require.Nil(t, appErr)

		channelMemberAfter, err := th.App.Srv().Store().Channel().GetMember(th.Context, th.BasicChannel.Id, th.BasicUser.Id)
		require.NoError(t, err)

		require.NotEqual(t, channelMemberAfter.LastViewedAt, channelMemberBefore.LastViewedAt)
	})

	t.Run("does not mark channel as viewed for reply post when CRT is on", func(t *testing.T) {
		mainHelper.Parallel(t)
		th := Setup(t).InitBasic(t)

		th.App.UpdateConfig(func(cfg *model.Config) {
			*cfg.ServiceSettings.ThreadAutoFollow = true
			*cfg.ServiceSettings.CollapsedThreads = model.CollapsedThreadsDefaultOn
		})

		post := &model.Post{
			ChannelId: th.BasicChannel.Id,
			Message:   "test",
			UserId:    th.BasicUser2.Id,
		}
		rootPost, _, appErr := th.App.CreatePostAsUser(th.Context, post, "", true)
		require.Nil(t, appErr)

		channelMemberBefore, err := th.App.Srv().Store().Channel().GetMember(th.Context, th.BasicChannel.Id, th.BasicUser.Id)
		require.NoError(t, err)

		time.Sleep(1 * time.Millisecond)
		replyPost := &model.Post{
			ChannelId: th.BasicChannel.Id,
			Message:   "test reply",
			UserId:    th.BasicUser.Id,
			RootId:    rootPost.Id,
		}
		_, _, appErr = th.App.CreatePostAsUser(th.Context, replyPost, "", true)
		require.Nil(t, appErr)

		channelMemberAfter, err := th.App.Srv().Store().Channel().GetMember(th.Context, th.BasicChannel.Id, th.BasicUser.Id)
		require.NoError(t, err)

		require.Equal(t, channelMemberAfter.LastViewedAt, channelMemberBefore.LastViewedAt)
	})

	t.Run("cannot create post as user in restricted DM", func(t *testing.T) {
		mainHelper.Parallel(t)
		th := Setup(t).InitBasic(t)

		th.App.UpdateConfig(func(cfg *model.Config) {
			*cfg.TeamSettings.RestrictDirectMessage = model.DirectMessageTeam
		})

		// Create a DM channel between two users who don't share a team
		dmChannel := th.CreateDmChannel(t, th.BasicUser2)

		// Ensure the two users do not share a team
		teams, err := th.App.GetTeamsForUser(th.BasicUser.Id)
		require.Nil(t, err)
		for _, team := range teams {
			teamErr := th.App.RemoveUserFromTeam(th.Context, team.Id, th.BasicUser.Id, th.SystemAdminUser.Id)
			require.Nil(t, teamErr)
		}
		teams, err = th.App.GetTeamsForUser(th.BasicUser2.Id)
		require.Nil(t, err)
		for _, team := range teams {
			teamErr := th.App.RemoveUserFromTeam(th.Context, team.Id, th.BasicUser2.Id, th.SystemAdminUser.Id)
			require.Nil(t, teamErr)
		}

		// Create separate teams for each user
		team1 := th.CreateTeam(t)
		team2 := th.CreateTeam(t)
		th.LinkUserToTeam(t, th.BasicUser, team1)
		th.LinkUserToTeam(t, th.BasicUser2, team2)

		post := &model.Post{
			UserId:    th.BasicUser.Id,
			ChannelId: dmChannel.Id,
			Message:   "test post",
		}

		_, _, appErr := th.App.CreatePostAsUser(th.Context, post, "", true)
		require.NotNil(t, appErr)
		require.Equal(t, "api.post.create_post.can_not_post_in_restricted_dm.error", appErr.Id)
		require.Equal(t, http.StatusBadRequest, appErr.StatusCode)

		// Reset config
		th.App.UpdateConfig(func(cfg *model.Config) {
			*cfg.TeamSettings.RestrictDirectMessage = model.DirectMessageAny
		})
	})
}

func TestPatchPostInArchivedChannel(t *testing.T) {
	mainHelper.Parallel(t)
	th := Setup(t).InitBasic(t)

	archivedChannel := th.CreateChannel(t, th.BasicTeam)
	post := th.CreatePost(t, archivedChannel)
	appErr := th.App.DeleteChannel(th.Context, archivedChannel, "")
	require.Nil(t, appErr)

	_, _, err := th.App.PatchPost(th.Context, post.Id, &model.PostPatch{IsPinned: new(true)}, nil)
	require.NotNil(t, err)
	require.Equal(t, "api.post.patch_post.can_not_update_post_in_deleted.error", err.Id)
}

func TestUpdateEphemeralPost(t *testing.T) {
	mainHelper.Parallel(t)
	t.Run("Post contains preview if the user has permissions", func(t *testing.T) {
		mainHelper.Parallel(t)
		th := Setup(t).InitBasic(t)

		th.AddUserToChannel(t, th.BasicUser, th.BasicChannel)

		referencedPost := &model.Post{
			ChannelId: th.BasicChannel.Id,
			Message:   "hello world",
			UserId:    th.BasicUser.Id,
		}

		th.App.UpdateConfig(func(cfg *model.Config) {
			*cfg.ServiceSettings.SiteURL = "http://mymattermost.com"
		})

		th.Context.Session().UserId = th.BasicUser.Id

		referencedPost, _, err := th.App.CreatePost(th.Context, referencedPost, th.BasicChannel, model.CreatePostFlags{})
		require.Nil(t, err)

		permalink := fmt.Sprintf("%s/%s/pl/%s", *th.App.Config().ServiceSettings.SiteURL, th.BasicTeam.Name, referencedPost.Id)

		testPost := &model.Post{
			ChannelId: th.BasicChannel.Id,
			Message:   permalink,
			UserId:    th.BasicUser.Id,
		}

		testPost, _ = th.App.UpdateEphemeralPost(th.Context, th.BasicUser.Id, testPost)
		require.NotNil(t, testPost.Metadata)
		require.Len(t, testPost.Metadata.Embeds, 1)
		require.Equal(t, model.PostEmbedPermalink, testPost.Metadata.Embeds[0].Type)
	})

	t.Run("Post does not contain preview if the user has no permissions", func(t *testing.T) {
		mainHelper.Parallel(t)
		th := Setup(t).InitBasic(t)

		privateChannel := th.CreatePrivateChannel(t, th.BasicTeam)
		th.AddUserToChannel(t, th.BasicUser, privateChannel)
		th.AddUserToChannel(t, th.BasicUser2, th.BasicChannel)

		referencedPost := &model.Post{
			ChannelId: privateChannel.Id,
			Message:   "hello world",
			UserId:    th.BasicUser.Id,
		}

		th.App.UpdateConfig(func(cfg *model.Config) {
			*cfg.ServiceSettings.SiteURL = "http://mymattermost.com"
		})

		th.Context.Session().UserId = th.BasicUser.Id

		referencedPost, _, err := th.App.CreatePost(th.Context, referencedPost, th.BasicChannel, model.CreatePostFlags{})
		require.Nil(t, err)

		permalink := fmt.Sprintf("%s/%s/pl/%s", *th.App.Config().ServiceSettings.SiteURL, th.BasicTeam.Name, referencedPost.Id)

		testPost := &model.Post{
			ChannelId: th.BasicChannel.Id,
			Message:   permalink,
			UserId:    th.BasicUser2.Id,
		}

		testPost, _ = th.App.UpdateEphemeralPost(th.Context, th.BasicUser2.Id, testPost)
		require.Nil(t, testPost.Metadata.Embeds)
	})
}

func TestDeleteEphemeralPostPublishesPostDeletedToUser(t *testing.T) {
	mainHelper.Parallel(t)
	th := Setup(t).InitBasic(t)

	messages, closeWS := connectFakeWebSocket(t, th, th.BasicUser.Id, "", []model.WebsocketEventType{model.WebsocketEventPostDeleted})
	defer closeWS()
	otherMessages, closeOtherWS := connectFakeWebSocket(t, th, th.BasicUser2.Id, "", []model.WebsocketEventType{model.WebsocketEventPostDeleted, model.WebsocketEventTyping})
	defer closeOtherWS()

	postID := model.NewId()
	before := model.GetMillis()
	th.App.DeleteEphemeralPost(th.Context, th.BasicUser.Id, postID)
	after := model.GetMillis()

	select {
	case ev := <-messages:
		require.Equal(t, model.WebsocketEventPostDeleted, ev.EventType())
		assert.Equal(t, th.BasicUser.Id, ev.GetBroadcast().UserId)
		assert.Empty(t, ev.GetBroadcast().ChannelId)
		assert.Empty(t, ev.GetBroadcast().TeamId)

		postStr, ok := ev.GetData()["post"].(string)
		require.True(t, ok, "post should be a JSON string")
		var got model.Post
		require.NoError(t, json.Unmarshal([]byte(postStr), &got))
		assert.Equal(t, postID, got.Id)
		assert.Equal(t, th.BasicUser.Id, got.UserId)
		assert.Equal(t, model.PostTypeEphemeral, got.Type)
		assert.GreaterOrEqual(t, got.DeleteAt, before)
		assert.LessOrEqual(t, got.DeleteAt, after)
		assert.GreaterOrEqual(t, got.UpdateAt, before)
		assert.LessOrEqual(t, got.UpdateAt, after)
	case <-time.After(5 * time.Second):
		require.Fail(t, "timed out waiting for post_deleted event")
	}

	// Events reach a connection in publish order, so once the follow-up sentinel arrives on
	// the other connection, a wrongly broadcast post_deleted would already have been seen.
	th.App.Publish(model.NewWebSocketEvent(model.WebsocketEventTyping, "", "", th.BasicUser2.Id, nil, ""))
	select {
	case ev := <-otherMessages:
		require.Equal(t, model.WebsocketEventTyping, ev.EventType(), "other user must not receive the post_deleted event")
	case <-time.After(10 * time.Second):
		require.Fail(t, "timed out waiting for the follow-up event on the other connection")
	}
}

func TestDeleteEphemeralPostDoesNotLogOnSuccess(t *testing.T) {
	mainHelper.Parallel(t)
	th := Setup(t).InitBasic(t)

	th.App.DeleteEphemeralPost(th.Context, th.BasicUser.Id, model.NewId())

	require.NoError(t, th.Server.Log().Flush())
	testlib.AssertNoLog(t, th.LogBuffer, mlog.LvlWarn.Name, "Failed to encode post to JSON")
}

func TestDeleteEphemeralPostTargetsGivenUser(t *testing.T) {
	mainHelper.Parallel(t)
	th := Setup(t).InitBasic(t)

	messages, closeWS := connectFakeWebSocket(t, th, th.BasicUser.Id, "", []model.WebsocketEventType{model.WebsocketEventPostDeleted, model.WebsocketEventTyping})
	defer closeWS()
	otherMessages, closeOtherWS := connectFakeWebSocket(t, th, th.BasicUser2.Id, "", []model.WebsocketEventType{model.WebsocketEventPostDeleted})
	defer closeOtherWS()

	postID := model.NewId()
	th.App.DeleteEphemeralPost(th.Context, th.BasicUser2.Id, postID)

	select {
	case ev := <-otherMessages:
		assert.Equal(t, th.BasicUser2.Id, ev.GetBroadcast().UserId)
		postStr, ok := ev.GetData()["post"].(string)
		require.True(t, ok)
		var got model.Post
		require.NoError(t, json.Unmarshal([]byte(postStr), &got))
		assert.Equal(t, postID, got.Id)
		assert.Equal(t, th.BasicUser2.Id, got.UserId)
	case <-time.After(5 * time.Second):
		require.Fail(t, "timed out waiting for post_deleted event")
	}

	// Events reach a connection in publish order, so once the follow-up sentinel arrives on
	// the first connection, a wrongly broadcast post_deleted would already have been seen.
	th.App.Publish(model.NewWebSocketEvent(model.WebsocketEventTyping, "", "", th.BasicUser.Id, nil, ""))
	select {
	case ev := <-messages:
		require.Equal(t, model.WebsocketEventTyping, ev.EventType(), "first user must not receive the post_deleted event")
	case <-time.After(10 * time.Second):
		require.Fail(t, "timed out waiting for the follow-up event on the first connection")
	}
}

func TestUpdatePost(t *testing.T) {
	mainHelper.Parallel(t)
	t.Run("call PreparePostForClient before returning", func(t *testing.T) {
		mainHelper.Parallel(t)
		th := Setup(t).InitBasic(t)

		th.App.UpdateConfig(func(cfg *model.Config) {
			*cfg.ServiceSettings.SiteURL = "http://mymattermost.com"
			*cfg.ImageProxySettings.Enable = true
			*cfg.ImageProxySettings.ImageProxyType = "local"
		})

		th.App.ch.imageProxy = imageproxy.MakeImageProxy(th.Server.platform, th.Server.HTTPService(), th.Server.Log())

		imageURL := "http://mydomain.com/myimage"
		proxiedImageURL := "http://mymattermost.com/api/v4/image?url=http%3A%2F%2Fmydomain.com%2Fmyimage"

		post := &model.Post{
			ChannelId: th.BasicChannel.Id,
			Message:   "![image](http://mydomain/anotherimage)",
			UserId:    th.BasicUser.Id,
		}

		rpost, _, err := th.App.CreatePost(th.Context, post, th.BasicChannel, model.CreatePostFlags{SetOnline: true})
		require.Nil(t, err)
		assert.NotEqual(t, "![image]("+proxiedImageURL+")", rpost.Message)

		post.Id = rpost.Id
		post.Message = "![image](" + imageURL + ")"

		rpost, isMemberForPreviews, err := th.App.UpdatePost(th.Context, post, nil)
		require.True(t, isMemberForPreviews)
		require.Nil(t, err)
		assert.Equal(t, "![image]("+proxiedImageURL+")", rpost.Message)
	})

	t.Run("Sets PostPropsPreviewedPost when a post is updated to have a permalink as the first link", func(t *testing.T) {
		mainHelper.Parallel(t)
		th := Setup(t).InitBasic(t)

		th.AddUserToChannel(t, th.BasicUser, th.BasicChannel)

		referencedPost := &model.Post{
			ChannelId: th.BasicChannel.Id,
			Message:   "hello world",
			UserId:    th.BasicUser.Id,
		}

		th.App.UpdateConfig(func(cfg *model.Config) {
			*cfg.ServiceSettings.SiteURL = "http://mymattermost.com"
		})

		th.Context.Session().UserId = th.BasicUser.Id

		referencedPost, _, err := th.App.CreatePost(th.Context, referencedPost, th.BasicChannel, model.CreatePostFlags{})
		require.Nil(t, err)

		permalink := fmt.Sprintf("%s/%s/pl/%s", *th.App.Config().ServiceSettings.SiteURL, th.BasicTeam.Name, referencedPost.Id)

		channelForTestPost := th.CreateChannel(t, th.BasicTeam)
		testPost := &model.Post{
			ChannelId: channelForTestPost.Id,
			Message:   "hello world",
			UserId:    th.BasicUser.Id,
		}

		testPost, _, err = th.App.CreatePost(th.Context, testPost, channelForTestPost, model.CreatePostFlags{})
		require.Nil(t, err)
		assert.Equal(t, model.StringInterface{}, testPost.GetProps())

		testPost.Message = permalink
		testPost, isMemberForPreviews, err := th.App.UpdatePost(th.Context, testPost, nil)
		require.True(t, isMemberForPreviews)
		require.Nil(t, err)
		assert.Equal(t, model.StringInterface{model.PostPropsPreviewedPost: referencedPost.Id}, testPost.GetProps())
	})

	t.Run("sanitizes post metadata appropriately", func(t *testing.T) {
		mainHelper.Parallel(t)
		th := Setup(t).InitBasic(t)

		th.App.UpdateConfig(func(cfg *model.Config) {
			*cfg.ServiceSettings.SiteURL = "http://mymattermost.com"
		})

		th.AddUserToChannel(t, th.BasicUser, th.BasicChannel)

		user1 := th.CreateUser(t)
		user2 := th.CreateUser(t)
		directChannel, err := th.App.createDirectChannel(th.Context, user1.Id, user2.Id)
		require.Nil(t, err)

		th.Context.Session().UserId = th.BasicUser.Id

		testCases := []struct {
			Description string
			Channel     *model.Channel
			Author      string
			Length      int
		}{
			{
				Description: "removes metadata from post for members who cannot read channel",
				Channel:     directChannel,
				Author:      user1.Id,
				Length:      0,
			},
			{
				Description: "does not remove metadata from post for members who can read channel",
				Channel:     th.BasicChannel,
				Author:      th.BasicUser.Id,
				Length:      1,
			},
		}

		for _, testCase := range testCases {
			t.Run(testCase.Description, func(t *testing.T) {
				referencedPost := &model.Post{
					ChannelId: testCase.Channel.Id,
					Message:   "hello world",
					UserId:    testCase.Author,
				}
				_, _, err = th.App.CreatePost(th.Context, referencedPost, testCase.Channel, model.CreatePostFlags{})
				require.Nil(t, err)

				previewPost := &model.Post{
					ChannelId: th.BasicChannel.Id,
					UserId:    th.BasicUser.Id,
				}
				previewPost, _, err = th.App.CreatePost(th.Context, previewPost, th.BasicChannel, model.CreatePostFlags{})
				require.Nil(t, err)

				permalink := fmt.Sprintf("%s/%s/pl/%s", *th.App.Config().ServiceSettings.SiteURL, th.BasicTeam.Name, referencedPost.Id)
				previewPost.Message = permalink
				previewPost, isMemberForPreviews, err := th.App.UpdatePost(th.Context, previewPost, nil)
				require.True(t, isMemberForPreviews)
				require.Nil(t, err)

				require.Len(t, previewPost.Metadata.Embeds, testCase.Length)
			})
		}
	})

	t.Run("should strip client-supplied embeds", func(t *testing.T) {
		// MM-67055: Verify that client-supplied metadata.embeds are stripped.
		// This prevents WebSocket message spoofing via permalink embeds.
		//
		// Note: Priority and Acknowledgements are stored in separate database tables,
		// not in post metadata. Shared Channels handles them separately via
		// syncRemotePriorityMetadata and syncRemoteAcknowledgementsMetadata after
		// calling UpdatePost. See sync_recv.go::upsertSyncPost
		mainHelper.Parallel(t)
		th := Setup(t).InitBasic(t)

		th.AddUserToChannel(t, th.BasicUser, th.BasicChannel)
		th.Context.Session().UserId = th.BasicUser.Id

		// Create a basic post
		post := &model.Post{
			ChannelId: th.BasicChannel.Id,
			Message:   "original message",
			UserId:    th.BasicUser.Id,
		}
		createdPost, _, err := th.App.CreatePost(th.Context, post, th.BasicChannel, model.CreatePostFlags{})
		require.Nil(t, err)

		// Try to update with spoofed embeds (the attack vector)
		updatePost := &model.Post{
			Id:        createdPost.Id,
			ChannelId: th.BasicChannel.Id,
			Message:   "updated message",
			UserId:    th.BasicUser.Id,
			Metadata: &model.PostMetadata{
				Embeds: []*model.PostEmbed{
					{
						Type: model.PostEmbedPermalink,
						Data: &model.PreviewPost{
							PostID: "spoofed-post-id",
							Post: &model.Post{
								Id:      "spoofed-post-id",
								UserId:  th.BasicUser2.Id,
								Message: "Spoofed message from another user!",
							},
						},
					},
				},
			},
		}

		updatedPost, _, err := th.App.UpdatePost(th.Context, updatePost, nil)
		require.Nil(t, err)
		require.NotNil(t, updatedPost.Metadata)

		// Verify embeds were stripped
		assert.Empty(t, updatedPost.Metadata.Embeds, "spoofed embeds should be stripped")
	})

	t.Run("cannot update post in restricted DM", func(t *testing.T) {
		mainHelper.Parallel(t)
		th := Setup(t).InitBasic(t)

		th.App.UpdateConfig(func(cfg *model.Config) {
			*cfg.TeamSettings.RestrictDirectMessage = model.DirectMessageTeam
		})

		// Create a DM channel between two users who don't share a team
		dmChannel := th.CreateDmChannel(t, th.BasicUser2)

		// Ensure the two users do not share a team
		teams, err := th.App.GetTeamsForUser(th.BasicUser.Id)
		require.Nil(t, err)
		for _, team := range teams {
			teamErr := th.App.RemoveUserFromTeam(th.Context, team.Id, th.BasicUser.Id, th.SystemAdminUser.Id)
			require.Nil(t, teamErr)
		}
		teams, err = th.App.GetTeamsForUser(th.BasicUser2.Id)
		require.Nil(t, err)
		for _, team := range teams {
			teamErr := th.App.RemoveUserFromTeam(th.Context, team.Id, th.BasicUser2.Id, th.SystemAdminUser.Id)
			require.Nil(t, teamErr)
		}

		// Create separate teams for each user
		team1 := th.CreateTeam(t)
		team2 := th.CreateTeam(t)
		th.LinkUserToTeam(t, th.BasicUser, team1)
		th.LinkUserToTeam(t, th.BasicUser2, team2)

		// Create a post in the DM channel
		post := &model.Post{
			UserId:    th.BasicUser.Id,
			ChannelId: dmChannel.Id,
			Message:   "test post",
		}
		post, _, err = th.App.CreatePost(th.Context, post, dmChannel, model.CreatePostFlags{})
		require.Nil(t, err)

		// Try to update the post
		post.Message = "updated message"
		_, _, appErr := th.App.UpdatePost(th.Context, post, model.DefaultUpdatePostOptions())
		require.NotNil(t, appErr)
		require.Equal(t, "api.post.update_post.can_not_update_post_in_restricted_dm.error", appErr.Id)
		require.Equal(t, http.StatusBadRequest, appErr.StatusCode)

		// Reset config
		th.App.UpdateConfig(func(cfg *model.Config) {
			*cfg.TeamSettings.RestrictDirectMessage = model.DirectMessageAny
		})
	})
}

func TestSearchPostsForUser(t *testing.T) {
	mainHelper.Parallel(t)
	perPage := 5
	searchTerm := "searchTerm"

	setup := func(t *testing.T, enableElasticsearch bool) (*TestHelper, []*model.Post) {
		th := Setup(t).InitBasic(t)

		posts := make([]*model.Post, 7)
		for i := range cap(posts) {
			post, _, err := th.App.CreatePost(th.Context, &model.Post{
				UserId:    th.BasicUser.Id,
				ChannelId: th.BasicChannel.Id,
				Message:   searchTerm,
			}, th.BasicChannel, model.CreatePostFlags{SetOnline: true})

			require.Nil(t, err)

			posts[i] = post
		}

		if enableElasticsearch {
			th.App.Srv().SetLicense(model.NewTestLicense("elastic_search"))

			th.App.UpdateConfig(func(cfg *model.Config) {
				*cfg.ElasticsearchSettings.EnableIndexing = true
				*cfg.ElasticsearchSettings.EnableSearching = true
			})
		} else {
			th.App.UpdateConfig(func(cfg *model.Config) {
				*cfg.ElasticsearchSettings.EnableSearching = false
			})
		}

		return th, posts
	}

	t.Run("should return everything as first page of posts from database", func(t *testing.T) {
		mainHelper.Parallel(t)
		th, posts := setup(t, false)

		page := 0

		results, allPostHaveMembership, err := th.App.SearchPostsForUser(th.Context, searchTerm, th.BasicUser.Id, th.BasicTeam.Id, false, false, 0, page, perPage)

		assert.Nil(t, err)
		assert.Equal(t, []string{
			posts[6].Id,
			posts[5].Id,
			posts[4].Id,
			posts[3].Id,
			posts[2].Id,
			posts[1].Id,
			posts[0].Id,
		}, results.Order)
		assert.True(t, allPostHaveMembership)
	})

	// The recent mentions filter sends channel ids in the in: modifier rather than channel names: a
	// name only identifies a channel within one team, so it can't express a filter that spans teams.
	// convertChannelNamesToChannelIds passes a value that is already an id straight through.
	t.Run("in: a channel id", func(t *testing.T) {
		mainHelper.Parallel(t)
		th, posts := setup(t, false)

		otherTeam := th.CreateTeam(t)
		th.LinkUserToTeam(t, th.BasicUser, otherTeam)
		otherTeamChannel := th.CreateChannel(t, otherTeam)
		otherTeamPost := th.CreateMessagePost(t, otherTeamChannel, searchTerm)

		notAMemberChannel := th.CreateChannel(t, th.BasicTeam)
		th.CreateMessagePost(t, notAMemberChannel, searchTerm)
		appErr := th.App.RemoveUserFromChannel(th.Context, th.BasicUser.Id, th.SystemAdminUser.Id, notAMemberChannel)
		require.Nil(t, appErr)

		notAMemberPrivateChannel := th.CreatePrivateChannel(t, th.BasicTeam)
		th.CreateMessagePost(t, notAMemberPrivateChannel, searchTerm)
		appErr = th.App.RemoveUserFromChannel(th.Context, th.BasicUser.Id, th.SystemAdminUser.Id, notAMemberPrivateChannel)
		require.Nil(t, appErr)

		// A channel on a team the user has left, which an unscoped search must not reach either.
		leftTeam := th.CreateTeam(t)
		th.LinkUserToTeam(t, th.BasicUser, leftTeam)
		leftTeamChannel := th.CreateChannel(t, leftTeam)
		th.CreateMessagePost(t, leftTeamChannel, searchTerm)
		appErr = th.App.RemoveUserFromTeam(th.Context, leftTeam.Id, th.BasicUser.Id, th.SystemAdminUser.Id)
		require.Nil(t, appErr)

		// The only other channel on the basic team the user can see, so an exclusion of the basic
		// channel has something left to return rather than nothing.
		siblingChannel := th.CreateChannel(t, th.BasicTeam)
		siblingPost := th.CreateMessagePost(t, siblingChannel, searchTerm)

		archivedChannel := th.CreateChannel(t, th.BasicTeam)
		archivedPost := th.CreateMessagePost(t, archivedChannel, searchTerm)
		appErr = th.App.DeleteChannel(th.Context, archivedChannel, th.SystemAdminUser.Id)
		require.Nil(t, appErr)

		searchWith := func(terms, teamID string, includeDeletedChannels bool) []string {
			results, _, err := th.App.SearchPostsForUser(th.Context, terms, th.BasicUser.Id, teamID, false, includeDeletedChannels, 0, 0, 20)
			require.Nil(t, err)
			return results.Order
		}

		search := func(terms, teamID string) []string {
			return searchWith(terms, teamID, false)
		}

		t.Run("returns the posts of a channel the user belongs to", func(t *testing.T) {
			assert.Equal(t, []string{
				posts[6].Id,
				posts[5].Id,
				posts[4].Id,
				posts[3].Id,
				posts[2].Id,
				posts[1].Id,
				posts[0].Id,
			}, search(searchTerm+" in:"+th.BasicChannel.Id, th.BasicTeam.Id))
		})

		t.Run("returns nothing for a channel the user does not belong to", func(t *testing.T) {
			assert.Empty(t, search(searchTerm+" in:"+notAMemberChannel.Id, th.BasicTeam.Id))
			assert.Empty(t, search(searchTerm+" in:"+notAMemberChannel.Id, ""))
		})

		t.Run("returns nothing for a private channel the user does not belong to", func(t *testing.T) {
			assert.Empty(t, search(searchTerm+" in:"+notAMemberPrivateChannel.Id, th.BasicTeam.Id))
			assert.Empty(t, search(searchTerm+" in:"+notAMemberPrivateChannel.Id, ""))
		})

		t.Run("returns nothing for a channel on a team the user is not on", func(t *testing.T) {
			assert.Empty(t, search(searchTerm+" in:"+leftTeamChannel.Id, ""))
			assert.Empty(t, search(searchTerm+" in:"+leftTeamChannel.Id, leftTeam.Id))
		})

		t.Run("reaches a channel on another team when the search is not scoped to one", func(t *testing.T) {
			// This is the case names can't express, and the reason the filter sends ids at all.
			assert.Equal(t, []string{otherTeamPost.Id}, search(searchTerm+" in:"+otherTeamChannel.Id, ""))
		})

		t.Run("still resolves a channel name, which wins over being read as an id", func(t *testing.T) {
			assert.Len(t, search(searchTerm+" in:"+th.BasicChannel.Name, th.BasicTeam.Id), len(posts))
		})

		t.Run("returns nothing for a channel on another team when the search is scoped to one", func(t *testing.T) {
			// The team filter still applies: an id reaches across teams only because an unscoped
			// search has no team filter to begin with.
			assert.Empty(t, search(searchTerm+" in:"+otherTeamChannel.Id, th.BasicTeam.Id))
		})

		t.Run("excludes a channel given by id", func(t *testing.T) {
			// -in: takes the same passthrough as in:, on its own line of the conversion.
			assert.Equal(t, []string{siblingPost.Id}, search(searchTerm+" -in:"+th.BasicChannel.Id, th.BasicTeam.Id))
		})

		t.Run("an archived channel id still answers to include_deleted_channels", func(t *testing.T) {
			// An id skips the name lookup the flag gates, so the flag reaches it only through the
			// store's own filter on archived channels. Both halves have to hold for that to be true.
			assert.Empty(t, searchWith(searchTerm+" in:"+archivedChannel.Id, th.BasicTeam.Id, false))
			assert.Equal(t, []string{archivedPost.Id}, searchWith(searchTerm+" in:"+archivedChannel.Id, th.BasicTeam.Id, true))
		})
	})

	t.Run("should not return later pages of posts from database", func(t *testing.T) {
		mainHelper.Parallel(t)
		th, _ := setup(t, false)

		page := 1

		results, allPostHaveMembership, err := th.App.SearchPostsForUser(th.Context, searchTerm, th.BasicUser.Id, th.BasicTeam.Id, false, false, 0, page, perPage)

		assert.Nil(t, err)
		assert.Equal(t, []string{}, results.Order)
		assert.True(t, allPostHaveMembership)
	})

	t.Run("should return first page of posts from ElasticSearch", func(t *testing.T) {
		mainHelper.Parallel(t)
		th, posts := setup(t, true)

		page := 0
		resultsPage := []string{
			posts[6].Id,
			posts[5].Id,
			posts[4].Id,
			posts[3].Id,
			posts[2].Id,
		}

		es := &mocks.SearchEngineInterface{}
		es.On("SearchPosts", mock.Anything, mock.Anything, page, perPage).Return(resultsPage, nil, nil)
		es.On("Start").Return(nil).Maybe()
		es.On("IsActive").Return(true)
		es.On("IsHealthy").Return(true)
		es.On("IsSearchEnabled").Return(true)
		th.App.Srv().Platform().SearchEngine.ElasticsearchEngine = es
		defer func() {
			th.App.Srv().Platform().SearchEngine.ElasticsearchEngine = nil
		}()

		results, allPostHaveMembership, err := th.App.SearchPostsForUser(th.Context, searchTerm, th.BasicUser.Id, th.BasicTeam.Id, false, false, 0, page, perPage)

		assert.Nil(t, err)
		assert.Equal(t, resultsPage, results.Order)
		assert.True(t, allPostHaveMembership)
		es.AssertExpectations(t)
	})

	t.Run("should return later pages of posts from ElasticSearch", func(t *testing.T) {
		mainHelper.Parallel(t)
		th, posts := setup(t, true)

		page := 1
		resultsPage := []string{
			posts[1].Id,
			posts[0].Id,
		}

		es := &mocks.SearchEngineInterface{}
		es.On("SearchPosts", mock.Anything, mock.Anything, page, perPage).Return(resultsPage, nil, nil)
		es.On("Start").Return(nil).Maybe()
		es.On("IsActive").Return(true)
		es.On("IsHealthy").Return(true)
		es.On("IsSearchEnabled").Return(true)
		th.App.Srv().Platform().SearchEngine.ElasticsearchEngine = es
		defer func() {
			th.App.Srv().Platform().SearchEngine.ElasticsearchEngine = nil
		}()

		results, allPostHaveMembership, err := th.App.SearchPostsForUser(th.Context, searchTerm, th.BasicUser.Id, th.BasicTeam.Id, false, false, 0, page, perPage)

		assert.Nil(t, err)
		assert.Equal(t, resultsPage, results.Order)
		assert.True(t, allPostHaveMembership)
		es.AssertExpectations(t)
	})

	t.Run("should fall back to database if ElasticSearch fails on first page", func(t *testing.T) {
		mainHelper.Parallel(t)
		th, posts := setup(t, true)

		page := 0

		es := &mocks.SearchEngineInterface{}
		es.On("SearchPosts", mock.Anything, mock.Anything, page, perPage).Return(nil, nil, &model.AppError{})
		es.On("GetName").Return("mock")
		es.On("Start").Return(nil).Maybe()
		es.On("IsActive").Return(true)
		es.On("IsHealthy").Return(true)
		es.On("IsSearchEnabled").Return(true)
		th.App.Srv().Platform().SearchEngine.ElasticsearchEngine = es
		defer func() {
			th.App.Srv().Platform().SearchEngine.ElasticsearchEngine = nil
		}()

		results, allPostHaveMembership, err := th.App.SearchPostsForUser(th.Context, searchTerm, th.BasicUser.Id, th.BasicTeam.Id, false, false, 0, page, perPage)

		assert.Nil(t, err)
		assert.Equal(t, []string{
			posts[6].Id,
			posts[5].Id,
			posts[4].Id,
			posts[3].Id,
			posts[2].Id,
			posts[1].Id,
			posts[0].Id,
		}, results.Order)
		assert.True(t, allPostHaveMembership)
		es.AssertExpectations(t)
	})

	t.Run("should return nothing if ElasticSearch fails on later pages", func(t *testing.T) {
		mainHelper.Parallel(t)
		th, _ := setup(t, true)

		page := 1

		es := &mocks.SearchEngineInterface{}
		es.On("SearchPosts", mock.Anything, mock.Anything, page, perPage).Return(nil, nil, &model.AppError{})
		es.On("GetName").Return("mock")
		es.On("Start").Return(nil).Maybe()
		es.On("IsActive").Return(true)
		es.On("IsHealthy").Return(true)
		es.On("IsSearchEnabled").Return(true)
		th.App.Srv().Platform().SearchEngine.ElasticsearchEngine = es
		defer func() {
			th.App.Srv().Platform().SearchEngine.ElasticsearchEngine = nil
		}()

		results, allPostHaveMembership, err := th.App.SearchPostsForUser(th.Context, searchTerm, th.BasicUser.Id, th.BasicTeam.Id, false, false, 0, page, perPage)

		assert.Nil(t, err)
		assert.Equal(t, []string{}, results.Order)
		assert.True(t, allPostHaveMembership)
		es.AssertExpectations(t)
	})

	t.Run("should return the same results if there is a tilde in the channel name", func(t *testing.T) {
		mainHelper.Parallel(t)
		th, _ := setup(t, false)

		page := 0

		searchQueryWithPrefix := fmt.Sprintf("in:~%s %s", th.BasicChannel.Name, searchTerm)

		resultsWithPrefix, _, err := th.App.SearchPostsForUser(th.Context, searchQueryWithPrefix, th.BasicUser.Id, th.BasicTeam.Id, false, false, 0, page, perPage)
		assert.Nil(t, err)
		assert.Greater(t, len(resultsWithPrefix.PostList.Posts), 0, "searching using a tilde in front of a channel should return results")
		searchQueryWithoutPrefix := fmt.Sprintf("in:%s %s", th.BasicChannel.Name, searchTerm)

		resultsWithoutPrefix, _, err := th.App.SearchPostsForUser(th.Context, searchQueryWithoutPrefix, th.BasicUser.Id, th.BasicTeam.Id, false, false, 0, page, perPage)
		assert.Nil(t, err)
		assert.Equal(t, len(resultsWithPrefix.Posts), len(resultsWithoutPrefix.Posts), "searching using a tilde in front of a channel should return the same number of results")
		for k, v := range resultsWithPrefix.Posts {
			assert.Equal(t, v, resultsWithoutPrefix.Posts[k], "post at %s was different", k)
		}
	})

	t.Run("should return the same results if there is an 'at' in the user", func(t *testing.T) {
		mainHelper.Parallel(t)
		th, _ := setup(t, false)

		page := 0

		searchQueryWithPrefix := fmt.Sprintf("from:@%s %s", th.BasicUser.Username, searchTerm)

		resultsWithPrefix, _, err := th.App.SearchPostsForUser(th.Context, searchQueryWithPrefix, th.BasicUser.Id, th.BasicTeam.Id, false, false, 0, page, perPage)
		assert.Nil(t, err)
		assert.Greater(t, len(resultsWithPrefix.PostList.Posts), 0, "searching using a 'at' symbol in front of a channel should return results")
		searchQueryWithoutPrefix := fmt.Sprintf("from:@%s %s", th.BasicUser.Username, searchTerm)

		resultsWithoutPrefix, _, err := th.App.SearchPostsForUser(th.Context, searchQueryWithoutPrefix, th.BasicUser.Id, th.BasicTeam.Id, false, false, 0, page, perPage)
		assert.Nil(t, err)
		assert.Equal(t, len(resultsWithPrefix.Posts), len(resultsWithoutPrefix.Posts), "searching using an 'at' symbol in front of a channel should return the same number of results")
		for k, v := range resultsWithPrefix.Posts {
			assert.Equal(t, v, resultsWithoutPrefix.Posts[k], "post at %s was different", k)
		}
	})
}

func TestCountMentionsFromPost(t *testing.T) {
	mainHelper.Parallel(t)
	t.Run("should not count posts without mentions", func(t *testing.T) {
		mainHelper.Parallel(t)
		th := Setup(t).InitBasic(t)

		user1 := th.BasicUser
		user2 := th.BasicUser2

		channel := th.CreateChannel(t, th.BasicTeam)
		th.AddUserToChannel(t, user2, channel)

		post1, _, err := th.App.CreatePost(th.Context, &model.Post{
			UserId:    user1.Id,
			ChannelId: channel.Id,
			Message:   "test",
		}, channel, model.CreatePostFlags{SetOnline: true})
		require.Nil(t, err)
		_, _, err = th.App.CreatePost(th.Context, &model.Post{
			UserId:    user1.Id,
			ChannelId: channel.Id,
			Message:   "test2",
		}, channel, model.CreatePostFlags{SetOnline: true})
		require.Nil(t, err)
		_, _, err = th.App.CreatePost(th.Context, &model.Post{
			UserId:    user1.Id,
			ChannelId: channel.Id,
			Message:   "test3",
		}, channel, model.CreatePostFlags{SetOnline: true})
		require.Nil(t, err)

		count, _, _, err := th.App.countMentionsFromPost(th.Context, user2, post1)

		assert.Nil(t, err)
		assert.Equal(t, 0, count)
	})

	t.Run("should count keyword mentions", func(t *testing.T) {
		mainHelper.Parallel(t)
		th := Setup(t).InitBasic(t)

		user1 := th.BasicUser
		user2 := th.BasicUser2

		channel := th.CreateChannel(t, th.BasicTeam)
		th.AddUserToChannel(t, user2, channel)

		user2.NotifyProps[model.MentionKeysNotifyProp] = "apple"

		post1, _, err := th.App.CreatePost(th.Context, &model.Post{
			UserId:    user1.Id,
			ChannelId: channel.Id,
			Message:   fmt.Sprintf("@%s", user2.Username),
		}, channel, model.CreatePostFlags{SetOnline: true})
		require.Nil(t, err)
		_, _, err = th.App.CreatePost(th.Context, &model.Post{
			UserId:    user1.Id,
			ChannelId: channel.Id,
			Message:   "test2",
		}, channel, model.CreatePostFlags{SetOnline: true})
		require.Nil(t, err)
		_, _, err = th.App.CreatePost(th.Context, &model.Post{
			UserId:    user1.Id,
			ChannelId: channel.Id,
			Message:   "apple",
		}, channel, model.CreatePostFlags{SetOnline: true})
		require.Nil(t, err)

		// post1 and post3 should mention the user

		count, _, _, err := th.App.countMentionsFromPost(th.Context, user2, post1)

		assert.Nil(t, err)
		assert.Equal(t, 2, count)
	})

	t.Run("should count channel-wide mentions when enabled", func(t *testing.T) {
		mainHelper.Parallel(t)
		th := Setup(t).InitBasic(t)

		user1 := th.BasicUser
		user2 := th.BasicUser2

		channel := th.CreateChannel(t, th.BasicTeam)
		th.AddUserToChannel(t, user2, channel)

		user2.NotifyProps[model.ChannelMentionsNotifyProp] = "true"

		post1, _, err := th.App.CreatePost(th.Context, &model.Post{
			UserId:    user1.Id,
			ChannelId: channel.Id,
			Message:   "test",
		}, channel, model.CreatePostFlags{SetOnline: true})
		require.Nil(t, err)
		_, _, err = th.App.CreatePost(th.Context, &model.Post{
			UserId:    user1.Id,
			ChannelId: channel.Id,
			Message:   "@channel",
		}, channel, model.CreatePostFlags{SetOnline: true})
		require.Nil(t, err)
		_, _, err = th.App.CreatePost(th.Context, &model.Post{
			UserId:    user1.Id,
			ChannelId: channel.Id,
			Message:   "@all",
		}, channel, model.CreatePostFlags{SetOnline: true})
		require.Nil(t, err)

		// post2 and post3 should mention the user

		count, _, _, err := th.App.countMentionsFromPost(th.Context, user2, post1)

		assert.Nil(t, err)
		assert.Equal(t, 2, count)
	})

	t.Run("should not count channel-wide mentions when disabled for user", func(t *testing.T) {
		mainHelper.Parallel(t)
		th := Setup(t).InitBasic(t)

		user1 := th.BasicUser
		user2 := th.BasicUser2

		channel := th.CreateChannel(t, th.BasicTeam)
		th.AddUserToChannel(t, user2, channel)

		user2.NotifyProps[model.ChannelMentionsNotifyProp] = "false"

		post1, _, err := th.App.CreatePost(th.Context, &model.Post{
			UserId:    user1.Id,
			ChannelId: channel.Id,
			Message:   "test",
		}, channel, model.CreatePostFlags{SetOnline: true})
		require.Nil(t, err)
		_, _, err = th.App.CreatePost(th.Context, &model.Post{
			UserId:    user1.Id,
			ChannelId: channel.Id,
			Message:   "@channel",
		}, channel, model.CreatePostFlags{SetOnline: true})
		require.Nil(t, err)
		_, _, err = th.App.CreatePost(th.Context, &model.Post{
			UserId:    user1.Id,
			ChannelId: channel.Id,
			Message:   "@all",
		}, channel, model.CreatePostFlags{SetOnline: true})
		require.Nil(t, err)

		count, _, _, err := th.App.countMentionsFromPost(th.Context, user2, post1)

		assert.Nil(t, err)
		assert.Equal(t, 0, count)
	})

	t.Run("should not count channel-wide mentions when disabled for channel", func(t *testing.T) {
		mainHelper.Parallel(t)
		th := Setup(t).InitBasic(t)

		user1 := th.BasicUser
		user2 := th.BasicUser2

		channel := th.CreateChannel(t, th.BasicTeam)
		th.AddUserToChannel(t, user2, channel)

		user2.NotifyProps[model.ChannelMentionsNotifyProp] = "true"

		_, err := th.App.UpdateChannelMemberNotifyProps(th.Context, map[string]string{
			model.IgnoreChannelMentionsNotifyProp: model.IgnoreChannelMentionsOn,
		}, channel.Id, user2.Id)
		require.Nil(t, err)

		post1, _, err := th.App.CreatePost(th.Context, &model.Post{
			UserId:    user1.Id,
			ChannelId: channel.Id,
			Message:   "test",
		}, channel, model.CreatePostFlags{SetOnline: true})
		require.Nil(t, err)
		_, _, err = th.App.CreatePost(th.Context, &model.Post{
			UserId:    user1.Id,
			ChannelId: channel.Id,
			Message:   "@channel",
		}, channel, model.CreatePostFlags{SetOnline: true})
		require.Nil(t, err)
		_, _, err = th.App.CreatePost(th.Context, &model.Post{
			UserId:    user1.Id,
			ChannelId: channel.Id,
			Message:   "@all",
		}, channel, model.CreatePostFlags{SetOnline: true})
		require.Nil(t, err)

		count, _, _, err := th.App.countMentionsFromPost(th.Context, user2, post1)

		assert.Nil(t, err)
		assert.Equal(t, 0, count)
	})

	t.Run("should count comment mentions when using COMMENTS_NOTIFY_ROOT", func(t *testing.T) {
		mainHelper.Parallel(t)
		th := Setup(t).InitBasic(t)

		user1 := th.BasicUser
		user2 := th.BasicUser2

		channel := th.CreateChannel(t, th.BasicTeam)
		th.AddUserToChannel(t, user2, channel)

		user2.NotifyProps[model.CommentsNotifyProp] = model.CommentsNotifyRoot

		post1, _, err := th.App.CreatePost(th.Context, &model.Post{
			UserId:    user2.Id,
			ChannelId: channel.Id,
			Message:   "test",
		}, channel, model.CreatePostFlags{SetOnline: true})
		require.Nil(t, err)
		_, _, err = th.App.CreatePost(th.Context, &model.Post{
			UserId:    user1.Id,
			ChannelId: channel.Id,
			RootId:    post1.Id,
			Message:   "test2",
		}, channel, model.CreatePostFlags{SetOnline: true})
		require.Nil(t, err)
		post3, _, err := th.App.CreatePost(th.Context, &model.Post{
			UserId:    user1.Id,
			ChannelId: channel.Id,
			Message:   "test3",
		}, channel, model.CreatePostFlags{SetOnline: true})
		require.Nil(t, err)
		_, _, err = th.App.CreatePost(th.Context, &model.Post{
			UserId:    user2.Id,
			ChannelId: channel.Id,
			RootId:    post3.Id,
			Message:   "test4",
		}, channel, model.CreatePostFlags{SetOnline: true})
		require.Nil(t, err)
		_, _, err = th.App.CreatePost(th.Context, &model.Post{
			UserId:    user1.Id,
			ChannelId: channel.Id,
			RootId:    post3.Id,
			Message:   "test5",
		}, channel, model.CreatePostFlags{SetOnline: true})
		require.Nil(t, err)

		// post2 should mention the user

		count, _, _, err := th.App.countMentionsFromPost(th.Context, user2, post1)

		assert.Nil(t, err)
		assert.Equal(t, 1, count)
	})

	t.Run("should count comment mentions when using COMMENTS_NOTIFY_ANY", func(t *testing.T) {
		mainHelper.Parallel(t)
		th := Setup(t).InitBasic(t)

		user1 := th.BasicUser
		user2 := th.BasicUser2

		channel := th.CreateChannel(t, th.BasicTeam)
		th.AddUserToChannel(t, user2, channel)

		user2.NotifyProps[model.CommentsNotifyProp] = model.CommentsNotifyAny

		post1, _, err := th.App.CreatePost(th.Context, &model.Post{
			UserId:    user2.Id,
			ChannelId: channel.Id,
			Message:   "test",
		}, channel, model.CreatePostFlags{SetOnline: true})
		require.Nil(t, err)
		_, _, err = th.App.CreatePost(th.Context, &model.Post{
			UserId:    user1.Id,
			ChannelId: channel.Id,
			RootId:    post1.Id,
			Message:   "test2",
		}, channel, model.CreatePostFlags{SetOnline: true})
		require.Nil(t, err)
		post3, _, err := th.App.CreatePost(th.Context, &model.Post{
			UserId:    user1.Id,
			ChannelId: channel.Id,
			Message:   "test3",
		}, channel, model.CreatePostFlags{SetOnline: true})
		require.Nil(t, err)
		_, _, err = th.App.CreatePost(th.Context, &model.Post{
			UserId:    user2.Id,
			ChannelId: channel.Id,
			RootId:    post3.Id,
			Message:   "test4",
		}, channel, model.CreatePostFlags{SetOnline: true})
		require.Nil(t, err)
		_, _, err = th.App.CreatePost(th.Context, &model.Post{
			UserId:    user1.Id,
			ChannelId: channel.Id,
			RootId:    post3.Id,
			Message:   "test5",
		}, channel, model.CreatePostFlags{SetOnline: true})
		require.Nil(t, err)

		// post2 and post5 should mention the user

		count, _, _, err := th.App.countMentionsFromPost(th.Context, user2, post1)

		assert.Nil(t, err)
		assert.Equal(t, 2, count)
	})

	t.Run("should count mentions caused by being added to the channel", func(t *testing.T) {
		mainHelper.Parallel(t)
		th := Setup(t).InitBasic(t)

		user1 := th.BasicUser
		user2 := th.BasicUser2

		channel := th.CreateChannel(t, th.BasicTeam)
		th.AddUserToChannel(t, user2, channel)

		post1, _, err := th.App.CreatePost(th.Context, &model.Post{
			UserId:    user1.Id,
			ChannelId: channel.Id,
			Message:   "test",
			Type:      model.PostTypeAddToChannel,
			Props: map[string]any{
				model.PostPropsAddedUserId: model.NewId(),
			},
		}, channel, model.CreatePostFlags{SetOnline: true})
		require.Nil(t, err)
		_, _, err = th.App.CreatePost(th.Context, &model.Post{
			UserId:    user1.Id,
			ChannelId: channel.Id,
			Message:   "test2",
			Type:      model.PostTypeAddToChannel,
			Props: map[string]any{
				model.PostPropsAddedUserId: user2.Id,
			},
		}, channel, model.CreatePostFlags{SetOnline: true})
		require.Nil(t, err)
		_, _, err = th.App.CreatePost(th.Context, &model.Post{
			UserId:    user1.Id,
			ChannelId: channel.Id,
			Message:   "test3",
			Type:      model.PostTypeAddToChannel,
			Props: map[string]any{
				model.PostPropsAddedUserId: user2.Id,
			},
		}, channel, model.CreatePostFlags{SetOnline: true})
		require.Nil(t, err)

		// should be mentioned by post2 and post3

		count, _, _, err := th.App.countMentionsFromPost(th.Context, user2, post1)

		assert.Nil(t, err)
		assert.Equal(t, 2, count)
	})

	t.Run("should return the number of posts made by the other user for a direct channel", func(t *testing.T) {
		mainHelper.Parallel(t)
		th := Setup(t).InitBasic(t)

		user1 := th.BasicUser
		user2 := th.BasicUser2

		channel, err := th.App.createDirectChannel(th.Context, user1.Id, user2.Id)
		require.Nil(t, err)

		post1, _, err := th.App.CreatePost(th.Context, &model.Post{
			UserId:    user1.Id,
			ChannelId: channel.Id,
			Message:   "test",
		}, channel, model.CreatePostFlags{SetOnline: true})
		require.Nil(t, err)

		_, _, err = th.App.CreatePost(th.Context, &model.Post{
			UserId:    user1.Id,
			ChannelId: channel.Id,
			Message:   "test2",
		}, channel, model.CreatePostFlags{SetOnline: true})
		require.Nil(t, err)

		count, _, _, err := th.App.countMentionsFromPost(th.Context, user2, post1)

		assert.Nil(t, err)
		assert.Equal(t, 2, count)

		count, _, _, err = th.App.countMentionsFromPost(th.Context, user1, post1)

		assert.Nil(t, err)
		assert.Equal(t, 0, count)
	})

	t.Run("should return the number of posts made by the other user for a group message", func(t *testing.T) {
		mainHelper.Parallel(t)
		th := Setup(t).InitBasic(t)

		user1 := th.BasicUser
		user2 := th.BasicUser2
		user3 := th.SystemAdminUser

		channel, err := th.App.createGroupChannel(th.Context, []string{user1.Id, user2.Id, user3.Id}, user1.Id)
		require.Nil(t, err)

		post1, _, err := th.App.CreatePost(th.Context, &model.Post{
			UserId:    user1.Id,
			ChannelId: channel.Id,
			Message:   "test",
		}, channel, model.CreatePostFlags{SetOnline: true})
		require.Nil(t, err)

		_, _, err = th.App.CreatePost(th.Context, &model.Post{
			UserId:    user1.Id,
			ChannelId: channel.Id,
			Message:   "test2",
		}, channel, model.CreatePostFlags{SetOnline: true})
		require.Nil(t, err)

		_, _, err = th.App.CreatePost(th.Context, &model.Post{
			UserId:    user3.Id,
			ChannelId: channel.Id,
			Message:   "test3",
		}, channel, model.CreatePostFlags{SetOnline: true})
		require.Nil(t, err)

		count, _, _, err := th.App.countMentionsFromPost(th.Context, user2, post1)

		assert.Nil(t, err)
		assert.Equal(t, 3, count)

		count, _, _, err = th.App.countMentionsFromPost(th.Context, user1, post1)

		assert.Nil(t, err)
		assert.Equal(t, 1, count)
	})

	t.Run("should not count mentions from the before the given post", func(t *testing.T) {
		mainHelper.Parallel(t)
		th := Setup(t).InitBasic(t)

		user1 := th.BasicUser
		user2 := th.BasicUser2

		channel := th.CreateChannel(t, th.BasicTeam)
		th.AddUserToChannel(t, user2, channel)

		_, _, err := th.App.CreatePost(th.Context, &model.Post{
			UserId:    user1.Id,
			ChannelId: channel.Id,
			Message:   fmt.Sprintf("@%s", user2.Username),
		}, channel, model.CreatePostFlags{SetOnline: true})
		require.Nil(t, err)
		post2, _, err := th.App.CreatePost(th.Context, &model.Post{
			UserId:    user1.Id,
			ChannelId: channel.Id,
			Message:   "test2",
		}, channel, model.CreatePostFlags{SetOnline: true})
		require.Nil(t, err)
		_, _, err = th.App.CreatePost(th.Context, &model.Post{
			UserId:    user1.Id,
			ChannelId: channel.Id,
			Message:   fmt.Sprintf("@%s", user2.Username),
		}, channel, model.CreatePostFlags{SetOnline: true})
		require.Nil(t, err)

		// post1 and post3 should mention the user, but we only count post3

		count, _, _, err := th.App.countMentionsFromPost(th.Context, user2, post2)

		assert.Nil(t, err)
		assert.Equal(t, 1, count)
	})

	t.Run("should not count mentions from the user's own posts", func(t *testing.T) {
		mainHelper.Parallel(t)
		th := Setup(t).InitBasic(t)

		user1 := th.BasicUser
		user2 := th.BasicUser2

		channel := th.CreateChannel(t, th.BasicTeam)
		th.AddUserToChannel(t, user2, channel)

		post1, _, err := th.App.CreatePost(th.Context, &model.Post{
			UserId:    user1.Id,
			ChannelId: channel.Id,
			Message:   fmt.Sprintf("@%s", user2.Username),
		}, channel, model.CreatePostFlags{SetOnline: true})
		require.Nil(t, err)
		_, _, err = th.App.CreatePost(th.Context, &model.Post{
			UserId:    user2.Id,
			ChannelId: channel.Id,
			Message:   fmt.Sprintf("@%s", user2.Username),
		}, channel, model.CreatePostFlags{SetOnline: true})
		require.Nil(t, err)

		// post2 should mention the user

		count, _, _, err := th.App.countMentionsFromPost(th.Context, user2, post1)

		assert.Nil(t, err)
		assert.Equal(t, 1, count)
	})

	t.Run("should include comments made before the given post when counting comment mentions", func(t *testing.T) {
		mainHelper.Parallel(t)
		th := Setup(t).InitBasic(t)

		user1 := th.BasicUser
		user2 := th.BasicUser2

		channel := th.CreateChannel(t, th.BasicTeam)
		th.AddUserToChannel(t, user2, channel)

		user2.NotifyProps[model.CommentsNotifyProp] = model.CommentsNotifyAny

		post1, _, err := th.App.CreatePost(th.Context, &model.Post{
			UserId:    user1.Id,
			ChannelId: channel.Id,
			Message:   "test1",
		}, channel, model.CreatePostFlags{SetOnline: true})
		require.Nil(t, err)
		_, _, err = th.App.CreatePost(th.Context, &model.Post{
			UserId:    user2.Id,
			ChannelId: channel.Id,
			RootId:    post1.Id,
			Message:   "test2",
		}, channel, model.CreatePostFlags{SetOnline: true})
		require.Nil(t, err)
		post3, _, err := th.App.CreatePost(th.Context, &model.Post{
			UserId:    user1.Id,
			ChannelId: channel.Id,
			Message:   "test3",
		}, channel, model.CreatePostFlags{SetOnline: true})
		require.Nil(t, err)
		_, _, err = th.App.CreatePost(th.Context, &model.Post{
			UserId:    user1.Id,
			ChannelId: channel.Id,
			RootId:    post1.Id,
			Message:   "test4",
		}, channel, model.CreatePostFlags{SetOnline: true})
		require.Nil(t, err)

		// post4 should mention the user

		count, _, _, err := th.App.countMentionsFromPost(th.Context, user2, post3)

		assert.Nil(t, err)
		assert.Equal(t, 1, count)
	})

	t.Run("should not include comments made before the given post when rootPost is inaccessible", func(t *testing.T) {
		mainHelper.Parallel(t)
		th := Setup(t).InitBasic(t)

		// Create an Entry license with post history limits
		license := model.NewTestLicenseSKU(model.LicenseShortSkuMattermostEntry)
		license.Limits = &model.LicenseLimits{
			PostHistory: 10000, // Set some post history limit to enable filtering
		}
		th.App.Srv().SetLicense(license)

		user1 := th.BasicUser
		user2 := th.BasicUser2

		channel := th.CreateChannel(t, th.BasicTeam)
		th.AddUserToChannel(t, user2, channel)

		user2.NotifyProps[model.CommentsNotifyProp] = model.CommentsNotifyAny

		post1, _, err := th.App.CreatePost(th.Context, &model.Post{
			UserId:    user1.Id,
			ChannelId: channel.Id,
			Message:   "test1",
		}, channel, model.CreatePostFlags{SetOnline: true})
		require.Nil(t, err)
		_, _, err = th.App.CreatePost(th.Context, &model.Post{
			UserId:    user2.Id,
			ChannelId: channel.Id,
			RootId:    post1.Id,
			Message:   "test2",
		}, channel, model.CreatePostFlags{SetOnline: true})
		require.Nil(t, err)

		time.Sleep(time.Millisecond * 2)

		post3, _, err := th.App.CreatePost(th.Context, &model.Post{
			UserId:    user1.Id,
			ChannelId: channel.Id,
			Message:   "test3",
		}, channel, model.CreatePostFlags{SetOnline: true})
		require.Nil(t, err)
		_, _, err = th.App.CreatePost(th.Context, &model.Post{
			UserId:    user1.Id,
			ChannelId: channel.Id,
			RootId:    post1.Id,
			Message:   "test4",
		}, channel, model.CreatePostFlags{SetOnline: true})
		require.Nil(t, err)

		// Make posts created before post3 inaccessible
		e := th.App.Srv().Store().System().SaveOrUpdate(&model.System{
			Name:  model.SystemLastAccessiblePostTime,
			Value: strconv.FormatInt(post3.CreateAt, 10),
		})
		require.NoError(t, e)

		// post4 should mention the user, but since post2 is inaccessible due to the cloud plan's limit,
		// post4 does not notify the user.

		count, _, _, err := th.App.countMentionsFromPost(th.Context, user2, post3)

		assert.Nil(t, err)
		assert.Zero(t, count)
	})

	t.Run("should count mentions from the user's webhook posts", func(t *testing.T) {
		mainHelper.Parallel(t)
		th := Setup(t).InitBasic(t)

		user1 := th.BasicUser
		user2 := th.BasicUser2

		channel := th.CreateChannel(t, th.BasicTeam)
		th.AddUserToChannel(t, user2, channel)

		post1, _, err := th.App.CreatePost(th.Context, &model.Post{
			UserId:    user1.Id,
			ChannelId: channel.Id,
			Message:   "test1",
		}, channel, model.CreatePostFlags{SetOnline: true})
		require.Nil(t, err)
		_, _, err = th.App.CreatePost(th.Context, &model.Post{
			UserId:    user2.Id,
			ChannelId: channel.Id,
			Message:   fmt.Sprintf("@%s", user2.Username),
		}, channel, model.CreatePostFlags{SetOnline: true})
		require.Nil(t, err)
		// from_webhook is now server-set via FromIncomingWebhook flag, not client-supplied Props.
		_, _, err = th.App.CreatePost(th.Context, &model.Post{
			UserId:    user2.Id,
			ChannelId: channel.Id,
			Message:   fmt.Sprintf("@%s", user2.Username),
		}, channel, model.CreatePostFlags{SetOnline: true, FromIncomingWebhook: true})
		require.Nil(t, err)

		// post3 should mention the user

		count, _, _, err := th.App.countMentionsFromPost(th.Context, user2, post1)

		assert.Nil(t, err)
		assert.Equal(t, 1, count)
	})

	t.Run("should count multiple pages of mentions", func(t *testing.T) {
		mainHelper.Parallel(t)
		th := Setup(t).InitBasic(t)

		user1 := th.BasicUser
		user2 := th.BasicUser2

		channel := th.CreateChannel(t, th.BasicTeam)
		th.AddUserToChannel(t, user2, channel)

		numPosts := 215

		post1, _, err := th.App.CreatePost(th.Context, &model.Post{
			UserId:    user1.Id,
			ChannelId: channel.Id,
			Message:   fmt.Sprintf("@%s", user2.Username),
		}, channel, model.CreatePostFlags{SetOnline: true})
		require.Nil(t, err)

		for range numPosts - 1 {
			_, _, err = th.App.CreatePost(th.Context, &model.Post{
				UserId:    user1.Id,
				ChannelId: channel.Id,
				Message:   fmt.Sprintf("@%s", user2.Username),
			}, channel, model.CreatePostFlags{SetOnline: true})
			require.Nil(t, err)
		}

		// Every post should mention the user

		count, _, _, err := th.App.countMentionsFromPost(th.Context, user2, post1)

		assert.Nil(t, err)
		assert.Equal(t, numPosts, count)
	})

	t.Run("should count urgent mentions", func(t *testing.T) {
		mainHelper.Parallel(t)
		th := Setup(t).InitBasic(t)

		th.App.UpdateConfig(func(cfg *model.Config) {
			*cfg.ServiceSettings.PostPriority = true
		})

		user1 := th.BasicUser
		user2 := th.BasicUser2

		channel := th.CreateChannel(t, th.BasicTeam)
		th.AddUserToChannel(t, user2, channel)

		user2.NotifyProps[model.MentionKeysNotifyProp] = "apple"

		post1, _, err := th.App.CreatePost(th.Context, &model.Post{
			UserId:    user1.Id,
			ChannelId: channel.Id,
			Message:   fmt.Sprintf("@%s", user2.Username),
			Metadata: &model.PostMetadata{
				Priority: &model.PostPriority{
					Priority: model.NewPointer(model.PostPriorityUrgent),
				},
			},
		}, channel, model.CreatePostFlags{SetOnline: true})
		require.Nil(t, err)

		_, _, err = th.App.CreatePost(th.Context, &model.Post{
			UserId:    user1.Id,
			ChannelId: channel.Id,
			Message:   fmt.Sprintf("@%s", user2.Username),
		}, channel, model.CreatePostFlags{SetOnline: true})
		require.Nil(t, err)

		_, _, err = th.App.CreatePost(th.Context, &model.Post{
			UserId:    user1.Id,
			ChannelId: channel.Id,
			Message:   "apple",
			Metadata: &model.PostMetadata{
				Priority: &model.PostPriority{
					Priority: model.NewPointer(model.PostPriorityUrgent),
				},
			},
		}, channel, model.CreatePostFlags{SetOnline: true})
		require.Nil(t, err)

		// all posts mention the user but only post1, post3 are urgent

		_, _, count, err := th.App.countMentionsFromPost(th.Context, user2, post1)

		assert.Nil(t, err)
		assert.Equal(t, 2, count)
	})
}

func TestFillInPostProps(t *testing.T) {
	mainHelper.Parallel(t)
	t.Run("should not add disable group highlight to post props for user with group mention permissions", func(t *testing.T) {
		mainHelper.Parallel(t)
		th := Setup(t).InitBasic(t)

		th.App.Srv().SetLicense(model.NewTestLicense("ldap"))

		user1 := th.BasicUser

		channel := th.CreateChannel(t, th.BasicTeam)

		post1, _, err := th.App.CreatePost(th.Context, &model.Post{
			UserId:    user1.Id,
			ChannelId: channel.Id,
			Message:   "test123123 @group1 @group2 blah blah blah",
		}, channel, model.CreatePostFlags{SetOnline: true})
		require.Nil(t, err)

		err = th.App.FillInPostProps(th.Context, post1, channel)

		assert.Nil(t, err)
		assert.Equal(t, post1.Props, model.StringInterface{})
	})

	t.Run("should not add disable group highlight to post props for app without license", func(t *testing.T) {
		mainHelper.Parallel(t)
		th := Setup(t).InitBasic(t)

		id := model.NewId()
		guest := &model.User{
			Email:         model.NewTestEmail(),
			Username:      "un_" + id,
			Nickname:      "nn_" + id,
			Password:      model.NewTestPassword(),
			EmailVerified: true,
		}
		guest, err := th.App.CreateGuest(th.Context, guest)
		require.Nil(t, err)
		th.LinkUserToTeam(t, guest, th.BasicTeam)

		channel := th.CreateChannel(t, th.BasicTeam)
		th.AddUserToChannel(t, guest, channel)

		post1, _, err := th.App.CreatePost(th.Context, &model.Post{
			UserId:    guest.Id,
			ChannelId: channel.Id,
			Message:   "test123123 @group1 @group2 blah blah blah",
		}, channel, model.CreatePostFlags{SetOnline: true})
		require.Nil(t, err)

		err = th.App.FillInPostProps(th.Context, post1, channel)

		assert.Nil(t, err)
		assert.Equal(t, post1.Props, model.StringInterface{})
	})

	t.Run("should add disable group highlight to post props for guest user", func(t *testing.T) {
		mainHelper.Parallel(t)
		th := Setup(t).InitBasic(t)

		th.App.Srv().SetLicense(model.NewTestLicense("ldap"))

		id := model.NewId()
		guest := &model.User{
			Email:         model.NewTestEmail(),
			Username:      "un_" + id,
			Nickname:      "nn_" + id,
			Password:      model.NewTestPassword(),
			EmailVerified: true,
		}
		guest, err := th.App.CreateGuest(th.Context, guest)
		require.Nil(t, err)
		th.LinkUserToTeam(t, guest, th.BasicTeam)

		channel := th.CreateChannel(t, th.BasicTeam)
		th.AddUserToChannel(t, guest, channel)

		post1, _, err := th.App.CreatePost(th.Context, &model.Post{
			UserId:    guest.Id,
			ChannelId: channel.Id,
			Message:   "test123123 @group1 @group2 blah blah blah",
		}, channel, model.CreatePostFlags{SetOnline: true})
		require.Nil(t, err)

		err = th.App.FillInPostProps(th.Context, post1, channel)

		assert.Nil(t, err)
		assert.Equal(t, post1.Props, model.StringInterface{"disable_group_highlight": true})
	})

	t.Run("should set AI-generated username when user ID is post creator", func(t *testing.T) {
		mainHelper.Parallel(t)
		th := Setup(t).InitBasic(t)

		user1 := th.BasicUser
		channel := th.CreateChannel(t, th.BasicTeam)

		post1 := &model.Post{
			UserId:    user1.Id,
			ChannelId: channel.Id,
			Message:   "test post",
		}
		post1.AddProp(model.PostPropsAIGeneratedByUserID, user1.Id)

		err := th.App.FillInPostProps(th.Context, post1, channel)

		assert.Nil(t, err)
		assert.Equal(t, user1.Id, post1.GetProp(model.PostPropsAIGeneratedByUserID))
		assert.Equal(t, user1.Username, post1.GetProp(model.PostPropsAIGeneratedByUsername))
	})

	t.Run("should set AI-generated username when user ID is a bot", func(t *testing.T) {
		mainHelper.Parallel(t)
		th := Setup(t).InitBasic(t)

		user1 := th.BasicUser
		channel := th.CreateChannel(t, th.BasicTeam)

		// Create a bot
		bot, appErr := th.App.CreateBot(th.Context, &model.Bot{
			Username:    "testbot",
			Description: "test bot",
			OwnerId:     user1.Id,
		})
		require.Nil(t, appErr)

		post1 := &model.Post{
			UserId:    user1.Id,
			ChannelId: channel.Id,
			Message:   "test post generated by bot",
		}
		post1.AddProp(model.PostPropsAIGeneratedByUserID, bot.UserId)

		err := th.App.FillInPostProps(th.Context, post1, channel)

		assert.Nil(t, err)
		assert.Equal(t, bot.UserId, post1.GetProp(model.PostPropsAIGeneratedByUserID))
		assert.Equal(t, bot.Username, post1.GetProp(model.PostPropsAIGeneratedByUsername))
	})

	t.Run("should return error when user ID is a different non-bot user", func(t *testing.T) {
		mainHelper.Parallel(t)
		th := Setup(t).InitBasic(t)

		user1 := th.BasicUser
		user2 := th.BasicUser2
		channel := th.CreateChannel(t, th.BasicTeam)

		post1 := &model.Post{
			UserId:    user1.Id,
			ChannelId: channel.Id,
			Message:   "test post",
		}
		// Try to set AI-generated user ID to a different user (not post creator, not bot)
		post1.AddProp(model.PostPropsAIGeneratedByUserID, user2.Id)

		err := th.App.FillInPostProps(th.Context, post1, channel)

		// Should return an error since user2 is neither the post creator nor a bot
		assert.NotNil(t, err)
		assert.Equal(t, "FillInPostProps", err.Where)
		assert.Equal(t, http.StatusBadRequest, err.StatusCode)
	})

	t.Run("should remove AI-generated prop when user ID does not exist", func(t *testing.T) {
		mainHelper.Parallel(t)
		th := Setup(t).InitBasic(t)

		user1 := th.BasicUser
		channel := th.CreateChannel(t, th.BasicTeam)

		post1 := &model.Post{
			UserId:    user1.Id,
			ChannelId: channel.Id,
			Message:   "test post",
		}
		// Set AI-generated user ID to a non-existent user
		post1.AddProp(model.PostPropsAIGeneratedByUserID, model.NewId())

		err := th.App.FillInPostProps(th.Context, post1, channel)

		assert.Nil(t, err)
		// The property should be removed since the user doesn't exist
		assert.Nil(t, post1.GetProp(model.PostPropsAIGeneratedByUserID))
		assert.Nil(t, post1.GetProp(model.PostPropsAIGeneratedByUsername))
	})

	t.Run("should not populate channel mentions for channels in teams where the user is not a member", func(t *testing.T) {
		mainHelper.Parallel(t)
		th := Setup(t).InitBasic(t)

		user1 := th.BasicUser
		user2 := th.BasicUser2

		team2 := th.CreateTeam(t)
		th.LinkUserToTeam(t, user2, team2)

		// Create a channel in team2 which user1 is not a member of
		channel2, err := th.App.CreateChannel(th.Context, &model.Channel{
			DisplayName: "Channel in Team 2",
			Name:        "channel-in-team-2",
			Type:        model.ChannelTypeOpen,
			TeamId:      team2.Id,
			CreatorId:   user2.Id,
		}, false)
		require.Nil(t, err)

		dmChannelBetweenUser1AndUser2 := th.CreateDmChannel(t, user2)

		th.Context.Session().UserId = user1.Id

		post, _, err := th.App.CreatePost(th.Context, &model.Post{
			UserId:    user1.Id,
			ChannelId: dmChannelBetweenUser1AndUser2.Id,
			Message:   "Testing out i should not be able to mention channel2 from team2? ~" + channel2.Name,
		}, dmChannelBetweenUser1AndUser2, model.CreatePostFlags{SetOnline: true})
		require.Nil(t, err)

		err = th.App.FillInPostProps(th.Context, post, dmChannelBetweenUser1AndUser2)
		require.Nil(t, err)

		mentions := post.GetProp(model.PostPropsChannelMentions)
		require.Nil(t, mentions)
	})

	t.Run("should populate channel mentions for channels in teams where the user is a member", func(t *testing.T) {
		mainHelper.Parallel(t)
		th := Setup(t).InitBasic(t)

		user1 := th.BasicUser
		user2 := th.BasicUser2

		channel := th.CreateChannel(t, th.BasicTeam)

		dmChannel := th.CreateDmChannel(t, user2)

		th.Context.Session().UserId = user1.Id

		post, _, err := th.App.CreatePost(th.Context, &model.Post{
			UserId:    user1.Id,
			ChannelId: dmChannel.Id,
			Message:   "Check out ~" + channel.Name,
		}, dmChannel, model.CreatePostFlags{SetOnline: true})
		require.Nil(t, err)

		mentions := post.GetProp(model.PostPropsChannelMentions)
		require.NotNil(t, mentions)

		mentionsMap, ok := mentions.(map[string]any)
		require.True(t, ok)
		require.Contains(t, mentionsMap, channel.Name)
	})
}

func TestThreadMembership(t *testing.T) {
	mainHelper.Parallel(t)
	t.Run("should update memberships for conversation participants", func(t *testing.T) {
		mainHelper.Parallel(t)
		th := Setup(t).InitBasic(t)

		th.App.UpdateConfig(func(cfg *model.Config) {
			*cfg.ServiceSettings.ThreadAutoFollow = true
			*cfg.ServiceSettings.CollapsedThreads = model.CollapsedThreadsDefaultOn
		})

		user1 := th.BasicUser
		user2 := th.BasicUser2

		channel := th.CreateChannel(t, th.BasicTeam)
		th.AddUserToChannel(t, user2, channel)

		postRoot, _, err := th.App.CreatePost(th.Context, &model.Post{
			UserId:    user1.Id,
			ChannelId: channel.Id,
			Message:   "root post",
		}, channel, model.CreatePostFlags{SetOnline: true})
		require.Nil(t, err)

		_, _, err = th.App.CreatePost(th.Context, &model.Post{
			UserId:    user1.Id,
			ChannelId: channel.Id,
			RootId:    postRoot.Id,
			Message:   fmt.Sprintf("@%s", user2.Username),
		}, channel, model.CreatePostFlags{SetOnline: true})
		require.Nil(t, err)

		// first user should now be part of the thread since they replied to a post
		memberships, err2 := th.App.GetThreadMembershipsForUser(user1.Id, th.BasicTeam.Id)
		require.NoError(t, err2)
		require.Len(t, memberships, 1)
		// second user should also be part of a thread since they were mentioned
		memberships, err2 = th.App.GetThreadMembershipsForUser(user2.Id, th.BasicTeam.Id)
		require.NoError(t, err2)
		require.Len(t, memberships, 1)

		post2, _, err := th.App.CreatePost(th.Context, &model.Post{
			UserId:    user2.Id,
			ChannelId: channel.Id,
			Message:   "second post",
		}, channel, model.CreatePostFlags{SetOnline: true})
		require.Nil(t, err)

		_, _, err = th.App.CreatePost(th.Context, &model.Post{
			UserId:    user2.Id,
			ChannelId: channel.Id,
			RootId:    post2.Id,
			Message:   fmt.Sprintf("@%s", user1.Username),
		}, channel, model.CreatePostFlags{SetOnline: true})
		require.Nil(t, err)

		// first user should now be part of two threads
		memberships, err2 = th.App.GetThreadMembershipsForUser(user1.Id, th.BasicTeam.Id)
		require.NoError(t, err2)
		require.Len(t, memberships, 2)
	})
}

func TestReplyMarksThreadAsReadForAuthor(t *testing.T) {
	mainHelper.Parallel(t)
	th := Setup(t).InitBasic(t)

	th.App.UpdateConfig(func(cfg *model.Config) {
		*cfg.ServiceSettings.ThreadAutoFollow = true
		*cfg.ServiceSettings.CollapsedThreads = model.CollapsedThreadsDefaultOn
	})

	user := th.BasicUser
	other := th.BasicUser2
	channel := th.BasicChannel
	th.AddUserToChannel(t, other, channel)

	createPost := func(post *model.Post) *model.Post {
		t.Helper()
		created, _, appErr := th.App.CreatePost(th.Context, post, channel, model.CreatePostFlags{SetOnline: true})
		require.Nil(t, appErr)
		return created
	}

	getThread := func(userID, rootID string) *model.ThreadResponse {
		t.Helper()
		membership, appErr := th.App.GetThreadMembershipForUser(userID, rootID)
		require.Nil(t, appErr)
		thread, appErr := th.App.GetThreadForUser(th.Context, membership, false)
		require.Nil(t, appErr)
		return thread
	}

	createRoot := func(message string) *model.Post {
		return createPost(&model.Post{ChannelId: channel.Id, UserId: other.Id, Message: message})
	}

	createReply := func(rootID, userID, message string) *model.Post {
		return createPost(&model.Post{ChannelId: channel.Id, UserId: userID, RootId: rootID, Message: message})
	}

	assertOwnReplyRead := func(t *testing.T, userID, rootID string, reply *model.Post) {
		t.Helper()
		thread := getThread(userID, rootID)
		require.Zero(t, thread.UnreadReplies)
		require.Zero(t, thread.UnreadMentions)
		require.GreaterOrEqual(t, thread.LastViewedAt, reply.CreateAt)
	}

	t.Run("should mark the author's own reply as read", func(t *testing.T) {
		root := createRoot("root")
		createReply(root.Id, other.Id, "reply from another user")
		reply := createReply(root.Id, user.Id, "own reply")
		assertOwnReplyRead(t, user.Id, root.Id, reply)
	})

	t.Run("should mark the author's own reply as read when CRT is disabled for them", func(t *testing.T) {
		err := th.App.Srv().Store().Preference().Save(model.Preferences{{
			UserId:   user.Id,
			Category: model.PreferenceCategoryDisplaySettings,
			Name:     model.PreferenceNameCollapsedThreadsEnabled,
			Value:    "off",
		}})
		require.NoError(t, err)
		defer func() {
			delErr := th.App.Srv().Store().Preference().Delete(user.Id, model.PreferenceCategoryDisplaySettings, model.PreferenceNameCollapsedThreadsEnabled)
			require.NoError(t, delErr)
		}()

		root := createRoot("root with CRT disabled")
		createReply(root.Id, other.Id, "reply from another user")
		reply := createReply(root.Id, user.Id, "own reply")
		assertOwnReplyRead(t, user.Id, root.Id, reply)

		// Replying marks the thread as read for the author only.
		require.EqualValues(t, 1, getThread(other.Id, root.Id).UnreadReplies)
	})

	t.Run("should mark a silenced reply as read for the author", func(t *testing.T) {
		bot := th.CreateBot(t)
		botUser, appErr := th.App.GetUser(th.Context, bot.UserId)
		require.Nil(t, appErr)
		th.LinkUserToTeam(t, botUser, th.BasicTeam)
		_, appErr = th.App.AddUserToChannel(th.Context, botUser, channel, false)
		require.Nil(t, appErr)

		root := createRoot("root with a silenced reply")
		reply, _, appErr := th.App.CreatePost(th.Context, &model.Post{
			ChannelId: channel.Id,
			UserId:    bot.UserId,
			RootId:    root.Id,
			Message:   "silenced own reply",
		}, channel, model.CreatePostFlags{SilentNotification: true})
		require.Nil(t, appErr)
		require.True(t, reply.HasSilentNotification())
		assertOwnReplyRead(t, bot.UserId, root.Id, reply)
	})

	t.Run("should not mark the thread as read for a plugin reply made as the user", func(t *testing.T) {
		root := createRoot("root with a plugin reply")
		createReply(root.Id, other.Id, "@"+user.Username+" please take a look")

		before := getThread(user.Id, root.Id)
		require.EqualValues(t, 1, before.UnreadMentions)

		reply, _, appErr := th.App.CreatePost(th.Context, &model.Post{
			ChannelId: channel.Id,
			UserId:    user.Id,
			RootId:    root.Id,
			Message:   "plugin reply",
		}, channel, model.CreatePostFlags{SilentNotification: true, FromPlugin: true})
		require.Nil(t, appErr)
		require.Equal(t, "true", reply.GetProp(model.PostPropsFromPlugin))

		after := getThread(user.Id, root.Id)
		require.Equal(t, before.LastViewedAt, after.LastViewedAt, "a plugin posting as the user must not advance LastViewed")
		require.EqualValues(t, 1, after.UnreadMentions, "a plugin posting as the user must not clear unread mentions")
	})

	t.Run("should report mention deltas for a webhook reply based on the actual increment", func(t *testing.T) {
		root := createRoot("root with webhook replies")
		createReply(root.Id, other.Id, "@"+user.Username+" please take a look")

		before := getThread(user.Id, root.Id)
		require.EqualValues(t, 1, before.UnreadMentions)

		messages, closeWS := connectFakeWebSocket(t, th, user.Id, "", []model.WebsocketEventType{model.WebsocketEventThreadUpdated})
		defer closeWS()

		nextThreadUpdated := func() *model.WebSocketEvent {
			t.Helper()
			for {
				select {
				case ev := <-messages:
					if threadData, ok := ev.GetData()["thread"].(string); ok {
						thread := &model.ThreadResponse{}
						if json.Unmarshal([]byte(threadData), thread) == nil && thread.Post.Id == root.Id {
							return ev
						}
					}
				case <-time.After(2 * time.Second):
					return nil
				}
			}
		}

		// Channel mentions enabled (default): the webhook reply increments
		// the owner's membership, so previous is current minus one.
		_, _, appErr := th.App.CreatePost(th.Context, &model.Post{
			ChannelId: channel.Id,
			UserId:    user.Id,
			RootId:    root.Id,
			Message:   "@channel webhook reply",
		}, channel, model.CreatePostFlags{FromIncomingWebhook: true})
		require.Nil(t, appErr)

		ev := nextThreadUpdated()
		require.NotNil(t, ev, "owner should receive a thread updated event for the webhook reply")
		require.EqualValues(t, 1, ev.GetData()["previous_unread_mentions"])

		thread := &model.ThreadResponse{}
		require.NoError(t, json.Unmarshal([]byte(ev.GetData()["thread"].(string)), thread))
		require.EqualValues(t, 2, thread.UnreadMentions)

		// Channel mentions disabled for the owner: the same @channel webhook
		// reply no longer increments their membership, so previous equals
		// current and the client delta is zero.
		_, appErr = th.App.PatchUser(th.Context, user.Id, &model.UserPatch{
			NotifyProps: model.StringMap{model.ChannelMentionsNotifyProp: "false"},
		}, true)
		require.Nil(t, appErr)

		_, _, appErr = th.App.CreatePost(th.Context, &model.Post{
			ChannelId: channel.Id,
			UserId:    user.Id,
			RootId:    root.Id,
			Message:   "@channel webhook reply with channel mentions disabled",
		}, channel, model.CreatePostFlags{FromIncomingWebhook: true})
		require.Nil(t, appErr)

		ev = nextThreadUpdated()
		require.NotNil(t, ev, "owner should receive a thread updated event for the second webhook reply")
		require.EqualValues(t, 2, ev.GetData()["previous_unread_mentions"])

		thread = &model.ThreadResponse{}
		require.NoError(t, json.Unmarshal([]byte(ev.GetData()["thread"].(string)), thread))
		require.EqualValues(t, 2, thread.UnreadMentions)

		after := getThread(user.Id, root.Id)
		require.Equal(t, before.LastViewedAt, after.LastViewedAt, "webhook replies must not advance LastViewed")
		require.EqualValues(t, 2, after.UnreadMentions)
	})

	t.Run("should not mark the thread as read for an out-of-office auto-responder reply", func(t *testing.T) {
		// CRT stays enabled for the author, so the follower loop reaches its
		// author branch; the auto-responder type must exclude the author
		// from mark-read there and in the fallback behind it.
		root := createRoot("root with an auto-responder reply")
		createReply(root.Id, other.Id, "@"+user.Username+" please take a look")

		before := getThread(user.Id, root.Id)
		require.EqualValues(t, 1, before.UnreadMentions)

		reply := createPost(&model.Post{
			ChannelId: channel.Id,
			UserId:    user.Id,
			RootId:    root.Id,
			Message:   "out of office auto-response",
			Type:      model.PostTypeAutoResponder,
		})
		require.Equal(t, model.PostTypeAutoResponder, reply.Type)

		after := getThread(user.Id, root.Id)
		require.Equal(t, before.LastViewedAt, after.LastViewedAt, "an auto-responder reply must not advance LastViewed")
		require.EqualValues(t, 1, after.UnreadMentions, "an auto-responder reply must not clear unread mentions")
	})

	t.Run("should not create a membership when auto-follow fails without a membership", func(t *testing.T) {
		bot := th.CreateBot(t)
		botUser, appErr := th.App.GetUser(th.Context, bot.UserId)
		require.Nil(t, appErr)
		th.LinkUserToTeam(t, botUser, th.BasicTeam)
		_, appErr = th.App.AddUserToChannel(th.Context, botUser, channel, false)
		require.Nil(t, appErr)

		root := createRoot("root without an author membership")

		_, appErr = th.App.GetThreadMembershipForUser(bot.UserId, root.Id)
		require.NotNil(t, appErr, "test must start with no membership for the author")

		originalStore := th.App.Srv().Store()
		threads := &failingAutoFollowThreadStore{ThreadStore: originalStore.Thread(), userID: bot.UserId, postID: root.Id}
		th.App.Srv().SetStore(&failingAutoFollowStore{Store: originalStore, threads: threads})
		t.Cleanup(func() { th.App.Srv().SetStore(originalStore) })

		_, _, appErr = th.App.CreatePost(th.Context, &model.Post{
			ChannelId: channel.Id,
			UserId:    bot.UserId,
			RootId:    root.Id,
			Message:   "silenced reply after failed auto-follow",
		}, channel, model.CreatePostFlags{SilentNotification: true})
		require.Nil(t, appErr, "a failed auto-follow only logs a warning in CreatePost")
		require.True(t, threads.injectedFailure(), "the auto-follow in CreatePost must have failed exactly as injected")

		_, appErr = th.App.GetThreadMembershipForUser(bot.UserId, root.Id)
		require.NotNil(t, appErr, "the reply must not leave any membership row behind")
	})
}

func TestFollowThreadSkipsParticipants(t *testing.T) {
	mainHelper.Parallel(t)
	th := Setup(t).InitBasic(t)

	th.App.UpdateConfig(func(cfg *model.Config) {
		*cfg.ServiceSettings.ThreadAutoFollow = true
		*cfg.ServiceSettings.CollapsedThreads = model.CollapsedThreadsDefaultOn
	})

	channel := th.BasicChannel
	user := th.BasicUser
	user2 := th.BasicUser2
	sysadmin := th.SystemAdminUser

	appErr := th.App.JoinChannel(th.Context, channel, user.Id)
	require.Nil(t, appErr)
	appErr = th.App.JoinChannel(th.Context, channel, user2.Id)
	require.Nil(t, appErr)
	_, appErr = th.App.JoinUserToTeam(th.Context, th.BasicTeam, sysadmin, sysadmin.Id)
	require.Nil(t, appErr)
	appErr = th.App.JoinChannel(th.Context, channel, sysadmin.Id)
	require.Nil(t, appErr)

	p1, _, appErr := th.App.CreatePost(th.Context, &model.Post{UserId: user.Id, ChannelId: channel.Id, Message: "Hi @" + sysadmin.Username}, channel, model.CreatePostFlags{})
	require.Nil(t, appErr)
	_, _, appErr = th.App.CreatePost(th.Context, &model.Post{RootId: p1.Id, UserId: user.Id, ChannelId: channel.Id, Message: "Hola"}, channel, model.CreatePostFlags{})
	require.Nil(t, appErr)

	threadMembership, appErr := th.App.GetThreadMembershipForUser(user.Id, p1.Id)
	require.Nil(t, appErr)
	thread, appErr := th.App.GetThreadForUser(th.Context, threadMembership, false)
	require.Nil(t, appErr)
	require.Len(t, thread.Participants, 1) // length should be 1, the original poster, since sysadmin was just mentioned but didn't post

	_, _, appErr = th.App.CreatePost(th.Context, &model.Post{RootId: p1.Id, UserId: sysadmin.Id, ChannelId: channel.Id, Message: "sysadmin reply"}, channel, model.CreatePostFlags{})
	require.Nil(t, appErr)

	threadMembership, appErr = th.App.GetThreadMembershipForUser(user.Id, p1.Id)
	require.Nil(t, appErr)
	thread, appErr = th.App.GetThreadForUser(th.Context, threadMembership, false)
	require.Nil(t, appErr)
	require.Len(t, thread.Participants, 2) // length should be 2, the original poster and sysadmin, since sysadmin participated now

	// another user follows the thread
	appErr = th.App.UpdateThreadFollowForUser(user2.Id, th.BasicTeam.Id, p1.Id, true)
	require.Nil(t, appErr)

	threadMembership, appErr = th.App.GetThreadMembershipForUser(user2.Id, p1.Id)
	require.Nil(t, appErr)
	thread, appErr = th.App.GetThreadForUser(th.Context, threadMembership, false)
	require.Nil(t, appErr)
	require.Len(t, thread.Participants, 2) // length should be 2, since follow shouldn't update participant list, only user1 and sysadmin are participants
	for _, p := range thread.Participants {
		require.True(t, p.Id == sysadmin.Id || p.Id == user.Id)
	}

	oldID := threadMembership.PostId
	threadMembership.PostId = "notfound"
	_, appErr = th.App.GetThreadForUser(th.Context, threadMembership, false)
	require.NotNil(t, appErr)
	assert.Equal(t, http.StatusNotFound, appErr.StatusCode)

	threadMembership.Following = false
	threadMembership.PostId = oldID
	_, appErr = th.App.GetThreadForUser(th.Context, threadMembership, false)
	require.NotNil(t, appErr)
	assert.Equal(t, http.StatusNotFound, appErr.StatusCode)
}

func TestAutofollowBasedOnRootPost(t *testing.T) {
	mainHelper.Parallel(t)
	th := Setup(t).InitBasic(t)

	th.App.UpdateConfig(func(cfg *model.Config) {
		*cfg.ServiceSettings.ThreadAutoFollow = true
		*cfg.ServiceSettings.CollapsedThreads = model.CollapsedThreadsDefaultOn
	})

	channel := th.BasicChannel
	user := th.BasicUser
	user2 := th.BasicUser2
	appErr := th.App.JoinChannel(th.Context, channel, user.Id)
	require.Nil(t, appErr)
	appErr = th.App.JoinChannel(th.Context, channel, user2.Id)
	require.Nil(t, appErr)
	p1, _, appErr := th.App.CreatePost(th.Context, &model.Post{UserId: user.Id, ChannelId: channel.Id, Message: "Hi @" + user2.Username}, channel, model.CreatePostFlags{})
	require.Nil(t, appErr)
	m, err := th.App.GetThreadMembershipsForUser(user2.Id, th.BasicTeam.Id)
	require.NoError(t, err)
	require.Len(t, m, 0)
	_, _, appErr = th.App.CreatePost(th.Context, &model.Post{RootId: p1.Id, UserId: user.Id, ChannelId: channel.Id, Message: "Hola"}, channel, model.CreatePostFlags{})
	require.Nil(t, appErr)
	m, err = th.App.GetThreadMembershipsForUser(user2.Id, th.BasicTeam.Id)
	require.NoError(t, err)
	require.Len(t, m, 1)
}

func TestViewChannelShouldNotUpdateThreads(t *testing.T) {
	mainHelper.Parallel(t)
	th := Setup(t).InitBasic(t)

	th.App.UpdateConfig(func(cfg *model.Config) {
		*cfg.ServiceSettings.ThreadAutoFollow = true
		*cfg.ServiceSettings.CollapsedThreads = model.CollapsedThreadsDefaultOn
	})

	channel := th.BasicChannel
	user := th.BasicUser
	user2 := th.BasicUser2
	appErr := th.App.JoinChannel(th.Context, channel, user.Id)
	require.Nil(t, appErr)
	appErr = th.App.JoinChannel(th.Context, channel, user2.Id)
	require.Nil(t, appErr)
	p1, _, appErr := th.App.CreatePost(th.Context, &model.Post{UserId: user.Id, ChannelId: channel.Id, Message: "Hi @" + user2.Username}, channel, model.CreatePostFlags{})
	require.Nil(t, appErr)
	_, _, appErr = th.App.CreatePost(th.Context, &model.Post{RootId: p1.Id, UserId: user.Id, ChannelId: channel.Id, Message: "Hola"}, channel, model.CreatePostFlags{})
	require.Nil(t, appErr)
	m, err := th.App.GetThreadMembershipsForUser(user2.Id, th.BasicTeam.Id)
	require.NoError(t, err)

	_, appErr = th.App.ViewChannel(th.Context, &model.ChannelView{
		ChannelId:     channel.Id,
		PrevChannelId: "",
	}, user2.Id, "", true)
	require.Nil(t, appErr)

	m1, err := th.App.GetThreadMembershipsForUser(user2.Id, th.BasicTeam.Id)
	require.NoError(t, err)
	require.Equal(t, m[0].LastViewed, m1[0].LastViewed) // opening the channel shouldn't update threads
}

func TestCollapsedThreadFetch(t *testing.T) {
	mainHelper.Parallel(t)
	th := Setup(t).InitBasic(t)

	th.App.UpdateConfig(func(cfg *model.Config) {
		*cfg.ServiceSettings.ThreadAutoFollow = true
		*cfg.ServiceSettings.CollapsedThreads = model.CollapsedThreadsDefaultOn
	})
	user1 := th.BasicUser
	user2 := th.BasicUser2

	t.Run("should only return root posts, enriched", func(t *testing.T) {
		channel := th.CreateChannel(t, th.BasicTeam)
		th.AddUserToChannel(t, user2, channel)
		defer func() {
			appErr := th.App.DeleteChannel(th.Context, channel, user1.Id)
			require.Nil(t, appErr)
		}()

		postRoot, _, appErr := th.App.CreatePost(th.Context, &model.Post{
			UserId:    user1.Id,
			ChannelId: channel.Id,
			Message:   "root post",
		}, channel, model.CreatePostFlags{SetOnline: true})
		require.Nil(t, appErr)

		_, _, appErr = th.App.CreatePost(th.Context, &model.Post{
			UserId:    user1.Id,
			ChannelId: channel.Id,
			RootId:    postRoot.Id,
			Message:   fmt.Sprintf("@%s", user2.Username),
		}, channel, model.CreatePostFlags{SetOnline: true})
		require.Nil(t, appErr)
		thread, err := th.App.Srv().Store().Thread().Get(postRoot.Id)
		require.NoError(t, err)
		require.Len(t, thread.Participants, 1)
		_, appErr = th.App.MarkChannelAsUnreadFromPost(th.Context, postRoot.Id, user1.Id, true)
		require.Nil(t, appErr)
		l, appErr := th.App.GetPostsForChannelAroundLastUnread(th.Context, channel.Id, user1.Id, 10, 10, true, true, false)
		require.Nil(t, appErr)
		require.Len(t, l.Order, 1)
		require.EqualValues(t, 1, l.Posts[postRoot.Id].ReplyCount)
		require.EqualValues(t, []string{user1.Id}, []string{l.Posts[postRoot.Id].Participants[0].Id})
		require.Empty(t, l.Posts[postRoot.Id].Participants[0].Email)
		require.NotZero(t, l.Posts[postRoot.Id].LastReplyAt)
		require.True(t, *l.Posts[postRoot.Id].IsFollowing)

		// try extended fetch
		l, appErr = th.App.GetPostsForChannelAroundLastUnread(th.Context, channel.Id, user1.Id, 10, 10, true, true, true)
		require.Nil(t, appErr)
		require.Len(t, l.Order, 1)
		require.NotEmpty(t, l.Posts[postRoot.Id].Participants[0].Email)
	})

	t.Run("Should not panic on unexpected db error", func(t *testing.T) {
		channel := th.CreateChannel(t, th.BasicTeam)
		th.AddUserToChannel(t, user2, channel)
		defer func() {
			appErr := th.App.DeleteChannel(th.Context, channel, user1.Id)
			require.Nil(t, appErr)
		}()

		postRoot, _, err := th.App.CreatePost(th.Context, &model.Post{
			UserId:    user1.Id,
			ChannelId: channel.Id,
			Message:   "root post",
		}, channel, model.CreatePostFlags{SetOnline: true})
		require.Nil(t, err)

		// we introduce a race to trigger an unexpected error from the db side.
		var wg sync.WaitGroup
		wg.Go(func() {
			err := th.Server.Store().Post().PermanentDeleteByUser(th.Context, user1.Id)
			require.NoError(t, err)
		})

		require.NotPanics(t, func() {
			// We're only testing that this doesn't panic, not checking the error
			// #nosec G104 - purposely not checking error as we're in a NotPanics block
			_, _, _ = th.App.CreatePost(th.Context, &model.Post{
				UserId:    user1.Id,
				ChannelId: channel.Id,
				RootId:    postRoot.Id,
				Message:   fmt.Sprintf("@%s", user2.Username),
			}, channel, model.CreatePostFlags{SetOnline: true})
		})

		wg.Wait()
	})

	t.Run("should sanitize participant data", func(t *testing.T) {
		id := model.NewId()
		user3, appErr := th.App.CreateUser(th.Context, &model.User{
			Email:         model.NewTestEmail(),
			Username:      "un_" + id,
			Nickname:      "nn_" + id,
			AuthData:      new("bobbytables"),
			AuthService:   "saml",
			EmailVerified: true,
		})
		require.Nil(t, appErr)
		defer func() {
			appErr = th.App.PermanentDeleteUser(th.Context, user3)
			require.Nil(t, appErr)
		}()

		channel := th.CreateChannel(t, th.BasicTeam)
		defer func() {
			appErr = th.App.DeleteChannel(th.Context, channel, user1.Id)
			require.Nil(t, appErr)
		}()

		th.LinkUserToTeam(t, user3, th.BasicTeam)
		th.AddUserToChannel(t, user3, channel)

		postRoot, _, appErr := th.App.CreatePost(th.Context, &model.Post{
			UserId:    user1.Id,
			ChannelId: channel.Id,
			Message:   "root post",
		}, channel, model.CreatePostFlags{SetOnline: true})
		require.Nil(t, appErr)

		_, _, appErr = th.App.CreatePost(th.Context, &model.Post{
			UserId:    user3.Id,
			ChannelId: channel.Id,
			RootId:    postRoot.Id,
			Message:   "reply",
		}, channel, model.CreatePostFlags{SetOnline: true})
		require.Nil(t, appErr)
		thread, err := th.App.Srv().Store().Thread().Get(postRoot.Id)
		require.NoError(t, err)
		require.Len(t, thread.Participants, 1)

		// extended fetch posts page
		l, appErr := th.App.GetPostsPage(th.Context, model.GetPostsOptions{
			UserId:                   user1.Id,
			ChannelId:                channel.Id,
			PerPage:                  int(10),
			SkipFetchThreads:         false,
			CollapsedThreads:         true,
			CollapsedThreadsExtended: true,
		})
		require.Nil(t, appErr)
		require.Len(t, l.Order, 1)
		require.NotEmpty(t, l.Posts[postRoot.Id].Participants[0].Email)
		require.Empty(t, l.Posts[postRoot.Id].Participants[0].AuthData)

		_, appErr = th.App.MarkChannelAsUnreadFromPost(th.Context, postRoot.Id, user1.Id, true)
		require.Nil(t, appErr)

		// extended fetch posts around
		l, appErr = th.App.GetPostsForChannelAroundLastUnread(th.Context, channel.Id, user1.Id, 10, 10, true, true, true)
		require.Nil(t, appErr)
		require.Len(t, l.Order, 1)
		require.NotEmpty(t, l.Posts[postRoot.Id].Participants[0].Email)
		require.Empty(t, l.Posts[postRoot.Id].Participants[0].AuthData)

		// extended fetch post thread
		opts := model.GetPostsOptions{
			SkipFetchThreads:         false,
			CollapsedThreads:         true,
			CollapsedThreadsExtended: true,
		}

		l, appErr = th.App.GetPostThread(th.Context, postRoot.Id, opts, user1.Id)
		require.Nil(t, appErr)
		require.Len(t, l.Order, 2)
		require.NotEmpty(t, l.Posts[postRoot.Id].Participants[0].Email)
		require.Empty(t, l.Posts[postRoot.Id].Participants[0].AuthData)
	})
}

func TestSharedChannelSyncForPostActions(t *testing.T) {
	mainHelper.Parallel(t)
	t.Run("creating a post in a shared channel performs a content sync when sync service is running on that node", func(t *testing.T) {
		th := setupSharedChannels(t).InitBasic(t)

		sharedChannelService := NewMockSharedChannelService(th.Server.GetSharedChannelSyncService())
		th.Server.SetSharedChannelSyncService(sharedChannelService)
		testCluster := &testlib.FakeClusterInterface{}
		th.Server.Platform().SetCluster(testCluster)

		user := th.BasicUser

		channel := th.CreateChannel(t, th.BasicTeam, WithShared(true))

		_, _, err := th.App.CreatePost(th.Context, &model.Post{
			UserId:    user.Id,
			ChannelId: channel.Id,
			Message:   "Hello folks",
		}, channel, model.CreatePostFlags{SetOnline: true})
		require.Nil(t, err, "Creating a post should not error")

		require.Len(t, sharedChannelService.channelNotifications, 1)
		assert.Equal(t, channel.Id, sharedChannelService.channelNotifications[0])
	})

	t.Run("updating a post in a shared channel performs a content sync when sync service is running on that node", func(t *testing.T) {
		th := setupSharedChannels(t).InitBasic(t)

		sharedChannelService := NewMockSharedChannelService(th.Server.GetSharedChannelSyncService())
		th.Server.SetSharedChannelSyncService(sharedChannelService)
		testCluster := &testlib.FakeClusterInterface{}
		th.Server.Platform().SetCluster(testCluster)

		user := th.BasicUser

		channel := th.CreateChannel(t, th.BasicTeam, WithShared(true))

		post, _, err := th.App.CreatePost(th.Context, &model.Post{
			UserId:    user.Id,
			ChannelId: channel.Id,
			Message:   "Hello folks",
		}, channel, model.CreatePostFlags{SetOnline: true})
		require.Nil(t, err, "Creating a post should not error")

		_, _, err = th.App.UpdatePost(th.Context, post, &model.UpdatePostOptions{SafeUpdate: true})
		require.Nil(t, err, "Updating a post should not error")

		require.Len(t, sharedChannelService.channelNotifications, 2)
		assert.Equal(t, channel.Id, sharedChannelService.channelNotifications[0])
		assert.Equal(t, channel.Id, sharedChannelService.channelNotifications[1])
	})

	t.Run("deleting a post in a shared channel performs a content sync when sync service is running on that node", func(t *testing.T) {
		th := setupSharedChannels(t).InitBasic(t)

		sharedChannelService := NewMockSharedChannelService(th.Server.GetSharedChannelSyncService())
		th.Server.SetSharedChannelSyncService(sharedChannelService)
		testCluster := &testlib.FakeClusterInterface{}
		th.Server.Platform().SetCluster(testCluster)

		user := th.BasicUser

		channel := th.CreateChannel(t, th.BasicTeam, WithShared(true))

		post, _, err := th.App.CreatePost(th.Context, &model.Post{
			UserId:    user.Id,
			ChannelId: channel.Id,
			Message:   "Hello folks",
		}, channel, model.CreatePostFlags{SetOnline: true})
		require.Nil(t, err, "Creating a post should not error")

		_, err = th.App.DeletePost(th.Context, post.Id, user.Id)
		require.Nil(t, err, "Deleting a post should not error")

		// one creation and two deletes
		require.Len(t, sharedChannelService.channelNotifications, 3)
		assert.Equal(t, channel.Id, sharedChannelService.channelNotifications[0])
		assert.Equal(t, channel.Id, sharedChannelService.channelNotifications[1])
		assert.Equal(t, channel.Id, sharedChannelService.channelNotifications[2])
	})
}

func TestAutofollowOnPostingAfterUnfollow(t *testing.T) {
	mainHelper.Parallel(t)
	th := Setup(t).InitBasic(t)

	th.App.UpdateConfig(func(cfg *model.Config) {
		*cfg.ServiceSettings.ThreadAutoFollow = true
		*cfg.ServiceSettings.CollapsedThreads = model.CollapsedThreadsDefaultOn
	})

	channel := th.BasicChannel
	user := th.BasicUser
	user2 := th.BasicUser2
	appErr := th.App.JoinChannel(th.Context, channel, user.Id)
	require.Nil(t, appErr)
	appErr = th.App.JoinChannel(th.Context, channel, user2.Id)
	require.Nil(t, appErr)
	p1, _, appErr := th.App.CreatePost(th.Context, &model.Post{UserId: user.Id, ChannelId: channel.Id, Message: "Hi @" + user2.Username}, channel, model.CreatePostFlags{})
	require.Nil(t, appErr)
	_, _, appErr = th.App.CreatePost(th.Context, &model.Post{RootId: p1.Id, UserId: user2.Id, ChannelId: channel.Id, Message: "Hola"}, channel, model.CreatePostFlags{})
	require.Nil(t, appErr)
	_, _, appErr = th.App.CreatePost(th.Context, &model.Post{RootId: p1.Id, UserId: user.Id, ChannelId: channel.Id, Message: "reply"}, channel, model.CreatePostFlags{})
	require.Nil(t, appErr)

	// unfollow thread
	m, err := th.App.Srv().Store().Thread().MaintainMembership(user.Id, p1.Id, store.ThreadMembershipOpts{
		Following:       false,
		UpdateFollowing: true,
	})
	require.NoError(t, err)
	require.False(t, m.Following)

	_, _, appErr = th.App.CreatePost(th.Context, &model.Post{RootId: p1.Id, UserId: user.Id, ChannelId: channel.Id, Message: "another reply"}, channel, model.CreatePostFlags{})
	require.Nil(t, appErr)

	// User should be following thread after posting in it, even after previously
	// unfollowing it, if ThreadAutoFollow is true
	m, appErr = th.App.GetThreadMembershipForUser(user.Id, p1.Id)
	require.Nil(t, appErr)
	require.True(t, m.Following)
}

func TestGetPostIfAuthorized(t *testing.T) {
	mainHelper.Parallel(t)
	th := Setup(t).InitBasic(t)

	t.Run("Private channel", func(t *testing.T) {
		privateChannel := th.CreatePrivateChannel(t, th.BasicTeam)
		post, _, err := th.App.CreatePost(th.Context, &model.Post{UserId: th.BasicUser.Id, ChannelId: privateChannel.Id, Message: "Hello"}, privateChannel, model.CreatePostFlags{})
		require.Nil(t, err)
		require.NotNil(t, post)

		session1, err := th.App.CreateSession(th.Context, &model.Session{UserId: th.BasicUser.Id, Props: model.StringMap{}})
		require.Nil(t, err)
		require.NotNil(t, session1)

		session2, err := th.App.CreateSession(th.Context, &model.Session{UserId: th.BasicUser2.Id, Props: model.StringMap{}})
		require.Nil(t, err)
		require.NotNil(t, session2)

		// User is not authorized to get post
		_, err, _ = th.App.GetPostIfAuthorized(th.Context, post.Id, session2, false)
		require.NotNil(t, err)

		// User is authorized to get post
		_, err, _ = th.App.GetPostIfAuthorized(th.Context, post.Id, session1, false)
		require.Nil(t, err)
	})

	t.Run("Public channel", func(t *testing.T) {
		publicChannel := th.CreateChannel(t, th.BasicTeam)
		post, _, err := th.App.CreatePost(th.Context, &model.Post{UserId: th.BasicUser.Id, ChannelId: publicChannel.Id, Message: "Hello"}, publicChannel, model.CreatePostFlags{})
		require.Nil(t, err)
		require.NotNil(t, post)

		session1, err := th.App.CreateSession(th.Context, &model.Session{UserId: th.BasicUser.Id, Props: model.StringMap{}})
		require.Nil(t, err)
		require.NotNil(t, session1)

		session2, err := th.App.CreateSession(th.Context, &model.Session{UserId: th.BasicUser2.Id, Props: model.StringMap{}})
		require.Nil(t, err)
		require.NotNil(t, session2)

		// User is authorized to get post
		_, err, _ = th.App.GetPostIfAuthorized(th.Context, post.Id, session2, false)
		require.Nil(t, err)

		// User is authorized to get post
		_, err, _ = th.App.GetPostIfAuthorized(th.Context, post.Id, session1, false)
		require.Nil(t, err)

		th.App.UpdateConfig(func(c *model.Config) {
			b := true
			c.ComplianceSettings.Enable = &b
		})

		// User is not authorized to get post
		_, err, _ = th.App.GetPostIfAuthorized(th.Context, post.Id, session2, false)
		require.NotNil(t, err)

		// User is authorized to get post
		_, err, _ = th.App.GetPostIfAuthorized(th.Context, post.Id, session1, false)
		require.Nil(t, err)
	})
}

// MM-68140: thread context for rewrite must not be built from posts in channels the session cannot read.
func TestBuildThreadContextForRewriteRequiresChannelReadAccess(t *testing.T) {
	mainHelper.Parallel(t)
	th := Setup(t).InitBasic(t)

	t.Run("direct message between other users", func(t *testing.T) {
		secretToken := "MM68140_SECRET_DM_THREAD_" + model.NewId()
		dm := th.CreateDmChannel(t, th.BasicUser2)
		root, _, err := th.App.CreatePost(th.Context, &model.Post{
			UserId:    th.BasicUser.Id,
			ChannelId: dm.Id,
			Message:   secretToken,
		}, dm, model.CreatePostFlags{})
		require.Nil(t, err)

		_, _, err = th.App.CreatePost(th.Context, &model.Post{
			RootId:    root.Id,
			UserId:    th.BasicUser2.Id,
			ChannelId: dm.Id,
			Message:   "reply only visible to DM participants",
		}, dm, model.CreatePostFlags{})
		require.Nil(t, err)

		attacker := th.CreateUser(t)
		session, err := th.App.CreateSession(th.Context, &model.Session{UserId: attacker.Id, Props: model.StringMap{}})
		require.Nil(t, err)
		ctx := th.Context.WithSession(session)

		contextStr, appErr := th.App.buildThreadContextForRewrite(ctx, root.Id)

		require.NotNil(t, appErr, "expected permission error when root_id is in a channel the user cannot read, got nil")
		assert.Equal(t, http.StatusForbidden, appErr.StatusCode)
		assert.NotContains(t, contextStr, secretToken)
	})

	t.Run("private channel the user is not a member of", func(t *testing.T) {
		secretToken := "MM68140_SECRET_PRIVATE_THREAD_" + model.NewId()
		privateCh := th.CreatePrivateChannel(t, th.BasicTeam)
		root, _, err := th.App.CreatePost(th.Context, &model.Post{
			UserId:    th.BasicUser.Id,
			ChannelId: privateCh.Id,
			Message:   secretToken,
		}, privateCh, model.CreatePostFlags{})
		require.Nil(t, err)

		session, err := th.App.CreateSession(th.Context, &model.Session{UserId: th.BasicUser2.Id, Props: model.StringMap{}})
		require.Nil(t, err)
		ctx := th.Context.WithSession(session)

		contextStr, appErr := th.App.buildThreadContextForRewrite(ctx, root.Id)

		require.NotNil(t, appErr)
		assert.Equal(t, http.StatusForbidden, appErr.StatusCode)
		assert.NotContains(t, contextStr, secretToken)
	})
}

// MM-68140: additional edge cases for thread context authorization and anchor resolution.
func TestBuildThreadContextForRewriteEdgeCasesMM68140(t *testing.T) {
	mainHelper.Parallel(t)
	th := Setup(t).InitBasic(t)

	t.Run("reply post id as root_id resolves thread and includes root message", func(t *testing.T) {
		_, appErr := th.App.AddUserToChannel(th.Context, th.BasicUser2, th.BasicChannel, false)
		require.Nil(t, appErr)

		rootSecret := "MM68140_ROOT_VIA_REPLY_ANCHOR_" + model.NewId()
		root, _, err := th.App.CreatePost(th.Context, &model.Post{
			UserId:    th.BasicUser.Id,
			ChannelId: th.BasicChannel.Id,
			Message:   rootSecret,
		}, th.BasicChannel, model.CreatePostFlags{})
		require.Nil(t, err)

		reply, _, err := th.App.CreatePost(th.Context, &model.Post{
			RootId:    root.Id,
			UserId:    th.BasicUser2.Id,
			ChannelId: th.BasicChannel.Id,
			Message:   "reply anchor",
		}, th.BasicChannel, model.CreatePostFlags{})
		require.Nil(t, err)

		session, err := th.App.CreateSession(th.Context, &model.Session{UserId: th.BasicUser2.Id, Props: model.StringMap{}})
		require.Nil(t, err)
		ctx := th.Context.WithSession(session)

		contextStr, appErr := th.App.buildThreadContextForRewrite(ctx, reply.Id)
		require.Nil(t, appErr)
		assert.Contains(t, contextStr, rootSecret)
		assert.Contains(t, contextStr, "reply anchor")
	})

	t.Run("nonexistent post id returns not found", func(t *testing.T) {
		session, err := th.App.CreateSession(th.Context, &model.Session{UserId: th.BasicUser.Id, Props: model.StringMap{}})
		require.Nil(t, err)
		ctx := th.Context.WithSession(session)

		_, appErr := th.App.buildThreadContextForRewrite(ctx, model.NewId())
		require.NotNil(t, appErr)
		assert.Equal(t, http.StatusNotFound, appErr.StatusCode)
	})

	t.Run("soft-deleted anchor post returns not found", func(t *testing.T) {
		root, _, err := th.App.CreatePost(th.Context, &model.Post{
			UserId:    th.BasicUser.Id,
			ChannelId: th.BasicChannel.Id,
			Message:   "to be deleted",
		}, th.BasicChannel, model.CreatePostFlags{})
		require.Nil(t, err)

		_, err = th.App.DeletePost(th.Context, root.Id, th.BasicUser.Id)
		require.Nil(t, err)

		session, err := th.App.CreateSession(th.Context, &model.Session{UserId: th.BasicUser.Id, Props: model.StringMap{}})
		require.Nil(t, err)
		ctx := th.Context.WithSession(session)

		_, appErr := th.App.buildThreadContextForRewrite(ctx, root.Id)
		require.NotNil(t, appErr)
		assert.Equal(t, http.StatusNotFound, appErr.StatusCode)
	})

	t.Run("guest on team cannot use root_id for private channel they are not in", func(t *testing.T) {
		th.App.UpdateConfig(func(cfg *model.Config) {
			*cfg.GuestAccountsSettings.Enable = true
		})

		guest := th.CreateGuest(t)
		_, _, appErr := th.App.AddUserToTeam(th.Context, th.BasicTeam.Id, guest.Id, "")
		require.Nil(t, appErr)

		privateCh := th.CreatePrivateChannel(t, th.BasicTeam)
		secretToken := "MM68140_GUEST_PRIVATE_" + model.NewId()
		root, _, err := th.App.CreatePost(th.Context, &model.Post{
			UserId:    th.BasicUser.Id,
			ChannelId: privateCh.Id,
			Message:   secretToken,
		}, privateCh, model.CreatePostFlags{})
		require.Nil(t, err)

		session, err := th.App.CreateSession(th.Context, &model.Session{UserId: guest.Id, Props: model.StringMap{}})
		require.Nil(t, err)
		ctx := th.Context.WithSession(session)

		contextStr, appErr := th.App.buildThreadContextForRewrite(ctx, root.Id)
		require.NotNil(t, appErr)
		assert.Equal(t, http.StatusForbidden, appErr.StatusCode)
		assert.NotContains(t, contextStr, secretToken)
	})

	t.Run("system admin may read thread context for DM they do not participate in", func(t *testing.T) {
		dm := th.CreateDmChannel(t, th.BasicUser2)
		secretToken := "MM68140_ADMIN_DM_THREAD_" + model.NewId()
		root, _, err := th.App.CreatePost(th.Context, &model.Post{
			UserId:    th.BasicUser.Id,
			ChannelId: dm.Id,
			Message:   secretToken,
		}, dm, model.CreatePostFlags{})
		require.Nil(t, err)

		_, _, err = th.App.CreatePost(th.Context, &model.Post{
			RootId:    root.Id,
			UserId:    th.BasicUser2.Id,
			ChannelId: dm.Id,
			Message:   "dm reply",
		}, dm, model.CreatePostFlags{})
		require.Nil(t, err)

		session, err := th.App.CreateSession(th.Context, &model.Session{UserId: th.SystemAdminUser.Id, Props: model.StringMap{}})
		require.Nil(t, err)
		ctx := th.Context.WithSession(session)

		contextStr, appErr := th.App.buildThreadContextForRewrite(ctx, root.Id)
		require.Nil(t, appErr)
		assert.Contains(t, contextStr, secretToken)
	})

	t.Run("member can build context after channel is archived", func(t *testing.T) {
		ch := th.CreateChannel(t, th.BasicTeam)
		root, _, err := th.App.CreatePost(th.Context, &model.Post{
			UserId:    th.BasicUser.Id,
			ChannelId: ch.Id,
			Message:   "MM68140_ARCHIVED_ROOT",
		}, ch, model.CreatePostFlags{})
		require.Nil(t, err)

		_, _, err = th.App.CreatePost(th.Context, &model.Post{
			RootId:    root.Id,
			UserId:    th.BasicUser.Id,
			ChannelId: ch.Id,
			Message:   "reply in archived",
		}, ch, model.CreatePostFlags{})
		require.Nil(t, err)

		appErr := th.App.DeleteChannel(th.Context, ch, th.SystemAdminUser.Id)
		require.Nil(t, appErr)

		session, err := th.App.CreateSession(th.Context, &model.Session{UserId: th.BasicUser.Id, Props: model.StringMap{}})
		require.Nil(t, err)
		ctx := th.Context.WithSession(session)

		contextStr, appErr := th.App.buildThreadContextForRewrite(ctx, root.Id)
		require.Nil(t, appErr)
		assert.Contains(t, contextStr, "MM68140_ARCHIVED_ROOT")
	})
}

func TestShouldNotRefollowOnOthersReply(t *testing.T) {
	mainHelper.Parallel(t)
	th := Setup(t).InitBasic(t)

	th.App.UpdateConfig(func(cfg *model.Config) {
		*cfg.ServiceSettings.ThreadAutoFollow = true
		*cfg.ServiceSettings.CollapsedThreads = model.CollapsedThreadsDefaultOn
	})

	channel := th.BasicChannel
	user := th.BasicUser
	user2 := th.BasicUser2
	appErr := th.App.JoinChannel(th.Context, channel, user.Id)
	require.Nil(t, appErr)
	appErr = th.App.JoinChannel(th.Context, channel, user2.Id)
	require.Nil(t, appErr)
	p1, _, appErr := th.App.CreatePost(th.Context, &model.Post{UserId: user.Id, ChannelId: channel.Id, Message: "Hi @" + user2.Username}, channel, model.CreatePostFlags{})
	require.Nil(t, appErr)
	_, _, appErr = th.App.CreatePost(th.Context, &model.Post{RootId: p1.Id, UserId: user2.Id, ChannelId: channel.Id, Message: "Hola"}, channel, model.CreatePostFlags{})
	require.Nil(t, appErr)

	// User2 unfollows thread
	m, err := th.App.Srv().Store().Thread().MaintainMembership(user2.Id, p1.Id, store.ThreadMembershipOpts{
		Following:       false,
		UpdateFollowing: true,
	})
	require.NoError(t, err)
	require.False(t, m.Following)

	// user posts in the thread
	_, _, appErr = th.App.CreatePost(th.Context, &model.Post{RootId: p1.Id, UserId: user.Id, ChannelId: channel.Id, Message: "another reply"}, channel, model.CreatePostFlags{})
	require.Nil(t, appErr)

	// User2 should still not be following the thread because they manually
	// unfollowed the thread
	m, appErr = th.App.GetThreadMembershipForUser(user2.Id, p1.Id)
	require.Nil(t, appErr)
	require.False(t, m.Following)

	// user posts in the thread mentioning user2
	_, _, appErr = th.App.CreatePost(th.Context, &model.Post{RootId: p1.Id, UserId: user.Id, ChannelId: channel.Id, Message: "reply with mention @" + user2.Username}, channel, model.CreatePostFlags{})
	require.Nil(t, appErr)

	// User2 should now be following the thread because they were explicitly mentioned
	m, appErr = th.App.GetThreadMembershipForUser(user2.Id, p1.Id)
	require.Nil(t, appErr)
	require.True(t, m.Following)
}

func TestGetLastAccessiblePostTime(t *testing.T) {
	mainHelper.Parallel(t)
	th := SetupWithStoreMock(t)

	// Setup store mocks needed for GetServerLimits
	mockStore := th.App.Srv().Store().(*storemocks.Store)
	mockUserStore := storemocks.UserStore{}
	mockUserStore.On("Count", mock.Anything).Return(int64(10), nil)
	mockStore.On("User").Return(&mockUserStore)

	// Test with no license - should return 0
	r, err := th.App.GetLastAccessiblePostTime()
	assert.Nil(t, err)
	assert.Equal(t, int64(0), r)

	// Test with Entry license but no limits configured - should return 0
	entryLicenseNoLimits := model.NewTestLicenseSKU(model.LicenseShortSkuMattermostEntry)
	entryLicenseNoLimits.Limits = nil // No limits configured
	th.App.Srv().SetLicense(entryLicenseNoLimits)
	r, err = th.App.GetLastAccessiblePostTime()
	assert.Nil(t, err)
	assert.Equal(t, int64(0), r, "Entry license with no limits should return 0")

	// Test with Entry license with zero post history limit - should return 0
	entryLicenseZeroLimit := model.NewTestLicenseSKU(model.LicenseShortSkuMattermostEntry)
	entryLicenseZeroLimit.Limits = &model.LicenseLimits{PostHistory: 0} // Zero limit
	th.App.Srv().SetLicense(entryLicenseZeroLimit)
	r, err = th.App.GetLastAccessiblePostTime()
	assert.Nil(t, err)
	assert.Equal(t, int64(0), r, "Entry license with zero post history limit should return 0")

	// Test with Entry license that has post history limits
	entryLicenseWithLimits := model.NewTestLicenseSKU(model.LicenseShortSkuMattermostEntry)
	entryLicenseWithLimits.Limits = &model.LicenseLimits{PostHistory: 1000} // Actual limit
	th.App.Srv().SetLicense(entryLicenseWithLimits)

	// Test case 1: No system value found (ErrNotFound) - should return 0
	mockSystemStore := storemocks.SystemStore{}
	mockStore.On("System").Return(&mockSystemStore)
	mockSystemStore.On("GetByName", mock.Anything).Return(nil, store.NewErrNotFound("", ""))
	r, err = th.App.GetLastAccessiblePostTime()
	assert.Nil(t, err)
	assert.Equal(t, int64(0), r)

	// Test case 2: Database error - should return error
	mockSystemStore = storemocks.SystemStore{}
	mockStore.On("System").Return(&mockSystemStore)
	mockSystemStore.On("GetByName", mock.Anything).Return(nil, errors.New("database error"))
	_, err = th.App.GetLastAccessiblePostTime()
	assert.NotNil(t, err)

	// Test case 3: Valid system value found - should return parsed timestamp
	mockSystemStore = storemocks.SystemStore{}
	mockStore.On("System").Return(&mockSystemStore)
	mockSystemStore.On("GetByName", mock.Anything).Return(&model.System{Name: model.SystemLastAccessiblePostTime, Value: "1234567890"}, nil)
	r, err = th.App.GetLastAccessiblePostTime()
	assert.Nil(t, err)
	assert.Equal(t, int64(1234567890), r)
}

func TestComputeLastAccessiblePostTime(t *testing.T) {
	mainHelper.Parallel(t)
	t.Run("Updates the time, if Entry license limit is applicable", func(t *testing.T) {
		th := SetupWithStoreMock(t)

		// Set Entry license with post history limit of 100 messages
		entryLicensePostsLimit := model.NewTestLicenseSKU(model.LicenseShortSkuMattermostEntry)
		entryLicensePostsLimit.Limits = &model.LicenseLimits{PostHistory: 100}
		th.App.Srv().SetLicense(entryLicensePostsLimit)

		mockStore := th.App.Srv().Store().(*storemocks.Store)
		mockPostStore := storemocks.PostStore{}
		mockPostStore.On("GetNthRecentPostTime", int64(100)).Return(int64(1234567890), nil)
		mockSystemStore := storemocks.SystemStore{}
		mockSystemStore.On("SaveOrUpdate", mock.Anything).Return(nil)
		mockStore.On("Post").Return(&mockPostStore)
		mockStore.On("System").Return(&mockSystemStore)

		err := th.App.ComputeLastAccessiblePostTime()
		assert.NoError(t, err)

		// Verify that the system value was saved with the calculated timestamp
		mockSystemStore.AssertCalled(t, "SaveOrUpdate", &model.System{
			Name:  model.SystemLastAccessiblePostTime,
			Value: "1234567890",
		})
	})

	t.Run("Remove the time if license limit is NOT applicable", func(t *testing.T) {
		th := SetupWithStoreMock(t)

		// Set license without post history limits (using test license without limits)
		license := model.NewTestLicense()
		license.Limits = nil // No limits
		th.App.Srv().SetLicense(license)

		mockStore := th.App.Srv().Store().(*storemocks.Store)
		mockSystemStore := storemocks.SystemStore{}
		mockSystemStore.On("GetByName", model.SystemLastAccessiblePostTime).Return(&model.System{Name: model.SystemLastAccessiblePostTime, Value: "1234567890"}, nil)
		mockSystemStore.On("PermanentDeleteByName", model.SystemLastAccessiblePostTime).Return(nil, nil)
		mockStore.On("System").Return(&mockSystemStore)

		err := th.App.ComputeLastAccessiblePostTime()
		assert.NoError(t, err)

		// Verify that SaveOrUpdate was not called (no new timestamp calculated)
		mockSystemStore.AssertNotCalled(t, "SaveOrUpdate", mock.Anything)
		// Verify that the previous value was deleted
		mockSystemStore.AssertCalled(t, "PermanentDeleteByName", model.SystemLastAccessiblePostTime)
	})
}

func TestGetEditHistoryForPost(t *testing.T) {
	mainHelper.Parallel(t)
	th := Setup(t).InitBasic(t)

	post := &model.Post{
		ChannelId: th.BasicChannel.Id,
		Message:   "new message",
		UserId:    th.BasicUser.Id,
	}

	rpost, _, err := th.App.CreatePost(th.Context, post, th.BasicChannel, model.CreatePostFlags{SetOnline: true})
	require.Nil(t, err)

	// update the post message
	patch := &model.PostPatch{
		Message: new("new message edited"),
	}
	_, _, err1 := th.App.PatchPost(th.Context, rpost.Id, patch, nil)
	require.Nil(t, err1)

	// update the post message again
	patch = &model.PostPatch{
		Message: new("new message edited again"),
	}

	_, _, err2 := th.App.PatchPost(th.Context, rpost.Id, patch, nil)
	require.Nil(t, err2)

	t.Run("should return the edit history", func(t *testing.T) {
		edits, err := th.App.GetEditHistoryForPost(th.Context, post.Id)
		require.Nil(t, err)

		require.Len(t, edits, 2)
		require.Equal(t, "new message edited", edits[0].Message)
		require.Equal(t, "new message", edits[1].Message)
	})

	t.Run("should return an error if the post is not found", func(t *testing.T) {
		edits, err := th.App.GetEditHistoryForPost(th.Context, "invalid-post-id")
		require.NotNil(t, err)
		require.Empty(t, edits)
	})

	t.Run("edit history should contain file metadata", func(t *testing.T) {
		fileBytes := []byte("file contents")
		fileInfo, err := th.App.UploadFile(th.Context, fileBytes, th.BasicChannel.Id, "file.txt")
		require.Nil(t, err)

		post := &model.Post{
			ChannelId: th.BasicChannel.Id,
			Message:   "new message",
			UserId:    th.BasicUser.Id,
			FileIds:   model.StringArray{fileInfo.Id},
		}

		_, _, err = th.App.CreatePost(th.Context, post, th.BasicChannel, model.CreatePostFlags{SetOnline: true})
		require.Nil(t, err)

		patch := &model.PostPatch{
			Message: new("new message edited"),
		}
		_, _, appErr := th.App.PatchPost(th.Context, post.Id, patch, nil)
		require.Nil(t, appErr)

		patch = &model.PostPatch{
			Message: new("new message edited 2"),
		}
		_, _, appErr = th.App.PatchPost(th.Context, post.Id, patch, nil)
		require.Nil(t, appErr)

		patch = &model.PostPatch{
			Message: new("new message edited 3"),
		}
		_, _, appErr = th.App.PatchPost(th.Context, post.Id, patch, nil)
		require.Nil(t, appErr)

		edits, err := th.App.GetEditHistoryForPost(th.Context, post.Id)
		require.Nil(t, err)

		require.Len(t, edits, 3)

		for _, edit := range edits {
			require.Len(t, edit.FileIds, 1)
			require.Equal(t, fileInfo.Id, edit.FileIds[0])
			require.Len(t, edit.Metadata.Files, 1)
			require.Equal(t, fileInfo.Id, edit.Metadata.Files[0].Id)
		}
	})

	t.Run("edit history should contain file metadata even if the file info is deleted", func(t *testing.T) {
		fileBytes := []byte("file contents")
		fileInfo, appErr := th.App.UploadFile(th.Context, fileBytes, th.BasicChannel.Id, "file.txt")
		require.Nil(t, appErr)

		post := &model.Post{
			ChannelId: th.BasicChannel.Id,
			Message:   "new message",
			UserId:    th.BasicUser.Id,
			FileIds:   model.StringArray{fileInfo.Id},
		}

		_, _, appErr = th.App.CreatePost(th.Context, post, th.BasicChannel, model.CreatePostFlags{SetOnline: true})
		require.Nil(t, appErr)

		patch := &model.PostPatch{
			Message: new("new message edited"),
		}
		_, _, appErr = th.App.PatchPost(th.Context, post.Id, patch, nil)
		require.Nil(t, appErr)

		patch = &model.PostPatch{
			Message: new("new message edited 2"),
		}
		_, _, appErr = th.App.PatchPost(th.Context, post.Id, patch, nil)
		require.Nil(t, appErr)

		patch = &model.PostPatch{
			Message: new("new message edited 3"),
		}
		_, _, appErr = th.App.PatchPost(th.Context, post.Id, patch, nil)
		require.Nil(t, appErr)

		// now delete the file info, and it should still be include in edit history metadata
		_, err := th.App.Srv().Store().FileInfo().DeleteForPost(th.Context, post.Id)
		require.NoError(t, err)

		edits, appErr := th.App.GetEditHistoryForPost(th.Context, post.Id)
		require.Nil(t, appErr)

		require.Len(t, edits, 3)

		for _, edit := range edits {
			require.Len(t, edit.FileIds, 1)
			require.Equal(t, fileInfo.Id, edit.FileIds[0])
			require.Len(t, edit.Metadata.Files, 1)
			require.Equal(t, fileInfo.Id, edit.Metadata.Files[0].Id)
			require.Greater(t, edit.Metadata.Files[0].DeleteAt, int64(0))
		}
	})
}

func TestGetEditHistoryForPostABACRedaction(t *testing.T) {
	mainHelper.Parallel(t)
	th := SetupConfig(t, func(cfg *model.Config) {
		cfg.FeatureFlags.PermissionPolicies = true
	}).InitBasic(t)

	fileInfo, appErr := th.App.UploadFile(th.Context, []byte("file contents"), th.BasicChannel.Id, "file.txt")
	require.Nil(t, appErr)

	post := &model.Post{
		ChannelId: th.BasicChannel.Id,
		Message:   "message with an attachment",
		UserId:    th.BasicUser.Id,
		FileIds:   model.StringArray{fileInfo.Id},
	}
	_, _, appErr = th.App.CreatePost(th.Context, post, th.BasicChannel, model.CreatePostFlags{SetOnline: true})
	require.Nil(t, appErr)

	_, _, appErr = th.App.PatchPost(th.Context, post.Id, &model.PostPatch{Message: new("edited")}, nil)
	require.Nil(t, appErr)

	th.App.UpdateConfig(func(cfg *model.Config) {
		*cfg.AccessControlSettings.EnableAttributeBasedAccessControl = true
	})

	mockACS := &eMocks.AccessControlServiceInterface{}
	originalACS := th.App.Srv().ch.AccessControl
	th.App.Srv().ch.AccessControl = mockACS
	t.Cleanup(func() { th.App.Srv().ch.AccessControl = originalACS })

	mockACS.On("AccessEvaluation", mock.Anything, mock.Anything).
		Return(model.AccessDecision{Decision: false}, (*model.AppError)(nil))

	rctx := th.Context.WithSession(&model.Session{UserId: th.BasicUser.Id, Roles: th.BasicUser.Roles})

	t.Run("redacts attachments for a reader denied the download action", func(t *testing.T) {
		edits, appErr := th.App.GetEditHistoryForPost(rctx, post.Id)
		require.Nil(t, appErr)
		require.NotEmpty(t, edits)

		for _, edit := range edits {
			require.Empty(t, edit.Metadata.Files)
			require.Empty(t, edit.FileIds)
			require.Equal(t, 1, edit.Metadata.RedactedFileCount)
		}
	})

	// Content flagging deletes and reports on this data on the system's behalf rather than
	// serving it to a reader, so it must keep the attachments regardless of the acting
	// reviewer's own download policy.
	t.Run("keeps attachments for content flagging", func(t *testing.T) {
		edits, appErr := th.App.getEditHistoryForPostUnrestricted(rctx, post.Id)
		require.Nil(t, appErr)
		require.NotEmpty(t, edits)

		for _, edit := range edits {
			require.Len(t, edit.Metadata.Files, 1)
			require.Equal(t, fileInfo.Id, edit.Metadata.Files[0].Id)
			require.Equal(t, model.StringArray{fileInfo.Id}, edit.FileIds)
			require.Zero(t, edit.Metadata.RedactedFileCount)
		}
	})
}

func TestPermanentDeletePost(t *testing.T) {
	mainHelper.Parallel(t)
	th := Setup(t).InitBasic(t)

	// Enable BurnOnRead feature flag
	th.App.UpdateConfig(func(cfg *model.Config) { cfg.FeatureFlags.BurnOnRead = true })

	t.Run("should permanently delete a post and its file attachment", func(t *testing.T) {
		// Create a post with a file attachment.
		teamID := th.BasicTeam.Id
		channelID := th.BasicChannel.Id
		userID := th.BasicUser.Id
		filename := "test"
		data := []byte("abcd")

		info1, err := th.App.DoUploadFile(th.Context, time.Date(2007, 2, 4, 1, 2, 3, 4, time.Local), teamID, channelID, userID, filename, data, true)
		assert.Nil(t, err)

		post := &model.Post{
			Message:       "asd",
			ChannelId:     channelID,
			PendingPostId: model.NewId() + ":" + fmt.Sprint(model.GetMillis()),
			UserId:        userID,
			CreateAt:      0,
			FileIds:       []string{info1.Id},
		}

		post, _, err = th.App.CreatePost(th.Context, post, th.BasicChannel, model.CreatePostFlags{SetOnline: true})
		assert.Nil(t, err)

		// Delete the post.
		err = th.App.PermanentDeletePost(th.Context, post.Id, userID)
		assert.Nil(t, err)

		// Wait for the cleanup routine to finish.
		time.Sleep(time.Millisecond * 100)

		// Check that the post can no longer be reached.
		_, err = th.App.GetSinglePost(th.Context, post.Id, true)
		assert.NotNil(t, err)

		// Check that the file can no longer be reached.
		_, err = th.App.GetFileInfo(th.Context, info1.Id)
		assert.NotNil(t, err)
	})

	t.Run("should permanently delete a post that is soft deleted", func(t *testing.T) {
		// Create a post with a file attachment.
		teamID := th.BasicTeam.Id
		channelID := th.BasicChannel.Id
		userID := th.BasicUser.Id
		filename := "test"
		data := []byte("abcd")

		info1, appErr := th.App.DoUploadFile(th.Context, time.Date(2007, 2, 4, 1, 2, 3, 4, time.Local), teamID, channelID, userID, filename, data, true)
		require.Nil(t, appErr)

		post := &model.Post{
			Message:       "asd",
			ChannelId:     channelID,
			PendingPostId: model.NewId() + ":" + fmt.Sprint(model.GetMillis()),
			UserId:        userID,
			CreateAt:      0,
			FileIds:       []string{info1.Id},
		}

		post, _, appErr = th.App.CreatePost(th.Context, post, th.BasicChannel, model.CreatePostFlags{SetOnline: true})
		assert.Nil(t, appErr)

		infos, err := th.App.Srv().Store().FileInfo().GetForPost(post.Id, true, true, false)
		require.NoError(t, err)
		assert.Len(t, infos, 1)

		// Soft delete the post.
		_, appErr = th.App.DeletePost(th.Context, post.Id, userID)
		assert.Nil(t, appErr)

		// Wait for the cleanup routine to finish.
		time.Sleep(time.Millisecond * 100)

		// Delete the post.
		appErr = th.App.PermanentDeletePost(th.Context, post.Id, userID)
		assert.Nil(t, appErr)

		// Check that the post can no longer be reached.
		_, appErr = th.App.GetSinglePost(th.Context, post.Id, true)
		assert.NotNil(t, appErr)

		infos, err = th.App.Srv().Store().FileInfo().GetForPost(post.Id, true, true, false)
		require.NoError(t, err)
		assert.Len(t, infos, 0)
	})

	t.Run("should permanently delete a burn-on-read post and its file attachments", func(t *testing.T) {
		// Enable feature with license
		th.App.Srv().SetLicense(model.NewTestLicenseSKU(model.LicenseShortSkuEnterpriseAdvanced))
		th.App.UpdateConfig(func(cfg *model.Config) {
			cfg.ServiceSettings.EnableBurnOnRead = new(true)
		})

		// Create a burn-on-read post with a file attachment
		teamID := th.BasicTeam.Id
		channelID := th.BasicChannel.Id
		userID := th.BasicUser.Id
		filename := "burn_on_read_file"
		data := []byte("burn on read file content")

		info1, err := th.App.DoUploadFile(th.Context, time.Date(2007, 2, 4, 1, 2, 3, 4, time.Local), teamID, channelID, userID, filename, data, true)
		require.Nil(t, err)

		post := &model.Post{
			Message:       "burn on read message with file",
			ChannelId:     channelID,
			PendingPostId: model.NewId() + ":" + fmt.Sprint(model.GetMillis()),
			UserId:        userID,
			CreateAt:      0,
			FileIds:       []string{info1.Id},
			Type:          model.PostTypeBurnOnRead,
		}
		post.AddProp(model.PostPropsExpireAt, model.GetMillis()+int64(model.DefaultExpirySeconds*1000))

		post, _, appErr := th.App.CreatePost(th.Context, post, th.BasicChannel, model.CreatePostFlags{SetOnline: true})
		require.Nil(t, appErr)
		require.Equal(t, model.PostTypeBurnOnRead, post.Type)

		// Verify that the post has empty message and file IDs (stored in TemporaryPosts)
		assert.Empty(t, post.Message)
		assert.Empty(t, post.FileIds)

		// Verify that TemporaryPost exists with original content
		tmpPost, tmpErr := th.App.Srv().Store().TemporaryPost().Get(th.Context, post.Id, true)
		require.NoError(t, tmpErr)
		require.NotNil(t, tmpPost)
		assert.Equal(t, "burn on read message with file", tmpPost.Message)
		assert.Equal(t, model.StringArray{info1.Id}, tmpPost.FileIDs)

		// Verify file info exists before deletion
		_, err = th.App.GetFileInfo(th.Context, info1.Id)
		require.Nil(t, err)

		// Permanently delete the post
		appErr = th.App.PermanentDeletePost(th.Context, post.Id, userID)
		require.Nil(t, appErr)

		// Check that the post can no longer be reached
		_, err = th.App.GetSinglePost(th.Context, post.Id, true)
		assert.NotNil(t, err)

		// Check that the file also deleted
		_, err = th.App.GetFileInfo(th.Context, info1.Id)
		assert.NotNil(t, err)

		// Verify TemporaryPost is also deleted
		_, tmpErr = th.App.Srv().Store().TemporaryPost().Get(th.Context, post.Id, true)
		assert.Error(t, tmpErr)
		assert.True(t, store.IsErrNotFound(tmpErr))
	})

	t.Run("should delete persistent notification for root post", func(t *testing.T) {
		th.App.Srv().SetLicense(getLicWithSkuShortName(model.LicenseShortSkuProfessional))
		th.App.UpdateConfig(func(cfg *model.Config) {
			*cfg.ServiceSettings.PostPriority = true
			*cfg.ServiceSettings.AllowPersistentNotifications = true
		})

		_, appErr := th.App.AddUserToChannel(th.Context, th.BasicUser2, th.BasicChannel, false)
		require.Nil(t, appErr)

		post := &model.Post{
			UserId:    th.BasicUser.Id,
			ChannelId: th.BasicChannel.Id,
			Message:   "urgent " + "@" + th.BasicUser2.Username,
			Metadata: &model.PostMetadata{
				Priority: &model.PostPriority{
					Priority:                model.NewPointer(model.PostPriorityUrgent),
					PersistentNotifications: new(true),
				},
			},
		}
		post, _, appErr = th.App.CreatePost(th.Context, post, th.BasicChannel, model.CreatePostFlags{})
		require.Nil(t, appErr)
		require.Empty(t, post.RootId, "test post must be a root post")

		// Verify persistent notification exists
		pn, err := th.App.Srv().Store().PostPersistentNotification().GetSingle(post.Id)
		require.NoError(t, err)
		require.NotNil(t, pn)

		// Permanently delete the post
		appErr = th.App.PermanentDeletePost(th.Context, post.Id, th.BasicUser.Id)
		require.Nil(t, appErr)

		// Verify persistent notification was deleted
		_, err = th.App.Srv().Store().PostPersistentNotification().GetSingle(post.Id)
		var nfErr *store.ErrNotFound
		require.Error(t, err)
		require.ErrorAs(t, err, &nfErr)
	})

	t.Run("should send unrevealed post in websocket broadcast", func(t *testing.T) {
		// Enable feature with license
		th.App.Srv().SetLicense(model.NewTestLicenseSKU(model.LicenseShortSkuEnterpriseAdvanced))
		th.App.UpdateConfig(func(cfg *model.Config) {
			cfg.ServiceSettings.EnableBurnOnRead = new(true)
		})

		// Create a burn-on-read post
		//teamID := th.BasicTeam.Id
		channelID := th.BasicChannel.Id
		userID := th.BasicUser.Id

		wsMessages, closeWS := connectFakeWebSocket(t, th, userID, "", []model.WebsocketEventType{model.WebsocketEventPostDeleted})
		defer closeWS()

		post := &model.Post{
			Message:       "burn on read message with file",
			ChannelId:     channelID,
			PendingPostId: model.NewId() + ":" + fmt.Sprint(model.GetMillis()),
			UserId:        userID,
			CreateAt:      0,
			Type:          model.PostTypeBurnOnRead,
		}
		post.AddProp(model.PostPropsExpireAt, model.GetMillis()+int64(model.DefaultExpirySeconds*1000))

		post, _, appErr := th.App.CreatePost(th.Context, post, th.BasicChannel, model.CreatePostFlags{SetOnline: true})
		require.Nil(t, appErr)
		require.Equal(t, model.PostTypeBurnOnRead, post.Type)

		appErr = th.App.PermanentDeletePost(th.Context, post.Id, userID)
		require.Nil(t, appErr)

		var received *model.WebSocketEvent
		select {
		case received = <-wsMessages:
			// the post sent in websocket payload shouldn't contain message or file IDs
			data := received.GetData()
			postJSON, ok := data["post"].(string)
			require.True(t, ok)
			var receivedPost model.Post
			err := json.Unmarshal([]byte(postJSON), &receivedPost)
			require.NoError(t, err)
			require.Equal(t, post.Id, receivedPost.Id)
			require.Equal(t, "", receivedPost.Message)
			require.Equal(t, 0, len(receivedPost.FileIds))
		case <-time.After(10 * time.Second):
			require.Fail(t, "Did not receive websocket message in time")
		}
	})
}

func TestCleanUpAfterPostDeletion(t *testing.T) {
	mainHelper.Parallel(t)
	th := Setup(t).InitBasic(t)

	appErr := th.App.JoinChannel(th.Context, th.BasicChannel, th.BasicUser.Id)
	require.Nil(t, appErr)
	appErr = th.App.JoinChannel(th.Context, th.BasicChannel, th.BasicUser2.Id)
	require.Nil(t, appErr)

	waitForPostDeleted := func(t *testing.T, messages chan *model.WebSocketEvent) *model.WebSocketEvent {
		t.Helper()

		select {
		case received := <-messages:
			return received
		case <-time.After(10 * time.Second):
			require.Fail(t, "Did not receive websocket message in time")
			return nil
		}
	}

	t.Run("post_deleted broadcast to channel members strips action integrations", func(t *testing.T) {
		post, _, appErr := th.App.CreatePost(th.Context, &model.Post{
			UserId:    th.BasicUser.Id,
			ChannelId: th.BasicChannel.Id,
			Message:   "interactive message",
			Props: model.StringInterface{
				model.PostPropsAttachments: []*model.MessageAttachment{
					{
						Text: "hello",
						Actions: []*model.PostAction{
							{
								Type: model.PostActionTypeButton,
								Name: "action",
								Integration: &model.PostActionIntegration{
									URL:     "http://localhost:8065/secret-endpoint",
									Context: map[string]any{"secret_marker": "s3cr3t"},
								},
							},
						},
					},
				},
			},
		}, th.BasicChannel, model.CreatePostFlags{})
		require.Nil(t, appErr)

		memberMessages, closeMemberWS := connectFakeWebSocket(t, th, th.BasicUser2.Id, "", []model.WebsocketEventType{model.WebsocketEventPostDeleted})
		defer closeMemberWS()

		_, appErr = th.App.DeletePost(th.Context, post.Id, th.BasicUser.Id)
		require.Nil(t, appErr)

		memberEvent := waitForPostDeleted(t, memberMessages)
		memberPostJSON, ok := memberEvent.GetData()["post"].(string)
		require.True(t, ok)
		assert.NotContains(t, memberPostJSON, "secret-endpoint")
		assert.NotContains(t, memberPostJSON, "secret_marker")
		assert.Nil(t, memberEvent.GetData()["delete_by"])

		var memberPost model.Post
		require.NoError(t, json.Unmarshal([]byte(memberPostJSON), &memberPost))
		require.Equal(t, post.Id, memberPost.Id)
		memberAttachments := memberPost.Attachments()
		require.Len(t, memberAttachments, 1)
		require.Len(t, memberAttachments[0].Actions, 1)
		assert.Equal(t, "action", memberAttachments[0].Actions[0].Name, "non-secret attachment data must be preserved")
		assert.Nil(t, memberAttachments[0].Actions[0].Integration)
	})

	t.Run("post_deleted broadcast to channel members strips mm_blocks_actions secrets", func(t *testing.T) {
		post, _, appErr := th.App.CreatePost(th.Context, &model.Post{
			UserId:    th.BasicUser.Id,
			ChannelId: th.BasicChannel.Id,
			Message:   "blocks message",
		}, th.BasicChannel, model.CreatePostFlags{})
		require.Nil(t, appErr)

		post.AddProp(model.PostPropsMmBlocksActions, map[string]any{
			"mm_blocks_act": map[string]any{
				"type":    model.MmBlocksActionTypeExternal,
				"url":     "http://localhost:8065/secret-endpoint",
				"context": map[string]any{"secret_marker": "s3cr3t"},
			},
		})

		memberMessages, closeMemberWS := connectFakeWebSocket(t, th, th.BasicUser2.Id, "", []model.WebsocketEventType{model.WebsocketEventPostDeleted})
		defer closeMemberWS()

		appErr = th.App.CleanUpAfterPostDeletion(th.Context, post, th.BasicUser.Id)
		require.Nil(t, appErr)

		memberEvent := waitForPostDeleted(t, memberMessages)
		memberPostJSON, ok := memberEvent.GetData()["post"].(string)
		require.True(t, ok)
		assert.NotContains(t, memberPostJSON, "secret-endpoint")
		assert.NotContains(t, memberPostJSON, "secret_marker")

		var memberPost model.Post
		require.NoError(t, json.Unmarshal([]byte(memberPostJSON), &memberPost))
		assert.Equal(t, post.Id, memberPost.Id)
		assert.Nil(t, memberPost.GetProp(model.PostPropsMmBlocksActions))
	})

	t.Run("burn-on-read post deletion is still broadcast when the temporary post is gone", func(t *testing.T) {
		th.App.Srv().SetLicense(model.NewTestLicenseSKU(model.LicenseShortSkuEnterpriseAdvanced))
		th.App.UpdateConfig(func(cfg *model.Config) {
			cfg.ServiceSettings.EnableBurnOnRead = new(true)
		})

		post := &model.Post{
			Message:       "burn on read message #tag",
			ChannelId:     th.BasicChannel.Id,
			PendingPostId: model.NewId() + ":" + fmt.Sprint(model.GetMillis()),
			UserId:        th.BasicUser.Id,
			Type:          model.PostTypeBurnOnRead,
		}
		post.AddProp(model.PostPropsExpireAt, model.GetMillis()+int64(model.DefaultExpirySeconds*1000))

		post, _, appErr := th.App.CreatePost(th.Context, post, th.BasicChannel, model.CreatePostFlags{SetOnline: true})
		require.Nil(t, appErr)
		require.Equal(t, model.PostTypeBurnOnRead, post.Type)

		require.NoError(t, th.App.Srv().Store().TemporaryPost().Delete(th.Context, post.Id))

		memberMessages, closeMemberWS := connectFakeWebSocket(t, th, th.BasicUser2.Id, "", []model.WebsocketEventType{model.WebsocketEventPostDeleted})
		defer closeMemberWS()

		appErr = th.App.CleanUpAfterPostDeletion(th.Context, post, th.BasicUser.Id)
		require.Nil(t, appErr)

		memberEvent := waitForPostDeleted(t, memberMessages)
		memberPostJSON, ok := memberEvent.GetData()["post"].(string)
		require.True(t, ok)

		var memberPost model.Post
		require.NoError(t, json.Unmarshal([]byte(memberPostJSON), &memberPost))
		assert.Equal(t, post.Id, memberPost.Id)
		assert.Empty(t, memberPost.Message)
		assert.Empty(t, memberPost.Hashtags)
	})
}

func TestSendTestMessage(t *testing.T) {
	mainHelper.Parallel(t)
	th := Setup(t).InitBasic(t)

	t.Run("Should create the post with the correct prop", func(t *testing.T) {
		post, result := th.App.SendTestMessage(th.Context, th.BasicUser.Id)
		assert.Nil(t, result)
		assert.NotEmpty(t, post.GetProp(model.PostPropsForceNotification))
	})
}

func TestPopulateEditHistoryFileMetadata(t *testing.T) {
	mainHelper.Parallel(t)
	th := Setup(t).InitBasic(t)

	t.Run("should populate file metadata for all posts", func(t *testing.T) {
		fileInfo1, err := th.App.Srv().Store().FileInfo().Save(th.Context,
			&model.FileInfo{
				CreatorId: th.BasicUser.Id,
				Path:      "path.txt",
			})
		require.NoError(t, err)

		fileInfo2, err := th.App.Srv().Store().FileInfo().Save(th.Context,
			&model.FileInfo{
				CreatorId: th.BasicUser.Id,
				Path:      "path.txt",
			})
		require.NoError(t, err)

		post1 := th.CreatePost(t, th.BasicChannel, func(post *model.Post) {
			post.FileIds = model.StringArray{fileInfo1.Id}
		})

		post2 := th.CreatePost(t, th.BasicChannel, func(post *model.Post) {
			post.FileIds = model.StringArray{fileInfo2.Id}
		})

		appErr := th.App.populateEditHistoryFileMetadata(th.Context, []*model.Post{post1, post2}, th.BasicUser.Id)
		require.Nil(t, appErr)

		require.Len(t, post1.Metadata.Files, 1)
		require.Equal(t, fileInfo1.Id, post1.Metadata.Files[0].Id)

		require.Len(t, post2.Metadata.Files, 1)
		require.Equal(t, fileInfo2.Id, post2.Metadata.Files[0].Id)
	})

	t.Run("should populate file metadata even for deleted posts", func(t *testing.T) {
		fileInfo1, err := th.App.Srv().Store().FileInfo().Save(th.Context,
			&model.FileInfo{
				CreatorId: th.BasicUser.Id,
				Path:      "path.txt",
			})
		require.NoError(t, err)

		fileInfo2, err := th.App.Srv().Store().FileInfo().Save(th.Context,
			&model.FileInfo{
				CreatorId: th.BasicUser.Id,
				Path:      "path.txt",
			})
		require.NoError(t, err)

		post1 := th.CreatePost(t, th.BasicChannel, func(post *model.Post) {
			post.FileIds = model.StringArray{fileInfo1.Id}
		})

		post2 := th.CreatePost(t, th.BasicChannel, func(post *model.Post) {
			post.FileIds = model.StringArray{fileInfo2.Id}
		})

		_, appErr := th.App.DeletePost(th.Context, post1.Id, th.BasicUser.Id)
		require.Nil(t, appErr)

		_, appErr = th.App.DeletePost(th.Context, post2.Id, th.BasicUser.Id)
		require.Nil(t, appErr)

		appErr = th.App.populateEditHistoryFileMetadata(th.Context, []*model.Post{post1, post2}, th.BasicUser.Id)
		require.Nil(t, appErr)

		require.Len(t, post1.Metadata.Files, 1)
		require.Equal(t, fileInfo1.Id, post1.Metadata.Files[0].Id)

		require.Len(t, post2.Metadata.Files, 1)
		require.Equal(t, fileInfo2.Id, post2.Metadata.Files[0].Id)
	})

	t.Run("should populate file metadata even for deleted fileInfos", func(t *testing.T) {
		fileInfo1, err := th.App.Srv().Store().FileInfo().Save(th.Context,
			&model.FileInfo{
				CreatorId: th.BasicUser.Id,
				Path:      "path.txt",
			})
		require.NoError(t, err)

		fileInfo2, err := th.App.Srv().Store().FileInfo().Save(th.Context,
			&model.FileInfo{
				CreatorId: th.BasicUser.Id,
				Path:      "path.txt",
			})
		require.NoError(t, err)

		post1 := th.CreatePost(t, th.BasicChannel, func(post *model.Post) {
			post.FileIds = model.StringArray{fileInfo1.Id}
		})

		post2 := th.CreatePost(t, th.BasicChannel, func(post *model.Post) {
			post.FileIds = model.StringArray{fileInfo2.Id}
		})

		_, err = th.App.Srv().Store().FileInfo().DeleteForPost(th.Context, post1.Id)
		require.NoError(t, err)

		_, err = th.App.Srv().Store().FileInfo().DeleteForPost(th.Context, post2.Id)
		require.NoError(t, err)

		appErr := th.App.populateEditHistoryFileMetadata(th.Context, []*model.Post{post1, post2}, th.BasicUser.Id)
		require.Nil(t, appErr)

		require.Len(t, post1.Metadata.Files, 1)
		require.Equal(t, fileInfo1.Id, post1.Metadata.Files[0].Id)
		require.Greater(t, post1.Metadata.Files[0].DeleteAt, int64(0))

		require.Len(t, post2.Metadata.Files, 1)
		require.Equal(t, fileInfo2.Id, post2.Metadata.Files[0].Id)
		require.Greater(t, post2.Metadata.Files[0].DeleteAt, int64(0))
	})
}

func TestFilterPostsByChannelPermissions(t *testing.T) {
	mainHelper.Parallel(t)
	th := Setup(t).InitBasic(t)

	th.App.UpdateConfig(func(cfg *model.Config) {
		*cfg.GuestAccountsSettings.Enable = true
	})

	guestUser := th.CreateGuest(t)
	_, _, appErr := th.App.AddUserToTeam(th.Context, th.BasicTeam.Id, guestUser.Id, "")
	require.Nil(t, appErr)

	privateChannel := th.CreatePrivateChannel(t, th.BasicTeam)

	_, appErr = th.App.AddUserToChannel(th.Context, guestUser, privateChannel, false)
	require.Nil(t, appErr)
	_, appErr = th.App.AddUserToChannel(th.Context, guestUser, th.BasicChannel, false)
	require.Nil(t, appErr)

	post1 := th.CreatePost(t, th.BasicChannel)
	post2 := th.CreatePost(t, privateChannel)
	post3 := th.CreatePost(t, th.BasicChannel)

	t.Run("should filter posts when user has read_channel_content permission", func(t *testing.T) {
		postList := model.NewPostList()
		postList.Posts[post1.Id] = post1
		postList.Posts[post2.Id] = post2
		postList.Posts[post3.Id] = post3
		postList.Order = []string{post1.Id, post2.Id, post3.Id}

		allPostHaveMembership, appErr := th.App.FilterPostsByChannelPermissions(th.Context, postList, th.BasicUser.Id)
		require.Nil(t, appErr)
		require.Len(t, postList.Posts, 3)
		require.Len(t, postList.Order, 3)
		require.True(t, allPostHaveMembership)
	})

	t.Run("should filter posts when guest has read_channel_content permission", func(t *testing.T) {
		postList := model.NewPostList()
		postList.Posts[post1.Id] = post1
		postList.Posts[post2.Id] = post2
		postList.Posts[post3.Id] = post3
		postList.Order = []string{post1.Id, post2.Id, post3.Id}

		allPostHaveMembership, appErr := th.App.FilterPostsByChannelPermissions(th.Context, postList, guestUser.Id)
		require.Nil(t, appErr)
		require.Len(t, postList.Posts, 3)
		require.Len(t, postList.Order, 3)
		require.True(t, allPostHaveMembership)
	})

	t.Run("should filter posts when guest does not have read_channel_content permission", func(t *testing.T) {
		channelGuestRole, appErr := th.App.GetRoleByName(th.Context, model.ChannelGuestRoleId)
		require.Nil(t, appErr)

		originalPermissions := make([]string, len(channelGuestRole.Permissions))
		copy(originalPermissions, channelGuestRole.Permissions)

		newPermissions := []string{}
		for _, perm := range channelGuestRole.Permissions {
			if perm != model.PermissionReadChannelContent.Id && perm != model.PermissionReadChannel.Id {
				newPermissions = append(newPermissions, perm)
			}
		}

		_, appErr = th.App.PatchRole(channelGuestRole, &model.RolePatch{
			Permissions: &newPermissions,
		})
		require.Nil(t, appErr)

		defer func() {
			_, err := th.App.PatchRole(channelGuestRole, &model.RolePatch{
				Permissions: &originalPermissions,
			})
			require.Nil(t, err)
		}()

		postList := model.NewPostList()
		postList.Posts[post1.Id] = post1
		postList.Posts[post2.Id] = post2
		postList.Posts[post3.Id] = post3
		postList.Order = []string{post1.Id, post2.Id, post3.Id}

		allPostHaveMembership, appErr := th.App.FilterPostsByChannelPermissions(th.Context, postList, guestUser.Id)
		require.Nil(t, appErr)
		require.Len(t, postList.Posts, 0)
		require.Len(t, postList.Order, 0)
		require.True(t, allPostHaveMembership)
	})

	t.Run("should handle empty post list", func(t *testing.T) {
		postList := model.NewPostList()
		allPostHaveMembership, appErr := th.App.FilterPostsByChannelPermissions(th.Context, postList, th.BasicUser.Id)
		require.Nil(t, appErr)
		require.Len(t, postList.Posts, 0)
		require.Len(t, postList.Order, 0)
		require.True(t, allPostHaveMembership)
	})

	t.Run("should handle nil post list", func(t *testing.T) {
		_, appErr := th.App.FilterPostsByChannelPermissions(th.Context, nil, th.BasicUser.Id)
		require.Nil(t, appErr)
	})

	t.Run("should handle posts with empty channel IDs", func(t *testing.T) {
		postList := model.NewPostList()
		postWithoutChannel := &model.Post{
			Id:        model.NewId(),
			ChannelId: "",
			Message:   "test",
		}
		postList.Posts[postWithoutChannel.Id] = postWithoutChannel
		postList.Order = []string{postWithoutChannel.Id}

		allPostHaveMembership, appErr := th.App.FilterPostsByChannelPermissions(th.Context, postList, th.BasicUser.Id)
		require.Nil(t, appErr)
		require.Len(t, postList.Posts, 0)
		require.Len(t, postList.Order, 0)
		require.True(t, allPostHaveMembership)
	})

	t.Run("should handle posts from non-existent channels", func(t *testing.T) {
		postList := model.NewPostList()
		postWithInvalidChannel := &model.Post{
			Id:        model.NewId(),
			ChannelId: model.NewId(),
			Message:   "test",
		}
		postList.Posts[postWithInvalidChannel.Id] = postWithInvalidChannel
		postList.Order = []string{postWithInvalidChannel.Id}

		allPostHaveMembership, appErr := th.App.FilterPostsByChannelPermissions(th.Context, postList, th.BasicUser.Id)
		require.Nil(t, appErr)
		require.Len(t, postList.Posts, 0)
		require.Len(t, postList.Order, 0)
		require.True(t, allPostHaveMembership)
	})
}

func TestPublishPostRevealedEventToAuthorSanitizesAfterPreviewLookupFailure(t *testing.T) {
	mainHelper.Parallel(t)
	th := SetupConfig(t, func(cfg *model.Config) {
		cfg.FeatureFlags.PermissionPolicies = true
	}).InitBasic(t)

	th.App.UpdateConfig(func(cfg *model.Config) {
		*cfg.AccessControlSettings.EnableAttributeBasedAccessControl = true
	})

	mockACS := &eMocks.AccessControlServiceInterface{}
	originalACS := th.App.Srv().ch.AccessControl
	th.App.Srv().ch.AccessControl = mockACS
	t.Cleanup(func() { th.App.Srv().ch.AccessControl = originalACS })
	mockACS.On("AccessEvaluation", mock.Anything, mock.Anything).
		Return(model.AccessDecision{Decision: false}, (*model.AppError)(nil))

	privateChannel := th.CreatePrivateChannel(t, th.BasicTeam, func(channel *model.Channel) {
		channel.CreatorId = th.BasicUser2.Id
	})

	fileID := model.NewId()
	fileName := "secret-attachment-" + fileID + ".txt"
	previewBody := "previewed-secret-" + model.NewId()

	post := &model.Post{
		Id:        model.NewId(),
		UserId:    th.BasicUser.Id,
		ChannelId: th.BasicChannel.Id,
		Message:   "revealed body",
		FileIds:   model.StringArray{fileID},
		Metadata: &model.PostMetadata{
			Files: []*model.FileInfo{{
				Id:   fileID,
				Name: fileName,
			}},
			Embeds: []*model.PostEmbed{{
				Type: model.PostEmbedPermalink,
				Data: &model.PreviewPost{
					PostID: model.NewId(),
					Post: &model.Post{
						Id:        model.NewId(),
						ChannelId: model.NewId(),
						Message:   previewBody,
					},
				},
			}},
		},
	}
	post.AddProp(model.PostPropsChannelMentions, map[string]any{
		privateChannel.Name: map[string]any{
			"display_name": privateChannel.DisplayName,
			"team_name":    th.BasicTeam.Name,
		},
	})

	var published *model.WebSocketEvent
	th.Server.Platform().SetPrePublishHook(func(message *model.WebSocketEvent) {
		published = message
	})

	rctx := th.Context.WithSession(&model.Session{UserId: th.BasicUser.Id, Roles: th.BasicUser.Roles})
	require.NoError(t, th.App.publishPostRevealedEventToAuthor(rctx, post, th.BasicUser2.Id, ""))
	require.NotNil(t, published)

	postJSON, ok := published.GetData()["post"].(string)
	require.True(t, ok)
	require.NotContains(t, postJSON, previewBody)
	require.NotContains(t, postJSON, privateChannel.DisplayName)
	require.NotContains(t, postJSON, privateChannel.Name)
	require.NotContains(t, postJSON, fileName)
	require.NotContains(t, postJSON, fileID)
}

func TestRevealPost(t *testing.T) {
	th := Setup(t).InitBasic(t)

	// Enable BurnOnRead feature flag
	th.App.UpdateConfig(func(cfg *model.Config) { cfg.FeatureFlags.BurnOnRead = true })

	// Helper to create a burn-on-read post
	createBurnOnReadPost := func() *model.Post {
		post := &model.Post{
			ChannelId: th.BasicChannel.Id,
			UserId:    th.BasicUser.Id,
			Message:   "burn on read message",
			Type:      model.PostTypeBurnOnRead,
		}
		post.AddProp(model.PostPropsExpireAt, model.GetMillis()+int64(model.DefaultExpirySeconds*1000))

		createdPost, _, appErr := th.App.CreatePost(th.Context, post, th.BasicChannel, model.CreatePostFlags{})
		require.Nil(t, appErr)
		require.NotNil(t, createdPost)
		return createdPost
	}

	// Helper to create a regular post
	createRegularPost := func() *model.Post {
		post := &model.Post{
			ChannelId: th.BasicChannel.Id,
			UserId:    th.BasicUser.Id,
			Message:   "regular message",
		}
		createdPost, _, appErr := th.App.CreatePost(th.Context, post, th.BasicChannel, model.CreatePostFlags{})
		require.Nil(t, appErr)
		require.NotNil(t, createdPost)
		return createdPost
	}

	// Create a second user for testing
	user2 := th.CreateUser(t)
	th.LinkUserToTeam(t, user2, th.BasicTeam)
	th.AddUserToChannel(t, user2, th.BasicChannel)

	t.Run("post type non burn on read", func(t *testing.T) {
		regularPost := createRegularPost()

		revealedPost, err := th.App.RevealPost(th.Context, regularPost, user2.Id, "")
		require.Error(t, err)
		require.Nil(t, revealedPost)
		var appErr *model.AppError
		require.ErrorAs(t, err, &appErr)
		require.Equal(t, "app.reveal_post.not_burn_on_read.app_error", appErr.Id)
		require.Equal(t, http.StatusBadRequest, appErr.StatusCode)
	})

	t.Run("post doesn't have required prop", func(t *testing.T) {
		enableBoRFeature(th)

		// Create a burn-on-read post without expire_at prop
		post := &model.Post{
			ChannelId: th.BasicChannel.Id,
			UserId:    th.BasicUser.Id,
			Message:   "burn on read message",
			Type:      model.PostTypeBurnOnRead,
		}

		// First save the post normally (which will add expire_at automatically)
		createdPost, _, appErr := th.App.CreatePost(th.Context, post, th.BasicChannel, model.CreatePostFlags{})
		require.Nil(t, appErr)

		// Now manually remove the expire_at prop to test missing prop scenario
		createdPost.SetProps(make(model.StringInterface))

		revealedPost, err := th.App.RevealPost(th.Context, createdPost, user2.Id, "")
		require.Error(t, err)
		require.Nil(t, revealedPost)
		require.ErrorAs(t, err, &appErr)
		require.Equal(t, "app.reveal_post.missing_expire_at.app_error", appErr.Id)
		require.Equal(t, http.StatusBadRequest, appErr.StatusCode)
	})

	t.Run("post with invalid expire_at prop type", func(t *testing.T) {
		enableBoRFeature(th)

		post := createBurnOnReadPost()

		// Manually set invalid expire_at type
		post.SetProps(make(model.StringInterface))
		post.AddProp(model.PostPropsExpireAt, "invalid_string")

		revealedPost, err := th.App.RevealPost(th.Context, post, user2.Id, "")
		require.Error(t, err)
		require.Nil(t, revealedPost)
		var appErr *model.AppError
		require.ErrorAs(t, err, &appErr)
		require.Equal(t, "app.reveal_post.missing_expire_at.app_error", appErr.Id)
	})

	t.Run("post with zero expire_at", func(t *testing.T) {
		enableBoRFeature(th)

		post := createBurnOnReadPost()

		// Manually set zero expire_at
		post.SetProps(make(model.StringInterface))
		post.AddProp(model.PostPropsExpireAt, float64(0))

		revealedPost, err := th.App.RevealPost(th.Context, post, user2.Id, "")
		require.Error(t, err)
		require.Nil(t, revealedPost)
		var appErr *model.AppError
		require.ErrorAs(t, err, &appErr)
		require.Equal(t, "app.reveal_post.missing_expire_at.app_error", appErr.Id)
	})

	t.Run("read receipt does not exist", func(t *testing.T) {
		enableBoRFeature(th)

		post := createBurnOnReadPost()

		revealedPost, err := th.App.RevealPost(th.Context, post, user2.Id, "")
		require.NoError(t, err)
		require.NotNil(t, revealedPost)
		require.Equal(t, "burn on read message", revealedPost.Message)
		require.NotNil(t, revealedPost.Metadata)
		require.NotZero(t, revealedPost.Metadata.ExpireAt)

		// Verify read receipt was created
		receipt, err := th.App.Srv().Store().ReadReceipt().Get(th.Context, post.Id, user2.Id)
		require.NoError(t, err)
		require.NotNil(t, receipt)
		require.Equal(t, post.Id, receipt.PostID)
		require.Equal(t, user2.Id, receipt.UserID)
		require.Equal(t, revealedPost.Metadata.ExpireAt, receipt.ExpireAt)
	})

	t.Run("read receipt exists and not expired", func(t *testing.T) {
		enableBoRFeature(th)

		post := createBurnOnReadPost()

		// First reveal to create receipt
		revealedPost1, err := th.App.RevealPost(th.Context, post, user2.Id, "")
		require.NoError(t, err)
		require.NotNil(t, revealedPost1)
		require.NotZero(t, revealedPost1.Metadata.ExpireAt)

		// Reveal again - should succeed and return the same post
		revealedPost2, err := th.App.RevealPost(th.Context, post, user2.Id, "")
		require.NoError(t, err)
		require.NotNil(t, revealedPost2)
		require.Equal(t, "burn on read message", revealedPost2.Message)
		require.NotNil(t, revealedPost2.Metadata)
		require.Equal(t, revealedPost1.Metadata.ExpireAt, revealedPost2.Metadata.ExpireAt)
	})

	t.Run("read receipt exists but expired", func(t *testing.T) {
		enableBoRFeature(th)

		post := createBurnOnReadPost()

		// Create an expired read receipt
		expiredReceipt := &model.ReadReceipt{
			UserID:   user2.Id,
			PostID:   post.Id,
			ExpireAt: model.GetMillis() - 1000, // Expired 1 second ago
		}
		_, err := th.App.Srv().Store().ReadReceipt().Save(th.Context, expiredReceipt)
		require.NoError(t, err)

		revealedPost, err := th.App.RevealPost(th.Context, post, user2.Id, "")
		require.Error(t, err)
		require.Nil(t, revealedPost)
		var appErr *model.AppError
		require.ErrorAs(t, err, &appErr)
		require.Equal(t, "app.reveal_post.read_receipt_expired.error", appErr.Id)
		require.Equal(t, http.StatusForbidden, appErr.StatusCode)
	})

	t.Run("post expired", func(t *testing.T) {
		post := createBurnOnReadPost()

		// Manually set expired expire_at
		post.SetProps(make(model.StringInterface))
		post.AddProp(model.PostPropsExpireAt, model.GetMillis()-1000)

		revealedPost, err := th.App.RevealPost(th.Context, post, user2.Id, "")
		require.Error(t, err)
		require.Nil(t, revealedPost)
		var appErr *model.AppError
		require.ErrorAs(t, err, &appErr)
		require.Equal(t, "app.reveal_post.post_expired.app_error", appErr.Id)
		require.Equal(t, http.StatusBadRequest, appErr.StatusCode)
	})

	t.Run("revealed post preserves existing metadata", func(t *testing.T) {
		enableBoRFeature(th)

		fileBytes := []byte("test")
		fileInfo, appErr := th.App.UploadFile(th.Context, fileBytes, th.BasicChannel.Id, "file.txt")
		require.Nil(t, appErr)

		post := &model.Post{
			ChannelId: th.BasicChannel.Id,
			UserId:    th.BasicUser.Id,
			Message:   "burn on read message",
			Type:      model.PostTypeBurnOnRead,
			FileIds:   model.StringArray{fileInfo.Id},
		}
		post.AddProp(model.PostPropsExpireAt, model.GetMillis()+int64(model.DefaultExpirySeconds*1000))

		createdPost, _, appErr := th.App.CreatePost(th.Context, post, th.BasicChannel, model.CreatePostFlags{})
		require.Nil(t, appErr)
		require.NotNil(t, createdPost)

		revealedPost, err := th.App.RevealPost(th.Context, createdPost, user2.Id, "")
		require.NoError(t, err)
		require.NotNil(t, revealedPost)
		require.NotNil(t, revealedPost.Metadata)
		require.NotZero(t, revealedPost.Metadata.ExpireAt)
		require.Len(t, revealedPost.Metadata.Files, 1)
	})

	t.Run("updateTemporaryPostIfAllRead bypasses cache to get fresh data", func(t *testing.T) {
		enableBoRFeature(th)

		// Create a third user to have multiple recipients
		user3 := th.CreateUser(t)
		th.LinkUserToTeam(t, user3, th.BasicTeam)
		th.AddUserToChannel(t, user3, th.BasicChannel)

		post := createBurnOnReadPost()

		// Get initial TemporaryPost ExpireAt (should be max TTL - 24 hours)
		tmpPostInitial, err := th.App.Srv().Store().TemporaryPost().Get(th.Context, post.Id, true)
		require.NoError(t, err)
		initialExpireAt := tmpPostInitial.ExpireAt

		// First reveal by user2 creates a read receipt
		_, err = th.App.RevealPost(th.Context, post, user2.Id, "")
		require.NoError(t, err)

		// Get the read receipt's ExpireAt (should be 5 minutes)
		receipt, err := th.App.Srv().Store().ReadReceipt().Get(th.Context, post.Id, user2.Id)
		require.NoError(t, err)

		// Verify receipt ExpireAt is less than initial tmpPost ExpireAt (5 minutes vs 24 hours)
		require.Less(t, receipt.ExpireAt, initialExpireAt)

		// At this point, user3 hasn't revealed yet, so TemporaryPost shouldn't be updated
		tmpPostAfterFirstReveal, err := th.App.Srv().Store().TemporaryPost().Get(th.Context, post.Id, false)
		require.NoError(t, err)
		require.Equal(t, initialExpireAt, tmpPostAfterFirstReveal.ExpireAt)

		// Now user3 reveals - this should trigger updateTemporaryPostIfAllRead
		_, err = th.App.RevealPost(th.Context, post, user3.Id, "")
		require.NoError(t, err)

		// Fetch the TemporaryPost with cache bypass to verify it was updated
		tmpPostAfterAllReveal, err := th.App.Srv().Store().TemporaryPost().Get(th.Context, post.Id, false)
		require.NoError(t, err)

		// Verify the ExpireAt was updated to match the shortest receipt ExpireAt
		require.Less(t, tmpPostAfterAllReveal.ExpireAt, initialExpireAt)
		// Should be close to the first recipient's ExpireAt (within a few ms due to timing)
		require.InDelta(t, receipt.ExpireAt, tmpPostAfterAllReveal.ExpireAt, 10000) // 10 second tolerance
	})
}

func TestBurnPost(t *testing.T) {
	th := Setup(t).InitBasic(t)

	// Enable BurnOnRead feature flag
	th.App.UpdateConfig(func(cfg *model.Config) { cfg.FeatureFlags.BurnOnRead = true })

	// feature flag, configuration and license is not checked for this feature
	// so we set these to enable the feature to create a burn on read post
	th.App.Srv().SetLicense(model.NewTestLicenseSKU(model.LicenseShortSkuEnterpriseAdvanced))
	th.App.UpdateConfig(func(cfg *model.Config) {
		cfg.ServiceSettings.EnableBurnOnRead = new(true)
	})

	th.AddUserToChannel(t, th.BasicUser, th.BasicChannel)  // author of the post
	th.AddUserToChannel(t, th.BasicUser2, th.BasicChannel) // recipient of the post

	// Helper to create a burn-on-read post
	createBurnOnReadPost := func() *model.Post {
		post := &model.Post{
			ChannelId: th.BasicChannel.Id,
			UserId:    th.BasicUser.Id,
			Message:   "burn on read message",
			Type:      model.PostTypeBurnOnRead,
		}
		post.AddProp(model.PostPropsExpireAt, model.GetMillis()+int64(model.DefaultExpirySeconds*1000))

		createdPost, _, appErr := th.App.CreatePost(th.Context, post, th.BasicChannel, model.CreatePostFlags{})
		require.Nil(t, appErr)
		require.NotNil(t, createdPost)
		return createdPost
	}

	// Helper to create a regular post
	createRegularPost := func() *model.Post {
		post := &model.Post{
			ChannelId: th.BasicChannel.Id,
			UserId:    th.BasicUser.Id,
			Message:   "regular message",
		}
		createdPost, _, appErr := th.App.CreatePost(th.Context, post, th.BasicChannel, model.CreatePostFlags{})
		require.Nil(t, appErr)
		require.NotNil(t, createdPost)
		return createdPost
	}

	t.Run("burn on read post", func(t *testing.T) {
		post := createBurnOnReadPost()

		appErr := th.App.BurnPost(th.Context, post, th.BasicUser.Id, "")
		require.Nil(t, appErr)

		// Verify post is deleted
		post, err := th.App.Srv().Store().Post().GetSingle(th.Context, post.Id, false)
		require.Error(t, err)
		require.Nil(t, post)
		require.True(t, store.IsErrNotFound(err))
	})

	t.Run("regular post", func(t *testing.T) {
		post := createRegularPost()

		appErr := th.App.BurnPost(th.Context, post, th.BasicUser.Id, "")
		require.NotNil(t, appErr)
		require.Equal(t, "app.burn_post.not_burn_on_read.app_error", appErr.Id)
	})

	t.Run("read receipt does not exist", func(t *testing.T) {
		post := createBurnOnReadPost()

		appErr := th.App.BurnPost(th.Context, post, th.BasicUser2.Id, "")
		require.NotNil(t, appErr)
		require.Equal(t, "app.burn_post.not_revealed.app_error", appErr.Id)
	})

	t.Run("read receipt exists but expired", func(t *testing.T) {
		post := createBurnOnReadPost()

		// Create an expired read receipt
		expiredTime := model.GetMillis() - 1000 // Expired 1 second ago
		expiredReceipt := &model.ReadReceipt{
			UserID:   th.BasicUser2.Id,
			PostID:   post.Id,
			ExpireAt: expiredTime,
		}
		_, err := th.App.Srv().Store().ReadReceipt().Save(th.Context, expiredReceipt)
		require.NoError(t, err)

		appErr := th.App.BurnPost(th.Context, post, th.BasicUser2.Id, "")
		require.Nil(t, appErr) // this is a no-op

		// Verify receipt ExpireAt is unchanged (no-op)
		receipt, err := th.App.Srv().Store().ReadReceipt().Get(th.Context, post.Id, th.BasicUser2.Id)
		require.NoError(t, err)
		require.Equal(t, expiredTime, receipt.ExpireAt)
	})

	t.Run("read receipt exists and not expired", func(t *testing.T) {
		post := createBurnOnReadPost()

		// Create a read receipt that is not expired
		notExpiredReceipt := &model.ReadReceipt{
			UserID:   th.BasicUser2.Id,
			PostID:   post.Id,
			ExpireAt: model.GetMillis() + 10000, // Not expired 10 seconds from now
		}
		_, err := th.App.Srv().Store().ReadReceipt().Save(th.Context, notExpiredReceipt)
		require.NoError(t, err)

		appErr := th.App.BurnPost(th.Context, post, th.BasicUser2.Id, "")
		require.Nil(t, appErr)

		// Verify receipt ExpireAt is updated to current time
		receipt, err := th.App.Srv().Store().ReadReceipt().Get(th.Context, post.Id, th.BasicUser2.Id)
		require.NoError(t, err)
		require.LessOrEqual(t, receipt.ExpireAt, model.GetMillis())
	})
}

func TestGetFlaggedPostsWithExpiredBurnOnRead(t *testing.T) {
	th := Setup(t).InitBasic(t)

	// Enable BurnOnRead feature flag
	th.App.UpdateConfig(func(cfg *model.Config) { cfg.FeatureFlags.BurnOnRead = true })

	// Create a second user for testing
	user2 := th.CreateUser(t)
	th.LinkUserToTeam(t, user2, th.BasicTeam)
	th.AddUserToChannel(t, user2, th.BasicChannel)

	t.Run("expired burn-on-read post should not be returned in flagged posts", func(t *testing.T) {
		enableBoRFeature(th)

		// Create a burn-on-read post
		borPost := &model.Post{
			ChannelId: th.BasicChannel.Id,
			UserId:    th.BasicUser.Id,
			Message:   "burn on read message",
			Type:      model.PostTypeBurnOnRead,
		}
		borPost.AddProp(model.PostPropsExpireAt, model.GetMillis()+int64(10*1000)) // 10 seconds

		createdPost, _, appErr := th.App.CreatePost(th.Context, borPost, th.BasicChannel, model.CreatePostFlags{})
		require.Nil(t, appErr)
		require.NotNil(t, createdPost)

		// User2 reveals the post
		revealedPost, err := th.App.RevealPost(th.Context, createdPost, user2.Id, "")
		require.NoError(t, err)
		require.NotNil(t, revealedPost)

		// User2 saves/flags the post
		preference := model.Preference{
			UserId:   user2.Id,
			Category: model.PreferenceCategoryFlaggedPost,
			Name:     createdPost.Id,
			Value:    "true",
		}
		err = th.App.Srv().Store().Preference().Save(model.Preferences{preference})
		require.NoError(t, err)

		// Verify post appears in flagged posts before expiration
		flaggedPosts, appErr := th.App.GetFlaggedPosts(th.Context, user2.Id, 0, 10)
		require.Nil(t, appErr)
		require.NotNil(t, flaggedPosts)
		require.Contains(t, flaggedPosts.Order, createdPost.Id)
		require.NotNil(t, flaggedPosts.Posts[createdPost.Id])

		// Simulate expiration by updating the receipt's ExpireAt to the past
		receipt, err := th.App.Srv().Store().ReadReceipt().Get(th.Context, createdPost.Id, user2.Id)
		require.NoError(t, err)
		require.NotNil(t, receipt)

		receipt.ExpireAt = model.GetMillis() - 1000 // 1 second in the past
		_, err = th.App.Srv().Store().ReadReceipt().Update(th.Context, receipt)
		require.NoError(t, err)

		// Get flagged posts again - expired post should be filtered out
		flaggedPosts, appErr = th.App.GetFlaggedPosts(th.Context, user2.Id, 0, 10)
		require.Nil(t, appErr)
		require.NotNil(t, flaggedPosts)
		require.NotContains(t, flaggedPosts.Order, createdPost.Id, "Expired burn-on-read post should not be in flagged posts")
		require.Nil(t, flaggedPosts.Posts[createdPost.Id], "Expired burn-on-read post should not be in posts map")
	})

	t.Run("expired burn-on-read post should not be returned in flagged posts for team", func(t *testing.T) {
		enableBoRFeature(th)

		// Create a burn-on-read post
		borPost := &model.Post{
			ChannelId: th.BasicChannel.Id,
			UserId:    th.BasicUser.Id,
			Message:   "burn on read team message",
			Type:      model.PostTypeBurnOnRead,
		}
		borPost.AddProp(model.PostPropsExpireAt, model.GetMillis()+int64(10*1000))

		createdPost, _, appErr := th.App.CreatePost(th.Context, borPost, th.BasicChannel, model.CreatePostFlags{})
		require.Nil(t, appErr)

		// User2 reveals and flags the post
		revealedPost, err := th.App.RevealPost(th.Context, createdPost, user2.Id, "")
		require.NoError(t, err)
		require.NotNil(t, revealedPost)

		preference := model.Preference{
			UserId:   user2.Id,
			Category: model.PreferenceCategoryFlaggedPost,
			Name:     createdPost.Id,
			Value:    "true",
		}
		err = th.App.Srv().Store().Preference().Save(model.Preferences{preference})
		require.NoError(t, err)

		// Expire the receipt
		receipt, err := th.App.Srv().Store().ReadReceipt().Get(th.Context, createdPost.Id, user2.Id)
		require.NoError(t, err)
		receipt.ExpireAt = model.GetMillis() - 1000
		_, err = th.App.Srv().Store().ReadReceipt().Update(th.Context, receipt)
		require.NoError(t, err)

		// Get flagged posts for team
		flaggedPosts, appErr := th.App.GetFlaggedPostsForTeam(th.Context, user2.Id, th.BasicTeam.Id, 0, 10)
		require.Nil(t, appErr)
		require.NotContains(t, flaggedPosts.Order, createdPost.Id)
	})

	t.Run("expired burn-on-read post should not be returned in flagged posts for channel", func(t *testing.T) {
		enableBoRFeature(th)

		// Create a burn-on-read post
		borPost := &model.Post{
			ChannelId: th.BasicChannel.Id,
			UserId:    th.BasicUser.Id,
			Message:   "burn on read channel message",
			Type:      model.PostTypeBurnOnRead,
		}
		borPost.AddProp(model.PostPropsExpireAt, model.GetMillis()+int64(10*1000))

		createdPost, _, appErr := th.App.CreatePost(th.Context, borPost, th.BasicChannel, model.CreatePostFlags{})
		require.Nil(t, appErr)

		// User2 reveals and flags the post
		revealedPost, err := th.App.RevealPost(th.Context, createdPost, user2.Id, "")
		require.NoError(t, err)
		require.NotNil(t, revealedPost)

		preference := model.Preference{
			UserId:   user2.Id,
			Category: model.PreferenceCategoryFlaggedPost,
			Name:     createdPost.Id,
			Value:    "true",
		}
		err = th.App.Srv().Store().Preference().Save(model.Preferences{preference})
		require.NoError(t, err)

		// Expire the receipt
		receipt, err := th.App.Srv().Store().ReadReceipt().Get(th.Context, createdPost.Id, user2.Id)
		require.NoError(t, err)
		receipt.ExpireAt = model.GetMillis() - 1000
		_, err = th.App.Srv().Store().ReadReceipt().Update(th.Context, receipt)
		require.NoError(t, err)

		// Get flagged posts for channel
		flaggedPosts, appErr := th.App.GetFlaggedPostsForChannel(th.Context, user2.Id, th.BasicChannel.Id, 0, 10)
		require.Nil(t, appErr)
		require.NotContains(t, flaggedPosts.Order, createdPost.Id)
	})

	t.Run("non-expired burn-on-read post should appear in flagged posts", func(t *testing.T) {
		enableBoRFeature(th)

		// Create a burn-on-read post with long expiration
		borPost := &model.Post{
			ChannelId: th.BasicChannel.Id,
			UserId:    th.BasicUser.Id,
			Message:   "burn on read message still valid",
			Type:      model.PostTypeBurnOnRead,
		}
		borPost.AddProp(model.PostPropsExpireAt, model.GetMillis()+int64(3600*1000)) // 1 hour

		createdPost, _, appErr := th.App.CreatePost(th.Context, borPost, th.BasicChannel, model.CreatePostFlags{})
		require.Nil(t, appErr)

		// User2 reveals and flags the post
		revealedPost, err := th.App.RevealPost(th.Context, createdPost, user2.Id, "")
		require.NoError(t, err)
		require.NotNil(t, revealedPost)

		preference := model.Preference{
			UserId:   user2.Id,
			Category: model.PreferenceCategoryFlaggedPost,
			Name:     createdPost.Id,
			Value:    "true",
		}
		err = th.App.Srv().Store().Preference().Save(model.Preferences{preference})
		require.NoError(t, err)

		// Get flagged posts - post should be present
		flaggedPosts, appErr := th.App.GetFlaggedPosts(th.Context, user2.Id, 0, 10)
		require.Nil(t, appErr)
		require.Contains(t, flaggedPosts.Order, createdPost.Id, "Non-expired burn-on-read post should be in flagged posts")
		require.NotNil(t, flaggedPosts.Posts[createdPost.Id])

		// Verify metadata is populated correctly
		post := flaggedPosts.Posts[createdPost.Id]
		require.NotNil(t, post.Metadata)
		require.NotZero(t, post.Metadata.ExpireAt)
		require.Greater(t, post.Metadata.ExpireAt, model.GetMillis())
	})
}

func TestBurnOnReadRestrictionsForDMsAndBots(t *testing.T) {
	th := Setup(t).InitBasic(t)

	// Enable BurnOnRead feature flag
	th.App.UpdateConfig(func(cfg *model.Config) { cfg.FeatureFlags.BurnOnRead = true })

	th.App.Srv().SetLicense(model.NewTestLicenseSKU(model.LicenseShortSkuEnterpriseAdvanced))

	th.App.UpdateConfig(func(cfg *model.Config) {
		cfg.ServiceSettings.EnableBurnOnRead = new(true)
		cfg.ServiceSettings.BurnOnReadMaximumTimeToLiveSeconds = new(600)
		cfg.ServiceSettings.BurnOnReadDurationSeconds = new(600)
	})

	t.Run("should allow burn-on-read posts in direct messages with another user", func(t *testing.T) {
		// Create a direct message channel between two different users
		dmChannel, appErr := th.App.GetOrCreateDirectChannel(th.Context, th.BasicUser.Id, th.BasicUser2.Id)
		require.Nil(t, appErr)
		require.Equal(t, model.ChannelTypeDirect, dmChannel.Type)

		post := &model.Post{
			ChannelId: dmChannel.Id,
			Message:   "This is a burn-on-read message in DM",
			UserId:    th.BasicUser.Id,
			Type:      model.PostTypeBurnOnRead,
		}

		createdPost, _, err := th.App.CreatePost(th.Context, post, dmChannel, model.CreatePostFlags{SetOnline: true})
		require.Nil(t, err)
		require.NotNil(t, createdPost)
		require.Equal(t, model.PostTypeBurnOnRead, createdPost.Type)
	})

	t.Run("should allow burn-on-read posts in group messages", func(t *testing.T) {
		// Create a group message channel with at least 3 users
		user3 := th.CreateUser(t)
		th.LinkUserToTeam(t, user3, th.BasicTeam)
		gmChannel := th.CreateGroupChannel(t, th.BasicUser2, user3)
		require.Equal(t, model.ChannelTypeGroup, gmChannel.Type)

		// This should succeed - group messages allow BoR
		post := &model.Post{
			ChannelId: gmChannel.Id,
			Message:   "This is a burn-on-read message in GM",
			UserId:    th.BasicUser.Id,
			Type:      model.PostTypeBurnOnRead,
		}

		createdPost, _, err := th.App.CreatePost(th.Context, post, gmChannel, model.CreatePostFlags{SetOnline: true})
		require.Nil(t, err)
		require.NotNil(t, createdPost)
		require.Equal(t, model.PostTypeBurnOnRead, createdPost.Type)
	})

	t.Run("should allow burn-on-read posts from bot users", func(t *testing.T) {
		// Create a bot user
		bot := &model.Bot{
			Username:    "testbot",
			DisplayName: "Test Bot",
			Description: "Test Bot for burn-on-read (bots can send BoR for OTP, integrations, etc.)",
			OwnerId:     th.BasicUser.Id,
		}
		createdBot, appErr := th.App.CreateBot(th.Context, bot)
		require.Nil(t, appErr)

		// Get the bot user
		botUser, appErr := th.App.GetUser(th.Context, createdBot.UserId)
		require.Nil(t, appErr)
		require.True(t, botUser.IsBot)

		// Create a burn-on-read post as bot (should succeed - bots can send BoR)
		post := &model.Post{
			ChannelId: th.BasicChannel.Id,
			Message:   "This is a burn-on-read message from bot",
			UserId:    botUser.Id,
			Type:      model.PostTypeBurnOnRead,
		}

		createdPost, _, err := th.App.CreatePost(th.Context, post, th.BasicChannel, model.CreatePostFlags{SetOnline: true})
		require.Nil(t, err)
		require.NotNil(t, createdPost)
		require.Equal(t, model.PostTypeBurnOnRead, createdPost.Type)
	})

	t.Run("should reject burn-on-read posts in self DMs", func(t *testing.T) {
		// Create a self DM channel (user messaging themselves)
		selfDMChannel, appErr := th.App.GetOrCreateDirectChannel(th.Context, th.BasicUser.Id, th.BasicUser.Id)
		require.Nil(t, appErr)
		require.Equal(t, model.ChannelTypeDirect, selfDMChannel.Type)

		// Try to create a burn-on-read post in self DM
		post := &model.Post{
			ChannelId: selfDMChannel.Id,
			Message:   "This is a burn-on-read message to myself",
			UserId:    th.BasicUser.Id,
			Type:      model.PostTypeBurnOnRead,
		}

		_, _, err := th.App.CreatePost(th.Context, post, selfDMChannel, model.CreatePostFlags{SetOnline: true})
		require.NotNil(t, err)
		require.Equal(t, "api.post.fill_in_post_props.burn_on_read.self_dm.app_error", err.Id)
	})

	t.Run("should reject burn-on-read posts in DMs with bots/AI agents", func(t *testing.T) {
		// Create a bot user
		bot := &model.Bot{
			Username:    "aiagent",
			DisplayName: "AI Agent",
			Description: "Test AI Agent for burn-on-read restrictions",
			OwnerId:     th.BasicUser.Id,
		}
		createdBot, appErr := th.App.CreateBot(th.Context, bot)
		require.Nil(t, appErr)

		// Get the bot user
		botUser, appErr := th.App.GetUser(th.Context, createdBot.UserId)
		require.Nil(t, appErr)
		require.True(t, botUser.IsBot)

		// Create a DM channel between the regular user and the bot
		dmWithBotChannel, appErr := th.App.GetOrCreateDirectChannel(th.Context, th.BasicUser.Id, botUser.Id)
		require.Nil(t, appErr)
		require.Equal(t, model.ChannelTypeDirect, dmWithBotChannel.Type)

		// Try to create a burn-on-read post in DM with bot (regular user sending)
		post := &model.Post{
			ChannelId: dmWithBotChannel.Id,
			Message:   "This is a burn-on-read message to AI agent",
			UserId:    th.BasicUser.Id,
			Type:      model.PostTypeBurnOnRead,
		}

		_, _, err := th.App.CreatePost(th.Context, post, dmWithBotChannel, model.CreatePostFlags{SetOnline: true})
		require.NotNil(t, err)
		require.Equal(t, "api.post.fill_in_post_props.burn_on_read.bot_dm.app_error", err.Id)
	})

	t.Run("should reject burn-on-read posts in DMs with deleted users", func(t *testing.T) {
		// Create a user that we'll delete
		userToDelete := th.CreateUser(t)
		th.LinkUserToTeam(t, userToDelete, th.BasicTeam)

		// Create a DM channel between the regular user and the user we'll delete
		dmChannel, appErr := th.App.GetOrCreateDirectChannel(th.Context, th.BasicUser.Id, userToDelete.Id)
		require.Nil(t, appErr)
		require.Equal(t, model.ChannelTypeDirect, dmChannel.Type)

		// Delete the user
		appErr = th.App.PermanentDeleteUser(th.Context, userToDelete)
		require.Nil(t, appErr)

		// Try to create a burn-on-read post in DM with deleted user
		post := &model.Post{
			ChannelId: dmChannel.Id,
			Message:   "This is a burn-on-read message to deleted user",
			UserId:    th.BasicUser.Id,
			Type:      model.PostTypeBurnOnRead,
		}

		// This should fail because we can't validate the other user (deleted)
		_, _, err := th.App.CreatePost(th.Context, post, dmChannel, model.CreatePostFlags{SetOnline: true})
		require.NotNil(t, err)
		require.Equal(t, "api.post.fill_in_post_props.burn_on_read.user.app_error", err.Id)
	})

	t.Run("should allow burn-on-read posts in public channels", func(t *testing.T) {
		// This should succeed - public channel, regular user
		require.Equal(t, model.ChannelTypeOpen, th.BasicChannel.Type)

		post := &model.Post{
			ChannelId: th.BasicChannel.Id,
			Message:   "This is a burn-on-read message in public channel",
			UserId:    th.BasicUser.Id,
			Type:      model.PostTypeBurnOnRead,
		}

		createdPost, _, err := th.App.CreatePost(th.Context, post, th.BasicChannel, model.CreatePostFlags{SetOnline: true})
		require.Nil(t, err)
		require.NotNil(t, createdPost)
		require.Equal(t, model.PostTypeBurnOnRead, createdPost.Type)
	})

	t.Run("should allow burn-on-read posts in private channels", func(t *testing.T) {
		// Create a private channel using helper
		createdPrivateChannel := th.CreatePrivateChannel(t, th.BasicTeam)
		require.Equal(t, model.ChannelTypePrivate, createdPrivateChannel.Type)

		// This should succeed - private channel, regular user
		post := &model.Post{
			ChannelId: createdPrivateChannel.Id,
			Message:   "This is a burn-on-read message in private channel",
			UserId:    th.BasicUser.Id,
			Type:      model.PostTypeBurnOnRead,
		}

		createdPost, _, err := th.App.CreatePost(th.Context, post, createdPrivateChannel, model.CreatePostFlags{SetOnline: true})
		require.Nil(t, err)
		require.NotNil(t, createdPost)
		require.Equal(t, model.PostTypeBurnOnRead, createdPost.Type)
	})
}

func TestGetBurnOnReadPost(t *testing.T) {
	t.Run("success - temporary post found", func(t *testing.T) {
		th := Setup(t).InitBasic(t)

		post := &model.Post{
			Id:        model.NewId(),
			ChannelId: th.BasicChannel.Id,
			UserId:    th.BasicUser.Id,
			Message:   "placeholder message",
			FileIds:   model.StringArray{"file1"},
			Type:      model.PostTypeBurnOnRead,
		}

		temporaryPost := &model.TemporaryPost{
			ID:       post.Id,
			Type:     model.PostTypeBurnOnRead,
			ExpireAt: model.GetMillis() + 3600000,
			Message:  "actual secret message",
			FileIDs:  model.StringArray{"file2", "file3"},
		}

		_, err := th.App.Srv().Store().TemporaryPost().Save(th.Context, temporaryPost)
		require.NoError(t, err)

		resultPost, err := th.App.getBurnOnReadPost(th.Context, post)

		require.NoError(t, err)
		require.NotNil(t, resultPost)
		assert.Equal(t, temporaryPost.Message, resultPost.Message)
		assert.Equal(t, temporaryPost.FileIDs, resultPost.FileIds)
		// Ensure original post is not modified
		assert.Equal(t, "placeholder message", post.Message)
		assert.Equal(t, model.StringArray{"file1"}, post.FileIds)
	})

	t.Run("temporary post not found - returns app error", func(t *testing.T) {
		th := Setup(t).InitBasic(t)

		post := &model.Post{
			Id:        model.NewId(),
			ChannelId: th.BasicChannel.Id,
			UserId:    th.BasicUser.Id,
			Message:   "placeholder message",
			Type:      model.PostTypeBurnOnRead,
		}

		resultPost, err := th.App.getBurnOnReadPost(th.Context, post)

		require.Error(t, err)
		require.Nil(t, resultPost)
		var appErr *model.AppError
		require.ErrorAs(t, err, &appErr)
		assert.Equal(t, "app.post.get_post.app_error", appErr.Id)
		assert.Equal(t, http.StatusInternalServerError, appErr.StatusCode)
	})
}

func TestPostChannelMentionsWithPrivateChannels(t *testing.T) {
	mainHelper.Parallel(t)
	th := Setup(t).InitBasic(t)

	channel := th.BasicChannel
	user := th.BasicUser

	// Create context with session for the user to properly test sanitization
	ctx := th.Context.WithSession(&model.Session{UserId: user.Id})

	// Create a private channel where user IS a member
	privateChannelMember, err := th.App.CreateChannel(th.Context, &model.Channel{
		DisplayName: "Private Member",
		Name:        "private-member",
		Type:        model.ChannelTypePrivate,
		TeamId:      th.BasicTeam.Id,
	}, false)
	require.Nil(t, err)
	th.AddUserToChannel(t, user, privateChannelMember)

	// Create a private channel where user is NOT a member
	privateChannelNonMember, err := th.App.CreateChannel(th.Context, &model.Channel{
		DisplayName: "Private Non-Member",
		Name:        "private-non-member",
		Type:        model.ChannelTypePrivate,
		TeamId:      th.BasicTeam.Id,
	}, false)
	require.Nil(t, err)

	// Create a public channel where user is NOT a member
	publicChannel, err := th.App.CreateChannel(th.Context, &model.Channel{
		DisplayName: "Public Channel",
		Name:        "public-channel",
		Type:        model.ChannelTypeOpen,
		TeamId:      th.BasicTeam.Id,
	}, false)
	require.Nil(t, err)

	post := &model.Post{
		Message:       fmt.Sprintf("~%v and ~%v and ~%v", privateChannelMember.Name, privateChannelNonMember.Name, publicChannel.Name),
		ChannelId:     channel.Id,
		PendingPostId: model.NewId() + ":" + fmt.Sprint(model.GetMillis()),
		UserId:        user.Id,
		CreateAt:      0,
	}

	post, _, err = th.App.CreatePostAsUser(ctx, post, "", true)
	require.Nil(t, err)

	mentions := post.GetProp(model.PostPropsChannelMentions)
	require.NotNil(t, mentions)
	mentionsMap, ok := mentions.(map[string]any)
	require.True(t, ok)

	// Should include private channel where user IS a member
	assert.Contains(t, mentionsMap, privateChannelMember.Name)

	// Should NOT include private channel where user is NOT a member
	assert.NotContains(t, mentionsMap, privateChannelNonMember.Name)

	// Should include public channel (user has team access)
	assert.Contains(t, mentionsMap, publicChannel.Name)
}

func TestAppendABACEtag(t *testing.T) {
	const base = "16.2.3.abcdefghij.1700000000000"

	setup := func(t *testing.T, abacEnabled bool) (*TestHelper, *storemocks.AccessControlPolicyStore, *storemocks.AttributesStore) {
		th := SetupConfigWithStoreMock(t, func(cfg *model.Config) {
			cfg.FeatureFlags.PermissionPolicies = true
			cfg.AccessControlSettings.EnableAttributeBasedAccessControl = model.NewPointer(abacEnabled)
		})
		mockStore := th.App.Srv().Store().(*storemocks.Store)

		mockACP := &storemocks.AccessControlPolicyStore{}
		mockStore.On("AccessControlPolicy").Return(mockACP).Maybe()

		mockAttributes := &storemocks.AttributesStore{}
		mockStore.On("Attributes").Return(mockAttributes).Maybe()

		return th, mockACP, mockAttributes
	}

	t.Run("returns the base ETag untouched and reads no store when ABAC is off", func(t *testing.T) {
		th, mockACP, mockAttributes := setup(t, false)

		assert.Equal(t, base, th.App.AppendABACEtag(th.Context.WithSession(&model.Session{UserId: model.NewId()}), base, model.NewId()))

		mockACP.AssertNotCalled(t, "GetEtagEpoch", mock.Anything, mock.Anything)
		mockAttributes.AssertNotCalled(t, "GetUserPropertyValuesEpoch", mock.Anything, mock.Anything)
	})

	t.Run("folds both epochs in when ABAC is on", func(t *testing.T) {
		th, mockACP, mockAttributes := setup(t, true)
		userID := model.NewId()
		channelID := model.NewId()

		mockACP.On("GetEtagEpoch", mock.Anything, channelID).Return("111-2", nil).Once()
		mockAttributes.On("GetUserPropertyValuesEpoch", mock.Anything, userID).Return("222-3", nil).Once()

		assert.Equal(t, base+".111-2.222-3."+unknownABACEtagEpoch, th.App.AppendABACEtag(th.Context.WithSession(&model.Session{UserId: userID}), base, channelID))

		mockACP.AssertExpectations(t)
		mockAttributes.AssertExpectations(t)
	})

	t.Run("skips the attribute and session epochs when there is no session in scope", func(t *testing.T) {
		th, mockACP, mockAttributes := setup(t, true)
		channelID := model.NewId()

		mockACP.On("GetEtagEpoch", mock.Anything, channelID).Return("111-2", nil).Once()

		assert.Equal(t, base+".111-2."+unknownABACEtagEpoch+"."+unknownABACEtagEpoch, th.App.AppendABACEtag(th.Context, base, channelID))

		mockAttributes.AssertNotCalled(t, "GetUserPropertyValuesEpoch", mock.Anything, mock.Anything)
	})

	t.Run("a store failure yields an ETag that cannot match the healthy one", func(t *testing.T) {
		th, mockACP, mockAttributes := setup(t, true)
		userID := model.NewId()
		channelID := model.NewId()

		mockACP.On("GetEtagEpoch", mock.Anything, channelID).Return("", errors.New("boom")).Twice()
		mockAttributes.On("GetUserPropertyValuesEpoch", mock.Anything, userID).Return("222-3", nil).Twice()

		etag := th.App.AppendABACEtag(th.Context.WithSession(&model.Session{UserId: userID}), base, channelID)

		assert.NotEqual(t, base, etag, "a failed epoch lookup must not collapse back onto the ungated ETag")
		assert.Contains(t, etag, unknownABACEtagEpoch)
		assert.NotEqual(t, etag, th.App.AppendABACEtag(th.Context.WithSession(&model.Session{UserId: userID}), base, channelID),
			"two failed lookups must not produce the same ETag, or a policy change between them would 304")
	})

	t.Run("changes only when a session attribute value changes", func(t *testing.T) {
		th := Setup(t).InitBasic(t)
		th.App.UpdateConfig(func(cfg *model.Config) {
			cfg.FeatureFlags.PermissionPolicies = true
			cfg.AccessControlSettings.EnableAttributeBasedAccessControl = model.NewPointer(true)
		})

		session, appErr := th.App.CreateSession(th.Context, &model.Session{UserId: th.BasicUser.Id, Props: model.StringMap{}})
		require.Nil(t, appErr)
		rctx := th.Context.WithSession(session)

		noAttrs := th.App.AppendABACEtag(rctx, base, th.BasicChannel.Id)

		require.NoError(t, th.App.Srv().Store().SessionAttribute().Refresh(session.Id, map[string]any{
			model.SessionAttributesPropertyFieldClientVersion: "6.2.0",
		}, 1000))
		first := th.App.AppendABACEtag(rctx, base, th.BasicChannel.Id)
		assert.NotEqual(t, noAttrs, first)

		require.NoError(t, th.App.Srv().Store().SessionAttribute().Refresh(session.Id, map[string]any{
			model.SessionAttributesPropertyFieldClientVersion: "6.2.0",
		}, 2000))
		assert.Equal(t, first, th.App.AppendABACEtag(rctx, base, th.BasicChannel.Id),
			"refreshing with the same values must not change the ETag")

		require.NoError(t, th.App.Srv().Store().SessionAttribute().Refresh(session.Id, map[string]any{
			model.SessionAttributesPropertyFieldClientVersion: "6.4.0",
		}, 3000))
		assert.NotEqual(t, first, th.App.AppendABACEtag(rctx, base, th.BasicChannel.Id))
	})

	t.Run("changes when the request's own session attributes change", func(t *testing.T) {
		th := Setup(t).InitBasic(t)
		enableSessionAttributesCollection(t, th)
		enableSessionAttributeFields(t, th, model.SessionAttributesPropertyFieldTLSDDeviceID)
		th.App.UpdateConfig(func(cfg *model.Config) {
			cfg.FeatureFlags.PermissionPolicies = true
			cfg.AccessControlSettings.EnableAttributeBasedAccessControl = model.NewPointer(true)
			cfg.AccessControlSettings.TrustProxyDeviceIdentityHeader = model.NewPointer(true)
		})

		session, appErr := th.App.CreateSession(th.Context, &model.Session{UserId: th.BasicUser.Id, Props: model.StringMap{}})
		require.Nil(t, appErr)
		rctx := th.Context.WithSession(session)
		etagFor := func(rctx request.CTX) string {
			return th.App.AppendABACEtag(rctx, base, th.BasicChannel.Id)
		}
		withRequestAttrs := func(ip, deviceID string) request.CTX {
			return WithRequestSessionAttributes(rctx, &platform.RequestSessionAttributes{
				Platform:      model.SessionAttributePlatformBrowser,
				ServerDerived: map[string]any{model.SessionAttributesPropertyFieldIPAddress: ip},
				ProxyDeviceID: deviceID,
			})
		}

		noRequestAttrs := etagFor(rctx)
		office := etagFor(withRequestAttrs("10.0.0.1", ""))
		assert.NotEqual(t, noRequestAttrs, office)
		assert.NotEqual(t, office, etagFor(withRequestAttrs("203.0.113.7", "")))
		assert.Equal(t, office, etagFor(withRequestAttrs("10.0.0.1", "")), "the same request attributes must give the same ETag")

		managedDevice := etagFor(withRequestAttrs("10.0.0.1", "managed-device"))
		assert.NotEqual(t, office, managedDevice)

		th.App.UpdateConfig(func(cfg *model.Config) {
			cfg.AccessControlSettings.TrustProxyDeviceIdentityHeader = model.NewPointer(false)
		})
		assert.Equal(t, office, etagFor(withRequestAttrs("10.0.0.1", "managed-device")),
			"an untrusted device ID is not evaluated, so it must not change the ETag")

		disableSessionAttributeFields(t, th, model.SessionAttributesPropertyFieldIPAddress)
		assert.Equal(t, noRequestAttrs, etagFor(withRequestAttrs("10.0.0.1", "")),
			"a disabled field is not evaluated, so it must not change the ETag")
	})
}

// replicaLagPostStore simulates a read replica that has not yet received one specific
// post. Any lookup of that post which is not pinned to the master DB fails with a
// not-found, exactly as a lagging PostgreSQL hot standby would. Every other lookup
// passes through to the real store.
type replicaLagPostStore struct {
	store.PostStore

	mu            sync.Mutex
	laggingPostID string
}

func (s *replicaLagPostStore) setLaggingPost(postID string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.laggingPostID = postID
}

func (s *replicaLagPostStore) missesPost(rctx request.CTX, postID string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.laggingPostID != "" && s.laggingPostID == postID && !sqlstore.HasMaster(rctx.Context())
}

func (s *replicaLagPostStore) GetSingle(rctx request.CTX, id string, inclDeleted bool) (*model.Post, error) {
	if s.missesPost(rctx, id) {
		return nil, store.NewErrNotFound("Post", id)
	}
	return s.PostStore.GetSingle(rctx, id, inclDeleted)
}

func (s *replicaLagPostStore) Get(rctx request.CTX, id string, opts model.GetPostsOptions, userID string, sanitizeOptions map[string]bool) (*model.PostList, error) {
	if s.missesPost(rctx, id) {
		return nil, store.NewErrNotFound("Post", id)
	}
	return s.PostStore.Get(rctx, id, opts, userID, sanitizeOptions)
}

// replicaLagStore decorates a real Store, swapping Post() for the lagging implementation
// above. All other store calls pass through.
type replicaLagStore struct {
	store.Store
	posts *replicaLagPostStore
}

func (s *replicaLagStore) Post() store.PostStore {
	return s.posts
}

// failingAutoFollowThreadStore fails the first auto-follow-shaped
// MaintainMembership call (Following with UpdateFollowing) for one user and
// thread, and delegates everything else to the real store. It reproduces a
// transient auto-follow failure in CreatePost, which only logs a warning and
// continues without a membership row.
type failingAutoFollowThreadStore struct {
	store.ThreadStore

	mu       sync.Mutex
	userID   string
	postID   string
	injected bool
}

func (s *failingAutoFollowThreadStore) MaintainMembership(userID, postID string, opts store.ThreadMembershipOpts) (*model.ThreadMembership, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.injected && userID == s.userID && postID == s.postID && opts.Following && opts.UpdateFollowing {
		s.injected = true
		return nil, errors.New("injected auto-follow failure")
	}
	return s.ThreadStore.MaintainMembership(userID, postID, opts)
}

func (s *failingAutoFollowThreadStore) injectedFailure() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.injected
}

// failingAutoFollowStore decorates a real Store, swapping Thread() for the
// failing implementation above. All other store calls pass through.
type failingAutoFollowStore struct {
	store.Store
	threads *failingAutoFollowThreadStore
}

func (s *failingAutoFollowStore) Thread() store.ThreadStore {
	return s.threads
}

// TestPostMutationsReadFromMaster covers MM-70867 at the app layer. UpdatePost, PatchPost
// and DeletePost each read the row they are about to mutate, and that read must come from
// master: the post may have been written milliseconds earlier, so a lagging replica would
// report it missing. These entry points are reached by callers that never pass through the
// api4 handlers - the plugin API, interactive action responses, post restore - so they
// cannot rely on the caller having pinned the context.
func TestPostMutationsReadFromMaster(t *testing.T) {
	th := Setup(t).InitBasic(t)

	originalStore := th.App.Srv().Store()
	lagging := &replicaLagPostStore{PostStore: originalStore.Post()}
	th.App.Srv().SetStore(&replicaLagStore{Store: originalStore, posts: lagging})
	t.Cleanup(func() { th.App.Srv().SetStore(originalStore) })

	// createPostWithLaggingReplica creates a post and then makes every unpinned lookup
	// of it miss, reproducing the read-after-write race.
	createPostWithLaggingReplica := func(t *testing.T) *model.Post {
		t.Helper()

		post := th.CreatePost(t, th.BasicChannel)
		lagging.setLaggingPost(post.Id)
		t.Cleanup(func() { lagging.setLaggingPost("") })

		return post
	}

	t.Run("UpdatePost", func(t *testing.T) {
		post := createPostWithLaggingReplica(t)

		edited := post.Clone()
		edited.Message = "edited message"
		updated, _, appErr := th.App.UpdatePost(th.Context, edited, &model.UpdatePostOptions{SafeUpdate: false})
		require.Nil(t, appErr, "UpdatePost must not depend on its caller having pinned the context")
		require.Equal(t, "edited message", updated.Message)
	})

	t.Run("PatchPost", func(t *testing.T) {
		post := createPostWithLaggingReplica(t)

		patched, _, appErr := th.App.PatchPost(th.Context, post.Id, &model.PostPatch{
			Message: model.NewPointer("patched message"),
		}, nil)
		require.Nil(t, appErr, "PatchPost must not depend on its caller having pinned the context")
		require.Equal(t, "patched message", patched.Message)
	})

	t.Run("DeletePost", func(t *testing.T) {
		post := createPostWithLaggingReplica(t)

		_, appErr := th.App.DeletePost(th.Context, post.Id, th.BasicUser.Id)
		require.Nil(t, appErr, "DeletePost must not depend on its caller having pinned the context")
	})
}

func reminderDMs(t *testing.T, th *TestHelper, userID string) []*model.Post {
	t.Helper()
	bot, appErr := th.App.GetSystemBot(th.Context)
	require.Nil(t, appErr)
	ch, appErr := th.App.GetOrCreateDirectChannel(th.Context, userID, bot.UserId)
	require.Nil(t, appErr)
	pl, appErr := th.App.GetPosts(th.Context, ch.Id, 0, 100)
	require.Nil(t, appErr)
	var out []*model.Post
	for _, id := range pl.Order {
		p := pl.Posts[id]
		if p.Type == model.PostTypeReminder {
			assert.Equal(t, bot.UserId, p.UserId)
			out = append(out, p)
		}
	}
	return out
}

func TestCheckPostRemindersSendsDueReminders(t *testing.T) {
	mainHelper.Parallel(t)
	th := Setup(t).InitBasic(t)
	ss := th.App.Srv().Store()
	now := model.GetMillis() / 1000

	post1 := th.CreatePost(t, th.BasicChannel)
	post2 := th.CreatePost(t, th.BasicChannel)
	futurePost := th.CreatePost(t, th.BasicChannel)

	// two due reminders for one user, one future reminder for the same user, one due for another user
	require.NoError(t, ss.Post().SetPostReminder(&model.PostReminder{PostId: post1.Id, UserId: th.BasicUser.Id, TargetTime: now - 10}))
	require.NoError(t, ss.Post().SetPostReminder(&model.PostReminder{PostId: post2.Id, UserId: th.BasicUser.Id, TargetTime: now - 10}))
	require.NoError(t, ss.Post().SetPostReminder(&model.PostReminder{PostId: futurePost.Id, UserId: th.BasicUser.Id, TargetTime: now + 100000}))
	require.NoError(t, ss.Post().SetPostReminder(&model.PostReminder{PostId: post1.Id, UserId: th.BasicUser2.Id, TargetTime: now - 10}))

	th.App.CheckPostReminders(th.Context)

	dms := reminderDMs(t, th, th.BasicUser.Id)
	require.Len(t, dms, 2, "only the due reminders of the user are delivered")
	got := map[string]*model.Post{}
	for _, p := range dms {
		got[p.GetProp("post_id").(string)] = p
	}
	require.Contains(t, got, post1.Id)
	require.Contains(t, got, post2.Id)
	require.NotContains(t, got, futurePost.Id)

	team, err := ss.Team().Get(th.BasicTeam.Id)
	require.NoError(t, err)
	for _, p := range got {
		assert.Equal(t, th.BasicUser.Username, p.GetProp("username"))
		assert.Equal(t, team.Name, p.GetProp("team_name"))
		assert.Contains(t, p.Message, p.GetProp("post_id").(string))
		assert.Contains(t, p.Message, team.Name)
	}

	dms2 := reminderDMs(t, th, th.BasicUser2.Id)
	require.Len(t, dms2, 1)
	assert.Equal(t, post1.Id, dms2[0].GetProp("post_id"))

	// due reminders were consumed, the future one remains
	remaining, err := ss.Post().GetPostReminders(now + 1000000)
	require.NoError(t, err)
	require.Len(t, remaining, 1)
	assert.Equal(t, futurePost.Id, remaining[0].PostId)
}

func TestCheckPostRemindersDoesNotResend(t *testing.T) {
	mainHelper.Parallel(t)
	th := Setup(t).InitBasic(t)
	ss := th.App.Srv().Store()

	post := th.CreatePost(t, th.BasicChannel)
	require.NoError(t, ss.Post().SetPostReminder(&model.PostReminder{PostId: post.Id, UserId: th.BasicUser.Id, TargetTime: model.GetMillis()/1000 - 5}))

	th.App.CheckPostReminders(th.Context)
	require.Len(t, reminderDMs(t, th, th.BasicUser.Id), 1)

	th.App.CheckPostReminders(th.Context)
	require.Len(t, reminderDMs(t, th, th.BasicUser.Id), 1, "a delivered reminder must not be sent again")
}

// reminderPostStore wraps the real post store and fails reminder lookups on demand: the
// whole load when failLoad is set, or the metadata of one post when failMetadataPostID is set.
type reminderPostStore struct {
	store.PostStore
	failLoad           bool
	loadCalls          int
	failMetadataPostID string
}

func TestCheckPostRemindersSkipsDeletedPost(t *testing.T) {
	// Setup: a fresh test server with a user, a team and a channel
	mainHelper.Parallel(t)
	th := Setup(t).InitBasic(t)
	ss := th.App.Srv().Store()

	// 1. create a post, with a reminder that was due 5 seconds ago
	post := th.CreatePost(t, th.BasicChannel)
	require.NoError(t, ss.Post().SetPostReminder(&model.PostReminder{PostId: post.Id, UserId: th.BasicUser.Id, TargetTime: model.GetMillis()/1000 - 5}))

	// 2. delete the post
	_, appErr := th.App.DeletePost(th.Context, post.Id, th.BasicUser.Id)
	require.Nil(t, appErr)

	// 3. run the job that normally runs every 5 minutes
	th.App.CheckPostReminders(th.Context)

	// 4. the user should have no reminder DMs
	require.Empty(t, reminderDMs(t, th, th.BasicUser.Id), "no reminder is sent for a deleted post")
}

func TestCheckPostRemindersSkipsReplyOfDeletedRoot(t *testing.T) {
	mainHelper.Parallel(t)
	th := Setup(t).InitBasic(t)
	ss := th.App.Srv().Store()

	// a root post with one reply
	root := th.CreatePost(t, th.BasicChannel)
	reply := th.CreatePostReply(t, root)

	// the reminder is on the REPLY
	require.NoError(t, ss.Post().SetPostReminder(&model.PostReminder{PostId: reply.Id, UserId: th.BasicUser.Id, TargetTime: model.GetMillis()/1000 - 5}))

	// but the ROOT is what gets deleted
	_, appErr := th.App.DeletePost(th.Context, root.Id, th.BasicUser.Id)
	require.Nil(t, appErr)

	th.App.CheckPostReminders(th.Context)
	require.Empty(t, reminderDMs(t, th, th.BasicUser.Id), "no reminder is sent for a reply whose root was deleted")
}

func (s *reminderPostStore) GetPostReminders(now int64) ([]*model.PostReminder, error) {
	s.loadCalls++
	if s.failLoad {
		return nil, errors.New("reminders unavailable")
	}
	reminders, err := s.PostStore.GetPostReminders(now)
	if err != nil || s.failMetadataPostID == "" {
		return reminders, err
	}
	// The real query has no ORDER BY; put the reminder whose metadata fails first so that
	// stopping at it, instead of skipping it, would drop the rest of the batch.
	rank := func(r *model.PostReminder) int {
		if r.PostId == s.failMetadataPostID {
			return 0
		}
		return 1
	}
	slices.SortStableFunc(reminders, func(a, b *model.PostReminder) int { return rank(a) - rank(b) })
	return reminders, nil
}

func (s *reminderPostStore) GetPostReminderMetadata(postID string) (*store.PostReminderMetadata, error) {
	if postID == s.failMetadataPostID {
		return nil, errors.New("metadata unavailable")
	}
	return s.PostStore.GetPostReminderMetadata(postID)
}

type reminderStore struct {
	store.Store
	post store.PostStore
}

func (s reminderStore) Post() store.PostStore { return s.post }

func TestCheckPostRemindersStoreErrorSendsNothing(t *testing.T) {
	mainHelper.Parallel(t)
	th := Setup(t).InitBasic(t)
	ss := th.App.Srv().Store()
	now := model.GetMillis() / 1000

	post := th.CreatePost(t, th.BasicChannel)
	require.NoError(t, ss.Post().SetPostReminder(&model.PostReminder{PostId: post.Id, UserId: th.BasicUser.Id, TargetTime: now - 5}))

	failing := &reminderPostStore{PostStore: ss.Post(), failLoad: true}
	th.App.Srv().SetStore(reminderStore{Store: ss, post: failing})
	t.Cleanup(func() { th.App.Srv().SetStore(ss) })

	th.App.CheckPostReminders(th.Context)
	assert.Equal(t, 1, failing.loadCalls)

	th.App.Srv().SetStore(ss)
	assert.Empty(t, reminderDMs(t, th, th.BasicUser.Id), "nothing is sent when reminders cannot be loaded")
	remaining, err := ss.Post().GetPostReminders(now + 1000)
	require.NoError(t, err)
	require.Len(t, remaining, 1, "the reminder is untouched when loading fails")
}

func TestCheckPostRemindersUnknownUserSendsNothing(t *testing.T) {
	mainHelper.Parallel(t)
	th := Setup(t).InitBasic(t)
	ss := th.App.Srv().Store()

	post := th.CreatePost(t, th.BasicChannel)
	require.NoError(t, ss.Post().SetPostReminder(&model.PostReminder{PostId: post.Id, UserId: model.NewId(), TargetTime: model.GetMillis()/1000 - 5}))

	require.NotPanics(t, func() { th.App.CheckPostReminders(th.Context) })
	assert.Empty(t, reminderDMs(t, th, th.BasicUser.Id))

	remaining, err := ss.Post().GetPostReminders(model.GetMillis()/1000 + 1000)
	require.NoError(t, err)
	assert.Empty(t, remaining, "reminder was consumed even though the DM channel could not be created")
}

func TestCheckPostRemindersFutureSendsNothing(t *testing.T) {
	mainHelper.Parallel(t)
	th := Setup(t).InitBasic(t)
	ss := th.App.Srv().Store()

	post := th.CreatePost(t, th.BasicChannel)
	require.NoError(t, ss.Post().SetPostReminder(&model.PostReminder{PostId: post.Id, UserId: th.BasicUser.Id, TargetTime: model.GetMillis()/1000 + 100000}))

	th.App.CheckPostReminders(th.Context)
	assert.Empty(t, reminderDMs(t, th, th.BasicUser.Id))
}

func TestCheckPostRemindersSkipsMissingMetadata(t *testing.T) {
	mainHelper.Parallel(t)
	th := Setup(t).InitBasic(t)
	ss := th.App.Srv().Store()
	now := model.GetMillis() / 1000

	post := th.CreatePost(t, th.BasicChannel)
	broken := th.CreatePost(t, th.BasicChannel)
	require.NoError(t, ss.Post().SetPostReminder(&model.PostReminder{PostId: broken.Id, UserId: th.BasicUser.Id, TargetTime: now - 5}))
	require.NoError(t, ss.Post().SetPostReminder(&model.PostReminder{PostId: post.Id, UserId: th.BasicUser.Id, TargetTime: now - 5}))

	th.App.Srv().SetStore(reminderStore{Store: ss, post: &reminderPostStore{PostStore: ss.Post(), failMetadataPostID: broken.Id}})
	t.Cleanup(func() { th.App.Srv().SetStore(ss) })

	th.App.CheckPostReminders(th.Context)
	th.App.Srv().SetStore(ss)

	dms := reminderDMs(t, th, th.BasicUser.Id)
	require.Len(t, dms, 1, "a failed metadata lookup skips only that reminder; the rest of the batch is still delivered")
	assert.Equal(t, post.Id, dms[0].GetProp("post_id"))
}

func TestParseChannelFromInFilter(t *testing.T) {
	mainHelper.Parallel(t)
	th := Setup(t).InitBasic(t)

	user3 := th.CreateUser(t)
	gm := th.CreateGroupChannel(t, th.BasicUser2, user3)
	dm := th.CreateDmChannel(t, th.BasicUser2)

	t.Run("channel name with tilde prefix", func(t *testing.T) {
		ch, err := th.App.parseAndFetchChannelIdByNameFromInFilter(th.Context, "~"+th.BasicChannel.Name, th.BasicUser.Id, th.BasicTeam.Id, false)
		require.NoError(t, err)
		assert.Equal(t, th.BasicChannel.Id, ch.Id)
	})

	t.Run("channel name without tilde", func(t *testing.T) {
		ch, err := th.App.parseAndFetchChannelIdByNameFromInFilter(th.Context, th.BasicChannel.Name, th.BasicUser.Id, th.BasicTeam.Id, false)
		require.NoError(t, err)
		assert.Equal(t, th.BasicChannel.Id, ch.Id)
	})

	t.Run("unknown channel returns error", func(t *testing.T) {
		ch, err := th.App.parseAndFetchChannelIdByNameFromInFilter(th.Context, "~nosuchchannel", th.BasicUser.Id, th.BasicTeam.Id, false)
		require.Error(t, err)
		assert.Nil(t, ch)
	})

	t.Run("deleted channel respects includeDeleted", func(t *testing.T) {
		deleted := th.CreateChannel(t, th.BasicTeam)
		require.Nil(t, th.App.DeleteChannel(th.Context, deleted, th.BasicUser.Id))

		ch, err := th.App.parseAndFetchChannelIdByNameFromInFilter(th.Context, deleted.Name, th.BasicUser.Id, th.BasicTeam.Id, false)
		require.Error(t, err)
		assert.Nil(t, ch)

		ch, err = th.App.parseAndFetchChannelIdByNameFromInFilter(th.Context, deleted.Name, th.BasicUser.Id, th.BasicTeam.Id, true)
		require.NoError(t, err)
		assert.Equal(t, deleted.Id, ch.Id)
	})

	t.Run("direct message by @username", func(t *testing.T) {
		ch, err := th.App.parseAndFetchChannelIdByNameFromInFilter(th.Context, "@"+th.BasicUser2.Username, th.BasicUser.Id, th.BasicTeam.Id, false)
		require.NoError(t, err)
		assert.Equal(t, dm.Id, ch.Id)
		assert.Equal(t, model.ChannelTypeDirect, ch.Type)
	})

	t.Run("direct message with ~@username", func(t *testing.T) {
		ch, err := th.App.parseAndFetchChannelIdByNameFromInFilter(th.Context, "~@"+th.BasicUser2.Username, th.BasicUser.Id, th.BasicTeam.Id, false)
		require.NoError(t, err)
		assert.Equal(t, dm.Id, ch.Id)
	})

	t.Run("direct message uses the requesting user", func(t *testing.T) {
		ch, err := th.App.parseAndFetchChannelIdByNameFromInFilter(th.Context, "@"+th.BasicUser2.Username, user3.Id, th.BasicTeam.Id, false)
		require.NoError(t, err)
		assert.NotEqual(t, dm.Id, ch.Id)
		assert.Equal(t, model.ChannelTypeDirect, ch.Type)
		assert.Equal(t, model.GetDMNameFromIds(user3.Id, th.BasicUser2.Id), ch.Name)
	})

	t.Run("direct message with unknown username", func(t *testing.T) {
		ch, err := th.App.parseAndFetchChannelIdByNameFromInFilter(th.Context, "@nosuchuser12345", th.BasicUser.Id, th.BasicTeam.Id, false)
		require.Error(t, err)
		assert.Nil(t, ch)
	})

	t.Run("group message by usernames", func(t *testing.T) {
		name := "@" + th.BasicUser.Username + "," + th.BasicUser2.Username + "," + user3.Username
		ch, err := th.App.parseAndFetchChannelIdByNameFromInFilter(th.Context, name, th.BasicUser.Id, th.BasicTeam.Id, false)
		require.NoError(t, err)
		assert.Equal(t, gm.Id, ch.Id)
		assert.Equal(t, model.ChannelTypeGroup, ch.Type)
	})

	t.Run("group message with no existing group channel", func(t *testing.T) {
		other := th.CreateUser(t)
		name := "~@" + th.BasicUser.Username + "," + th.BasicUser2.Username + "," + other.Username
		ch, err := th.App.parseAndFetchChannelIdByNameFromInFilter(th.Context, name, th.BasicUser.Id, th.BasicTeam.Id, false)
		require.Error(t, err)
		assert.Nil(t, ch)
	})
}

func TestGetPostIdBeforeTime(t *testing.T) {
	mainHelper.Parallel(t)
	th := Setup(t).InitBasic(t)

	channel := th.CreateChannel(t, th.BasicTeam)
	base := model.GetMillis() - 100000
	at := func(v int64) PostOptions { return func(p *model.Post) { p.CreateAt = v } }

	p1 := th.CreatePost(t, channel, at(base+1000))
	p2 := th.CreatePost(t, channel, at(base+2000))
	reply := th.CreatePost(t, channel, at(base+3000), func(p *model.Post) { p.RootId = p1.Id })

	t.Run("returns the latest post strictly before the time", func(t *testing.T) {
		id, appErr := th.App.GetPostIdBeforeTime(channel.Id, base+2500, false)
		require.Nil(t, appErr)
		assert.Equal(t, p2.Id, id)

		id, appErr = th.App.GetPostIdBeforeTime(channel.Id, base+1500, false)
		require.Nil(t, appErr)
		assert.Equal(t, p1.Id, id)
	})

	t.Run("time is exclusive", func(t *testing.T) {
		id, appErr := th.App.GetPostIdBeforeTime(channel.Id, base+2000, false)
		require.Nil(t, appErr)
		assert.Equal(t, p1.Id, id)
	})

	t.Run("no earlier post returns empty id", func(t *testing.T) {
		id, appErr := th.App.GetPostIdBeforeTime(channel.Id, base+1000, false)
		require.Nil(t, appErr)
		assert.Empty(t, id)
	})

	t.Run("collapsed threads skips replies", func(t *testing.T) {
		id, appErr := th.App.GetPostIdBeforeTime(channel.Id, base+4000, false)
		require.Nil(t, appErr)
		assert.Equal(t, reply.Id, id)

		id, appErr = th.App.GetPostIdBeforeTime(channel.Id, base+4000, true)
		require.Nil(t, appErr)
		assert.Equal(t, p2.Id, id)
	})

	t.Run("other channel posts are ignored", func(t *testing.T) {
		other := th.CreateChannel(t, th.BasicTeam)
		id, appErr := th.App.GetPostIdBeforeTime(other.Id, base+4000, false)
		require.Nil(t, appErr)
		assert.Empty(t, id)
	})
}

func TestGetPostIdBeforeTimeErrors(t *testing.T) {
	mainHelper.Parallel(t)

	setup := func(t *testing.T, chErr error) (*TestHelper, *storemocks.PostStore) {
		th := SetupWithStoreMock(t)
		mockStore := th.App.Srv().Store().(*storemocks.Store)
		mockChannelStore := &storemocks.ChannelStore{}
		mockPostStore := &storemocks.PostStore{}
		if chErr == nil {
			mockChannelStore.On("Get", "chid", true).Return(&model.Channel{Id: "chid", Type: model.ChannelTypeOpen}, nil)
		} else {
			mockChannelStore.On("Get", "chid", true).Return(nil, chErr)
		}
		mockStore.On("Channel").Return(mockChannelStore)
		mockStore.On("Post").Return(mockPostStore)
		return th, mockPostStore
	}

	t.Run("channel lookup failure is returned and post store is not queried", func(t *testing.T) {
		th, postStore := setup(t, errors.New("db down"))
		id, appErr := th.App.GetPostIdBeforeTime("chid", 1000, false)
		require.NotNil(t, appErr)
		assert.Equal(t, http.StatusInternalServerError, appErr.StatusCode)
		assert.Equal(t, "app.channel.get.find.app_error", appErr.Id)
		assert.Empty(t, id)
		postStore.AssertNotCalled(t, "GetPostIdBeforeTime", mock.Anything, mock.Anything, mock.Anything, mock.Anything)
	})

	t.Run("post store failure is wrapped as internal error", func(t *testing.T) {
		th, postStore := setup(t, nil)
		postStore.On("GetPostIdBeforeTime", "chid", int64(1000), true, false).Return("", errors.New("boom"))
		id, appErr := th.App.GetPostIdBeforeTime("chid", 1000, true)
		require.NotNil(t, appErr)
		assert.Equal(t, http.StatusInternalServerError, appErr.StatusCode)
		assert.Equal(t, "app.post.get_post_id_around.app_error", appErr.Id)
		assert.Empty(t, id)
	})

	t.Run("channel not found is tolerated and store result is returned", func(t *testing.T) {
		th, postStore := setup(t, store.NewErrNotFound("Channel", "chid"))
		postStore.On("GetPostIdBeforeTime", "chid", int64(1000), false, false).Return("postid", nil)
		id, appErr := th.App.GetPostIdBeforeTime("chid", 1000, false)
		require.Nil(t, appErr)
		assert.Equal(t, "postid", id)
	})
}

func TestGetPostAfterTime(t *testing.T) {
	mainHelper.Parallel(t)
	th := Setup(t).InitBasic(t)

	channel := th.CreateChannel(t, th.BasicTeam)
	base := model.GetMillis() - 100000
	at := func(v int64) PostOptions { return func(p *model.Post) { p.CreateAt = v } }

	p1 := th.CreatePost(t, channel, at(base+1000))
	reply := th.CreatePost(t, channel, at(base+2000), func(p *model.Post) { p.RootId = p1.Id })
	p3 := th.CreatePost(t, channel, at(base+3000))

	t.Run("returns the earliest post strictly after the time", func(t *testing.T) {
		post, appErr := th.App.GetPostAfterTime(th.Context, channel.Id, base+500, false)
		require.Nil(t, appErr)
		assert.Equal(t, p1.Id, post.Id)

		post, appErr = th.App.GetPostAfterTime(th.Context, channel.Id, base+1500, false)
		require.Nil(t, appErr)
		assert.Equal(t, reply.Id, post.Id)
	})

	t.Run("time is exclusive", func(t *testing.T) {
		post, appErr := th.App.GetPostAfterTime(th.Context, channel.Id, base+1000, false)
		require.Nil(t, appErr)
		assert.Equal(t, reply.Id, post.Id)
	})

	t.Run("collapsed threads skips replies", func(t *testing.T) {
		post, appErr := th.App.GetPostAfterTime(th.Context, channel.Id, base+1000, true)
		require.Nil(t, appErr)
		assert.Equal(t, p3.Id, post.Id)
	})

	t.Run("no later post returns empty post", func(t *testing.T) {
		post, appErr := th.App.GetPostAfterTime(th.Context, channel.Id, base+3000, false)
		require.Nil(t, appErr)
		require.NotNil(t, post)
		assert.Empty(t, post.Id)
	})

	t.Run("other channel posts are ignored", func(t *testing.T) {
		other := th.CreateChannel(t, th.BasicTeam)
		post, appErr := th.App.GetPostAfterTime(th.Context, other.Id, base, false)
		require.Nil(t, appErr)
		assert.Empty(t, post.Id)
	})

	t.Run("deleted posts are skipped", func(t *testing.T) {
		ch := th.CreateChannel(t, th.BasicTeam)
		d := th.CreatePost(t, ch, at(base+1000))
		keep := th.CreatePost(t, ch, at(base+2000))
		_, appErr := th.App.DeletePost(th.Context, d.Id, th.BasicUser.Id)
		require.Nil(t, appErr)
		post, appErr := th.App.GetPostAfterTime(th.Context, ch.Id, base, false)
		require.Nil(t, appErr)
		assert.Equal(t, keep.Id, post.Id)
	})
}

func TestGetPostAfterTimeAppliesConsumedHook(t *testing.T) {
	mainHelper.Parallel(t)
	th := Setup(t).InitBasic(t)

	var mockAPI plugintest.API
	mockAPI.On("LoadPluginConfiguration", mock.Anything).Return(nil)
	mockAPI.On("LogDebug", mock.Anything).Return(nil)

	tearDown, _, _ := SetAppEnvironmentWithPlugins(t, []string{`
		package main

		import (
			"github.com/mattermost/mattermost/server/public/plugin"
			"github.com/mattermost/mattermost/server/public/model"
		)

		type MyPlugin struct {
			plugin.MattermostPlugin
		}

		func (p *MyPlugin) MessagesWillBeConsumed(posts []*model.Post) []*model.Post {
			for _, post := range posts {
				post.Message = "mwbc_plugin:" + post.Message
			}
			return posts
		}

		func main() {
			plugin.ClientMain(&MyPlugin{})
		}
	`}, th.App, func(*model.Manifest) plugin.API { return &mockAPI })
	t.Cleanup(tearDown)

	channel := th.CreateChannel(t, th.BasicTeam)
	base := model.GetMillis() - 100000
	p1 := th.CreatePost(t, channel, func(p *model.Post) { p.CreateAt = base + 1000; p.Message = "hello" })

	post, appErr := th.App.GetPostAfterTime(th.Context, channel.Id, base, false)
	require.Nil(t, appErr)
	assert.Equal(t, p1.Id, post.Id)
	assert.Equal(t, "mwbc_plugin:hello", post.Message)
}

func TestGetPostAfterTimeStoreError(t *testing.T) {
	mainHelper.Parallel(t)
	th := SetupWithStoreMock(t)
	mockStore := th.App.Srv().Store().(*storemocks.Store)
	mockPostStore := &storemocks.PostStore{}
	mockStore.On("Post").Return(mockPostStore)
	mockPostStore.On("GetPostAfterTime", "chid", int64(1000), true).Return(nil, errors.New("boom"))

	post, appErr := th.App.GetPostAfterTime(th.Context, "chid", 1000, true)
	require.NotNil(t, appErr)
	assert.Nil(t, post)
	assert.Equal(t, http.StatusInternalServerError, appErr.StatusCode)
	assert.Equal(t, "app.post.get_post_after_time.app_error", appErr.Id)
	mockPostStore.AssertCalled(t, "GetPostAfterTime", "chid", int64(1000), true)
}

func TestDeleteFlaggedPostsRemovesOnlyTargetPostFlags(t *testing.T) {
	mainHelper.Parallel(t)
	th := Setup(t).InitBasic(t)

	u1 := th.BasicUser
	u2 := th.BasicUser2
	target := model.NewId()
	other := model.NewId()

	prefs1 := model.Preferences{
		{UserId: u1.Id, Category: model.PreferenceCategoryFlaggedPost, Name: target, Value: "true"},
		{UserId: u1.Id, Category: model.PreferenceCategoryFlaggedPost, Name: other, Value: "true"},
		{UserId: u1.Id, Category: model.PreferenceCategoryDisplaySettings, Name: target, Value: "keep"},
	}
	prefs2 := model.Preferences{
		{UserId: u2.Id, Category: model.PreferenceCategoryFlaggedPost, Name: target, Value: "true"},
	}
	require.NoError(t, th.App.Srv().Store().Preference().Save(prefs1))
	require.NoError(t, th.App.Srv().Store().Preference().Save(prefs2))

	th.App.deleteFlaggedPosts(th.Context, target)

	require.NoError(t, th.TestLogger.Flush())
	assert.NotContains(t, th.LogBuffer.String(), "Unable to delete flagged post preference")

	_, err := th.App.Srv().Store().Preference().Get(u1.Id, model.PreferenceCategoryFlaggedPost, target)
	require.Error(t, err)
	_, err = th.App.Srv().Store().Preference().Get(u2.Id, model.PreferenceCategoryFlaggedPost, target)
	require.Error(t, err)

	pref, err := th.App.Srv().Store().Preference().Get(u1.Id, model.PreferenceCategoryFlaggedPost, other)
	require.NoError(t, err)
	assert.Equal(t, "true", pref.Value)

	pref, err = th.App.Srv().Store().Preference().Get(u1.Id, model.PreferenceCategoryDisplaySettings, target)
	require.NoError(t, err)
	assert.Equal(t, "keep", pref.Value)
}

func TestDeleteFlaggedPostsStoreErrorIsSwallowed(t *testing.T) {
	mainHelper.Parallel(t)
	th := SetupWithStoreMock(t)
	mockStore := th.App.Srv().Store().(*storemocks.Store)
	mockPrefStore := &storemocks.PreferenceStore{}
	mockStore.On("Preference").Return(mockPrefStore)
	mockPrefStore.On("DeleteCategoryAndName", model.PreferenceCategoryFlaggedPost, "pid").Return(errors.New("boom"))

	require.NotPanics(t, func() { th.App.deleteFlaggedPosts(th.Context, "pid") })
	mockPrefStore.AssertCalled(t, "DeleteCategoryAndName", model.PreferenceCategoryFlaggedPost, "pid")

	require.NoError(t, th.TestLogger.Flush())
	assert.Contains(t, th.LogBuffer.String(), "Unable to delete flagged post preference when deleting post.")
}

func TestDeletePostRemovesFlaggedPreference(t *testing.T) {
	mainHelper.Parallel(t)
	th := Setup(t).InitBasic(t)

	post, _, appErr := th.App.CreatePost(th.Context, &model.Post{UserId: th.BasicUser.Id, ChannelId: th.BasicChannel.Id, Message: "flag me"}, th.BasicChannel, model.CreatePostFlags{})
	require.Nil(t, appErr)
	require.NoError(t, th.App.Srv().Store().Preference().Save(model.Preferences{
		{UserId: th.BasicUser.Id, Category: model.PreferenceCategoryFlaggedPost, Name: post.Id, Value: "true"},
	}))

	_, appErr = th.App.DeletePost(th.Context, post.Id, th.BasicUser.Id)
	require.Nil(t, appErr)

	require.Eventually(t, func() bool {
		_, err := th.App.Srv().Store().Preference().Get(th.BasicUser.Id, model.PreferenceCategoryFlaggedPost, post.Id)
		return err != nil
	}, 5*time.Second, 50*time.Millisecond)
}

func TestDeleteDraftsAssociatedWithPostStoreError(t *testing.T) {
	mainHelper.Parallel(t)
	th := SetupWithStoreMock(t)

	channel := &model.Channel{Id: model.NewId()}
	post := &model.Post{Id: model.NewId(), ChannelId: channel.Id}

	for name, retErr := range map[string]error{"store error is swallowed": errors.New("db down"), "success": nil} {
		t.Run(name, func(t *testing.T) {
			mockDraftStore := storemocks.DraftStore{}
			mockDraftStore.On("DeleteDraftsAssociatedWithPost", channel.Id, post.Id).Return(retErr).Once()
			mockStore := th.App.Srv().Store().(*storemocks.Store)
			mockStore.On("Draft").Return(&mockDraftStore).Once()

			assert.NotPanics(t, func() {
				th.App.deleteDraftsAssociatedWithPost(th.Context, channel, post)
			})
			require.NoError(t, th.Server.Log().Flush())
			logged := testlib.CheckLog(t, th.LogBuffer, mlog.LvlError.Name, "Failed to delete drafts associated with post when deleting post")
			assert.Equal(t, retErr != nil, logged)
			mockDraftStore.AssertNumberOfCalls(t, "DeleteDraftsAssociatedWithPost", 1)
			mockDraftStore.AssertExpectations(t)
		})
	}
}

func TestDeleteDraftsAssociatedWithPost(t *testing.T) {
	mainHelper.Parallel(t)
	th := Setup(t).InitBasic(t)

	post, _, appErr := th.App.CreatePost(th.Context, &model.Post{UserId: th.BasicUser.Id, ChannelId: th.BasicChannel.Id, Message: "root"}, th.BasicChannel, model.CreatePostFlags{})
	require.Nil(t, appErr)
	otherPost, _, appErr := th.App.CreatePost(th.Context, &model.Post{UserId: th.BasicUser.Id, ChannelId: th.BasicChannel.Id, Message: "other root"}, th.BasicChannel, model.CreatePostFlags{})
	require.Nil(t, appErr)
	otherChannel := th.CreateChannel(t, th.BasicTeam)

	upsert := func(userID, channelID, rootID string) {
		_, err := th.App.Srv().Store().Draft().Upsert(&model.Draft{UserId: userID, ChannelId: channelID, RootId: rootID, Message: "draft"})
		require.NoError(t, err)
	}
	exists := func(userID, channelID, rootID string) bool {
		_, err := th.App.Srv().Store().Draft().Get(userID, channelID, rootID, false)
		if err != nil {
			var nfErr *store.ErrNotFound
			require.ErrorAs(t, err, &nfErr)
			return false
		}
		return true
	}

	upsert(th.BasicUser.Id, th.BasicChannel.Id, post.Id)
	upsert(th.BasicUser2.Id, th.BasicChannel.Id, post.Id)
	upsert(th.BasicUser.Id, th.BasicChannel.Id, otherPost.Id)
	upsert(th.BasicUser.Id, th.BasicChannel.Id, "")
	upsert(th.BasicUser.Id, otherChannel.Id, post.Id)

	th.App.deleteDraftsAssociatedWithPost(th.Context, th.BasicChannel, post)

	assert.False(t, exists(th.BasicUser.Id, th.BasicChannel.Id, post.Id))
	assert.False(t, exists(th.BasicUser2.Id, th.BasicChannel.Id, post.Id))
	assert.True(t, exists(th.BasicUser.Id, th.BasicChannel.Id, otherPost.Id))
	assert.True(t, exists(th.BasicUser.Id, th.BasicChannel.Id, ""))
	assert.True(t, exists(th.BasicUser.Id, otherChannel.Id, post.Id))

	// Nothing left to delete: must not touch unrelated drafts.
	// (see also TestDeleteDraftsAssociatedWithPostStoreError)
	th.App.deleteDraftsAssociatedWithPost(th.Context, th.BasicChannel, post)
	assert.True(t, exists(th.BasicUser.Id, th.BasicChannel.Id, otherPost.Id))
}

func TestCheckPostRemindersWithoutSystemAdmin(t *testing.T) {
	mainHelper.Parallel(t)
	th := Setup(t).InitBasic(t)

	require.Nil(t, th.App.PermanentDeleteAllUsers(th.Context))

	th.App.CheckPostReminders(th.Context)

	require.NoError(t, th.TestLogger.Flush())
	logs := th.LogBuffer.String()
	testlib.AssertNoLog(t, strings.NewReader(logs), mlog.LvlError.Name, "Failed to get system bot")
	testlib.AssertLog(t, strings.NewReader(logs), mlog.LvlDebug.Name, "Skipping post reminders because there is no system admin to own the system bot")
}
