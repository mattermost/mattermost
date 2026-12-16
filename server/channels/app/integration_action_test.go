// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package app

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/public/shared/request"
)

// Test for MM-13598 where an invalid integration URL was causing a crash
func TestPostActionInvalidURL(t *testing.T) {
	mainHelper.Parallel(t)
	th := Setup(t).InitBasic(t)

	th.App.UpdateConfig(func(cfg *model.Config) {
		*cfg.ServiceSettings.AllowedUntrustedInternalConnections = "localhost,127.0.0.1"
	})

	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var request model.PostActionIntegrationRequest
		jsonErr := json.NewDecoder(r.Body).Decode(&request)
		assert.NoError(t, jsonErr)
	}))
	defer ts.Close()

	interactivePost := model.Post{
		Message:       "Interactive post",
		ChannelId:     th.BasicChannel.Id,
		PendingPostId: model.NewId() + ":" + fmt.Sprint(model.GetMillis()),
		UserId:        th.BasicUser.Id,
		Props: model.StringInterface{
			model.PostPropsAttachments: []*model.MessageAttachment{
				{
					Text: "hello",
					Actions: []*model.PostAction{
						{
							Type: model.PostActionTypeButton,
							Name: "action",
							Integration: &model.PostActionIntegration{
								URL: ":test",
							},
						},
					},
				},
			},
		},
	}

	post, _, err := th.App.CreatePostAsUser(th.Context, &interactivePost, "", true)
	require.Nil(t, err)
	attachments, ok := post.GetProp(model.PostPropsAttachments).([]*model.MessageAttachment)
	require.True(t, ok)
	require.NotEmpty(t, attachments[0].Actions)
	require.NotEmpty(t, attachments[0].Actions[0].Id)

	_, _, err = th.App.DoPostActionWithCookie(th.Context, post.Id, attachments[0].Actions[0].Id, th.BasicUser.Id, "", nil, nil, nil, "")
	require.NotNil(t, err)
	assert.ErrorContains(t, err, "missing protocol scheme")
}

func TestPostActionEmptyResponse(t *testing.T) {
	mainHelper.Parallel(t)
	th := Setup(t).InitBasic(t)

	channel := th.BasicChannel
	th.App.UpdateConfig(func(cfg *model.Config) {
		*cfg.ServiceSettings.AllowedUntrustedInternalConnections = "localhost,127.0.0.1"
	})

	t.Run("Empty response on post action", func(t *testing.T) {
		ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
		defer ts.Close()

		interactivePost := model.Post{
			Message:       "Interactive post",
			ChannelId:     channel.Id,
			PendingPostId: model.NewId() + ":" + fmt.Sprint(model.GetMillis()),
			UserId:        th.BasicUser.Id,
			Props: model.StringInterface{
				model.PostPropsAttachments: []*model.MessageAttachment{
					{
						Text: "hello",
						Actions: []*model.PostAction{
							{
								Type:       model.PostActionTypeSelect,
								Name:       "action",
								DataSource: model.PostActionDataSourceUsers,
								Integration: &model.PostActionIntegration{
									Context: model.StringInterface{
										"s": "foo",
										"n": 3,
									},
									URL: ts.URL,
								},
							},
						},
					},
				},
			},
		}

		post, _, err := th.App.CreatePostAsUser(th.Context, &interactivePost, "", true)
		require.Nil(t, err)

		attachments, ok := post.GetProp(model.PostPropsAttachments).([]*model.MessageAttachment)
		require.True(t, ok)

		_, _, err = th.App.DoPostActionWithCookie(th.Context, post.Id, attachments[0].Actions[0].Id, th.BasicUser.Id, "", nil, nil, nil, "")
		require.Nil(t, err)
	})

	t.Run("Empty response on post action, timeout", func(t *testing.T) {
		ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			time.Sleep(2 * time.Second)
		}))
		defer ts.Close()

		interactivePost := model.Post{
			Message:       "Interactive post",
			ChannelId:     channel.Id,
			PendingPostId: model.NewId() + ":" + fmt.Sprint(model.GetMillis()),
			UserId:        th.BasicUser.Id,
			Props: model.StringInterface{
				model.PostPropsAttachments: []*model.MessageAttachment{
					{
						Text: "hello",
						Actions: []*model.PostAction{
							{
								Type:       model.PostActionTypeSelect,
								Name:       "action",
								DataSource: model.PostActionDataSourceUsers,
								Integration: &model.PostActionIntegration{
									Context: model.StringInterface{
										"s": "foo",
										"n": 3,
									},
									URL: ts.URL,
								},
							},
						},
					},
				},
			},
		}

		post, _, err := th.App.CreatePostAsUser(th.Context, &interactivePost, "", true)
		require.Nil(t, err)

		attachments, ok := post.GetProp(model.PostPropsAttachments).([]*model.MessageAttachment)
		require.True(t, ok)

		th.App.UpdateConfig(func(cfg *model.Config) {
			cfg.ServiceSettings.OutgoingIntegrationRequestsTimeout = new(int64(1))
		})

		_, _, err = th.App.DoPostActionWithCookie(th.Context, post.Id, attachments[0].Actions[0].Id, th.BasicUser.Id, "", nil, nil, nil, "")
		require.NotNil(t, err)
		assert.ErrorContains(t, err, "context deadline exceeded")
	})
}

func TestDoPostActionWithCookieGotoLocation(t *testing.T) {
	mainHelper.Parallel(t)
	th := Setup(t).InitBasic(t)

	th.App.UpdateConfig(func(cfg *model.Config) {
		*cfg.ServiceSettings.AllowedUntrustedInternalConnections = "localhost,127.0.0.1"
	})

	wantGoto := "http://127.0.0.1:9999/some/relative/path"
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		payload, _ := json.Marshal(map[string]string{"goto_location": wantGoto})
		_, _ = w.Write(payload)
	}))
	defer ts.Close()

	interactivePost := model.Post{
		Message:       "Interactive post",
		ChannelId:     th.BasicChannel.Id,
		PendingPostId: model.NewId() + ":" + fmt.Sprint(model.GetMillis()),
		UserId:        th.BasicUser.Id,
		Props: model.StringInterface{
			model.PostPropsAttachments: []*model.MessageAttachment{
				{
					Text: "hello",
					Actions: []*model.PostAction{
						{
							Type: model.PostActionTypeButton,
							Name: "action",
							Integration: &model.PostActionIntegration{
								URL: ts.URL,
							},
						},
					},
				},
			},
		},
	}

	post, _, err := th.App.CreatePostAsUser(th.Context, &interactivePost, "", true)
	require.Nil(t, err)
	attachments, ok := post.GetProp(model.PostPropsAttachments).([]*model.MessageAttachment)
	require.True(t, ok)

	_, gotoLoc, err := th.App.DoPostActionWithCookie(th.Context, post.Id, attachments[0].Actions[0].Id, th.BasicUser.Id, "", nil, nil, nil, "")
	require.Nil(t, err)
	assert.Equal(t, wantGoto, gotoLoc)
}

// infiniteReader generates unlimited data for testing response size limits
type infiniteReader struct{}

func (r infiniteReader) Read(p []byte) (n int, err error) {
	for i := range p {
		p[i] = 'a'
	}
	return len(p), nil
}

// MM-67074: TestPostActionResponseSizeLimit verifies that DoPostActionWithCookie
// properly limits response sizes to prevent OOM attacks
func TestPostActionResponseSizeLimit(t *testing.T) {
	mainHelper.Parallel(t)
	th := Setup(t).InitBasic(t)

	channel := th.BasicChannel
	th.App.UpdateConfig(func(cfg *model.Config) {
		*cfg.ServiceSettings.AllowedUntrustedInternalConnections = "localhost,127.0.0.1"
	})

	t.Run("large valid JSON response is truncated", func(t *testing.T) {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			// Send response larger than MaxIntegrationResponseSize (1MB)
			// Response starts as valid JSON but becomes truncated
			_, _ = io.Copy(w, io.MultiReader(
				strings.NewReader(`{"update":{"message":"`),
				infiniteReader{},
				strings.NewReader(`"}}`),
			))
		}))
		defer server.Close()

		interactivePost := model.Post{
			Message:       "Interactive post",
			ChannelId:     channel.Id,
			PendingPostId: model.NewId() + ":" + fmt.Sprint(model.GetMillis()),
			UserId:        th.BasicUser.Id,
			Props: model.StringInterface{
				model.PostPropsAttachments: []*model.MessageAttachment{
					{
						Text: "hello",
						Actions: []*model.PostAction{
							{
								Type: model.PostActionTypeButton,
								Name: "action",
								Integration: &model.PostActionIntegration{
									URL: server.URL,
								},
							},
						},
					},
				},
			},
		}

		post, _, err := th.App.CreatePostAsUser(th.Context, &interactivePost, "", true)
		require.Nil(t, err)
		attachments, ok := post.GetProp(model.PostPropsAttachments).([]*model.MessageAttachment)
		require.True(t, ok)

		// Should return error due to truncated JSON, but NOT crash or OOM
		_, _, err = th.App.DoPostActionWithCookie(th.Context, post.Id,
			attachments[0].Actions[0].Id, th.BasicUser.Id, "", nil, nil, nil, "")
		require.NotNil(t, err)
		// Truncated JSON causes unmarshal error
		assert.Equal(t, "api.post.do_action.action_integration.app_error", err.Id)
	})

	t.Run("large invalid response is truncated", func(t *testing.T) {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			// Send infinite non-JSON data
			_, _ = io.Copy(w, infiniteReader{})
		}))
		defer server.Close()

		interactivePost := model.Post{
			Message:       "Interactive post",
			ChannelId:     channel.Id,
			PendingPostId: model.NewId() + ":" + fmt.Sprint(model.GetMillis()),
			UserId:        th.BasicUser.Id,
			Props: model.StringInterface{
				model.PostPropsAttachments: []*model.MessageAttachment{
					{
						Text: "hello",
						Actions: []*model.PostAction{
							{
								Type: model.PostActionTypeButton,
								Name: "action",
								Integration: &model.PostActionIntegration{
									URL: server.URL,
								},
							},
						},
					},
				},
			},
		}

		post, _, err := th.App.CreatePostAsUser(th.Context, &interactivePost, "", true)
		require.Nil(t, err)
		attachments, ok := post.GetProp(model.PostPropsAttachments).([]*model.MessageAttachment)
		require.True(t, ok)

		// Should return error due to invalid JSON, but NOT crash or OOM
		_, _, err = th.App.DoPostActionWithCookie(th.Context, post.Id,
			attachments[0].Actions[0].Id, th.BasicUser.Id, "", nil, nil, nil, "")
		require.NotNil(t, err)
		assert.Equal(t, "api.post.do_action.action_integration.app_error", err.Id)
	})
}

func TestPostAction(t *testing.T) {
	mainHelper.Parallel(t)
	testCases := []struct {
		Description string
		Channel     func(th *TestHelper) *model.Channel
	}{
		{"public channel", func(th *TestHelper) *model.Channel {
			return th.BasicChannel
		}},
		{"direct channel", func(th *TestHelper) *model.Channel {
			user1 := th.CreateUser(t)

			return th.CreateDmChannel(t, user1)
		}},
		{"group channel", func(th *TestHelper) *model.Channel {
			user1 := th.CreateUser(t)
			user2 := th.CreateUser(t)

			return th.CreateGroupChannel(t, user1, user2)
		}},
	}

	for _, testCase := range testCases {
		t.Run(testCase.Description, func(t *testing.T) {
			th := Setup(t).InitBasic(t)

			channel := testCase.Channel(th)

			th.App.UpdateConfig(func(cfg *model.Config) {
				*cfg.ServiceSettings.AllowedUntrustedInternalConnections = "localhost,127.0.0.1"
			})

			ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				var request model.PostActionIntegrationRequest
				jsonErr := json.NewDecoder(r.Body).Decode(&request)
				assert.NoError(t, jsonErr)

				assert.Equal(t, th.BasicUser.Id, request.UserId)
				assert.Equal(t, th.BasicUser.Username, request.UserName)
				assert.Equal(t, channel.Id, request.ChannelId)
				assert.Equal(t, channel.Name, request.ChannelName)
				if channel.Type == model.ChannelTypeDirect || channel.Type == model.ChannelTypeGroup {
					assert.Empty(t, request.TeamId)
					assert.Empty(t, request.TeamName)
				} else {
					assert.Equal(t, th.BasicTeam.Id, request.TeamId)
					assert.Equal(t, th.BasicTeam.Name, request.TeamName)
				}
				assert.True(t, request.TriggerId != "")
				if request.Type == model.PostActionTypeSelect {
					if selectedOption, ok := request.Context["selected_option"]; ok {
						// If something was selected, confirm that the data source and selected option are present
						assert.Equal(t, model.PostActionDataSourceUsers, request.DataSource)
						assert.Equal(t, "selected", selectedOption)
					} else {
						assert.Empty(t, request.DataSource)
					}
				} else {
					assert.Equal(t, "", request.DataSource)
				}
				assert.Equal(t, "foo", request.Context["s"])
				assert.EqualValues(t, 3, request.Context["n"])
				fmt.Fprintf(w, `{"post": {"message": "updated"}, "ephemeral_text": "foo"}`)
			}))
			defer ts.Close()

			interactivePost := model.Post{
				Message:       "Interactive post",
				ChannelId:     channel.Id,
				PendingPostId: model.NewId() + ":" + fmt.Sprint(model.GetMillis()),
				UserId:        th.BasicUser.Id,
				Props: model.StringInterface{
					model.PostPropsAttachments: []*model.MessageAttachment{
						{
							Text: "hello",
							Actions: []*model.PostAction{
								{
									Type:       model.PostActionTypeSelect,
									Name:       "action",
									DataSource: model.PostActionDataSourceUsers,
									Integration: &model.PostActionIntegration{
										Context: model.StringInterface{
											"s": "foo",
											"n": 3,
										},
										URL: ts.URL,
									},
								},
							},
						},
					},
				},
			}

			post, _, err := th.App.CreatePostAsUser(th.Context, &interactivePost, "", true)
			require.Nil(t, err)

			attachments, ok := post.GetProp(model.PostPropsAttachments).([]*model.MessageAttachment)
			require.True(t, ok)

			require.NotEmpty(t, attachments[0].Actions)
			require.NotEmpty(t, attachments[0].Actions[0].Id)

			menuPost := model.Post{
				Message:       "Interactive post",
				ChannelId:     channel.Id,
				PendingPostId: model.NewId() + ":" + fmt.Sprint(model.GetMillis()),
				UserId:        th.BasicUser.Id,
				Props: model.StringInterface{
					model.PostPropsAttachments: []*model.MessageAttachment{
						{
							Text: "hello",
							Actions: []*model.PostAction{
								{
									Type:       model.PostActionTypeSelect,
									Name:       "action",
									DataSource: model.PostActionDataSourceUsers,
									Integration: &model.PostActionIntegration{
										Context: model.StringInterface{
											"s": "foo",
											"n": 3,
										},
										URL: ts.URL,
									},
								},
							},
						},
					},
				},
			}

			post2, _, err := th.App.CreatePostAsUser(th.Context, &menuPost, "", true)
			require.Nil(t, err)

			attachments2, ok := post2.GetProp(model.PostPropsAttachments).([]*model.MessageAttachment)
			require.True(t, ok)

			require.NotEmpty(t, attachments2[0].Actions)
			require.NotEmpty(t, attachments2[0].Actions[0].Id)

			clientTriggerID, _, err := th.App.DoPostActionWithCookie(th.Context, post.Id, "notavalidid", th.BasicUser.Id, "", nil, nil, nil, "")
			require.NotNil(t, err)
			assert.Equal(t, http.StatusNotFound, err.StatusCode)
			assert.Len(t, clientTriggerID, 0)

			clientTriggerID, _, err = th.App.DoPostActionWithCookie(th.Context, post.Id, attachments[0].Actions[0].Id, th.BasicUser.Id, "", nil, nil, nil, "")
			require.Nil(t, err)
			assert.Len(t, clientTriggerID, 26)

			clientTriggerID, _, err = th.App.DoPostActionWithCookie(th.Context, post2.Id, attachments2[0].Actions[0].Id, th.BasicUser.Id, "selected", nil, nil, nil, "")
			require.Nil(t, err)
			assert.Len(t, clientTriggerID, 26)

			th.App.UpdateConfig(func(cfg *model.Config) {
				*cfg.ServiceSettings.AllowedUntrustedInternalConnections = ""
			})

			_, _, err = th.App.DoPostActionWithCookie(th.Context, post.Id, attachments[0].Actions[0].Id, th.BasicUser.Id, "", nil, nil, nil, "")
			require.NotNil(t, err)
			assert.ErrorContains(t, err, "address forbidden")

			interactivePostPlugin := model.Post{
				Message:       "Interactive post",
				ChannelId:     channel.Id,
				PendingPostId: model.NewId() + ":" + fmt.Sprint(model.GetMillis()),
				UserId:        th.BasicUser.Id,
				Props: model.StringInterface{
					model.PostPropsAttachments: []*model.MessageAttachment{
						{
							Text: "hello",
							Actions: []*model.PostAction{
								{
									Type:       model.PostActionTypeSelect,
									Name:       "action",
									DataSource: model.PostActionDataSourceUsers,
									Integration: &model.PostActionIntegration{
										Context: model.StringInterface{
											"s": "foo",
											"n": 3,
										},
										URL: ts.URL + "/plugins/myplugin/myaction",
									},
								},
							},
						},
					},
				},
			}

			postplugin, _, err := th.App.CreatePostAsUser(th.Context, &interactivePostPlugin, "", true)
			require.Nil(t, err)

			attachmentsPlugin, ok := postplugin.GetProp(model.PostPropsAttachments).([]*model.MessageAttachment)
			require.True(t, ok)

			_, _, err = th.App.DoPostActionWithCookie(th.Context, postplugin.Id, attachmentsPlugin[0].Actions[0].Id, th.BasicUser.Id, "", nil, nil, nil, "")
			require.Equal(t, "api.post.do_action.action_integration.app_error", err.Id)

			th.App.UpdateConfig(func(cfg *model.Config) {
				*cfg.ServiceSettings.AllowedUntrustedInternalConnections = "localhost,127.0.0.1"
			})

			_, _, err = th.App.DoPostActionWithCookie(th.Context, postplugin.Id, attachmentsPlugin[0].Actions[0].Id, th.BasicUser.Id, "", nil, nil, nil, "")
			require.Nil(t, err)

			th.App.UpdateConfig(func(cfg *model.Config) {
				// Unreachable localhost port fails immediately (connection refused) instead of
				// waiting for OutgoingIntegrationRequestsTimeout on black-holed addresses.
				*cfg.ServiceSettings.SiteURL = "http://127.0.0.1:1"
				cfg.ServiceSettings.OutgoingIntegrationRequestsTimeout = new(int64(1))
			})

			interactivePostSiteURL := model.Post{
				Message:       "Interactive post",
				ChannelId:     channel.Id,
				PendingPostId: model.NewId() + ":" + fmt.Sprint(model.GetMillis()),
				UserId:        th.BasicUser.Id,
				Props: model.StringInterface{
					model.PostPropsAttachments: []*model.MessageAttachment{
						{
							Text: "hello",
							Actions: []*model.PostAction{
								{
									Type:       model.PostActionTypeSelect,
									Name:       "action",
									DataSource: model.PostActionDataSourceUsers,
									Integration: &model.PostActionIntegration{
										Context: model.StringInterface{
											"s": "foo",
											"n": 3,
										},
										URL: "http://127.0.0.1:1/plugins/myplugin/myaction",
									},
								},
							},
						},
					},
				},
			}

			postSiteURL, _, err := th.App.CreatePostAsUser(th.Context, &interactivePostSiteURL, "", true)
			require.Nil(t, err)

			attachmentsSiteURL, ok := postSiteURL.GetProp(model.PostPropsAttachments).([]*model.MessageAttachment)
			require.True(t, ok)

			_, _, err = th.App.DoPostActionWithCookie(th.Context, postSiteURL.Id, attachmentsSiteURL[0].Actions[0].Id, th.BasicUser.Id, "", nil, nil, nil, "")
			require.NotNil(t, err)

			th.App.UpdateConfig(func(cfg *model.Config) {
				*cfg.ServiceSettings.SiteURL = ts.URL + "/subpath"
			})

			interactivePostSubpath := model.Post{
				Message:       "Interactive post",
				ChannelId:     channel.Id,
				PendingPostId: model.NewId() + ":" + fmt.Sprint(model.GetMillis()),
				UserId:        th.BasicUser.Id,
				Props: model.StringInterface{
					model.PostPropsAttachments: []*model.MessageAttachment{
						{
							Text: "hello",
							Actions: []*model.PostAction{
								{
									Type:       model.PostActionTypeSelect,
									Name:       "action",
									DataSource: model.PostActionDataSourceUsers,
									Integration: &model.PostActionIntegration{
										Context: model.StringInterface{
											"s": "foo",
											"n": 3,
										},
										URL: ts.URL + "/subpath/plugins/myplugin/myaction",
									},
								},
							},
						},
					},
				},
			}

			postSubpath, _, err := th.App.CreatePostAsUser(th.Context, &interactivePostSubpath, "", true)
			require.Nil(t, err)

			attachmentsSubpath, ok := postSubpath.GetProp(model.PostPropsAttachments).([]*model.MessageAttachment)
			require.True(t, ok)

			_, _, err = th.App.DoPostActionWithCookie(th.Context, postSubpath.Id, attachmentsSubpath[0].Actions[0].Id, th.BasicUser.Id, "", nil, nil, nil, "")
			require.NotNil(t, err)
		})
	}
}

func TestPostActionProps(t *testing.T) {
	mainHelper.Parallel(t)
	th := Setup(t).InitBasic(t)

	th.App.UpdateConfig(func(cfg *model.Config) {
		*cfg.ServiceSettings.AllowedUntrustedInternalConnections = "localhost,127.0.0.1"
	})

	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var request model.PostActionIntegrationRequest
		jsonErr := json.NewDecoder(r.Body).Decode(&request)
		assert.NoError(t, jsonErr)

		fmt.Fprintf(w, `{
			"update": {
				"message": "updated",
				"has_reactions": true,
				"is_pinned": false,
				"props": {
					"from_webhook":"true",
					"override_username":"new_override_user",
					"override_icon_url":"new_override_icon",
					"A":"AA"
				}
			},
			"ephemeral_text": "foo"
		}`)
	}))
	defer ts.Close()

	interactivePost := model.Post{
		Message:       "Interactive post",
		ChannelId:     th.BasicChannel.Id,
		PendingPostId: model.NewId() + ":" + fmt.Sprint(model.GetMillis()),
		UserId:        th.BasicUser.Id,
		HasReactions:  false,
		IsPinned:      true,
		Props: model.StringInterface{
			model.PostPropsAttachments: []*model.MessageAttachment{
				{
					Text: "hello",
					Actions: []*model.PostAction{
						{
							Type:       model.PostActionTypeSelect,
							Name:       "action",
							DataSource: model.PostActionDataSourceUsers,
							Integration: &model.PostActionIntegration{
								Context: model.StringInterface{
									"s": "foo",
									"n": 3,
								},
								URL: ts.URL,
							},
						},
					},
				},
			},
			model.PostPropsOverrideIconURL: "old_override_icon",
			model.PostPropsFromWebhook:     "false",
			"B":                            "BB",
		},
	}

	post, _, err := th.App.CreatePostAsUser(th.Context, &interactivePost, "", true)
	require.Nil(t, err)
	attachments, ok := post.GetProp(model.PostPropsAttachments).([]*model.MessageAttachment)
	require.True(t, ok)

	clientTriggerId, _, err := th.App.DoPostActionWithCookie(th.Context, post.Id, attachments[0].Actions[0].Id, th.BasicUser.Id, "", nil, nil, nil, "")
	require.Nil(t, err)
	assert.Len(t, clientTriggerId, 26)

	newPost, nErr := th.App.Srv().Store().Post().GetSingle(th.Context, post.Id, false)
	require.NoError(t, nErr)

	assert.True(t, newPost.IsPinned)
	assert.False(t, newPost.HasReactions)
	assert.Nil(t, newPost.GetProp("B"))
	assert.Equal(t, "AA", newPost.GetProp("A"))
	// v12: SanitizeProps strips from_*, override_*, and webhook_display_name by
	// default. The test's original post is created via CreatePostAsUser (regular
	// user, no integration flags), so the forged props ("override_icon_url",
	// "from_webhook") never survive the initial CreatePost. PostActionRetainPropKeys
	// then has nothing to carry forward — the retain map is empty and the values
	// from the action responder are dropped through `remove`. The end state is a
	// post that contains only the non-identity props the responder supplied.
	assert.Nil(t, newPost.GetProp(model.PostPropsOverrideUsername))
	assert.Nil(t, newPost.GetProp(model.PostPropsOverrideIconURL))
	assert.Nil(t, newPost.GetProp(model.PostPropsFromWebhook))
}

// TestPostActionPropsRetainsIntegrationIdentity covers the v12 retain-on-update
// contract: an interactive-action update on a post that was authored by a
// trusted integration (incoming webhook here) must preserve the bot's display
// identity. PostActionRetainPropKeys carries the values into the action
// response, but UpdatePost's SanitizeProps strips them again — so the survival
// relies on postIdentityPropsPreservedOnUpdate re-applying them from the prior
// post. This is the regression test for that interaction.
func TestPostActionPropsRetainsIntegrationIdentity(t *testing.T) {
	mainHelper.Parallel(t)
	th := Setup(t).InitBasic(t)

	th.App.UpdateConfig(func(cfg *model.Config) {
		*cfg.ServiceSettings.AllowedUntrustedInternalConnections = "localhost,127.0.0.1"
		*cfg.ServiceSettings.EnablePostUsernameOverride = true
		*cfg.ServiceSettings.EnablePostIconOverride = true
		*cfg.ServiceSettings.EnableIncomingWebhooks = true
	})

	hook, appErr := th.App.CreateIncomingWebhookForChannel(th.BasicUser.Id, th.BasicChannel, &model.IncomingWebhook{
		ChannelId:   th.BasicChannel.Id,
		DisplayName: "RetainHook",
	})
	require.Nil(t, appErr)
	defer func() {
		appErr = th.App.DeleteIncomingWebhook(hook.Id)
		require.Nil(t, appErr)
	}()

	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var request model.PostActionIntegrationRequest
		require.NoError(t, json.NewDecoder(r.Body).Decode(&request))
		fmt.Fprintf(w, `{"update":{"message":"updated","props":{"A":"AA"}}}`)
	}))
	defer ts.Close()

	attachments := []*model.MessageAttachment{
		{
			Text: "hello",
			Actions: []*model.PostAction{
				{
					Name: "action",
					Integration: &model.PostActionIntegration{
						URL: ts.URL,
					},
				},
			},
		},
	}

	// override_icon_url is a hook-level fallback; override_icon_emoji is a
	// per-message override that OverrideIconURLIfEmoji resolves into the actual
	// displayable override_icon_url on the client-facing copy built after
	// Store().Save (see post_metadata.go) — the persisted value, checked after
	// the action update below, stays the raw fallback string.
	expectedIconURL, appErr := th.App.GetEmojiStaticURL(th.Context, "robot")
	require.Nil(t, appErr)

	post, appErr := th.App.CreateWebhookPost(th.Context, hook.UserId, th.BasicChannel, "initial",
		"OriginalBot", "http://example.com/icon.png", ":robot:",
		model.StringInterface{
			model.PostPropsAttachments:        attachments,
			model.PostPropsWebhookDisplayName: hook.DisplayName,
		},
		model.PostTypeMessageAttachment, "", nil, false)
	require.Nil(t, appErr)

	// Sanity: CreatePost re-injected all four display-identity props under the
	// FromIncomingWebhook authority.
	require.Equal(t, "OriginalBot", post.GetProp(model.PostPropsOverrideUsername))
	require.Equal(t, expectedIconURL, post.GetProp(model.PostPropsOverrideIconURL))
	require.Equal(t, ":robot:", post.GetProp(model.PostPropsOverrideIconEmoji))
	require.Equal(t, "RetainHook", post.GetProp(model.PostPropsWebhookDisplayName))

	persistedAttachments, ok := post.GetProp(model.PostPropsAttachments).([]*model.MessageAttachment)
	require.True(t, ok)

	_, _, appErr = th.App.DoPostActionWithCookie(th.Context, post.Id, persistedAttachments[0].Actions[0].Id, th.BasicUser.Id, "", nil, nil, nil, "")
	require.Nil(t, appErr)

	newPost, nErr := th.App.Srv().Store().Post().GetSingle(th.Context, post.Id, false)
	require.NoError(t, nErr)

	assert.Equal(t, "updated", newPost.Message)
	assert.Equal(t, "AA", newPost.GetProp("A"))

	// All four display-identity props must survive the action update. Trace:
	// DoPostActionWithCookie carries override_username/override_icon_url through
	// PostActionRetainPropKeys into response.Update.Props; the action update then
	// flows through UpdatePost, where SanitizeProps strips them again (v12 default)
	// and postIdentityPropsPreservedOnUpdate restores all four from the prior
	// post. The retain map adds nothing functional now that preservation covers
	// the same keys, but it remains as the cookie-path carrier (where no oldPost
	// is available — see DoPostActionWithCookie's cookie branch).
	//
	// newPost is read straight from the store, not from CreatePost's return
	// value: OverrideIconURLIfEmoji resolves override_icon_emoji into the
	// static emoji URL only on the client-facing copy built after Store().Save,
	// so the persisted (and here, round-tripped) override_icon_url stays the
	// raw fallback the webhook supplied.
	assert.Equal(t, "OriginalBot", newPost.GetProp(model.PostPropsOverrideUsername))
	assert.Equal(t, "http://example.com/icon.png", newPost.GetProp(model.PostPropsOverrideIconURL))
	assert.Equal(t, ":robot:", newPost.GetProp(model.PostPropsOverrideIconEmoji))
	assert.Equal(t, "RetainHook", newPost.GetProp(model.PostPropsWebhookDisplayName))
	assert.Equal(t, "true", newPost.GetProp(model.PostPropsFromWebhook))
}

func TestSubmitInteractiveDialog(t *testing.T) {
	mainHelper.Parallel(t)
	th := Setup(t).InitBasic(t)

	th.App.UpdateConfig(func(cfg *model.Config) {
		*cfg.ServiceSettings.AllowedUntrustedInternalConnections = "localhost,127.0.0.1"
	})

	submit := model.SubmitDialogRequest{
		UserId:     th.BasicUser.Id,
		ChannelId:  th.BasicChannel.Id,
		TeamId:     th.BasicTeam.Id,
		CallbackId: "someid",
		State:      "somestate",
		Submission: map[string]any{
			"name1": "value1",
		},
	}

	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var request model.SubmitDialogRequest
		err := json.NewDecoder(r.Body).Decode(&request)
		require.NoError(t, err)
		assert.NotNil(t, request)

		assert.Equal(t, request.URL, "")
		assert.Equal(t, request.UserId, submit.UserId)
		assert.Equal(t, request.ChannelId, submit.ChannelId)
		assert.Equal(t, request.TeamId, submit.TeamId)
		assert.Equal(t, request.CallbackId, submit.CallbackId)
		assert.Equal(t, request.State, submit.State)
		val, ok := request.Submission["name1"].(string)
		require.True(t, ok)
		assert.Equal(t, "value1", val)

		resp := model.SubmitDialogResponse{
			Error:  "some generic error",
			Errors: map[string]string{"name1": "some error"},
		}

		b, err := json.Marshal(resp)
		require.NoError(t, err)

		_, err = w.Write(b)
		require.NoError(t, err)
	}))
	defer ts.Close()

	setupPluginAPITest(t,
		`
		package main

		import (
			"net/http"
			"encoding/json"

			"github.com/mattermost/mattermost/server/public/plugin"
			"github.com/mattermost/mattermost/server/public/model"
		)

		type MyPlugin struct {
			plugin.MattermostPlugin
		}

		func (p *MyPlugin) ServeHTTP(c *plugin.Context, w http.ResponseWriter, r *http.Request) {
			errReply := "some error"
 			if r.URL.Query().Get("abc") == "xyz" {
				errReply = "some other error"
			}
			response := &model.SubmitDialogResponse{
				Errors: map[string]string{"name1": errReply},
			}
			w.WriteHeader(http.StatusOK)
			responseJSON, _ := json.Marshal(response)
			_, _ = w.Write(responseJSON)
		}

		func main() {
			plugin.ClientMain(&MyPlugin{})
		}
		`, `{"id": "myplugin", "server": {"executable": "backend.exe"}}`, "myplugin", th.App, th.Context)

	hooks, err2 := th.App.GetPluginsEnvironment().HooksForPlugin("myplugin")
	require.NoError(t, err2)
	require.NotNil(t, hooks)

	submit.URL = ts.URL

	resp, err := th.App.SubmitInteractiveDialog(th.Context, submit)
	assert.Nil(t, err)
	require.NotNil(t, resp)
	assert.Equal(t, "some generic error", resp.Error)
	assert.Equal(t, "some error", resp.Errors["name1"])

	submit.URL = ""
	resp, err = th.App.SubmitInteractiveDialog(th.Context, submit)
	assert.NotNil(t, err)
	assert.Nil(t, resp)

	th.App.UpdateConfig(func(cfg *model.Config) {
		*cfg.ServiceSettings.AllowedUntrustedInternalConnections = ""
		*cfg.ServiceSettings.SiteURL = ts.URL
	})

	submit.URL = "/notvalid/myplugin/myaction"
	resp, err = th.App.SubmitInteractiveDialog(th.Context, submit)
	assert.NotNil(t, err)
	require.Nil(t, resp)

	submit.URL = "/plugins/myplugin/myaction"
	resp, err = th.App.SubmitInteractiveDialog(th.Context, submit)
	assert.Nil(t, err)
	require.NotNil(t, resp)
	assert.Equal(t, "some error", resp.Errors["name1"])

	submit.URL = "/plugins/myplugin/myaction?abc=xyz"
	resp, err = th.App.SubmitInteractiveDialog(th.Context, submit)
	assert.Nil(t, err)
	require.NotNil(t, resp)
	assert.Equal(t, "some other error", resp.Errors["name1"])
}

func TestPostActionRelativeURL(t *testing.T) {
	mainHelper.Parallel(t)
	th := Setup(t).InitBasic(t)

	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var request model.PostActionIntegrationRequest
		jsonErr := json.NewDecoder(r.Body).Decode(&request)
		assert.NoError(t, jsonErr)
		fmt.Fprintf(w, `{"post": {"message": "updated"}, "ephemeral_text": "foo"}`)
	}))
	defer ts.Close()

	t.Run("invalid relative URL", func(t *testing.T) {
		th.App.UpdateConfig(func(cfg *model.Config) {
			*cfg.ServiceSettings.AllowedUntrustedInternalConnections = ""
			*cfg.ServiceSettings.SiteURL = ts.URL
		})

		interactivePost := model.Post{
			Message:       "Interactive post",
			ChannelId:     th.BasicChannel.Id,
			PendingPostId: model.NewId() + ":" + fmt.Sprint(model.GetMillis()),
			UserId:        th.BasicUser.Id,
			Props: model.StringInterface{
				model.PostPropsAttachments: []*model.MessageAttachment{
					{
						Text: "hello",
						Actions: []*model.PostAction{
							{
								Type: model.PostActionTypeButton,
								Name: "action",
								Integration: &model.PostActionIntegration{
									URL: "/notaplugin/some/path",
								},
							},
						},
					},
				},
			},
		}

		post, _, err := th.App.CreatePostAsUser(th.Context, &interactivePost, "", true)
		require.Nil(t, err)
		attachments, ok := post.GetProp(model.PostPropsAttachments).([]*model.MessageAttachment)
		require.True(t, ok)
		require.NotEmpty(t, attachments[0].Actions)
		require.NotEmpty(t, attachments[0].Actions[0].Id)

		_, _, err = th.App.DoPostActionWithCookie(th.Context, post.Id, attachments[0].Actions[0].Id, th.BasicUser.Id, "", nil, nil, nil, "")
		require.NotNil(t, err)
	})

	t.Run("valid relative URL without SiteURL set", func(t *testing.T) {
		th.App.UpdateConfig(func(cfg *model.Config) {
			*cfg.ServiceSettings.AllowedUntrustedInternalConnections = ""
			*cfg.ServiceSettings.SiteURL = ""
		})

		interactivePost := model.Post{
			Message:       "Interactive post",
			ChannelId:     th.BasicChannel.Id,
			PendingPostId: model.NewId() + ":" + fmt.Sprint(model.GetMillis()),
			UserId:        th.BasicUser.Id,
			Props: model.StringInterface{
				model.PostPropsAttachments: []*model.MessageAttachment{
					{
						Text: "hello",
						Actions: []*model.PostAction{
							{
								Type: model.PostActionTypeButton,
								Name: "action",
								Integration: &model.PostActionIntegration{
									URL: "/plugins/myplugin/myaction",
								},
							},
						},
					},
				},
			},
		}

		post, _, err := th.App.CreatePostAsUser(th.Context, &interactivePost, "", true)
		require.Nil(t, err)
		attachments, ok := post.GetProp(model.PostPropsAttachments).([]*model.MessageAttachment)
		require.True(t, ok)
		require.NotEmpty(t, attachments[0].Actions)
		require.NotEmpty(t, attachments[0].Actions[0].Id)

		_, _, err = th.App.DoPostActionWithCookie(th.Context, post.Id, attachments[0].Actions[0].Id, th.BasicUser.Id, "", nil, nil, nil, "")
		require.NotNil(t, err)
	})

	t.Run("valid relative URL with SiteURL set", func(t *testing.T) {
		th.App.UpdateConfig(func(cfg *model.Config) {
			*cfg.ServiceSettings.AllowedUntrustedInternalConnections = ""
			*cfg.ServiceSettings.SiteURL = ts.URL
		})

		interactivePost := model.Post{
			Message:       "Interactive post",
			ChannelId:     th.BasicChannel.Id,
			PendingPostId: model.NewId() + ":" + fmt.Sprint(model.GetMillis()),
			UserId:        th.BasicUser.Id,
			Props: model.StringInterface{
				model.PostPropsAttachments: []*model.MessageAttachment{
					{
						Text: "hello",
						Actions: []*model.PostAction{
							{
								Type: model.PostActionTypeButton,
								Name: "action",
								Integration: &model.PostActionIntegration{
									URL: "/plugins/myplugin/myaction",
								},
							},
						},
					},
				},
			},
		}

		post, _, err := th.App.CreatePostAsUser(th.Context, &interactivePost, "", true)
		require.Nil(t, err)
		attachments, ok := post.GetProp(model.PostPropsAttachments).([]*model.MessageAttachment)
		require.True(t, ok)
		require.NotEmpty(t, attachments[0].Actions)
		require.NotEmpty(t, attachments[0].Actions[0].Id)

		_, _, err = th.App.DoPostActionWithCookie(th.Context, post.Id, attachments[0].Actions[0].Id, th.BasicUser.Id, "", nil, nil, nil, "")
		require.NotNil(t, err)
	})

	t.Run("valid (but dirty) relative URL with SiteURL set", func(t *testing.T) {
		th.App.UpdateConfig(func(cfg *model.Config) {
			*cfg.ServiceSettings.AllowedUntrustedInternalConnections = ""
			*cfg.ServiceSettings.SiteURL = ts.URL
		})

		interactivePost := model.Post{
			Message:       "Interactive post",
			ChannelId:     th.BasicChannel.Id,
			PendingPostId: model.NewId() + ":" + fmt.Sprint(model.GetMillis()),
			UserId:        th.BasicUser.Id,
			Props: model.StringInterface{
				model.PostPropsAttachments: []*model.MessageAttachment{
					{
						Text: "hello",
						Actions: []*model.PostAction{
							{
								Type: model.PostActionTypeButton,
								Name: "action",
								Integration: &model.PostActionIntegration{
									URL: "//plugins/myplugin///myaction",
								},
							},
						},
					},
				},
			},
		}

		post, _, err := th.App.CreatePostAsUser(th.Context, &interactivePost, "", true)
		require.Nil(t, err)
		attachments, ok := post.GetProp(model.PostPropsAttachments).([]*model.MessageAttachment)
		require.True(t, ok)
		require.NotEmpty(t, attachments[0].Actions)
		require.NotEmpty(t, attachments[0].Actions[0].Id)

		_, _, err = th.App.DoPostActionWithCookie(th.Context, post.Id, attachments[0].Actions[0].Id, th.BasicUser.Id, "", nil, nil, nil, "")
		require.NotNil(t, err)
	})

	t.Run("valid relative URL with SiteURL set and no leading slash", func(t *testing.T) {
		th.App.UpdateConfig(func(cfg *model.Config) {
			*cfg.ServiceSettings.AllowedUntrustedInternalConnections = ""
			*cfg.ServiceSettings.SiteURL = ts.URL
		})

		interactivePost := model.Post{
			Message:       "Interactive post",
			ChannelId:     th.BasicChannel.Id,
			PendingPostId: model.NewId() + ":" + fmt.Sprint(model.GetMillis()),
			UserId:        th.BasicUser.Id,
			Props: model.StringInterface{
				model.PostPropsAttachments: []*model.MessageAttachment{
					{
						Text: "hello",
						Actions: []*model.PostAction{
							{
								Type: model.PostActionTypeButton,
								Name: "action",
								Integration: &model.PostActionIntegration{
									URL: "plugins/myplugin/myaction",
								},
							},
						},
					},
				},
			},
		}

		post, _, err := th.App.CreatePostAsUser(th.Context, &interactivePost, "", true)
		require.Nil(t, err)
		attachments, ok := post.GetProp(model.PostPropsAttachments).([]*model.MessageAttachment)
		require.True(t, ok)
		require.NotEmpty(t, attachments[0].Actions)
		require.NotEmpty(t, attachments[0].Actions[0].Id)

		_, _, err = th.App.DoPostActionWithCookie(th.Context, post.Id, attachments[0].Actions[0].Id, th.BasicUser.Id, "", nil, nil, nil, "")
		require.NotNil(t, err)
	})
}

func TestPostActionRelativePluginURL(t *testing.T) {
	mainHelper.Parallel(t)
	th := Setup(t).InitBasic(t)

	setupPluginAPITest(t,
		`
		package main

		import (
			"net/http"
			"encoding/json"

			"github.com/mattermost/mattermost/server/public/plugin"
			"github.com/mattermost/mattermost/server/public/model"
		)

		type MyPlugin struct {
			plugin.MattermostPlugin
		}

		func (p *MyPlugin) 	ServeHTTP(c *plugin.Context, w http.ResponseWriter, r *http.Request) {
			response := &model.PostActionIntegrationResponse{}
			w.WriteHeader(http.StatusOK)
			responseJSON, _ := json.Marshal(response)
			_, _ = w.Write(responseJSON)
		}

		func main() {
			plugin.ClientMain(&MyPlugin{})
		}
		`, `{"id": "myplugin", "server": {"executable": "backend.exe"}}`, "myplugin", th.App, th.Context)

	hooks, err2 := th.App.GetPluginsEnvironment().HooksForPlugin("myplugin")
	require.NoError(t, err2)
	require.NotNil(t, hooks)

	t.Run("invalid relative URL", func(t *testing.T) {
		th.App.UpdateConfig(func(cfg *model.Config) {
			*cfg.ServiceSettings.AllowedUntrustedInternalConnections = ""
			*cfg.ServiceSettings.SiteURL = ""
		})

		interactivePost := model.Post{
			Message:       "Interactive post",
			ChannelId:     th.BasicChannel.Id,
			PendingPostId: model.NewId() + ":" + fmt.Sprint(model.GetMillis()),
			UserId:        th.BasicUser.Id,
			Props: model.StringInterface{
				model.PostPropsAttachments: []*model.MessageAttachment{
					{
						Text: "hello",
						Actions: []*model.PostAction{
							{
								Type: model.PostActionTypeButton,
								Name: "action",
								Integration: &model.PostActionIntegration{
									URL: "/notaplugin/some/path",
								},
							},
						},
					},
				},
			},
		}

		post, _, err := th.App.CreatePostAsUser(th.Context, &interactivePost, "", true)
		require.Nil(t, err)
		attachments, ok := post.GetProp(model.PostPropsAttachments).([]*model.MessageAttachment)
		require.True(t, ok)
		require.NotEmpty(t, attachments[0].Actions)
		require.NotEmpty(t, attachments[0].Actions[0].Id)

		_, _, err = th.App.DoPostActionWithCookie(th.Context, post.Id, attachments[0].Actions[0].Id, th.BasicUser.Id, "", nil, nil, nil, "")
		require.NotNil(t, err)
	})

	t.Run("valid relative URL", func(t *testing.T) {
		th.App.UpdateConfig(func(cfg *model.Config) {
			*cfg.ServiceSettings.AllowedUntrustedInternalConnections = ""
			*cfg.ServiceSettings.SiteURL = ""
		})

		interactivePost := model.Post{
			Message:       "Interactive post",
			ChannelId:     th.BasicChannel.Id,
			PendingPostId: model.NewId() + ":" + fmt.Sprint(model.GetMillis()),
			UserId:        th.BasicUser.Id,
			Props: model.StringInterface{
				model.PostPropsAttachments: []*model.MessageAttachment{
					{
						Text: "hello",
						Actions: []*model.PostAction{
							{
								Type: model.PostActionTypeButton,
								Name: "action",
								Integration: &model.PostActionIntegration{
									URL: "/plugins/myplugin/myaction",
								},
							},
						},
					},
				},
			},
		}

		post, _, err := th.App.CreatePostAsUser(th.Context, &interactivePost, "", true)
		require.Nil(t, err)
		attachments, ok := post.GetProp(model.PostPropsAttachments).([]*model.MessageAttachment)
		require.True(t, ok)
		require.NotEmpty(t, attachments[0].Actions)
		require.NotEmpty(t, attachments[0].Actions[0].Id)

		_, _, err = th.App.DoPostActionWithCookie(th.Context, post.Id, attachments[0].Actions[0].Id, th.BasicUser.Id, "", nil, nil, nil, "")
		require.NotNil(t, err)
	})

	t.Run("valid (but dirty) relative URL", func(t *testing.T) {
		th.App.UpdateConfig(func(cfg *model.Config) {
			*cfg.ServiceSettings.AllowedUntrustedInternalConnections = ""
			*cfg.ServiceSettings.SiteURL = ""
		})

		interactivePost := model.Post{
			Message:       "Interactive post",
			ChannelId:     th.BasicChannel.Id,
			PendingPostId: model.NewId() + ":" + fmt.Sprint(model.GetMillis()),
			UserId:        th.BasicUser.Id,
			Props: model.StringInterface{
				model.PostPropsAttachments: []*model.MessageAttachment{
					{
						Text: "hello",
						Actions: []*model.PostAction{
							{
								Type: model.PostActionTypeButton,
								Name: "action",
								Integration: &model.PostActionIntegration{
									URL: "//plugins/myplugin///myaction",
								},
							},
						},
					},
				},
			},
		}

		post, _, err := th.App.CreatePostAsUser(th.Context, &interactivePost, "", true)
		require.Nil(t, err)
		attachments, ok := post.GetProp(model.PostPropsAttachments).([]*model.MessageAttachment)
		require.True(t, ok)
		require.NotEmpty(t, attachments[0].Actions)
		require.NotEmpty(t, attachments[0].Actions[0].Id)

		_, _, err = th.App.DoPostActionWithCookie(th.Context, post.Id, attachments[0].Actions[0].Id, th.BasicUser.Id, "", nil, nil, nil, "")
		require.NotNil(t, err)
	})

	t.Run("valid relative URL and no leading slash", func(t *testing.T) {
		th.App.UpdateConfig(func(cfg *model.Config) {
			*cfg.ServiceSettings.AllowedUntrustedInternalConnections = ""
			*cfg.ServiceSettings.SiteURL = ""
		})

		interactivePost := model.Post{
			Message:       "Interactive post",
			ChannelId:     th.BasicChannel.Id,
			PendingPostId: model.NewId() + ":" + fmt.Sprint(model.GetMillis()),
			UserId:        th.BasicUser.Id,
			Props: model.StringInterface{
				model.PostPropsAttachments: []*model.MessageAttachment{
					{
						Text: "hello",
						Actions: []*model.PostAction{
							{
								Type: model.PostActionTypeButton,
								Name: "action",
								Integration: &model.PostActionIntegration{
									URL: "plugins/myplugin/myaction",
								},
							},
						},
					},
				},
			},
		}

		post, _, err := th.App.CreatePostAsUser(th.Context, &interactivePost, "", true)
		require.Nil(t, err)
		attachments, ok := post.GetProp(model.PostPropsAttachments).([]*model.MessageAttachment)
		require.True(t, ok)
		require.NotEmpty(t, attachments[0].Actions)
		require.NotEmpty(t, attachments[0].Actions[0].Id)

		_, _, err = th.App.DoPostActionWithCookie(th.Context, post.Id, attachments[0].Actions[0].Id, th.BasicUser.Id, "", nil, nil, nil, "")
		require.NotNil(t, err)
	})
}

// TestDoPostActionPluginRouteAuthor checks which stored attachment actions call a plugin route.
// The plugin records each ServeHTTP call. Rows differ by the post author and the action URL.
func TestDoPostActionPluginRouteAuthor(t *testing.T) {
	mainHelper.Parallel(t)
	th := Setup(t).InitBasic(t)

	th.App.UpdateConfig(func(cfg *model.Config) {
		*cfg.ServiceSettings.AllowedUntrustedInternalConnections = "localhost,127.0.0.1"
	})

	th.AddUserToChannel(t, th.BasicUser2, th.BasicChannel)
	canRead, isMember := th.App.HasPermissionToChannel(th.Context, th.BasicUser2.Id, th.BasicChannel.Id, model.PermissionReadChannelContent)
	require.True(t, canRead)
	require.True(t, isMember)

	require.False(t, th.SystemAdminUser.IsBot)
	require.Contains(t, th.SystemAdminUser.Roles, model.SystemAdminRoleId)
	th.LinkUserToTeam(t, th.SystemAdminUser, th.BasicTeam)
	th.AddUserToChannel(t, th.SystemAdminUser, th.BasicChannel)

	clickerSession, appErr := th.App.CreateSession(th.Context, &model.Session{UserId: th.BasicUser2.Id})
	require.Nil(t, appErr)
	require.NotEmpty(t, clickerSession.Token)
	require.Equal(t, th.BasicUser2.Id, clickerSession.UserId)

	counterPath := filepath.Join(t.TempDir(), "plugin-route-hits")
	setupPluginAPITest(t,
		fmt.Sprintf(`
		package main

		import (
			"fmt"
			"net/http"
			"os"

			"github.com/mattermost/mattermost/server/public/model"
			"github.com/mattermost/mattermost/server/public/plugin"
		)

		type MyPlugin struct {
			plugin.MattermostPlugin
		}

		func (p *MyPlugin) OnActivate() error {
			return p.API.RegisterCommand(&model.Command{Trigger: "routebutton"})
		}

		func (p *MyPlugin) ExecuteCommand(c *plugin.Context, args *model.CommandArgs) (*model.CommandResponse, *model.AppError) {
			return &model.CommandResponse{
				ResponseType: model.CommandResponseTypeInChannel,
				Text:         "interactive",
			}, nil
		}

		func (p *MyPlugin) ServeHTTP(c *plugin.Context, w http.ResponseWriter, r *http.Request) {
			f, openErr := os.OpenFile(%q, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0600)
			if openErr != nil {
				http.Error(w, "record", http.StatusInternalServerError)
				return
			}
			_, _ = fmt.Fprintf(f, "%%s %%s\n", r.Header.Get("Mattermost-User-Id"), r.URL.RawQuery)
			_ = f.Close()

			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte("{}"))
		}

		func main() {
			plugin.ClientMain(&MyPlugin{})
		}
		`, counterPath),
		`{"id": "myplugin", "server": {"executable": "backend.exe"}}`,
		"myplugin",
		th.App,
		th.Context,
	)

	hooks, hooksErr := th.App.GetPluginsEnvironment().HooksForPlugin("myplugin")
	require.NoError(t, hooksErr)
	require.NotNil(t, hooks)

	var httpHits atomic.Int32
	var authValue atomic.Value
	authValue.Store("")
	recorder := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		httpHits.Add(1)
		authValue.Store(r.Header.Get(model.HeaderAuth))
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("{}"))
	}))
	t.Cleanup(recorder.Close)

	readHits := func(t *testing.T) []string {
		t.Helper()
		data, err := os.ReadFile(counterPath)
		if os.IsNotExist(err) {
			return nil
		}
		require.NoError(t, err)
		text := strings.TrimSpace(string(data))
		if text == "" {
			return nil
		}
		return strings.Split(text, "\n")
	}

	// storeAttachmentAction writes the action onto the already-saved post so the
	// click reads the stored URL rather than a value that only existed at create time.
	storeAttachmentAction := func(t *testing.T, postID, actionURL string) string {
		t.Helper()
		stored, err := th.App.Srv().Store().Post().GetSingle(th.Context, postID, false)
		require.NoError(t, err)

		actionID := model.NewId()
		stored.AddProp(model.PostPropsAttachments, []*model.MessageAttachment{{
			Text: "hello",
			Actions: []*model.PostAction{{
				Id:   actionID,
				Type: model.PostActionTypeButton,
				Name: "action",
				Integration: &model.PostActionIntegration{
					URL: actionURL,
				},
			}},
		}})
		_, err = th.App.Srv().Store().Post().Overwrite(th.Context, stored)
		require.NoError(t, err)

		reloaded, err := th.App.Srv().Store().Post().GetSingle(th.Context, postID, false)
		require.NoError(t, err)
		action := reloaded.GetAction(actionID)
		require.NotNil(t, action)
		require.NotNil(t, action.Integration)
		require.Equal(t, actionURL, action.Integration.URL)
		return actionID
	}

	// urlKind empty selects the relative /plugins/<id> path. Other kinds are
	// action URL shapes the dispatcher already routes.
	testCases := []struct {
		name       string
		author     string
		urlKind    string
		expectCall bool
		// ordinary marks a URL the dispatcher sends as a plain HTTP request
		// without the clicker's session, not as a plugin route.
		ordinary bool
	}{
		{
			name:       "ordinary user relative plugin route",
			author:     "user",
			expectCall: false,
		},
		{
			name:       "ordinary user siteurl plugin route",
			author:     "user",
			urlKind:    "site",
			expectCall: false,
		},
		{
			name:       "bot relative plugin route",
			author:     "bot",
			expectCall: true,
		},
		{
			name:       "incoming webhook relative plugin route",
			author:     "webhook",
			expectCall: true,
		},
		{
			name:       "system admin relative plugin route",
			author:     "admin",
			expectCall: false,
		},
		{
			name:       "ordinary user create with identity props",
			author:     "create-props",
			expectCall: false,
		},
		{
			name:       "ordinary user update with identity props",
			author:     "update-props",
			expectCall: false,
		},
		{
			name:       "plugin relative plugin route",
			author:     "plugin",
			expectCall: true,
		},
		{
			name:       "plugin slash command response relative plugin route",
			author:     "plugin-command",
			expectCall: true,
		},
		{
			name:       "built-in slash command response relative plugin route",
			author:     "builtin-command",
			expectCall: false,
		},
		{
			name:       "custom slash command response relative plugin route",
			author:     "custom-command",
			expectCall: true,
		},
		{
			name:       "oauth app relative plugin route",
			author:     "oauth",
			expectCall: false,
		},
		{
			name:       "shared channel bot relative plugin route",
			author:     "remote",
			expectCall: false,
		},
		{
			name:       "relative plugin route without leading slash",
			author:     "user",
			urlKind:    "noslash",
			expectCall: false,
		},
		{
			name:       "dirty relative plugin route",
			author:     "user",
			urlKind:    "dirty",
			expectCall: false,
		},
		{
			name:       "siteurl plugin route with subpath",
			author:     "user",
			urlKind:    "subpath",
			expectCall: false,
		},
		{
			name:     "siteurl plugin path on another port is an ordinary request",
			author:   "user",
			urlKind:  "port",
			ordinary: true,
		},
		{
			name:       "siteurl plugin route with userinfo",
			author:     "user",
			urlKind:    "userinfo",
			expectCall: false,
		},
		{
			name:       "siteurl plugin route with encoded dot segment",
			author:     "user",
			urlKind:    "encoded",
			expectCall: false,
		},
		{
			name:     "siteurl path with plugins prefix is an ordinary request",
			author:   "user",
			urlKind:  "prefix",
			ordinary: true,
		},
		{
			name:       "siteurl plugin route with uppercase scheme",
			author:     "user",
			urlKind:    "scheme",
			expectCall: false,
		},
		{
			name:       "empty action url",
			author:     "user",
			urlKind:    "empty",
			expectCall: false,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			require.NoError(t, os.WriteFile(counterPath, nil, 0600))
			httpHits.Store(0)
			authValue.Store("")

			var postID string
			switch tc.author {
			case "user":
				require.False(t, th.BasicUser.IsBot)
				created, _, createErr := th.App.CreatePostAsUser(th.Context, &model.Post{
					Message:   "interactive",
					ChannelId: th.BasicChannel.Id,
					UserId:    th.BasicUser.Id,
				}, "", true)
				require.Nil(t, createErr)
				postID = created.Id
			case "bot":
				botUser := setupBotInChannel(t, th)
				require.True(t, botUser.IsBot)
				created, _, createErr := th.App.CreatePostAsUser(th.Context, &model.Post{
					Message:   "interactive",
					ChannelId: th.BasicChannel.Id,
					UserId:    botUser.Id,
				}, "", true)
				require.Nil(t, createErr)
				require.Equal(t, "true", created.GetProp(model.PostPropsFromBot))
				postID = created.Id
			case "webhook":
				th.App.UpdateConfig(func(cfg *model.Config) {
					*cfg.ServiceSettings.EnableIncomingWebhooks = true
				})
				hook, hookErr := th.App.CreateIncomingWebhookForChannel(th.BasicUser.Id, th.BasicChannel, &model.IncomingWebhook{
					ChannelId: th.BasicChannel.Id,
				})
				require.Nil(t, hookErr)
				created, createErr := th.App.CreateWebhookPost(th.Context, hook.UserId, th.BasicChannel, "interactive",
					"", "", "", nil, "", "", nil, false)
				require.Nil(t, createErr)
				require.Equal(t, "true", created.GetProp(model.PostPropsFromWebhook))
				require.False(t, th.BasicUser.IsBot)
				postID = created.Id
			case "admin":
				created, _, createErr := th.App.CreatePostAsUser(th.Context, &model.Post{
					Message:   "interactive",
					ChannelId: th.BasicChannel.Id,
					UserId:    th.SystemAdminUser.Id,
				}, "", true)
				require.Nil(t, createErr)
				require.Equal(t, th.SystemAdminUser.Id, created.UserId)
				postID = created.Id
			case "create-props":
				// Identity props are supplied on the normal create path.
				created, _, createErr := th.App.CreatePostAsUser(th.Context, &model.Post{
					Message:   "interactive",
					ChannelId: th.BasicChannel.Id,
					UserId:    th.BasicUser.Id,
					Props: model.StringInterface{
						model.PostPropsFromBot:      "true",
						model.PostPropsFromWebhook:  "true",
						model.PostPropsFromPlugin:   "true",
						model.PostPropsFromOAuthApp: "true",
					},
				}, "", true)
				require.Nil(t, createErr)
				require.Equal(t, th.BasicUser.Id, created.UserId)
				postID = created.Id
			case "update-props":
				created, _, createErr := th.App.CreatePostAsUser(th.Context, &model.Post{
					Message:   "interactive",
					ChannelId: th.BasicChannel.Id,
					UserId:    th.BasicUser.Id,
				}, "", true)
				require.Nil(t, createErr)
				updated := created.Clone()
				// Identity props are supplied on the normal update path.
				updated.SetProps(model.StringInterface{
					model.PostPropsFromBot:      "true",
					model.PostPropsFromWebhook:  "true",
					model.PostPropsFromPlugin:   "true",
					model.PostPropsFromOAuthApp: "true",
				})
				saved, _, updateErr := th.App.UpdatePost(th.Context, updated, model.DefaultUpdatePostOptions())
				require.Nil(t, updateErr)
				require.Equal(t, th.BasicUser.Id, saved.UserId)
				postID = saved.Id
			case "plugin":
				api := NewPluginAPI(th.App, th.Context, &model.Manifest{Id: "com.mattermost.test-plugin"})
				created, createErr := api.CreatePost(&model.Post{
					Message:   "interactive",
					ChannelId: th.BasicChannel.Id,
					UserId:    th.BasicUser.Id,
				})
				require.Nil(t, createErr)
				require.Equal(t, "true", created.GetProp(model.PostPropsFromPlugin))
				require.False(t, th.BasicUser.IsBot)
				postID = created.Id
			case "plugin-command", "builtin-command", "custom-command":
				args := &model.CommandArgs{
					TeamId:    th.BasicTeam.Id,
					ChannelId: th.BasicChannel.Id,
					UserId:    th.BasicUser.Id,
					Command:   "/routebutton",
				}
				if tc.author == "plugin-command" {
					_, cmdErr := th.App.ExecuteCommand(th.Context, args)
					require.Nil(t, cmdErr)
				} else {
					_, cmdErr := th.App.HandleCommandResponse(th.Context, &model.Command{Trigger: "routebutton"}, args, &model.CommandResponse{
						ResponseType: model.CommandResponseTypeInChannel,
						Text:         "interactive",
					}, tc.author == "builtin-command")
					require.Nil(t, cmdErr)
				}
				posts, postsErr := th.App.GetPosts(th.Context, th.BasicChannel.Id, 0, 1)
				require.Nil(t, postsErr)
				require.Len(t, posts.Order, 1)
				created := posts.Posts[posts.Order[0]]
				require.Equal(t, th.BasicUser.Id, created.UserId)
				require.Equal(t, "interactive", created.Message)
				postID = created.Id
			case "oauth":
				oauthCtx := th.Context.WithSession(&model.Session{UserId: th.BasicUser.Id, IsOAuth: true})
				created, _, createErr := th.App.CreatePostAsUser(oauthCtx, &model.Post{
					Message:   "interactive",
					ChannelId: th.BasicChannel.Id,
					UserId:    th.BasicUser.Id,
				}, "", true)
				require.Nil(t, createErr)
				require.Equal(t, "true", created.GetProp(model.PostPropsFromOAuthApp))
				require.Nil(t, created.GetProp(model.PostPropsFromBot))
				require.Nil(t, created.GetProp(model.PostPropsFromWebhook))
				require.Nil(t, created.GetProp(model.PostPropsFromPlugin))
				require.False(t, th.BasicUser.IsBot)
				postID = created.Id
			case "remote":
				botUser := setupBotInChannel(t, th)
				created, _, createErr := th.App.CreatePostAsUser(th.Context, &model.Post{
					Message:   "interactive",
					ChannelId: th.BasicChannel.Id,
					UserId:    botUser.Id,
				}, "", true)
				require.Nil(t, createErr)
				stored, err := th.App.Srv().Store().Post().GetSingle(th.Context, created.Id, false)
				require.NoError(t, err)
				stored.RemoteId = model.NewPointer(model.NewId())
				_, err = th.App.Srv().Store().Post().Overwrite(th.Context, stored)
				require.NoError(t, err)
				postID = created.Id
			default:
				t.Fatalf("unknown author %q", tc.author)
			}

			actionURL := "/plugins/myplugin/myaction?source=button"
			siteURL := ""
			switch tc.urlKind {
			case "", "relative":
			case "site":
				actionURL = recorder.URL + "/plugins/myplugin/myaction"
				siteURL = recorder.URL
			case "noslash":
				actionURL = "plugins/myplugin/myaction?source=button"
			case "dirty":
				actionURL = "//plugins/myplugin///myaction"
			case "subpath":
				actionURL = recorder.URL + "/subpath/plugins/myplugin/myaction"
				siteURL = recorder.URL + "/subpath"
			case "port":
				parsed, parseErr := url.Parse(recorder.URL)
				require.NoError(t, parseErr)
				altPort := "1"
				if parsed.Port() == "1" {
					altPort = "2"
				}
				actionURL = recorder.URL + "/plugins/myplugin/myaction"
				siteURL = parsed.Scheme + "://" + parsed.Hostname() + ":" + altPort
			case "userinfo":
				parsed, parseErr := url.Parse(recorder.URL)
				require.NoError(t, parseErr)
				parsed.User = url.UserPassword("clicker", "secret")
				parsed.Path = "/plugins/myplugin/myaction"
				parsed.RawQuery = ""
				actionURL = parsed.String()
				siteURL = recorder.URL
			case "encoded":
				actionURL = recorder.URL + "/%2e/plugins/myplugin/myaction"
				siteURL = recorder.URL
			case "prefix":
				actionURL = recorder.URL + "/pluginsExtra"
				siteURL = recorder.URL
			case "scheme":
				actionURL = strings.Replace(recorder.URL, "http://", "HTTP://", 1) + "/plugins/myplugin/myaction"
				siteURL = recorder.URL
			case "empty":
				actionURL = ""
			default:
				t.Fatalf("unknown url kind %q", tc.urlKind)
			}
			th.App.UpdateConfig(func(cfg *model.Config) {
				*cfg.ServiceSettings.SiteURL = siteURL
			})

			actionID := storeAttachmentAction(t, postID, actionURL)

			reloaded, err := th.App.Srv().Store().Post().GetSingle(th.Context, postID, false)
			require.NoError(t, err)
			require.NotEqual(t, th.BasicUser2.Id, reloaded.UserId)
			switch tc.author {
			case "user", "admin":
				require.Nil(t, reloaded.GetProp(model.PostPropsFromBot))
				require.Nil(t, reloaded.GetProp(model.PostPropsFromWebhook))
				require.Nil(t, reloaded.GetProp(model.PostPropsFromPlugin))
				require.Nil(t, reloaded.GetProp(model.PostPropsFromOAuthApp))
			case "bot":
				require.Equal(t, "true", reloaded.GetProp(model.PostPropsFromBot))
			case "webhook":
				require.Equal(t, "true", reloaded.GetProp(model.PostPropsFromWebhook))
			case "plugin", "plugin-command":
				require.Equal(t, "true", reloaded.GetProp(model.PostPropsFromPlugin))
				require.Nil(t, reloaded.GetProp(model.PostPropsFromBot))
			case "builtin-command":
				require.Nil(t, reloaded.GetProp(model.PostPropsFromPlugin))
				require.Nil(t, reloaded.GetProp(model.PostPropsFromWebhook))
			case "custom-command":
				require.Equal(t, "true", reloaded.GetProp(model.PostPropsFromWebhook))
				require.Nil(t, reloaded.GetProp(model.PostPropsFromPlugin))
			case "oauth":
				require.Equal(t, "true", reloaded.GetProp(model.PostPropsFromOAuthApp))
				require.Nil(t, reloaded.GetProp(model.PostPropsFromBot))
				require.Nil(t, reloaded.GetProp(model.PostPropsFromPlugin))
				require.Nil(t, reloaded.GetProp(model.PostPropsFromWebhook))
			case "remote":
				require.Equal(t, "true", reloaded.GetProp(model.PostPropsFromBot))
				require.True(t, reloaded.IsRemote())
			}

			clickCtx := th.Context.WithSession(clickerSession)
			_, _, appErr := th.App.DoPostActionWithCookie(clickCtx, postID, actionID, th.BasicUser2.Id, "", nil, nil, nil, model.PostActionIntegrationFormatAttachment)

			hits := readHits(t)
			for _, line := range hits {
				recordedUser, _, _ := strings.Cut(line, " ")
				assert.Equal(t, th.BasicUser2.Id, recordedUser, "user id recorded by the plugin route")
			}

			if tc.expectCall {
				require.Nil(t, appErr)
				require.Len(t, hits, 1, "plugin route calls")
				_, recordedQuery, _ := strings.Cut(hits[0], " ")
				assert.Equal(t, "source=button", recordedQuery, "query recorded by the plugin route")
				assert.Zero(t, httpHits.Load(), "outbound requests")
				return
			}

			if tc.ordinary {
				assert.Empty(t, hits, "plugin route calls")
				assert.EqualValues(t, 1, httpHits.Load(), "outbound requests")
				gotAuth, _ := authValue.Load().(string)
				assert.NotContains(t, gotAuth, clickerSession.Token, "session token sent to a non-plugin URL")
				return
			}

			// The plugin route is not called, and a SiteURL plugin path is not requested.
			if n := httpHits.Load(); n != 0 {
				t.Errorf("siteurl plugin route requests = %d, want 0", n)
			}
			gotAuth, _ := authValue.Load().(string)
			if strings.Contains(gotAuth, clickerSession.Token) {
				t.Errorf("siteurl plugin route request included the clicking user's session token")
			}
			if len(hits) != 0 {
				t.Errorf("plugin route calls = %d, want 0; recorded %q; from_bot=%v from_webhook=%v from_plugin=%v from_oauth_app=%v",
					len(hits), hits,
					reloaded.GetProp(model.PostPropsFromBot),
					reloaded.GetProp(model.PostPropsFromWebhook),
					reloaded.GetProp(model.PostPropsFromPlugin),
					reloaded.GetProp(model.PostPropsFromOAuthApp),
				)
			}
			if appErr == nil {
				t.Errorf("DoPostActionWithCookie returned no error")
			} else {
				assert.Equal(t, "api.post.do_action.action_integration.app_error", appErr.Id)
				assert.Equal(t, http.StatusBadRequest, appErr.StatusCode)
				assert.Empty(t, appErr.DetailedError, "a dispatch failure, not the plugin-route gate")
			}
		})
	}
}

func TestCheckPostEditPluginRouteActions(t *testing.T) {
	mainHelper.Parallel(t)
	th := Setup(t).InitBasic(t)

	th.App.UpdateConfig(func(cfg *model.Config) {
		*cfg.ServiceSettings.EnableIncomingWebhooks = true
		*cfg.ServiceSettings.SiteURL = "http://localhost:8065"
	})

	pluginAction := func(id, actionURL string) *model.PostAction {
		return &model.PostAction{
			Id:   id,
			Type: model.PostActionTypeButton,
			Name: "action",
			Integration: &model.PostActionIntegration{
				URL:     actionURL,
				Context: map[string]any{"step": "one"},
			},
		}
	}
	attachmentProps := func(actions ...*model.PostAction) model.StringInterface {
		return model.StringInterface{
			model.PostPropsAttachments: []*model.MessageAttachment{{Text: "hello", Actions: actions}},
		}
	}
	// roundTrip stores props the way they come back from the database or a
	// REST request body.
	roundTrip := func(t *testing.T, props model.StringInterface) model.StringInterface {
		t.Helper()
		var out model.StringInterface
		require.NoError(t, json.Unmarshal([]byte(model.StringInterfaceToJSON(props)), &out))
		return out
	}

	hook, appErr := th.App.CreateIncomingWebhookForChannel(th.BasicUser.Id, th.BasicChannel, &model.IncomingWebhook{ChannelId: th.BasicChannel.Id})
	require.Nil(t, appErr)
	webhookPost, appErr := th.App.CreateWebhookPost(th.Context, hook.UserId, th.BasicChannel, "interactive", "", "", "", nil, "", "", nil, false)
	require.Nil(t, appErr)
	require.Equal(t, "true", webhookPost.GetProp(model.PostPropsFromWebhook))
	webhookPost.SetProps(roundTrip(t, model.StringInterface{
		model.PostPropsFromWebhook: "true",
		model.PostPropsAttachments: attachmentProps(pluginAction("a1", "/plugins/myplugin/one"))[model.PostPropsAttachments],
	}))

	userPost := th.CreatePost(t, th.BasicChannel)
	userPost.SetProps(roundTrip(t, attachmentProps(pluginAction("a1", "/plugins/myplugin/one"))))

	botUser := setupBotInChannel(t, th)
	botPost, _, appErr := th.App.CreatePostAsUser(th.Context, &model.Post{
		Message:   "interactive",
		ChannelId: th.BasicChannel.Id,
		UserId:    botUser.Id,
	}, "", true)
	require.Nil(t, appErr)
	botPost.SetProps(roundTrip(t, model.StringInterface{
		model.PostPropsFromBot:     "true",
		model.PostPropsAttachments: attachmentProps(pluginAction("a1", "/plugins/myplugin/one"))[model.PostPropsAttachments],
	}))

	userCtx := th.Context.WithSession(&model.Session{UserId: th.BasicUser.Id})
	botCtx := th.Context.WithSession(&model.Session{UserId: botUser.Id})

	changedContext := pluginAction("a1", "/plugins/myplugin/one")
	changedContext.Integration.Context = map[string]any{"step": "two"}
	relabeled := pluginAction("a1", "/plugins/myplugin/one")
	relabeled.Name = "renamed"
	relabeled.Style = "danger"

	testCases := []struct {
		name      string
		rctx      request.CTX
		oldPost   *model.Post
		newProps  model.StringInterface
		expectErr bool
	}{
		{
			name:     "unchanged plugin action on webhook post",
			rctx:     userCtx,
			oldPost:  webhookPost,
			newProps: attachmentProps(pluginAction("a1", "/plugins/myplugin/one")),
		},
		{
			name:     "attachment text change keeps plugin action",
			rctx:     userCtx,
			oldPost:  webhookPost,
			newProps: model.StringInterface{model.PostPropsAttachments: []*model.MessageAttachment{{Text: "edited", Actions: []*model.PostAction{pluginAction("a1", "/plugins/myplugin/one")}}}},
		},
		{
			name:     "plugin action removed",
			rctx:     userCtx,
			oldPost:  webhookPost,
			newProps: model.StringInterface{},
		},
		{
			name:     "plugin action resent without its id on webhook post",
			rctx:     userCtx,
			oldPost:  webhookPost,
			newProps: attachmentProps(pluginAction("", "/plugins/myplugin/one")),
		},
		{
			name:     "plugin action label and style changed on webhook post",
			rctx:     userCtx,
			oldPost:  webhookPost,
			newProps: attachmentProps(relabeled),
		},
		{
			name:      "plugin action url changed on webhook post",
			rctx:      userCtx,
			oldPost:   webhookPost,
			newProps:  attachmentProps(pluginAction("a1", "/plugins/myplugin/two")),
			expectErr: true,
		},
		{
			name:      "plugin action context changed on webhook post",
			rctx:      userCtx,
			oldPost:   webhookPost,
			newProps:  attachmentProps(changedContext),
			expectErr: true,
		},
		{
			name:      "plugin action added on webhook post",
			rctx:      userCtx,
			oldPost:   webhookPost,
			newProps:  attachmentProps(pluginAction("a1", "/plugins/myplugin/one"), pluginAction("a2", "/plugins/myplugin/two")),
			expectErr: true,
		},
		{
			name:      "duplicate action id placed first on webhook post",
			rctx:      userCtx,
			oldPost:   webhookPost,
			newProps:  attachmentProps(pluginAction("a1", "/plugins/myplugin/two"), pluginAction("a1", "/plugins/myplugin/one")),
			expectErr: true,
		},
		{
			name:      "existing action changed to siteurl plugin route",
			rctx:      userCtx,
			oldPost:   webhookPost,
			newProps:  attachmentProps(pluginAction("a1", "http://localhost:8065/plugins/myplugin/two")),
			expectErr: true,
		},
		{
			name:    "mm_blocks plugin action added on webhook post",
			rctx:    userCtx,
			oldPost: webhookPost,
			newProps: model.StringInterface{
				model.PostPropsAttachments: attachmentProps(pluginAction("a1", "/plugins/myplugin/one"))[model.PostPropsAttachments],
				model.PostPropsMmBlocksActions: map[string]any{
					"b1": map[string]any{"type": model.MmBlocksActionTypeExternal, "url": "/plugins/myplugin/two"},
				},
			},
			expectErr: true,
		},
		{
			name:     "external action changed on webhook post",
			rctx:     userCtx,
			oldPost:  webhookPost,
			newProps: attachmentProps(pluginAction("a1", "/plugins/myplugin/one"), pluginAction("a2", "https://example.com/action")),
		},
		{
			name:     "plugin action changed on ordinary user post",
			rctx:     userCtx,
			oldPost:  userPost,
			newProps: attachmentProps(pluginAction("a1", "/plugins/myplugin/two")),
		},
		{
			name:     "bot changes plugin action on its own post",
			rctx:     botCtx,
			oldPost:  botPost,
			newProps: attachmentProps(pluginAction("a1", "/plugins/myplugin/two")),
		},
		{
			name:      "another user changes plugin action on bot post",
			rctx:      userCtx,
			oldPost:   botPost,
			newProps:  attachmentProps(pluginAction("a1", "/plugins/myplugin/two")),
			expectErr: true,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			err := th.App.CheckPostEditPluginRouteActions(tc.rctx, tc.oldPost, roundTrip(t, tc.newProps))
			if tc.expectErr {
				require.Error(t, err)
				appErr := model.AsAppError(err)
				assert.Equal(t, "api.post.update_post.plugin_route_actions.app_error", appErr.Id)
				assert.Equal(t, http.StatusBadRequest, appErr.StatusCode)
				return
			}
			require.NoError(t, err)
		})
	}
}

func TestPluginRouteActionsFromPlugins(t *testing.T) {
	mainHelper.Parallel(t)
	th := Setup(t).InitBasic(t)
	th.AddUserToChannel(t, th.BasicUser2, th.BasicChannel)

	clickerSession, appErr := th.App.CreateSession(th.Context, &model.Session{UserId: th.BasicUser2.Id})
	require.Nil(t, appErr)

	counterPath := filepath.Join(t.TempDir(), "plugin-route-hits")
	setupPluginAPITest(t,
		fmt.Sprintf(`
		package main

		import (
			"fmt"
			"net/http"
			"os"

			"github.com/mattermost/mattermost/server/public/model"
			"github.com/mattermost/mattermost/server/public/plugin"
		)

		type MyPlugin struct {
			plugin.MattermostPlugin
		}

		func applyHook(post *model.Post) bool {
			attachments := post.Attachments()
			switch post.Message {
			case "add-button", "add-button-noid":
				actionID := "hookaction"
				if post.Message == "add-button-noid" {
					actionID = ""
				}
				attachments = append(attachments, &model.MessageAttachment{
					Text: "from hook",
					Actions: []*model.PostAction{{
						Id:   actionID,
						Type: model.PostActionTypeButton,
						Name: "hook",
						Integration: &model.PostActionIntegration{
							URL: "/plugins/myplugin/myaction?source=button",
						},
					}},
				})
			case "tag-actions":
				for _, attachment := range attachments {
					for _, action := range attachment.Actions {
						if action.Integration == nil {
							continue
						}
						if action.Integration.Context == nil {
							action.Integration.Context = map[string]any{}
						}
						action.Integration.Context["tagged"] = "true"
					}
				}
			default:
				return false
			}
			post.AddProp(model.PostPropsAttachments, attachments)
			return true
		}

		func (p *MyPlugin) MessageWillBePosted(c *plugin.Context, post *model.Post) (*model.Post, string) {
			if !applyHook(post) {
				return nil, ""
			}
			return post, ""
		}

		func (p *MyPlugin) MessageWillBeUpdated(c *plugin.Context, newPost, oldPost *model.Post) (*model.Post, string) {
			applyHook(newPost)
			return newPost, ""
		}

		func (p *MyPlugin) ServeHTTP(c *plugin.Context, w http.ResponseWriter, r *http.Request) {
			f, openErr := os.OpenFile(%q, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0600)
			if openErr != nil {
				http.Error(w, "record", http.StatusInternalServerError)
				return
			}
			_, _ = fmt.Fprintf(f, "%%s %%s\n", r.Header.Get("Mattermost-User-Id"), r.URL.RawQuery)
			_ = f.Close()
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte("{}"))
		}

		func main() {
			plugin.ClientMain(&MyPlugin{})
		}
		`, counterPath),
		`{"id": "myplugin", "server": {"executable": "backend.exe"}}`,
		"myplugin",
		th.App,
		th.Context,
	)

	secret := th.App.PostActionCookieSecret()
	pluginAction := func(id, actionURL string) *model.PostAction {
		return &model.PostAction{
			Id:   id,
			Type: model.PostActionTypeButton,
			Name: "action",
			Integration: &model.PostActionIntegration{
				URL: actionURL,
			},
		}
	}
	attachmentPost := func(message string, actions ...*model.PostAction) *model.Post {
		return &model.Post{
			UserId:    th.BasicUser.Id,
			ChannelId: th.BasicChannel.Id,
			Message:   message,
			Props: model.StringInterface{
				model.PostPropsAttachments: []*model.MessageAttachment{{
					Text:    "hello",
					Actions: actions,
				}},
			},
		}
	}
	readHits := func(t *testing.T) []string {
		t.Helper()
		data, err := os.ReadFile(counterPath)
		if os.IsNotExist(err) {
			return nil
		}
		require.NoError(t, err)
		text := strings.TrimSpace(string(data))
		if text == "" {
			return nil
		}
		return strings.Split(text, "\n")
	}
	resetHits := func(t *testing.T) {
		t.Helper()
		require.NoError(t, os.RemoveAll(counterPath))
	}
	click := func(t *testing.T, postID, actionID string, cookie *model.PostActionCookie) *model.AppError {
		t.Helper()
		resetHits(t)
		_, _, clickErr := th.App.DoPostActionWithCookie(
			th.Context.WithSession(clickerSession),
			postID,
			actionID,
			th.BasicUser2.Id,
			"",
			cookie,
			nil,
			nil,
			model.PostActionIntegrationFormatAttachment,
		)
		return clickErr
	}
	requireCalled := func(t *testing.T, clickErr *model.AppError) {
		t.Helper()
		require.Nil(t, clickErr)
		hits := readHits(t)
		require.Len(t, hits, 1)
		recordedUser, query, _ := strings.Cut(hits[0], " ")
		assert.Equal(t, th.BasicUser2.Id, recordedUser)
		assert.Equal(t, "source=button", query)
	}
	requireNotCalled := func(t *testing.T, clickErr *model.AppError) {
		t.Helper()
		require.NotNil(t, clickErr)
		assert.Empty(t, clickErr.DetailedError)
		assert.Empty(t, readHits(t))
	}
	cookieFrom := func(t *testing.T, post *model.Post) (string, *model.PostActionCookie) {
		t.Helper()
		attachments := post.Attachments()
		require.NotEmpty(t, attachments)
		require.NotEmpty(t, attachments[0].Actions)
		action := attachments[0].Actions[0]
		require.NotEmpty(t, action.Cookie)
		plain, err := model.DecryptPostActionCookie(action.Cookie, secret)
		require.NoError(t, err)
		cookie, _, err := model.ParseDecryptedActionCookiePayload(plain)
		require.NoError(t, err)
		require.NotNil(t, cookie)
		return action.Id, cookie
	}

	t.Run("ephemeral post from the plugin api", func(t *testing.T) {
		api := NewPluginAPI(th.App, th.Context, &model.Manifest{Id: "myplugin"})
		sent := api.SendEphemeralPost(th.BasicUser2.Id, attachmentPost("ephemeral", pluginAction("eph", "/plugins/myplugin/myaction?source=button")))
		actionID, cookie := cookieFrom(t, sent)
		require.True(t, cookie.PluginOrigin)
		requireCalled(t, click(t, sent.Id, actionID, cookie))
	})

	t.Run("ephemeral post from the server", func(t *testing.T) {
		post := attachmentPost("ephemeral", pluginAction("eph", "/plugins/myplugin/myaction?source=button"))
		post.AddProp(model.PostPropsFromPlugin, "true")
		sent, _ := th.App.SendEphemeralPost(th.Context, th.BasicUser2.Id, post)
		actionID, cookie := cookieFrom(t, sent)
		require.False(t, cookie.PluginOrigin)
		requireNotCalled(t, click(t, sent.Id, actionID, cookie))
	})

	t.Run("ephemeral command response", func(t *testing.T) {
		args := &model.CommandArgs{
			TeamId:    th.BasicTeam.Id,
			ChannelId: th.BasicChannel.Id,
			UserId:    th.BasicUser.Id,
			Command:   "/routebutton",
		}
		commandResponse := func() *model.CommandResponse {
			return &model.CommandResponse{
				ResponseType:     model.CommandResponseTypeEphemeral,
				Text:             "ephemeral",
				SkipSlackParsing: true,
				Props:            model.StringInterface{model.PostPropsFromPlugin: "true"},
				Attachments: []*model.MessageAttachment{{
					Text:    "hello",
					Actions: []*model.PostAction{pluginAction("eph", "/plugins/myplugin/myaction?source=button")},
				}},
			}
		}

		denied, cmdErr := th.App.handleCommandResponsePost(th.Context, &model.Command{Trigger: "routebutton"}, args, commandResponse(), true, false)
		require.NoError(t, cmdErr)
		actionID, cookie := cookieFrom(t, denied)
		require.False(t, cookie.PluginOrigin)
		require.NotNil(t, cookie.Integration)
		require.Equal(t, "/plugins/myplugin/myaction?source=button", cookie.Integration.URL)
		deniedErr := click(t, denied.Id, actionID, cookie)
		require.NotNil(t, deniedErr)
		assert.Empty(t, deniedErr.DetailedError)
		assert.Empty(t, readHits(t))

		allowed, cmdErr := th.App.handleCommandResponsePost(th.Context, &model.Command{Trigger: "routebutton"}, args, commandResponse(), true, true)
		require.NoError(t, cmdErr)
		actionID, cookie = cookieFrom(t, allowed)
		require.True(t, cookie.PluginOrigin)
		require.NotNil(t, cookie.Integration)
		requireCalled(t, click(t, allowed.Id, actionID, cookie))
	})

	t.Run("action added while the post is created", func(t *testing.T) {
		created, _, createErr := th.App.CreatePostAsUser(th.Context, attachmentPost(
			"add-button",
			pluginAction("useraction", "/plugins/myplugin/myaction?source=user"),
		), "", true)
		require.Nil(t, createErr)
		require.NotNil(t, created.GetAction("useraction"))
		require.NotNil(t, created.GetAction("hookaction"))

		requireNotCalled(t, click(t, created.Id, "useraction", nil))
		requireCalled(t, click(t, created.Id, "hookaction", nil))

		edited := created.Clone()
		edited.Message = "edited"
		edited.DelProp(model.PostPropsPluginRouteActions)
		edited.SetProps(model.StringInterface{
			model.PostPropsAttachments: []*model.MessageAttachment{{
				Text:    "hello",
				Actions: []*model.PostAction{pluginAction("hookaction", "/plugins/myplugin/myaction?source=edited")},
			}},
		})
		saved, _, updateErr := th.App.UpdatePost(th.Context, edited, model.DefaultUpdatePostOptions())
		require.Nil(t, updateErr)
		require.NotNil(t, saved.GetAction("hookaction"))
		requireNotCalled(t, click(t, saved.Id, "hookaction", nil))
	})

	t.Run("hook action edited to another request shape", func(t *testing.T) {
		created, _, createErr := th.App.CreatePostAsUser(th.Context, attachmentPost(
			"add-button",
			pluginAction("useraction", "/plugins/myplugin/myaction?source=user"),
		), "", true)
		require.Nil(t, createErr)

		hookAction := func(mutate func(*model.PostAction)) model.StringInterface {
			action := pluginAction("hookaction", "/plugins/myplugin/myaction?source=button")
			mutate(action)
			return model.StringInterface{
				model.PostPropsAttachments: []*model.MessageAttachment{{
					Text:    "from hook",
					Actions: []*model.PostAction{action},
				}},
			}
		}
		editWith := func(t *testing.T, id string, message string, props model.StringInterface) *model.Post {
			t.Helper()
			current, getErr := th.App.GetSinglePost(th.Context, id, false)
			require.Nil(t, getErr)
			edited := current.Clone()
			edited.Message = message
			edited.SetProps(props)
			saved, _, updateErr := th.App.UpdatePost(th.Context, edited, model.DefaultUpdatePostOptions())
			require.Nil(t, updateErr)
			require.NotNil(t, saved.GetAction("hookaction"))
			return saved
		}

		saved := editWith(t, created.Id, "renamed", hookAction(func(action *model.PostAction) { action.Name = "renamed" }))
		requireCalled(t, click(t, saved.Id, "hookaction", nil))

		saved = editWith(t, created.Id, "select", hookAction(func(action *model.PostAction) {
			action.Type = model.PostActionTypeSelect
			action.Options = []*model.PostActionOptions{{Text: "a", Value: "b"}}
		}))
		requireNotCalled(t, click(t, saved.Id, "hookaction", nil))
	})

	t.Run("duplicate action id across formats", func(t *testing.T) {
		attachmentAction := pluginAction("dup", "/plugins/myplugin/attachment")
		mmSpec := &model.MmBlocksActionSpec{Type: model.MmBlocksActionTypeExternal, URL: "/plugins/myplugin/block"}
		post := attachmentPost("duplicate", attachmentAction)
		post.Id = model.NewId()
		post.AddProp(model.PostPropsMmBlocksActions, buildMmBlocksActionsProp("dup", mmSpec.URL, nil))
		post.AddProp(model.PostPropsPluginRouteActions, []string{pluginRouteActionHash(mmBlocksPluginRouteKey(mmSpec))})

		resolve := func(format string) *postActionSetup {
			setup, gotoURL, resolveErr := th.App.resolvePostActionSetupFromPost(post, th.BasicChannel, "dup", nil, format, &model.PostActionIntegrationRequest{})
			require.Nil(t, resolveErr)
			require.Empty(t, gotoURL)
			return setup
		}

		require.NoError(t, th.App.pluginActionRouteError(th.Context, resolve(model.PostActionIntegrationFormatMmBlock)))
		require.Error(t, th.App.pluginActionRouteError(th.Context, resolve(model.PostActionIntegrationFormatAttachment)))
	})

	t.Run("action added by the plugin update api", func(t *testing.T) {
		created, _, createErr := th.App.CreatePostAsUser(th.Context, &model.Post{
			UserId:    th.BasicUser.Id,
			ChannelId: th.BasicChannel.Id,
			Message:   "plain",
		}, "", true)
		require.Nil(t, createErr)

		api := NewPluginAPI(th.App, th.Context, &model.Manifest{Id: "myplugin"})
		edited := created.Clone()
		edited.SetProps(model.StringInterface{
			model.PostPropsAttachments: []*model.MessageAttachment{{
				Text:    "hello",
				Actions: []*model.PostAction{pluginAction("pluginupdate", "/plugins/myplugin/myaction?source=button")},
			}},
		})
		saved, updateErr := api.UpdatePost(edited)
		require.Nil(t, updateErr)
		requireCalled(t, click(t, saved.Id, "pluginupdate", nil))
	})

	t.Run("action added by a hook without an id", func(t *testing.T) {
		created, _, createErr := th.App.CreatePostAsUser(th.Context, attachmentPost(
			"add-button-noid",
			pluginAction("", "/plugins/myplugin/myaction?source=user"),
		), "", true)
		require.Nil(t, createErr)
		attachments := created.Attachments()
		require.Len(t, attachments, 2)
		userActionID := attachments[0].Actions[0].Id
		hookActionID := attachments[1].Actions[0].Id
		require.NotEmpty(t, userActionID)
		require.NotEmpty(t, hookActionID)

		requireNotCalled(t, click(t, created.Id, userActionID, nil))
		requireCalled(t, click(t, created.Id, hookActionID, nil))
	})

	t.Run("user action modified by a hook", func(t *testing.T) {
		created, _, createErr := th.App.CreatePostAsUser(th.Context, attachmentPost(
			"tag-actions",
			pluginAction("useraction", "/plugins/myplugin/myaction?source=button"),
		), "", true)
		require.Nil(t, createErr)
		requireTagged := func(t *testing.T, postID string) {
			t.Helper()
			stored, err := th.App.Srv().Store().Post().GetSingle(th.Context, postID, false)
			require.NoError(t, err)
			action := stored.GetAction("useraction")
			require.NotNil(t, action)
			require.NotNil(t, action.Integration)
			require.Equal(t, "true", action.Integration.Context["tagged"])
		}
		requireTagged(t, created.Id)
		requireNotCalled(t, click(t, created.Id, "useraction", nil))

		plain, _, createErr := th.App.CreatePostAsUser(th.Context, attachmentPost(
			"plain",
			pluginAction("useraction", "/plugins/myplugin/myaction?source=button"),
		), "", true)
		require.Nil(t, createErr)
		edited, err := th.App.Srv().Store().Post().GetSingle(th.Context, plain.Id, false)
		require.NoError(t, err)
		edited.Message = "tag-actions"
		saved, _, updateErr := th.App.UpdatePost(th.Context, edited, model.DefaultUpdatePostOptions())
		require.Nil(t, updateErr)
		requireTagged(t, saved.Id)
		requireNotCalled(t, click(t, saved.Id, "useraction", nil))
	})

	t.Run("ephemeral update returned by an external action", func(t *testing.T) {
		th.App.UpdateConfig(func(cfg *model.Config) {
			*cfg.ServiceSettings.AllowedUntrustedInternalConnections = "localhost,127.0.0.1"
		})
		external := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"update":{"message":"updated","props":{"attachments":[{"text":"hello","actions":[{"id":"next","type":"button","name":"next","integration":{"url":"/plugins/myplugin/myaction?source=button"}}]}]}}}`))
		}))
		t.Cleanup(external.Close)

		api := NewPluginAPI(th.App, th.Context, &model.Manifest{Id: "myplugin"})
		sent := api.SendEphemeralPost(th.BasicUser2.Id, attachmentPost("ephemeral", pluginAction("eph", external.URL+"/action")))
		actionID, cookie := cookieFrom(t, sent)
		require.True(t, cookie.PluginOrigin)

		messages, closeWS := connectFakeWebSocket(t, th, th.BasicUser2.Id, "", []model.WebsocketEventType{model.WebsocketEventPostEdited})
		defer closeWS()
		require.Nil(t, click(t, sent.Id, actionID, cookie))

		var updated *model.Post
		select {
		case msg := <-messages:
			postJSON, ok := msg.GetData()["post"].(string)
			require.True(t, ok)
			require.NoError(t, json.Unmarshal([]byte(postJSON), &updated))
		case <-time.After(10 * time.Second):
			require.FailNow(t, "ephemeral update was not sent")
		}
		nextID, nextCookie := cookieFrom(t, updated)
		require.Equal(t, "next", nextID)
		require.False(t, nextCookie.PluginOrigin)
		requireNotCalled(t, click(t, updated.Id, nextID, nextCookie))
	})

	t.Run("copied post keeps plugin actions", func(t *testing.T) {
		target := th.CreateChannel(t, th.BasicTeam)
		th.AddUserToChannel(t, th.BasicUser2, target)
		api := NewPluginAPI(th.App, th.Context, &model.Manifest{Id: "myplugin"})

		copyPost := func(t *testing.T, source *model.Post) *model.Post {
			t.Helper()
			copied, _, copyErr := th.App.CopyWranglerPostlist(th.Context, &model.WranglerPostList{Posts: []*model.Post{source}}, target)
			require.Nil(t, copyErr)
			require.NotEqual(t, source.Id, copied.Id)
			require.Equal(t, target.Id, copied.ChannelId)
			return copied
		}

		pluginPost, createErr := api.CreatePost(attachmentPost("from plugin", pluginAction("pluginaction", "/plugins/myplugin/myaction?source=button")))
		require.Nil(t, createErr)
		stored, getErr := th.App.GetSinglePost(th.Context, pluginPost.Id, false)
		require.Nil(t, getErr)
		copied := copyPost(t, stored)
		require.Equal(t, "true", copied.GetProp(model.PostPropsFromPlugin))
		requireCalled(t, click(t, copied.Id, "pluginaction", nil))

		created, _, createErr2 := th.App.CreatePostAsUser(th.Context, attachmentPost(
			"plain",
			pluginAction("useraction", "/plugins/myplugin/myaction?source=user"),
		), "", true)
		require.Nil(t, createErr2)
		edited := created.Clone()
		edited.SetProps(model.StringInterface{
			model.PostPropsAttachments: []*model.MessageAttachment{{
				Text: "hello",
				Actions: []*model.PostAction{
					pluginAction("useraction", "/plugins/myplugin/myaction?source=user"),
					pluginAction("pluginupdate", "/plugins/myplugin/myaction?source=button"),
				},
			}},
		})
		_, updateErr := api.UpdatePost(edited)
		require.Nil(t, updateErr)
		stored, getErr = th.App.GetSinglePost(th.Context, created.Id, false)
		require.Nil(t, getErr)
		copied = copyPost(t, stored)
		require.Nil(t, copied.GetProp(model.PostPropsFromPlugin))
		requireCalled(t, click(t, copied.Id, "pluginupdate", nil))
		requireNotCalled(t, click(t, copied.Id, "useraction", nil))

		remote := stored.Clone()
		remote.RemoteId = model.NewPointer(model.NewId())
		remote.AddProp(model.PostPropsFromPlugin, "true")
		copied = copyPost(t, remote)
		requireNotCalled(t, click(t, copied.Id, "pluginupdate", nil))
	})
}

func TestLookupInteractiveDialog(t *testing.T) {
	mainHelper.Parallel(t)
	th := Setup(t).InitBasic(t)

	th.App.UpdateConfig(func(cfg *model.Config) {
		*cfg.ServiceSettings.AllowedUntrustedInternalConnections = "localhost,127.0.0.1"
	})

	t.Run("should handle successful lookup request", func(t *testing.T) {
		ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			var request model.SubmitDialogRequest
			err := json.NewDecoder(r.Body).Decode(&request)
			require.NoError(t, err)

			assert.Equal(t, "dialog_lookup", request.Type)
			assert.Equal(t, th.BasicUser.Id, request.UserId)
			assert.Equal(t, th.BasicChannel.Id, request.ChannelId)
			assert.Equal(t, th.BasicTeam.Id, request.TeamId)
			assert.Equal(t, "callbackid", request.CallbackId)

			// Check for query and selected_field in submission
			query, ok := request.Submission["query"].(string)
			require.True(t, ok)
			assert.Equal(t, "test query", query)

			selectedField, ok := request.Submission["selected_field"].(string)
			require.True(t, ok)
			assert.Equal(t, "dynamic_field", selectedField)

			// Return mock lookup response
			response := model.LookupDialogResponse{
				Items: []model.DialogSelectOption{
					{Text: "Option 1", Value: "value1"},
					{Text: "Option 2", Value: "value2"},
					{Text: "Option 3", Value: "value3"},
				},
			}
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(response)
		}))
		defer ts.Close()

		submit := model.SubmitDialogRequest{
			URL:        ts.URL,
			CallbackId: "callbackid",
			State:      "somestate",
			UserId:     th.BasicUser.Id,
			ChannelId:  th.BasicChannel.Id,
			TeamId:     th.BasicTeam.Id,
			Submission: map[string]any{
				"query":          "test query",
				"selected_field": "dynamic_field",
			},
		}

		resp, err := th.App.LookupInteractiveDialog(th.Context, submit)
		require.Nil(t, err)
		require.NotNil(t, resp)
		assert.Len(t, resp.Items, 3)
		assert.Equal(t, "Option 1", resp.Items[0].Text)
		assert.Equal(t, "value1", resp.Items[0].Value)
		assert.Equal(t, "Option 2", resp.Items[1].Text)
		assert.Equal(t, "value2", resp.Items[1].Value)
	})

	t.Run("should handle empty response", func(t *testing.T) {
		ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusOK)
			// Empty response body
		}))
		defer ts.Close()

		submit := model.SubmitDialogRequest{
			URL:        ts.URL,
			CallbackId: "callbackid",
			State:      "somestate",
			UserId:     th.BasicUser.Id,
			ChannelId:  th.BasicChannel.Id,
			TeamId:     th.BasicTeam.Id,
			Submission: map[string]any{"query": "test"},
		}

		resp, err := th.App.LookupInteractiveDialog(th.Context, submit)
		require.Nil(t, err)
		require.NotNil(t, resp)
		assert.Empty(t, resp.Items)
	})

	t.Run("should handle HTTP error response", func(t *testing.T) {
		ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusInternalServerError)
			_, _ = w.Write([]byte("Internal server error"))
		}))
		defer ts.Close()

		submit := model.SubmitDialogRequest{
			URL:        ts.URL,
			CallbackId: "callbackid",
			State:      "somestate",
			UserId:     th.BasicUser.Id,
			ChannelId:  th.BasicChannel.Id,
			TeamId:     th.BasicTeam.Id,
			Submission: map[string]any{"query": "test"},
		}

		resp, err := th.App.LookupInteractiveDialog(th.Context, submit)
		require.NotNil(t, err)
		assert.Nil(t, resp)
		assert.Contains(t, err.Error(), "status=500")
	})

	t.Run("should handle malformed JSON response", func(t *testing.T) {
		ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte("invalid json"))
		}))
		defer ts.Close()

		submit := model.SubmitDialogRequest{
			URL:        ts.URL,
			CallbackId: "callbackid",
			State:      "somestate",
			UserId:     th.BasicUser.Id,
			ChannelId:  th.BasicChannel.Id,
			TeamId:     th.BasicTeam.Id,
			Submission: map[string]any{"query": "test"},
		}

		resp, err := th.App.LookupInteractiveDialog(th.Context, submit)
		require.NotNil(t, err)
		assert.Nil(t, resp)
		assert.Contains(t, err.Error(), "Encountered an error decoding JSON response")
	})

	t.Run("should handle plugin lookup", func(t *testing.T) {
		setupPluginAPITest(t,
			`
			package main

			import (
				"encoding/json"
				"net/http"

				"github.com/mattermost/mattermost/server/public/plugin"
				"github.com/mattermost/mattermost/server/public/model"
			)

			type MyPlugin struct {
				plugin.MattermostPlugin
			}

			func (p *MyPlugin) ServeHTTP(c *plugin.Context, w http.ResponseWriter, r *http.Request) {
				var request model.SubmitDialogRequest
				json.NewDecoder(r.Body).Decode(&request)

				response := &model.LookupDialogResponse{
					Items: []model.DialogSelectOption{
						{Text: "Plugin Option 1", Value: "plugin_value1"},
						{Text: "Plugin Option 2", Value: "plugin_value2"},
					},
				}
				w.WriteHeader(http.StatusOK)
				responseJSON, _ := json.Marshal(response)
				w.Write(responseJSON)
			}

			func main() {
				plugin.ClientMain(&MyPlugin{})
			}
			`, `{"id": "myplugin", "server": {"executable": "backend.exe"}}`, "myplugin", th.App, th.Context)

		submit := model.SubmitDialogRequest{
			URL:        "/plugins/myplugin/lookup",
			CallbackId: "callbackid",
			State:      "somestate",
			UserId:     th.BasicUser.Id,
			ChannelId:  th.BasicChannel.Id,
			TeamId:     th.BasicTeam.Id,
			Submission: map[string]any{"query": "test"},
		}

		resp, err := th.App.LookupInteractiveDialog(th.Context, submit)
		require.Nil(t, err)
		require.NotNil(t, resp)
		assert.Len(t, resp.Items, 2)
		assert.Equal(t, "Plugin Option 1", resp.Items[0].Text)
		assert.Equal(t, "plugin_value1", resp.Items[0].Value)
	})

	t.Run("should fail on invalid URL", func(t *testing.T) {
		submit := model.SubmitDialogRequest{
			URL:        "not-a-valid-url",
			CallbackId: "callbackid",
			State:      "somestate",
			UserId:     th.BasicUser.Id,
			ChannelId:  th.BasicChannel.Id,
			TeamId:     th.BasicTeam.Id,
			Submission: map[string]any{"query": "test"},
		}

		resp, err := th.App.LookupInteractiveDialog(th.Context, submit)
		require.NotNil(t, err)
		assert.Nil(t, resp)
		assert.Contains(t, err.Error(), "unsupported protocol scheme")
	})

	t.Run("should handle timeout", func(t *testing.T) {
		ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			// Simulate a slow response that would trigger a timeout
			time.Sleep(2 * time.Second)
			w.WriteHeader(http.StatusOK)
		}))
		defer ts.Close()

		th.App.UpdateConfig(func(cfg *model.Config) {
			cfg.ServiceSettings.OutgoingIntegrationRequestsTimeout = new(int64(1))
		})

		submit := model.SubmitDialogRequest{
			URL:        ts.URL,
			CallbackId: "callbackid",
			State:      "somestate",
			UserId:     th.BasicUser.Id,
			ChannelId:  th.BasicChannel.Id,
			TeamId:     th.BasicTeam.Id,
			Submission: map[string]any{"query": "test"},
		}

		resp, err := th.App.LookupInteractiveDialog(th.Context, submit)
		require.NotNil(t, err)
		assert.Nil(t, resp)
		assert.Contains(t, err.Error(), "context deadline exceeded")
	})
}

func TestOpenInteractiveDialog(t *testing.T) {
	mainHelper.Parallel(t)
	th := Setup(t).InitBasic(t)

	t.Run("should successfully open dialog with valid trigger ID", func(t *testing.T) {
		_, triggerId, err := model.GenerateTriggerId(th.BasicUser.Id, th.BasicChannel.Id, th.App.AsymmetricSigningKey())
		require.Nil(t, err)

		request := model.OpenDialogRequest{
			TriggerId: triggerId,
			URL:       "http://localhost:8065",
			Dialog: model.Dialog{
				CallbackId: "callbackid",
				Title:      "Test Dialog",
				Elements: []model.DialogElement{
					{
						DisplayName: "Field Name",
						Name:        "field_name",
						Type:        "text",
						Placeholder: "Enter value",
					},
				},
				SubmitLabel:    "Submit",
				NotifyOnCancel: false,
				State:          "somestate",
			},
		}

		err = th.App.OpenInteractiveDialog(th.Context, request)
		require.Nil(t, err)
	})

	t.Run("should fail with invalid trigger ID", func(t *testing.T) {
		request := model.OpenDialogRequest{
			TriggerId: "invalid_trigger_id",
			URL:       "http://localhost:8065",
			Dialog: model.Dialog{
				CallbackId: "callbackid",
				Title:      "Test Dialog",
			},
		}

		err := th.App.OpenInteractiveDialog(th.Context, request)
		require.NotNil(t, err)
		assert.Contains(t, err.Error(), "trigger ID")
	})

	t.Run("should fail with expired trigger ID", func(t *testing.T) {
		th.App.UpdateConfig(func(cfg *model.Config) {
			cfg.ServiceSettings.OutgoingIntegrationRequestsTimeout = new(int64(1))
		})

		// Generate trigger ID and wait for it to expire
		_, triggerId, err := model.GenerateTriggerId(th.BasicUser.Id, th.BasicChannel.Id, th.App.AsymmetricSigningKey())
		require.Nil(t, err)

		time.Sleep(2 * time.Second)

		request := model.OpenDialogRequest{
			TriggerId: triggerId,
			URL:       "http://localhost:8065",
			Dialog: model.Dialog{
				CallbackId: "callbackid",
				Title:      "Test Dialog",
			},
		}

		err = th.App.OpenInteractiveDialog(th.Context, request)
		require.NotNil(t, err)
		assert.Contains(t, err.Error(), "Trigger ID for interactive dialog is expired")
	})

	t.Run("should handle dialog with invalid elements", func(t *testing.T) {
		_, triggerId, err := model.GenerateTriggerId(th.BasicUser.Id, th.BasicChannel.Id, th.App.AsymmetricSigningKey())
		require.Nil(t, err)

		request := model.OpenDialogRequest{
			TriggerId: triggerId,
			URL:       "http://localhost:8065",
			Dialog: model.Dialog{
				CallbackId: "callbackid",
				Title:      "Test Dialog",
				Elements: []model.DialogElement{
					{
						DisplayName: strings.Repeat("A", 500), // Too long display name
						Name:        "field_name",
						Type:        "text",
					},
				},
			},
		}

		// Should succeed but log warning about invalid dialog
		err = th.App.OpenInteractiveDialog(th.Context, request)
		require.Nil(t, err)
	})

	// Dialog.Size and a collapsible's subtype are both validated by
	// Dialog.IsValid, but validation here is advisory: the error is logged and
	// the dialog opens regardless. The docs say so, and these pin it, because
	// "rejected" would be a reasonable thing to assume and is not what happens.
	t.Run("should open the dialog despite an unknown size, logging rather than rejecting", func(t *testing.T) {
		_, triggerId, err := model.GenerateTriggerId(th.BasicUser.Id, th.BasicChannel.Id, th.App.AsymmetricSigningKey())
		require.Nil(t, err)

		request := model.OpenDialogRequest{
			TriggerId: triggerId,
			URL:       "http://localhost:8065",
			Dialog: model.Dialog{
				CallbackId: "callbackid",
				Title:      "Test Dialog",
				Size:       "enormous",
			},
		}

		require.Error(t, request.Dialog.IsValid())

		err = th.App.OpenInteractiveDialog(th.Context, request)
		require.Nil(t, err)
	})

	t.Run("should open the dialog despite an unknown collapsible subtype", func(t *testing.T) {
		_, triggerId, err := model.GenerateTriggerId(th.BasicUser.Id, th.BasicChannel.Id, th.App.AsymmetricSigningKey())
		require.Nil(t, err)

		request := model.OpenDialogRequest{
			TriggerId: triggerId,
			URL:       "http://localhost:8065",
			Dialog: model.Dialog{
				CallbackId: "callbackid",
				Title:      "Test Dialog",
				Elements: []model.DialogElement{
					{
						DisplayName: "Orders",
						Name:        "order_grid",
						Type:        "collapsible",
						SubType:     "gird",
						Optional:    true,
						CollapsibleConfig: &model.DialogElementCollapsibleConfig{
							Elements: []model.DialogElement{
								{DisplayName: "Order #", Name: "cell_r1_order", Type: "text"},
							},
						},
					},
				},
			},
		}

		require.Error(t, request.Dialog.IsValid())

		// The client is what falls back to a stacked layout; nothing on this
		// path refuses the dialog.
		err = th.App.OpenInteractiveDialog(th.Context, request)
		require.Nil(t, err)
	})
}

func TestDoActionRequest(t *testing.T) {
	mainHelper.Parallel(t)
	th := Setup(t).InitBasic(t)

	th.App.UpdateConfig(func(cfg *model.Config) {
		*cfg.ServiceSettings.AllowedUntrustedInternalConnections = "localhost,127.0.0.1"
	})

	t.Run("should handle successful external request", func(t *testing.T) {
		ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			assert.Equal(t, "POST", r.Method)
			assert.Equal(t, "application/json", r.Header.Get("Content-Type"))
			assert.Equal(t, "application/json", r.Header.Get("Accept"))

			body, err := io.ReadAll(r.Body)
			require.NoError(t, err)
			assert.NotEmpty(t, body)

			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(`{"success": true}`))
		}))
		defer ts.Close()

		requestBody := []byte(`{"test": "data"}`)
		resp, err := th.App.DoActionRequest(th.Context, ts.URL, requestBody)
		require.Nil(t, err)
		require.NotNil(t, resp)
		assert.Equal(t, http.StatusOK, resp.StatusCode)

		body, readErr := io.ReadAll(resp.Body)
		require.NoError(t, readErr)
		assert.Equal(t, `{"success": true}`, string(body))
		resp.Body.Close()
	})

	t.Run("should handle non-200 status code", func(t *testing.T) {
		ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusBadRequest)
			_, _ = w.Write([]byte("Bad request"))
		}))
		defer ts.Close()

		requestBody := []byte(`{"test": "data"}`)
		resp, err := th.App.DoActionRequest(th.Context, ts.URL, requestBody)
		require.NotNil(t, err)
		require.NotNil(t, resp)
		assert.Equal(t, http.StatusBadRequest, resp.StatusCode)
		assert.Contains(t, err.Error(), "status=400")
		resp.Body.Close()
	})

	t.Run("should preserve 429 status code from plugin", func(t *testing.T) {
		ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusTooManyRequests)
			_, _ = w.Write([]byte("Rate limited"))
		}))
		defer ts.Close()

		requestBody := []byte(`{"test": "data"}`)
		resp, err := th.App.DoActionRequest(th.Context, ts.URL, requestBody)
		require.NotNil(t, err)
		require.NotNil(t, resp)
		assert.Equal(t, http.StatusTooManyRequests, resp.StatusCode)
		assert.Equal(t, http.StatusTooManyRequests, err.StatusCode)
		assert.Contains(t, err.Error(), "status=429")
		resp.Body.Close()
	})

	t.Run("should preserve 503 status code from plugin", func(t *testing.T) {
		ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusServiceUnavailable)
			_, _ = w.Write([]byte("Service unavailable"))
		}))
		defer ts.Close()

		requestBody := []byte(`{"test": "data"}`)
		resp, err := th.App.DoActionRequest(th.Context, ts.URL, requestBody)
		require.NotNil(t, err)
		require.NotNil(t, resp)
		assert.Equal(t, http.StatusServiceUnavailable, resp.StatusCode)
		assert.Equal(t, http.StatusServiceUnavailable, err.StatusCode)
		assert.Contains(t, err.Error(), "status=503")
		resp.Body.Close()
	})

	t.Run("should map other 5xx status codes to 502 Bad Gateway", func(t *testing.T) {
		ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusInternalServerError)
			_, _ = w.Write([]byte("Internal error"))
		}))
		defer ts.Close()

		requestBody := []byte(`{"test": "data"}`)
		resp, err := th.App.DoActionRequest(th.Context, ts.URL, requestBody)
		require.NotNil(t, err)
		require.NotNil(t, resp)
		assert.Equal(t, http.StatusInternalServerError, resp.StatusCode)
		assert.Equal(t, http.StatusBadGateway, err.StatusCode)
		assert.Contains(t, err.Error(), "status=500")
		resp.Body.Close()
	})

	t.Run("should sanitize other 4xx status codes to 400", func(t *testing.T) {
		ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusNotFound)
			_, _ = w.Write([]byte("Not found"))
		}))
		defer ts.Close()

		requestBody := []byte(`{"test": "data"}`)
		resp, err := th.App.DoActionRequest(th.Context, ts.URL, requestBody)
		require.NotNil(t, err)
		require.NotNil(t, resp)
		assert.Equal(t, http.StatusNotFound, resp.StatusCode)
		assert.Equal(t, http.StatusBadRequest, err.StatusCode)
		assert.Contains(t, err.Error(), "status=404")
		resp.Body.Close()
	})

	t.Run("should handle invalid URL", func(t *testing.T) {
		requestBody := []byte(`{"test": "data"}`)
		resp, err := th.App.DoActionRequest(th.Context, "invalid-url", requestBody)
		require.NotNil(t, err)
		assert.Nil(t, resp)
		assert.Contains(t, err.Error(), "unsupported protocol scheme")
	})

	t.Run("should handle plugin URL", func(t *testing.T) {
		requestBody := []byte(`{"test": "data"}`)
		resp, err := th.App.DoActionRequest(th.Context, "/plugins/myplugin/action", requestBody)
		require.Nil(t, err) // Plugin URLs return HTTP response, not Go error
		require.NotNil(t, resp)
		assert.Equal(t, http.StatusNotFound, resp.StatusCode) // Plugin doesn't exist, returns 404
		resp.Body.Close()
	})

	t.Run("should handle context timeout", func(t *testing.T) {
		ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			time.Sleep(2 * time.Second)
			w.WriteHeader(http.StatusOK)
		}))
		defer ts.Close()

		ctx, cancel := context.WithTimeout(context.Background(), 500*time.Millisecond)
		defer cancel()
		c := th.Context.WithContext(ctx)

		requestBody := []byte(`{"test": "data"}`)
		resp, err := th.App.DoActionRequest(c, ts.URL, requestBody)
		require.NotNil(t, err)
		assert.Nil(t, resp)
		assert.Contains(t, err.Error(), "context deadline exceeded")
	})

	t.Run("should handle network error", func(t *testing.T) {
		requestBody := []byte(`{"test": "data"}`)
		resp, err := th.App.DoActionRequest(th.Context, "http://invalid-host-that-does-not-exist:9999", requestBody)
		require.NotNil(t, err)
		assert.Nil(t, resp)
	})

	t.Run("plugin path redirects", func(t *testing.T) {
		type redirectCase struct {
			name          string
			expectReached bool
			setup         func(t *testing.T) (siteURL, actionURL string, destReached *atomic.Bool, cleanup func())
		}

		cases := []redirectCase{
			{
				name:          "same host outside the plugin path is not followed",
				expectReached: false,
				setup: func(t *testing.T) (string, string, *atomic.Bool, func()) {
					var destReached atomic.Bool
					origin := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
						if strings.HasPrefix(r.URL.Path, "/plugins/") {
							http.Redirect(w, r, "/api/v4/users/me", http.StatusFound)
							return
						}
						destReached.Store(true)
						w.WriteHeader(http.StatusOK)
						_, _ = w.Write([]byte(`{"ok":true}`))
					}))
					return origin.URL, origin.URL + "/plugins/myplugin/action", &destReached, origin.Close
				},
			},
			{
				name:          "same host different port is not followed",
				expectReached: false,
				setup: func(t *testing.T) (string, string, *atomic.Bool, func()) {
					var destReached atomic.Bool
					dest := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
						destReached.Store(true)
						w.WriteHeader(http.StatusOK)
						_, _ = w.Write([]byte(`{"ok":true}`))
					}))
					origin := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
						http.Redirect(w, r, dest.URL+"/plugins/myplugin/action", http.StatusFound)
					}))
					return origin.URL, origin.URL + "/plugins/myplugin/action", &destReached, func() {
						dest.Close()
						origin.Close()
					}
				},
			},
			{
				name:          "same host remaining on the plugin path is followed",
				expectReached: true,
				setup: func(t *testing.T) (string, string, *atomic.Bool, func()) {
					var destReached atomic.Bool
					origin := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
						if r.URL.Path == "/plugins/myplugin/action" {
							http.Redirect(w, r, "/plugins/myplugin/other", http.StatusFound)
							return
						}
						destReached.Store(true)
						w.WriteHeader(http.StatusOK)
						_, _ = w.Write([]byte(`{"ok":true}`))
					}))
					return origin.URL, origin.URL + "/plugins/myplugin/action", &destReached, origin.Close
				},
			},
		}

		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				siteURL, actionURL, destReached, cleanup := tc.setup(t)
				defer cleanup()

				th.App.UpdateConfig(func(cfg *model.Config) {
					*cfg.ServiceSettings.SiteURL = siteURL
				})

				inURL, err := url.Parse(actionURL)
				require.NoError(t, err)
				probeReq, err := http.NewRequest("POST", actionURL, nil)
				require.NoError(t, err)
				rctx := th.Context.WithSession(&model.Session{UserId: th.BasicUser.Id, Token: model.NewId()})
				_ = th.App.getPostActionClient(rctx, inURL, probeReq)
				require.NotEmpty(t, probeReq.Header.Get(model.HeaderAuth), "same-origin plugin path should attach the session token")

				resp, doErr := th.App.DoActionRequest(rctx, actionURL, []byte(`{}`))
				if resp != nil {
					resp.Body.Close()
				}

				if tc.expectReached {
					assert.Nil(t, doErr)
				} else {
					require.NotNil(t, doErr)
					assert.Contains(t, doErr.Error(), "outside the site plugin path")
				}
				assert.Equal(t, tc.expectReached, destReached.Load())
			})
		}

		t.Run("different hostname on the same scheme, port, and plugin path is not followed", func(t *testing.T) {
			th.App.UpdateConfig(func(cfg *model.Config) {
				*cfg.ServiceSettings.SiteURL = "http://localhost:8065"
			})

			actionURL := "http://localhost:8065/plugins/myplugin/action"
			inURL, err := url.Parse(actionURL)
			require.NoError(t, err)
			req, err := http.NewRequest("POST", actionURL, nil)
			require.NoError(t, err)
			rctx := th.Context.WithSession(&model.Session{UserId: th.BasicUser.Id, Token: model.NewId()})
			client := th.App.getPostActionClient(rctx, inURL, req)
			require.NotNil(t, client.CheckRedirect)

			sameHost, err := http.NewRequest("POST", "http://localhost:8065/plugins/myplugin/other", nil)
			require.NoError(t, err)
			assert.NoError(t, client.CheckRedirect(sameHost, []*http.Request{req}))

			otherHost, err := http.NewRequest("POST", "http://example.com:8065/plugins/myplugin/other", nil)
			require.NoError(t, err)
			err = client.CheckRedirect(otherHost, []*http.Request{req})
			require.Error(t, err)
			assert.Contains(t, err.Error(), "outside the site plugin path")
		})
	})
}

func TestGetPostActionClient(t *testing.T) {
	mainHelper.Parallel(t)
	th := Setup(t).InitBasic(t)

	tests := []struct {
		name       string
		siteURL    string
		subpath    string
		requestURL string
		expectAuth bool
	}{
		{
			name:       "same host with plugin path gets auth",
			siteURL:    "http://localhost:8065",
			requestURL: "http://localhost:8065/plugins/myplugin/action",
			expectAuth: true,
		},
		{
			name:       "same host with non-plugin path does not get auth",
			siteURL:    "http://localhost:8065",
			requestURL: "http://localhost:8065/api/v4/posts",
			expectAuth: false,
		},
		{
			name:       "different host with plugin path does not get auth",
			siteURL:    "http://localhost:8065",
			requestURL: "http://evil.com/plugins/myplugin/action",
			expectAuth: false,
		},
		{
			name:       "different host same port does not get auth",
			siteURL:    "http://localhost:8065",
			requestURL: "http://attacker.com:8065/plugins/myplugin/action",
			expectAuth: false,
		},
		{
			name:       "path traversal to reach plugins does not get auth",
			siteURL:    "http://localhost:8065",
			requestURL: "http://localhost:8065/api/../../plugins/myplugin",
			expectAuth: true, // path.Clean normalizes to /plugins/myplugin
		},
		{
			name:       "path traversal escaping plugins does not get auth",
			siteURL:    "http://localhost:8065",
			requestURL: "http://localhost:8065/plugins/../api/v4/posts",
			expectAuth: false, // path.Clean normalizes to /api/v4/posts
		},
		{
			name:       "subpath with plugin path gets auth",
			siteURL:    "http://localhost:8065/mattermost",
			subpath:    "/mattermost",
			requestURL: "http://localhost:8065/mattermost/plugins/myplugin/action",
			expectAuth: true,
		},
		{
			name:       "subpath without subpath prefix does not get auth",
			siteURL:    "http://localhost:8065/mattermost",
			subpath:    "/mattermost",
			requestURL: "http://localhost:8065/plugins/myplugin/action",
			expectAuth: false, // plugins path doesn't include subpath
		},
		{
			name:       "empty path does not get auth",
			siteURL:    "http://localhost:8065",
			requestURL: "http://localhost:8065/",
			expectAuth: false,
		},
		{
			name:       "plugins as query param does not get auth",
			siteURL:    "http://localhost:8065",
			requestURL: "http://localhost:8065/api?path=plugins/myplugin",
			expectAuth: false,
		},
		{
			name:       "same host different port does not get auth",
			siteURL:    "http://localhost:8065",
			requestURL: "http://localhost:9999/plugins/myplugin/action",
			expectAuth: false,
		},
		{
			name:       "same host different scheme does not get auth",
			siteURL:    "https://localhost:8065",
			requestURL: "http://localhost:8065/plugins/myplugin/action",
			expectAuth: false,
		},
		{
			name:       "plugin path prefix without separator does not get auth",
			siteURL:    "http://localhost:8065",
			requestURL: "http://localhost:8065/pluginsX/myplugin/action",
			expectAuth: false,
		},
		{
			name:       "empty site URL does not get auth",
			siteURL:    "",
			requestURL: "http:///plugins/myplugin/action",
			expectAuth: false,
		},
		{
			name:       "same IPv6 host and port with plugin path gets auth",
			siteURL:    "http://[::1]:8065",
			requestURL: "http://[::1]:8065/plugins/myplugin/action",
			expectAuth: true,
		},
		{
			name:       "same IPv6 host different port does not get auth",
			siteURL:    "http://[::1]:8065",
			requestURL: "http://[::1]:9999/plugins/myplugin/action",
			expectAuth: false,
		},
		{
			name:       "http implicit and explicit default port with plugin path gets auth",
			siteURL:    "http://localhost",
			requestURL: "http://localhost:80/plugins/myplugin/action",
			expectAuth: true,
		},
		{
			name:       "http explicit default port and implicit with plugin path gets auth",
			siteURL:    "http://localhost:80",
			requestURL: "http://localhost/plugins/myplugin/action",
			expectAuth: true,
		},
		{
			name:       "http host with non-default port 443 does not get auth",
			siteURL:    "http://localhost",
			requestURL: "http://localhost:443/plugins/myplugin/action",
			expectAuth: false,
		},
		{
			name:       "https implicit and explicit default port with plugin path gets auth",
			siteURL:    "https://localhost",
			requestURL: "https://localhost:443/plugins/myplugin/action",
			expectAuth: true,
		},
		{
			name:       "https host with non-default port 80 does not get auth",
			siteURL:    "https://localhost",
			requestURL: "https://localhost:80/plugins/myplugin/action",
			expectAuth: false,
		},
		{
			name:       "same host differing by case with plugin path gets auth",
			siteURL:    "http://localhost:8065",
			requestURL: "http://LocalHost:8065/plugins/myplugin/action",
			expectAuth: true,
		},
		{
			name:       "subpath plugin path prefix without separator does not get auth",
			siteURL:    "http://localhost:8065/mattermost",
			subpath:    "/mattermost",
			requestURL: "http://localhost:8065/mattermost/pluginsX/myplugin/action",
			expectAuth: false,
		},
		{
			name:       "path sharing only the subpath name prefix does not get auth",
			siteURL:    "http://localhost:8065/mattermost",
			subpath:    "/mattermost",
			requestURL: "http://localhost:8065/mattermostplugins/myplugin/action",
			expectAuth: false,
		},
		{
			name:       "exact plugin path without extra segment gets auth",
			siteURL:    "http://localhost:8065",
			requestURL: "http://localhost:8065/plugins",
			expectAuth: true,
		},
		{
			name:       "exact plugin path with trailing slash gets auth",
			siteURL:    "http://localhost:8065",
			requestURL: "http://localhost:8065/plugins/",
			expectAuth: true,
		},
		{
			name:       "userinfo on the site host with plugin path gets auth",
			siteURL:    "http://localhost:8065",
			requestURL: "http://user@localhost:8065/plugins/myplugin/action",
			expectAuth: true,
		},
		{
			name:       "userinfo host differing from the site host does not get auth",
			siteURL:    "http://localhost:8065",
			requestURL: "http://localhost@evil.com/plugins/myplugin/action",
			expectAuth: false,
		},
		{
			name:       "hostname with a trailing dot does not get auth",
			siteURL:    "http://localhost:8065",
			requestURL: "http://localhost.:8065/plugins/myplugin/action",
			expectAuth: false,
		},
		{
			name:       "IPv6 host in a different textual form does not get auth",
			siteURL:    "http://[::1]:8065",
			requestURL: "http://[0:0:0:0:0:0:0:1]:8065/plugins/myplugin/action",
			expectAuth: false,
		},
		{
			name:       "percent-encoded parent segment leaving the plugin path does not get auth",
			siteURL:    "http://localhost:8065",
			requestURL: "http://localhost:8065/plugins/%2e%2e/api",
			expectAuth: false,
		},
		{
			name:       "double-percent-encoded path separator does not get auth",
			siteURL:    "http://localhost:8065",
			requestURL: "http://localhost:8065/plugins%252fmyplugin",
			expectAuth: false,
		},
		{
			name:       "plugin path differing by case does not get auth",
			siteURL:    "http://localhost:8065",
			requestURL: "http://localhost:8065/Plugins/myplugin/action",
			expectAuth: false,
		},
		{
			name:       "site URL without a host does not get auth",
			siteURL:    "localhost:8065",
			requestURL: "http://localhost:8065/plugins/myplugin/action",
			expectAuth: false,
		},
		{
			name:       "request with empty scheme does not get auth",
			siteURL:    "http://localhost:8065",
			requestURL: "//localhost:8065/plugins/myplugin/action",
			expectAuth: false,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			th.App.UpdateConfig(func(cfg *model.Config) {
				*cfg.ServiceSettings.SiteURL = tc.siteURL
			})

			inURL, err := url.Parse(tc.requestURL)
			require.NoError(t, err)

			req, err := http.NewRequest("POST", tc.requestURL, nil)
			require.NoError(t, err)

			_ = th.App.getPostActionClient(th.Context, inURL, req)

			if tc.expectAuth {
				assert.NotEmpty(t, req.Header.Get(model.HeaderAuth), "expected auth header to be set")
				assert.Contains(t, req.Header.Get(model.HeaderAuth), "Bearer ")
			} else {
				assert.Empty(t, req.Header.Get(model.HeaderAuth), "expected no auth header")
			}
		})
	}

	// DoActionRequest's callers put OutgoingIntegrationRequestsTimeout on the request context, so
	// when a deadline is present the client must not add a timeout of its own that would cap a
	// value configured above httpservice.RequestTimeout. A request without a deadline instead
	// falls back to the configured timeout so it never runs unbounded.
	t.Run("client timeout", func(t *testing.T) {
		const configuredTimeout = 60 * time.Second

		th.App.UpdateConfig(func(cfg *model.Config) {
			*cfg.ServiceSettings.SiteURL = "http://localhost:8065"
			cfg.ServiceSettings.OutgoingIntegrationRequestsTimeout = new(int64(configuredTimeout / time.Second))
		})

		deadlineCtx, cancel := context.WithTimeout(context.Background(), configuredTimeout)
		defer cancel()

		for _, rawURL := range []string{
			"http://localhost:8065/plugins/myplugin/action", // trusted plugin route
			"http://example.com/action",                     // untrusted external URL
		} {
			inURL, err := url.Parse(rawURL)
			require.NoError(t, err)

			req, err := http.NewRequest("POST", rawURL, nil)
			require.NoError(t, err)

			client := th.App.getPostActionClient(th.Context.WithContext(deadlineCtx), inURL, req)
			assert.Zero(t, client.Timeout, "url: %s", rawURL)

			client = th.App.getPostActionClient(th.Context, inURL, req)
			assert.Equal(t, configuredTimeout, client.Timeout, "url: %s", rawURL)
		}
	})
}

func TestDoLocalRequest(t *testing.T) {
	mainHelper.Parallel(t)
	th := Setup(t).InitBasic(t)

	t.Run("should delegate to doPluginRequest", func(t *testing.T) {
		requestBody := []byte(`{"test": "data"}`)
		resp, err := th.App.DoLocalRequest(th.Context, "/plugins/nonexistent/action", requestBody)
		require.Nil(t, err) // DoLocalRequest returns HTTP response, not error
		require.NotNil(t, resp)
		assert.Equal(t, http.StatusNotFound, resp.StatusCode) // Plugin doesn't exist, returns 404
	})
}

func TestDoPostActionWithCookieEdgeCases(t *testing.T) {
	mainHelper.Parallel(t)
	th := Setup(t).InitBasic(t)

	th.App.UpdateConfig(func(cfg *model.Config) {
		*cfg.ServiceSettings.AllowedUntrustedInternalConnections = "localhost,127.0.0.1"
	})

	t.Run("should handle missing post with valid cookie", func(t *testing.T) {
		ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(`{}`))
		}))
		defer ts.Close()

		cookie := &model.PostActionCookie{
			PostId:    "nonexistent_post_id",
			ChannelId: th.BasicChannel.Id,
			Type:      model.PostActionTypeButton,
			Integration: &model.PostActionIntegration{
				URL: ts.URL,
			},
		}

		_, _, err := th.App.DoPostActionWithCookie(th.Context, "nonexistent_post_id", "action_id", th.BasicUser.Id, "", cookie, nil, nil, "")
		require.Nil(t, err)
	})

	t.Run("should handle cookie with mismatched post ID", func(t *testing.T) {
		cookie := &model.PostActionCookie{
			PostId:    "different_post_id",
			ChannelId: th.BasicChannel.Id,
			Type:      model.PostActionTypeButton,
			Integration: &model.PostActionIntegration{
				URL: "http://example.com",
			},
		}

		_, _, err := th.App.DoPostActionWithCookie(th.Context, "actual_post_id", "action_id", th.BasicUser.Id, "", cookie, nil, nil, "")
		require.NotNil(t, err)
		assert.Contains(t, err.Error(), "postId doesn't match")
	})

	t.Run("should handle cookie with nil integration", func(t *testing.T) {
		cookie := &model.PostActionCookie{
			PostId:      "nonexistent_post_id",
			ChannelId:   th.BasicChannel.Id,
			Type:        model.PostActionTypeButton,
			Integration: nil,
		}

		_, _, err := th.App.DoPostActionWithCookie(th.Context, "nonexistent_post_id", "action_id", th.BasicUser.Id, "", cookie, nil, nil, "")
		require.NotNil(t, err)
		assert.Contains(t, err.Error(), "no Integration in action cookie")
	})

	t.Run("should handle missing user error", func(t *testing.T) {
		ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(`{}`))
		}))
		defer ts.Close()

		cookie := &model.PostActionCookie{
			PostId:    "nonexistent_post_id",
			ChannelId: th.BasicChannel.Id,
			Type:      model.PostActionTypeButton,
			Integration: &model.PostActionIntegration{
				URL: ts.URL,
			},
		}

		_, _, err := th.App.DoPostActionWithCookie(th.Context, "nonexistent_post_id", "action_id", "nonexistent_user_id", "", cookie, nil, nil, "")
		require.NotNil(t, err)
		assert.Contains(t, err.Error(), "Unable to find the user.")
	})

	t.Run("rejects oversized query at the App boundary (independent of API handler)", func(t *testing.T) {
		// ValidateActionQuery is called at the top of DoPostActionWithCookie,
		// not just in the API handler. Direct App-layer callers (plugins,
		// tests, internal triggers) get the same enforcement as REST clients.
		oversized := make(map[string]string, model.MaxActionQueryEntries+1)
		for i := range model.MaxActionQueryEntries + 1 {
			oversized["k"+strconv.Itoa(i)] = "v"
		}

		_, _, err := th.App.DoPostActionWithCookie(th.Context, "any_post", "any_action", th.BasicUser.Id, "", nil, nil, oversized, "")
		require.NotNil(t, err)
		assert.Equal(t, http.StatusBadRequest, err.StatusCode)
		assert.Equal(t, "api.post.do_action.query.app_error", err.Id)
	})
}

// TestCloneMmBlocksActionsProp guards the deep-clone semantics used when
// restoring an original spec after a plugin update response is rejected.
// A shallow clone would alias the nested per-action map back into post.Props,
// so a later mutation through response.Update could reach into the live post.
func TestCloneMmBlocksActionsProp(t *testing.T) {
	t.Run("nil and non-map values are returned unchanged", func(t *testing.T) {
		assert.Nil(t, cloneMmBlocksActionsProp(nil))
		assert.Equal(t, "string", cloneMmBlocksActionsProp("string"))
	})

	t.Run("top-level and nested mutations on the clone do not leak", func(t *testing.T) {
		original := map[string]any{
			"btn1": map[string]any{
				"type": "external",
				"url":  "http://example.com/hook",
			},
		}

		cloned, ok := cloneMmBlocksActionsProp(original).(map[string]any)
		require.True(t, ok)

		// Mutating the top-level map on the clone (adding a key) must not
		// reach the original.
		cloned["btn2"] = map[string]any{"type": "external", "url": "http://example.com/other"}
		assert.NotContains(t, original, "btn2")

		// Mutating a nested per-action map on the clone (changing the URL)
		// must not reach the original — this is the case the shallow-clone
		// bug actually exposed.
		clonedEntry, ok := cloned["btn1"].(map[string]any)
		require.True(t, ok)
		clonedEntry["url"] = "http://attacker.example/"

		originalEntry, ok := original["btn1"].(map[string]any)
		require.True(t, ok)
		assert.Equal(t, "http://example.com/hook", originalEntry["url"])
	})

	t.Run("deeply nested context and array mutations on the clone do not leak", func(t *testing.T) {
		// Per-action specs can carry nested context maps and arrays. A
		// shallow per-entry clone would still alias these structures back
		// to the live post's props.
		original := map[string]any{
			"btn1": map[string]any{
				"type":    "external",
				"url":     "http://example.com/hook",
				"context": map[string]any{"team": "alpha", "tags": []any{"a", "b"}},
			},
		}

		cloned, ok := cloneMmBlocksActionsProp(original).(map[string]any)
		require.True(t, ok)

		clonedEntry := cloned["btn1"].(map[string]any)
		clonedContext := clonedEntry["context"].(map[string]any)

		// Mutate the nested context map on the clone.
		clonedContext["team"] = "tampered"
		clonedContext["new"] = "added"

		// Mutate the nested array on the clone.
		clonedTags := clonedContext["tags"].([]any)
		clonedTags[0] = "tampered"

		// Original must be untouched at every level.
		originalEntry := original["btn1"].(map[string]any)
		originalContext := originalEntry["context"].(map[string]any)
		assert.Equal(t, "alpha", originalContext["team"])
		assert.NotContains(t, originalContext, "new")
		assert.Equal(t, []any{"a", "b"}, originalContext["tags"])
	})

	t.Run("pathologically nested input is truncated past maxMmBlocksActionsCloneDepth", func(t *testing.T) {
		// ValidateMmBlocksActions doesn't bound nesting depth inside
		// spec.Context — defense-in-depth against stack exhaustion if a
		// bot/plugin author crafts deeply nested input.
		var leaf any = "leaf"
		const tooDeep = maxMmBlocksActionsCloneDepth + 100
		for range tooDeep {
			leaf = map[string]any{"n": leaf}
		}

		// Must not stack-overflow / panic.
		var cloned any
		require.NotPanics(t, func() {
			cloned = cloneMmBlocksActionsProp(leaf)
		})

		// Walk the clone; should hit nil before reaching the leaf string.
		current := cloned
		for i := range tooDeep {
			m, ok := current.(map[string]any)
			if !ok {
				assert.Greater(t, i, maxMmBlocksActionsCloneDepth-2,
					"truncation should kick in at or near maxMmBlocksActionsCloneDepth")
				assert.Nil(t, current, "subtree past depth cap must be nil, not aliased to source")
				return
			}
			current = m["n"]
		}
		t.Fatalf("clone walked %d levels without hitting truncation", tooDeep)
	})
}

// MM-60200: a slash command typed in a thread runs against the thread's channel, which is
// not necessarily the one the client is displaying — and is empty in Threads, Drafts and
// Recaps. The trigger must carry the channel the command executed against, so a dialog the
// command opens submits there rather than wherever the client happens to be.
//
// This guards the single argument at command.go's GenerateTriggerId call: drop it and the
// webapp tests still pass, because they only prove the client sent the channel.
func TestExecuteCommandTriggerCarriesCommandChannel(t *testing.T) {
	mainHelper.Parallel(t)

	th := Setup(t).InitBasic(t)
	th.App.UpdateConfig(func(cfg *model.Config) {
		*cfg.ServiceSettings.EnableCommands = true
		*cfg.ServiceSettings.AllowedUntrustedInternalConnections = "localhost,127.0.0.1"
		*cfg.ServiceSettings.SiteURL = "http://localhost:8065"
	})

	// The command's integration receives the full trigger in the request form.
	triggerIds := make(chan string, 1)
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// assert, not require: this runs on the server's goroutine, where FailNow would
		// stop that goroutine instead of failing the test.
		assert.NoError(t, r.ParseForm())
		triggerIds <- r.FormValue("trigger_id")
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"text": "ok"}`))
	}))
	defer ts.Close()

	_, appErr := th.App.CreateCommand(&model.Command{
		CreatorId: th.BasicUser.Id,
		TeamId:    th.BasicTeam.Id,
		URL:       ts.URL,
		Method:    model.CommandMethodPost,
		Trigger:   "triggerchannelcmd",
	})
	require.Nil(t, appErr)

	// Deliberately a different channel from th.BasicChannel: whatever channel the caller
	// supplies is what must end up in the trigger.
	commandChannel := th.CreateChannel(t, th.BasicTeam)

	_, appErr = th.App.ExecuteCommand(th.Context, &model.CommandArgs{
		Command:   "/triggerchannelcmd",
		UserId:    th.BasicUser.Id,
		TeamId:    th.BasicTeam.Id,
		ChannelId: commandChannel.Id,
	})
	require.Nil(t, appErr)

	var triggerId string
	select {
	case triggerId = <-triggerIds:
	case <-time.After(5 * time.Second):
		require.FailNow(t, "timed out waiting for the command's integration request")
	}
	require.NotEmpty(t, triggerId)

	timeout := time.Duration(*th.App.Config().ServiceSettings.OutgoingIntegrationRequestsTimeout) * time.Second
	_, userID, channelID, appErr := model.DecodeAndVerifyTriggerId(triggerId, th.App.AsymmetricSigningKey(), timeout)
	require.Nil(t, appErr)
	assert.Equal(t, th.BasicUser.Id, userID)
	assert.Equal(t, commandChannel.Id, channelID)
}

// MM-43351: an action button clicked from the global threads inbox has no current channel
// on the client. The trigger must carry the post's own channel so the dialog it opens
// submits against that channel instead of an empty one.
func TestDoPostActionWithCookieTriggerCarriesPostChannel(t *testing.T) {
	mainHelper.Parallel(t)

	th := Setup(t).InitBasic(t)
	th.App.UpdateConfig(func(cfg *model.Config) {
		*cfg.ServiceSettings.AllowedUntrustedInternalConnections = "localhost,127.0.0.1"
	})

	// The integration receives the full trigger, so capture it as sent upstream.
	var received model.PostActionIntegrationRequest
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// assert, not require: this runs on the server's goroutine, where FailNow would
		// stop that goroutine instead of failing the test.
		assert.NoError(t, json.NewDecoder(r.Body).Decode(&received))
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{}`))
	}))
	defer ts.Close()

	interactivePost := model.Post{
		Message:       "Interactive post",
		ChannelId:     th.BasicChannel.Id,
		PendingPostId: model.NewId() + ":" + fmt.Sprint(model.GetMillis()),
		UserId:        th.BasicUser.Id,
		Props: model.StringInterface{
			model.PostPropsAttachments: []*model.MessageAttachment{
				{
					Text: "hello",
					Actions: []*model.PostAction{
						{
							Type: model.PostActionTypeButton,
							Name: "action",
							Integration: &model.PostActionIntegration{
								URL: ts.URL,
							},
						},
					},
				},
			},
		},
	}

	post, _, err := th.App.CreatePostAsUser(th.Context, &interactivePost, "", true)
	require.Nil(t, err)
	attachments, ok := post.GetProp(model.PostPropsAttachments).([]*model.MessageAttachment)
	require.True(t, ok)
	require.NotEmpty(t, attachments[0].Actions)

	_, _, err = th.App.DoPostActionWithCookie(th.Context, post.Id, attachments[0].Actions[0].Id, th.BasicUser.Id, "", nil, nil, nil, "")
	require.Nil(t, err)
	require.NotEmpty(t, received.TriggerId)

	timeout := time.Duration(*th.App.Config().ServiceSettings.OutgoingIntegrationRequestsTimeout) * time.Second
	_, userID, channelID, appErr := model.DecodeAndVerifyTriggerId(received.TriggerId, th.App.AsymmetricSigningKey(), timeout)
	require.Nil(t, appErr)
	assert.Equal(t, th.BasicUser.Id, userID)
	assert.Equal(t, th.BasicChannel.Id, channelID)
}

func TestDoPostActionWithCookie(t *testing.T) {
	mainHelper.Parallel(t)

	t.Run("mm blocks cookie missing post update", func(t *testing.T) {
		th := Setup(t).InitBasic(t)

		th.App.UpdateConfig(func(cfg *model.Config) {
			*cfg.ServiceSettings.AllowedUntrustedInternalConnections = "localhost,127.0.0.1"
		})

		const missingPostID = "nonexistent_post_for_mm_blocks_update"

		ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(`{"update": {"message": "PLAYWRIGHT_MM_BLOCKS_UPDATED"}}`))
		}))
		defer ts.Close()

		mmCookie := &model.MmBlocksActionCookie{
			Kind:       model.MmBlocksActionCookieKind,
			PostId:     missingPostID,
			ChannelId:  th.BasicChannel.Id,
			RootPostId: missingPostID,
			Actions: map[string]map[string]any{
				"apply_update": {
					"type": "external",
					"url":  ts.URL,
				},
			},
		}

		_, _, err := th.App.DoPostActionWithCookie(th.Context, missingPostID, "apply_update", th.BasicUser.Id, "", nil, mmCookie, nil, "")
		require.Nil(t, err)
	})

	t.Run("legacy cookie missing post update", func(t *testing.T) {
		th := Setup(t).InitBasic(t)

		th.App.UpdateConfig(func(cfg *model.Config) {
			*cfg.ServiceSettings.AllowedUntrustedInternalConnections = "localhost,127.0.0.1"
		})

		const missingPostID = "nonexistent_post_for_legacy_attachment_update"

		ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(`{"update": {"message": "ephemeral_attachment_updated"}}`))
		}))
		defer ts.Close()

		cookie := &model.PostActionCookie{
			PostId:    missingPostID,
			ChannelId: th.BasicChannel.Id,
			Type:      model.PostActionTypeButton,
			Integration: &model.PostActionIntegration{
				URL: ts.URL,
			},
		}

		_, _, err := th.App.DoPostActionWithCookie(th.Context, missingPostID, "action_id", th.BasicUser.Id, "", cookie, nil, nil, "")
		require.Nil(t, err)
	})

	t.Run("mm blocks disabled", func(t *testing.T) {
		th := Setup(t).InitBasic(t)

		th.ConfigStore.SetReadOnlyFF(false)
		defer th.ConfigStore.SetReadOnlyFF(true)

		th.App.UpdateConfig(func(cfg *model.Config) { cfg.FeatureFlags.MmBlocksEnabled = false })
		defer th.App.UpdateConfig(func(cfg *model.Config) { cfg.FeatureFlags.MmBlocksEnabled = true })

		th.App.UpdateConfig(func(cfg *model.Config) {
			*cfg.ServiceSettings.AllowedUntrustedInternalConnections = "localhost,127.0.0.1"
		})

		botUser := setupBotInChannel(t, th)
		intSeedCtx := th.Context.WithSession(&model.Session{UserId: botUser.Id, IsOAuth: true})

		ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(`{}`))
		}))
		defer ts.Close()

		root := model.Post{
			Message:   "mm_blocks disabled host post",
			ChannelId: th.BasicChannel.Id,
			UserId:    botUser.Id,
			Props: model.StringInterface{
				model.PostPropsMmBlocks: []any{
					map[string]any{"type": "button", "text": "Go", "action_id": "mm_blocks_act"},
				},
				model.PostPropsMmBlocksActions: buildMmBlocksActionsProp("mm_blocks_act", ts.URL, nil),
			},
		}

		post, _, appErr := th.App.CreatePostAsUser(intSeedCtx, &root, "", true)
		require.Nil(t, appErr)

		_, _, err := th.App.DoPostActionWithCookie(
			th.Context,
			post.Id,
			"mm_blocks_act",
			th.BasicUser.Id,
			"",
			nil,
			nil,
			nil,
			model.PostActionIntegrationFormatMmBlock,
		)
		require.NotNil(t, err)
		assert.Equal(t, "api.post.do_action.action_integration.app_error", err.Id)
		assert.Contains(t, err.Error(), "mm_blocks are not enabled")
	})

	t.Run("mm blocks external forwards selected option", func(t *testing.T) {
		th := Setup(t).InitBasic(t)

		th.App.UpdateConfig(func(cfg *model.Config) {
			*cfg.ServiceSettings.AllowedUntrustedInternalConnections = "localhost,127.0.0.1"
		})

		botUser := setupBotInChannel(t, th)
		intSeedCtx := th.Context.WithSession(&model.Session{UserId: botUser.Id, IsOAuth: true})

		var gotJSON string
		ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			body, readErr := io.ReadAll(r.Body)
			require.NoError(t, readErr)
			gotJSON = string(body)
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(`{}`))
		}))
		defer ts.Close()

		root := model.Post{
			Message:   "mm_blocks static_select host post",
			ChannelId: th.BasicChannel.Id,
			UserId:    botUser.Id,
			Props: model.StringInterface{
				"mm_blocks": []any{
					map[string]any{
						"type":        "static_select",
						"action_id":   "mm_blocks_sel_act",
						"placeholder": "Choose",
						"options": []any{
							map[string]any{"text": "Alpha", "value": "opt_alpha"},
							map[string]any{"text": "Beta", "value": "opt_beta"},
						},
					},
				},
				model.PostPropsMmBlocksActions: map[string]any{
					"mm_blocks_sel_act": map[string]any{
						"type":    model.MmBlocksActionTypeExternal,
						"url":     ts.URL,
						"context": map[string]any{"track": "mm_blocks_select"},
					},
				},
			},
		}

		post, _, appErr := th.App.CreatePostAsUser(intSeedCtx, &root, "", true)
		require.Nil(t, appErr)
		require.NotNil(t, post.GetProp(model.PostPropsMmBlocksActions))

		_, _, err := th.App.DoPostActionWithCookie(
			th.Context,
			post.Id,
			"mm_blocks_sel_act",
			th.BasicUser.Id,
			"opt_beta",
			nil,
			nil,
			nil,
			model.PostActionIntegrationFormatMmBlock,
		)
		require.Nil(t, err)

		var req model.PostActionIntegrationRequest
		require.NoError(t, json.Unmarshal([]byte(gotJSON), &req))
		assert.Equal(t, model.PostActionTypeButton, req.Type)
		sel, ok := req.Context["selected_option"]
		require.True(t, ok)
		assert.Equal(t, "opt_beta", sel)
		_, ok = req.Context["track"]
		require.True(t, ok)
	})
}

func TestDoPluginRequest(t *testing.T) {
	mainHelper.Parallel(t)
	th := Setup(t)

	th.App.UpdateConfig(func(cfg *model.Config) {
		*cfg.ServiceSettings.AllowedUntrustedInternalConnections = "localhost,127.0.0.1"
	})

	setupPluginAPITest(t,
		`
		package main

		import (
			"net/http"
			"reflect"
			"slices"

			"github.com/mattermost/mattermost/server/public/plugin"
		)

		type MyPlugin struct {
			plugin.MattermostPlugin
		}

		func (p *MyPlugin) ServeHTTP(c *plugin.Context, w http.ResponseWriter, r *http.Request) {
			q := r.URL.Query()
			if q.Get("abc") != "xyz" {
				w.WriteHeader(http.StatusInternalServerError)
				_, _ = w.Write([]byte("could not find param abc=xyz"))
				return
			}

			multiple := q["multiple"]
			if len(multiple) != 3 {
				w.WriteHeader(http.StatusInternalServerError)
				_, _ = w.Write([]byte("param multiple should have 3 values"))
				return
			}
			slices.Sort(multiple)
			if !reflect.DeepEqual(multiple, []string{"1 first", "2 second", "3 third"}) {
				w.WriteHeader(http.StatusInternalServerError)
				_, _ = w.Write([]byte("param multiple not correct"))
				return
			}

			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte("OK"))
		}

		func main() {
			plugin.ClientMain(&MyPlugin{})
		}
		`, `{"id": "myplugin", "server": {"executable": "backend.exe"}}`, "myplugin", th.App, th.Context)

	hooks, err2 := th.App.GetPluginsEnvironment().HooksForPlugin("myplugin")
	require.NoError(t, err2)
	require.NotNil(t, hooks)

	resp, err := th.App.doPluginRequest(th.Context, "GET", "/plugins/myplugin", nil, nil)
	assert.Nil(t, err)
	require.NotNil(t, resp)
	body, _ := io.ReadAll(resp.Body)
	assert.Equal(t, "could not find param abc=xyz", string(body))

	resp, err = th.App.doPluginRequest(th.Context, "GET", "/plugins/myplugin?abc=xyz", nil, nil)
	assert.Nil(t, err)
	require.NotNil(t, resp)
	body, _ = io.ReadAll(resp.Body)
	assert.Equal(t, "param multiple should have 3 values", string(body))

	resp, err = th.App.doPluginRequest(th.Context, "GET", "/plugins/myplugin",
		url.Values{"abc": []string{"xyz"}, "multiple": []string{"1 first", "2 second", "3 third"}}, nil)
	assert.Nil(t, err)
	require.NotNil(t, resp)
	body, _ = io.ReadAll(resp.Body)
	assert.Equal(t, "OK", string(body))

	resp, err = th.App.doPluginRequest(th.Context, "GET", "/plugins/myplugin?abc=xyz&multiple=1%20first",
		url.Values{"multiple": []string{"2 second", "3 third"}}, nil)
	assert.Nil(t, err)
	require.NotNil(t, resp)
	body, _ = io.ReadAll(resp.Body)
	assert.Equal(t, "OK", string(body))

	resp, err = th.App.doPluginRequest(th.Context, "GET", "/plugins/myplugin?abc=xyz&multiple=1%20first&multiple=3%20third",
		url.Values{"multiple": []string{"2 second"}}, nil)
	assert.Nil(t, err)
	require.NotNil(t, resp)
	body, _ = io.ReadAll(resp.Body)
	assert.Equal(t, "OK", string(body))

	resp, err = th.App.doPluginRequest(th.Context, "GET", "/plugins/myplugin?multiple=1%20first&multiple=3%20third",
		url.Values{"multiple": []string{"2 second"}, "abc": []string{"xyz"}}, nil)
	assert.Nil(t, err)
	require.NotNil(t, resp)
	body, _ = io.ReadAll(resp.Body)
	assert.Equal(t, "OK", string(body))

	resp, err = th.App.doPluginRequest(th.Context, "GET", "/plugins/myplugin?multiple=1%20first&multiple=3%20third",
		url.Values{"multiple": []string{"4 fourth"}, "abc": []string{"xyz"}}, nil)
	assert.Nil(t, err)
	require.NotNil(t, resp)
	body, _ = io.ReadAll(resp.Body)
	assert.Equal(t, "param multiple not correct", string(body))

	t.Run("should handle URLs with path traversals", func(t *testing.T) {
		tests := []struct {
			name      string
			rawURL    string
			expectErr bool
			errDetail string
		}{
			{
				name:      "path traversal to escape plugins directory",
				rawURL:    "/plugins/../../../etc/passwd",
				expectErr: true,
				errDetail: "plugins not in path",
			},
			{
				name:      "path traversal with encoded slashes",
				rawURL:    "/plugins/..%2F..%2F..%2Fetc%2Fpasswd",
				expectErr: true, // url.Parse decodes %2F, path.Clean normalizes traversal
				errDetail: "plugins not in path",
			},
			{
				name:      "double dot in plugin path",
				rawURL:    "/plugins/../plugins/myplugin/action",
				expectErr: false, // path.Clean normalizes this back to plugins/myplugin/action
			},
			{
				name:      "path traversal without leading slash",
				rawURL:    "plugins/../../../etc/passwd",
				expectErr: true,
				errDetail: "plugins not in path",
			},
			{
				name:      "only plugins with no plugin ID",
				rawURL:    "/plugins/",
				expectErr: true,
				errDetail: "Unable to find pluginId",
			},
			{
				name:      "just plugins no trailing slash",
				rawURL:    "/plugins",
				expectErr: true,
				errDetail: "Unable to find pluginId",
			},
			{
				name:      "non-plugins path",
				rawURL:    "/api/v4/users",
				expectErr: true,
				errDetail: "plugins not in path",
			},
			{
				name:      "path traversal via dot segments after plugin ID",
				rawURL:    "/plugins/myplugin/../../etc/passwd",
				expectErr: true,
				errDetail: "plugins not in path",
			},
			{
				name:      "backslash traversal attempt",
				rawURL:    "/plugins/myplugin/..\\..\\etc\\passwd",
				expectErr: false, // backslashes are not path separators in URL paths; treated as literal
			},
			{
				name:      "null byte injection attempt",
				rawURL:    "/plugins/myplugin\x00/action",
				expectErr: true, // url.Parse rejects URLs with null bytes
			},
		}

		for _, tc := range tests {
			t.Run(tc.name, func(t *testing.T) {
				resp, appErr := th.App.doPluginRequest(th.Context, "GET", tc.rawURL, nil, nil)
				if tc.expectErr {
					require.NotNil(t, appErr, "expected error for URL: %s", tc.rawURL)
					if tc.errDetail != "" {
						assert.Contains(t, appErr.DetailedError, tc.errDetail)
					}
				} else {
					// Should not return an app error from path validation;
					// may still get a 404 if the plugin doesn't exist, which is fine.
					assert.Nil(t, appErr, "unexpected error for URL: %s - %v", tc.rawURL, appErr)
					if resp != nil {
						resp.Body.Close()
					}
				}
			})
		}
	})
}

func TestDoPostActionIntegrationFormatCollision(t *testing.T) {
	mainHelper.Parallel(t)
	th := Setup(t).InitBasic(t)

	th.App.UpdateConfig(func(cfg *model.Config) {
		*cfg.ServiceSettings.AllowedUntrustedInternalConnections = "localhost,127.0.0.1"
	})

	botUser := setupBotInChannel(t, th)
	intSeedCtx := th.Context.WithSession(&model.Session{UserId: botUser.Id, IsOAuth: true})

	sharedActionID := "dupact1"
	var sawAttachment, sawMmBlock bool
	tsAttachment := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		sawAttachment = true
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{}`))
	}))
	defer tsAttachment.Close()
	tsMmBlock := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		sawMmBlock = true
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{}`))
	}))
	defer tsMmBlock.Close()

	interactivePost := &model.Post{
		Message:       "collision",
		ChannelId:     th.BasicChannel.Id,
		PendingPostId: model.NewId() + ":" + fmt.Sprint(model.GetMillis()),
		UserId:        botUser.Id,
		Props: model.StringInterface{
			model.PostPropsAttachments: []*model.MessageAttachment{
				{
					Text: "a",
					Actions: []*model.PostAction{
						{
							Id:   sharedActionID,
							Type: model.PostActionTypeButton,
							Name: "btn",
							Integration: &model.PostActionIntegration{
								URL: tsAttachment.URL,
							},
						},
					},
				},
			},
			model.PostPropsMmBlocksActions: map[string]any{
				sharedActionID: map[string]any{
					"type": model.MmBlocksActionTypeExternal,
					"url":  tsMmBlock.URL,
				},
			},
		},
	}

	post, _, err := th.App.CreatePostAsUser(intSeedCtx, interactivePost, "", true)
	require.Nil(t, err)
	require.NotNil(t, post.GetProp(model.PostPropsMmBlocksActions))

	sawAttachment = false
	sawMmBlock = false
	_, _, err = th.App.DoPostActionWithCookie(th.Context, post.Id, sharedActionID, th.BasicUser.Id, "", nil, nil, nil, model.PostActionIntegrationFormatAttachment)
	require.Nil(t, err)
	assert.True(t, sawAttachment)
	assert.False(t, sawMmBlock)

	sawAttachment = false
	sawMmBlock = false
	_, _, err = th.App.DoPostActionWithCookie(th.Context, post.Id, sharedActionID, th.BasicUser.Id, "", nil, nil, nil, model.PostActionIntegrationFormatMmBlock)
	require.Nil(t, err)
	assert.False(t, sawAttachment)
	assert.True(t, sawMmBlock)
}

// buildMmBlocksActionsProp returns a mm_blocks_actions map (an "external"-type
// action) suitable for use as a post prop in tests.
func buildMmBlocksActionsProp(id, url string, context map[string]any) map[string]any {
	entry := map[string]any{
		"type": model.MmBlocksActionTypeExternal,
		"url":  url,
	}
	if context != nil {
		entry["context"] = context
	}
	return map[string]any{id: entry}
}

// setupBotInChannel creates a bot, joins it to the team and channel, and
// returns the resolved *model.User for the bot.
func setupBotInChannel(t *testing.T, th *TestHelper) *model.User {
	t.Helper()
	bot := th.CreateBot(t)
	botUser, appErr := th.App.GetUser(th.Context, bot.UserId)
	require.Nil(t, appErr)
	_, _, appErr = th.App.AddUserToTeam(th.Context, th.BasicTeam.Id, botUser.Id, "")
	require.Nil(t, appErr)
	_, appErr = th.App.AddUserToChannel(th.Context, botUser, th.BasicChannel, false)
	require.Nil(t, appErr)
	return botUser
}

func TestMmBlocksActionsStrippedOnCreate(t *testing.T) {
	mainHelper.Parallel(t)
	th := Setup(t).InitBasic(t)

	th.App.UpdateConfig(func(cfg *model.Config) {
		*cfg.ServiceSettings.AllowedUntrustedInternalConnections = "localhost,127.0.0.1"
	})

	post := &model.Post{
		Message:       "hello with inline actions",
		ChannelId:     th.BasicChannel.Id,
		PendingPostId: model.NewId() + ":" + fmt.Sprint(model.GetMillis()),
		UserId:        th.BasicUser.Id,
		Props: model.StringInterface{
			model.PostPropsMmBlocksActions: buildMmBlocksActionsProp(
				"actionone",
				"http://127.0.0.1/plugins/myplugin/doit",
				map[string]any{"operation": "STORM"},
			),
		},
	}

	created, _, err := th.App.CreatePostAsUser(th.Context, post, "", true)
	require.Nil(t, err)
	assert.Nil(t, created.GetProp(model.PostPropsMmBlocksActions), "non-bot, non-integration user should have mm_blocks_actions stripped")

	stored, nErr := th.App.Srv().Store().Post().GetSingle(th.Context, created.Id, false)
	require.NoError(t, nErr)
	assert.Nil(t, stored.GetProp(model.PostPropsMmBlocksActions), "stored post should not carry mm_blocks_actions")
}

func TestMmBlocksActionsKeptForBotIntegration(t *testing.T) {
	mainHelper.Parallel(t)
	th := Setup(t).InitBasic(t)

	th.App.UpdateConfig(func(cfg *model.Config) {
		*cfg.ServiceSettings.AllowedUntrustedInternalConnections = "localhost,127.0.0.1"
	})

	botUser := setupBotInChannel(t, th)

	// IsOAuth=true makes Session.IsIntegration() return true without needing
	// a full bot-token session.
	intSession := &model.Session{UserId: botUser.Id, IsOAuth: true}
	intCtx := th.Context.WithSession(intSession)

	post := &model.Post{
		Message:       "hello from a bot",
		ChannelId:     th.BasicChannel.Id,
		PendingPostId: model.NewId() + ":" + fmt.Sprint(model.GetMillis()),
		UserId:        botUser.Id,
		Props: model.StringInterface{
			model.PostPropsMmBlocksActions: buildMmBlocksActionsProp(
				"actiontwo",
				"http://127.0.0.1/plugins/myplugin/doit",
				map[string]any{"operation": "STORM"},
			),
		},
	}

	created, _, err := th.App.CreatePostAsUser(intCtx, post, "", true)
	require.Nil(t, err)
	require.NotNil(t, created.GetProp(model.PostPropsMmBlocksActions), "bot post via integration session should preserve mm_blocks_actions")

	stored, nErr := th.App.Srv().Store().Post().GetSingle(th.Context, created.Id, false)
	require.NoError(t, nErr)
	require.NotNil(t, stored.GetProp(model.PostPropsMmBlocksActions), "stored bot post should carry mm_blocks_actions")

	spec := stored.GetMmBlocksActionSpec("actiontwo")
	require.NotNil(t, spec)
	assert.Equal(t, "http://127.0.0.1/plugins/myplugin/doit", spec.URL)
}

// TestPluginAPICreatePostKeepsMmBlocksActions locks the contract that a
// plugin creating a post via PluginAPI.CreatePost retains mm_blocks_actions.
// Plugins are server-trusted code, but their static activation-time rctx
// has an unmarked session — without pluginIntegrationCtx the strip in
// CreatePost would delete the prop and clicks would 404 with
// "invalid action id".
func TestPluginAPICreatePostKeepsMmBlocksActions(t *testing.T) {
	mainHelper.Parallel(t)
	th := Setup(t).InitBasic(t)

	botUser := setupBotInChannel(t, th)

	manifest := &model.Manifest{Id: "com.mattermost.test-plugin"}
	api := NewPluginAPI(th.App, th.Context, manifest)

	post := &model.Post{
		ChannelId: th.BasicChannel.Id,
		UserId:    botUser.Id,
		Message:   "issue tracker post",
		Props: model.StringInterface{
			model.PostPropsMmBlocksActions: buildMmBlocksActionsProp(
				"triage",
				"/plugins/com.mattermost.test-plugin/inline_action/triage",
				map[string]any{"project": "Demo Project"},
			),
		},
	}

	created, appErr := api.CreatePost(post)
	require.Nil(t, appErr)
	require.NotNil(t, created.GetProp(model.PostPropsMmBlocksActions),
		"plugin-created post must preserve mm_blocks_actions; the strip in CreatePost should not fire because PluginAPI marks the session as integration")

	// Re-read from the store to confirm persistence (not just in-memory).
	stored, nErr := th.App.Srv().Store().Post().GetSingle(th.Context, created.Id, false)
	require.NoError(t, nErr)
	spec := stored.GetMmBlocksActionSpec("triage")
	require.NotNil(t, spec, "stored plugin post must resolve the action spec at click time")
	assert.Equal(t, "/plugins/com.mattermost.test-plugin/inline_action/triage", spec.URL)
}

// TestMmBlocksActionsKeptForWebhookImpersonation verifies that an integration
// session is sufficient on its own — the post's author does not need to be a
// bot. This is the webhook-impersonation flow: a webhook posts as a regular
// user with from_webhook=true, and we must not strip the prop just because
// user.IsBot is false.
func TestMmBlocksActionsKeptForWebhookImpersonation(t *testing.T) {
	mainHelper.Parallel(t)
	th := Setup(t).InitBasic(t)

	th.App.UpdateConfig(func(cfg *model.Config) {
		*cfg.ServiceSettings.AllowedUntrustedInternalConnections = "localhost,127.0.0.1"
	})

	// Integration session for a regular (non-bot) user.
	intSession := &model.Session{UserId: th.BasicUser.Id, IsOAuth: true}
	intCtx := th.Context.WithSession(intSession)

	post := &model.Post{
		Message:       "post from impersonating webhook",
		ChannelId:     th.BasicChannel.Id,
		PendingPostId: model.NewId() + ":" + fmt.Sprint(model.GetMillis()),
		UserId:        th.BasicUser.Id,
		Props: model.StringInterface{
			model.PostPropsMmBlocksActions: buildMmBlocksActionsProp(
				"webhook1",
				"http://127.0.0.1/plugins/myplugin/wh",
				nil,
			),
		},
	}

	created, _, err := th.App.CreatePostAsUser(intCtx, post, "", true)
	require.Nil(t, err)
	require.NotNil(t, created.GetProp(model.PostPropsMmBlocksActions),
		"non-bot author via integration session must preserve mm_blocks_actions (webhook flow)")

	stored, nErr := th.App.Srv().Store().Post().GetSingle(th.Context, created.Id, false)
	require.NoError(t, nErr)
	require.NotNil(t, stored.GetProp(model.PostPropsMmBlocksActions))
}

// TestMmBlocksActionsStripGate locks the create-time strip policy: keep
// when the post is bot-authored or the session is an integration; strip
// when neither signal is present. Incoming webhooks use AllowMmBlocksActions
// (see TestCreateWebhookPostKeepsMmBlocksActions). The bot-author signal
// covers PluginAPI.CreatePost (whose static rctx is unmarked) where the post
// is authored by the plugin's bot user; the integration-session signal
// covers REST callers using bot tokens, PATs, or OAuth apps.
func TestMmBlocksActionsStripGate(t *testing.T) {
	mainHelper.Parallel(t)
	th := Setup(t).InitBasic(t)

	th.App.UpdateConfig(func(cfg *model.Config) {
		*cfg.ServiceSettings.AllowedUntrustedInternalConnections = "localhost,127.0.0.1"
	})

	botUser := setupBotInChannel(t, th)

	inline := buildMmBlocksActionsProp(
		"mx",
		"http://127.0.0.1/plugins/myplugin/mx",
		nil,
	)

	t.Run("bot author via non-integration session is kept", func(t *testing.T) {
		// Models the PluginAPI.CreatePost path: post.UserId is the plugin's
		// bot user but rctx.Session() is the unmarked plugin context. The
		// bot-author signal alone must be sufficient to keep the prop.
		post := &model.Post{
			Message:       "hello",
			ChannelId:     th.BasicChannel.Id,
			PendingPostId: model.NewId() + ":" + fmt.Sprint(model.GetMillis()),
			UserId:        botUser.Id,
			Props:         model.StringInterface{model.PostPropsMmBlocksActions: inline},
		}
		created, _, err := th.App.CreatePostAsUser(th.Context, post, "", true)
		require.Nil(t, err)
		assert.NotNil(t, created.GetProp(model.PostPropsMmBlocksActions),
			"bot-authored post must keep mm_blocks_actions even without an integration session")
	})

	t.Run("regular user via non-integration session is stripped", func(t *testing.T) {
		// Neither signal present: the prop must be removed. Catches the
		// baseline user-content case.
		post := &model.Post{
			Message:       "hello",
			ChannelId:     th.BasicChannel.Id,
			PendingPostId: model.NewId() + ":" + fmt.Sprint(model.GetMillis()),
			UserId:        th.BasicUser.Id,
			Props:         model.StringInterface{model.PostPropsMmBlocksActions: inline},
		}
		created, _, err := th.App.CreatePostAsUser(th.Context, post, "", true)
		require.Nil(t, err)
		assert.Nil(t, created.GetProp(model.PostPropsMmBlocksActions),
			"regular-user post via non-integration session must strip mm_blocks_actions")
	})
}

func TestUpdatePostMmBlocksActionsGuard(t *testing.T) {
	mainHelper.Parallel(t)
	th := Setup(t).InitBasic(t)

	th.App.UpdateConfig(func(cfg *model.Config) {
		*cfg.ServiceSettings.AllowedUntrustedInternalConnections = "localhost,127.0.0.1"
	})

	botUser := setupBotInChannel(t, th)

	// Bot posts with mm_blocks_actions must be CREATED via an integration
	// session — see the matching create-time strip in CreatePostAsUser.
	intSeedSession := &model.Session{UserId: botUser.Id, IsOAuth: true}
	intSeedCtx := th.Context.WithSession(intSeedSession)

	// originalInline is the mm_blocks_actions value we expect the bot post to
	// keep after non-integration edits.
	originalInline := buildMmBlocksActionsProp(
		"keep",
		"http://127.0.0.1/plugins/myplugin/original",
		map[string]any{"k": "orig"},
	)

	t.Run("non-integration edit of bot post reverts mm_blocks_actions", func(t *testing.T) {
		botPost := &model.Post{
			Message:       "bot post with inline actions [keep](mmaction://keep)",
			ChannelId:     th.BasicChannel.Id,
			PendingPostId: model.NewId() + ":" + fmt.Sprint(model.GetMillis()),
			UserId:        botUser.Id,
			Props: model.StringInterface{
				model.PostPropsMmBlocksActions: originalInline,
			},
		}
		created, _, cErr := th.App.CreatePostAsUser(intSeedCtx, botPost, "", true)
		require.Nil(t, cErr)
		require.NotNil(t, created.GetProp(model.PostPropsMmBlocksActions))

		// A non-integration session tries to swap mm_blocks_actions wholesale.
		// The message keeps referencing "keep" so reconciliation retains the
		// (reverted) original action; only the guard is under test here.
		newInline := buildMmBlocksActionsProp(
			"swap",
			"http://127.0.0.1/plugins/myplugin/swapped",
			map[string]any{"k": "attacker"},
		)
		edit := created.Clone()
		edit.Message = "edited message [keep](mmaction://keep)"
		edit.AddProp(model.PostPropsMmBlocksActions, newInline)

		// th.Context has an empty/zero session — not an integration.
		updated, _, uErr := th.App.UpdatePost(th.Context, edit, &model.UpdatePostOptions{SafeUpdate: false})
		require.Nil(t, uErr)

		// mm_blocks_actions should revert to the original value.
		got := updated.GetMmBlocksActionSpec("keep")
		require.NotNil(t, got, "original inline action should still be reachable")
		assert.Equal(t, "http://127.0.0.1/plugins/myplugin/original", got.URL)

		// The attacker's swapped action should not be present.
		assert.Nil(t, updated.GetMmBlocksActionSpec("swap"))

		// Message change should still be applied.
		assert.Equal(t, "edited message [keep](mmaction://keep)", updated.Message)
	})

	t.Run("non-integration edit cannot add mm_blocks_actions when original had none", func(t *testing.T) {
		plainBotPost := &model.Post{
			Message:       "bot post without inline actions",
			ChannelId:     th.BasicChannel.Id,
			PendingPostId: model.NewId() + ":" + fmt.Sprint(model.GetMillis()),
			UserId:        botUser.Id,
		}
		created, _, cErr := th.App.CreatePostAsUser(intSeedCtx, plainBotPost, "", true)
		require.Nil(t, cErr)
		require.Nil(t, created.GetProp(model.PostPropsMmBlocksActions))

		newInline := buildMmBlocksActionsProp(
			"added",
			"http://127.0.0.1/plugins/myplugin/added",
			nil,
		)
		edit := created.Clone()
		edit.AddProp(model.PostPropsMmBlocksActions, newInline)

		updated, _, uErr := th.App.UpdatePost(th.Context, edit, &model.UpdatePostOptions{SafeUpdate: false})
		require.Nil(t, uErr)
		assert.Nil(t, updated.GetProp(model.PostPropsMmBlocksActions), "non-integration update must not introduce mm_blocks_actions")
	})

	t.Run("integration session alone cannot modify mm_blocks_actions", func(t *testing.T) {
		// Even with an integration session (PAT / OAuth / bot-token), the
		// UpdatePost path requires AllowMmBlocksActionsUpdate to modify
		// mm_blocks_actions. A PAT-holding user could otherwise inject
		// mm_blocks_actions on any post they can edit.
		botPost := &model.Post{
			Message:       "bot post for integration edit [keep](mmaction://keep)",
			ChannelId:     th.BasicChannel.Id,
			PendingPostId: model.NewId() + ":" + fmt.Sprint(model.GetMillis()),
			UserId:        botUser.Id,
			Props: model.StringInterface{
				model.PostPropsMmBlocksActions: originalInline,
			},
		}
		created, _, cErr := th.App.CreatePostAsUser(intSeedCtx, botPost, "", true)
		require.Nil(t, cErr)

		intSession := &model.Session{UserId: th.BasicUser.Id, IsOAuth: true}
		intCtx := th.Context.WithSession(intSession)
		require.True(t, intCtx.Session().IsIntegration())

		newInline := buildMmBlocksActionsProp(
			"replaced",
			"http://127.0.0.1/plugins/myplugin/new",
			map[string]any{"k": "integration"},
		)
		edit := created.Clone()
		edit.AddProp(model.PostPropsMmBlocksActions, newInline)

		updated, _, uErr := th.App.UpdatePost(intCtx, edit, &model.UpdatePostOptions{SafeUpdate: false})
		require.Nil(t, uErr)

		// The attacker's "replaced" entry must not land; the original stays.
		assert.Nil(t, updated.GetMmBlocksActionSpec("replaced"), "integration session alone must not overwrite mm_blocks_actions")
		keep := updated.GetMmBlocksActionSpec("keep")
		require.NotNil(t, keep, "original inline action must be preserved")
		assert.Equal(t, "http://127.0.0.1/plugins/myplugin/original", keep.URL)
	})

	t.Run("AllowMmBlocksActionsUpdate option accepts new mm_blocks_actions", func(t *testing.T) {
		botPost := &model.Post{
			Message:       "bot post for plugin-path edit [keep](mmaction://keep)",
			ChannelId:     th.BasicChannel.Id,
			PendingPostId: model.NewId() + ":" + fmt.Sprint(model.GetMillis()),
			UserId:        botUser.Id,
			Props: model.StringInterface{
				model.PostPropsMmBlocksActions: originalInline,
			},
		}
		created, _, cErr := th.App.CreatePostAsUser(intSeedCtx, botPost, "", true)
		require.Nil(t, cErr)

		newInline := buildMmBlocksActionsProp(
			"plugin",
			"http://127.0.0.1/plugins/myplugin/plugin",
			map[string]any{"k": "plugin"},
		)
		edit := created.Clone()
		// Point the content at the new action so reconciliation keeps it.
		edit.Message = "plugin-path edit [plugin](mmaction://plugin)"
		edit.AddProp(model.PostPropsMmBlocksActions, newInline)

		// Non-integration session, but AllowMmBlocksActionsUpdate grants write.
		updated, _, uErr := th.App.UpdatePost(th.Context, edit, &model.UpdatePostOptions{SafeUpdate: false, AllowMmBlocksActionsUpdate: true})
		require.Nil(t, uErr)

		assert.Nil(t, updated.GetMmBlocksActionSpec("keep"))
		integration := updated.GetMmBlocksActionSpec("plugin")
		require.NotNil(t, integration)
		assert.Equal(t, "http://127.0.0.1/plugins/myplugin/plugin", integration.URL)
	})

	t.Run("integration session can modify mm_blocks_actions on its own post", func(t *testing.T) {
		// A bot editing its OWN post over REST may change its buttons — this is
		// the case the freeze previously blocked with no available flag.
		botPost := &model.Post{
			Message:       "bot post for own-post edit [keep](mmaction://keep)",
			ChannelId:     th.BasicChannel.Id,
			PendingPostId: model.NewId() + ":" + fmt.Sprint(model.GetMillis()),
			UserId:        botUser.Id,
			Props: model.StringInterface{
				model.PostPropsMmBlocksActions: originalInline,
			},
		}
		created, _, cErr := th.App.CreatePostAsUser(intSeedCtx, botPost, "", true)
		require.Nil(t, cErr)

		// Integration session belonging to the post's own bot author.
		ownSession := &model.Session{UserId: botUser.Id, IsOAuth: true}
		ownCtx := th.Context.WithSession(ownSession)
		require.True(t, ownCtx.Session().IsIntegration())

		newInline := buildMmBlocksActionsProp(
			"refreshed",
			"http://127.0.0.1/plugins/myplugin/refreshed",
			map[string]any{"k": "new"},
		)
		edit := created.Clone()
		// New content references the new action; reconciliation keeps it and
		// drops the now-unreferenced "keep".
		edit.Message = "refreshed message [refreshed](mmaction://refreshed)"
		edit.AddProp(model.PostPropsMmBlocksActions, newInline)

		updated, _, uErr := th.App.UpdatePost(ownCtx, edit, &model.UpdatePostOptions{SafeUpdate: false})
		require.Nil(t, uErr)

		// The new value lands; the old one is gone.
		refreshed := updated.GetMmBlocksActionSpec("refreshed")
		require.NotNil(t, refreshed, "bot editing its own post should be able to change mm_blocks_actions")
		assert.Equal(t, "http://127.0.0.1/plugins/myplugin/refreshed", refreshed.URL)
		assert.Nil(t, updated.GetMmBlocksActionSpec("keep"))
		assert.Equal(t, "refreshed message [refreshed](mmaction://refreshed)", updated.Message)
	})

	t.Run("message-only edit that keeps the button preserves mm_blocks_actions", func(t *testing.T) {
		// A message-only edit that still references the action must not wipe
		// its button — the update carries no mm_blocks_actions, so the original
		// is preserved, and the content still references it, so reconciliation
		// keeps it.
		botPost := &model.Post{
			Message:       "bot post for message-only edit [keep](mmaction://keep)",
			ChannelId:     th.BasicChannel.Id,
			PendingPostId: model.NewId() + ":" + fmt.Sprint(model.GetMillis()),
			UserId:        botUser.Id,
			Props: model.StringInterface{
				model.PostPropsMmBlocksActions: originalInline,
			},
		}
		created, _, cErr := th.App.CreatePostAsUser(intSeedCtx, botPost, "", true)
		require.Nil(t, cErr)

		ownSession := &model.Session{UserId: botUser.Id, IsOAuth: true}
		ownCtx := th.Context.WithSession(ownSession)

		edit := created.Clone()
		edit.Message = "message only change [keep](mmaction://keep)"
		edit.DelProp(model.PostPropsMmBlocksActions)

		updated, _, uErr := th.App.UpdatePost(ownCtx, edit, &model.UpdatePostOptions{SafeUpdate: false})
		require.Nil(t, uErr)

		keep := updated.GetMmBlocksActionSpec("keep")
		require.NotNil(t, keep, "message-only edit that keeps the button must not wipe mm_blocks_actions")
		assert.Equal(t, "http://127.0.0.1/plugins/myplugin/original", keep.URL)
		assert.Equal(t, "message only change [keep](mmaction://keep)", updated.Message)
	})

	t.Run("dropping the button from content revokes the lingering action", func(t *testing.T) {
		// The reviewer's scenario: a post with an action is edited to remove
		// the button from its content while the update omits mm_blocks_actions.
		// The guard preserves the old registry value, but reconciliation prunes
		// it against the new content — since nothing references the action any
		// more, it is genuinely revoked rather than left callable-but-invisible.
		botPost := &model.Post{
			Message:       "bot post that will lose its button [keep](mmaction://keep)",
			ChannelId:     th.BasicChannel.Id,
			PendingPostId: model.NewId() + ":" + fmt.Sprint(model.GetMillis()),
			UserId:        botUser.Id,
			Props: model.StringInterface{
				model.PostPropsMmBlocksActions: originalInline,
			},
		}
		created, _, cErr := th.App.CreatePostAsUser(intSeedCtx, botPost, "", true)
		require.Nil(t, cErr)
		require.NotNil(t, created.GetMmBlocksActionSpec("keep"))

		ownSession := &model.Session{UserId: botUser.Id, IsOAuth: true}
		ownCtx := th.Context.WithSession(ownSession)

		// The edit removes the button reference and does not carry the prop.
		edit := created.Clone()
		edit.Message = "the button is gone now"
		edit.DelProp(model.PostPropsMmBlocksActions)

		updated, _, uErr := th.App.UpdatePost(ownCtx, edit, &model.UpdatePostOptions{SafeUpdate: false})
		require.Nil(t, uErr)

		assert.Nil(t, updated.GetMmBlocksActionSpec("keep"), "action unreferenced by content must be pruned")
		assert.Nil(t, updated.GetAction("keep"), "pruned action must not be dispatchable at click time")
		assert.Equal(t, "the button is gone now", updated.Message)
	})
}

// TestCreateWebhookPostKeepsMmBlocksActions locks the contract that an
// incoming webhook can persist mm_blocks_actions from its props map.
// CreateWebhookPost passes AllowMmBlocksActions into CreatePost so the
// create-time strip does not remove the prop (the webhook URL is the
// trust boundary, same as legacy attachment actions).
func TestCreateWebhookPostKeepsMmBlocksActions(t *testing.T) {
	mainHelper.Parallel(t)
	th := Setup(t).InitBasic(t)

	th.App.UpdateConfig(func(cfg *model.Config) { *cfg.ServiceSettings.EnableIncomingWebhooks = true })

	hook, hookErr := th.App.CreateIncomingWebhookForChannel(th.BasicUser.Id, th.BasicChannel, &model.IncomingWebhook{ChannelId: th.BasicChannel.Id})
	require.Nil(t, hookErr)
	defer func() {
		_ = th.App.DeleteIncomingWebhook(hook.Id)
	}()

	inline := buildMmBlocksActionsProp(
		"actx",
		"http://127.0.0.1/plugins/myplugin/x",
		nil,
	)

	post, appErr := th.App.CreateWebhookPost(th.Context, hook.UserId, th.BasicChannel, "hello", "user", "http://iconurl", "",
		model.StringInterface{
			model.PostPropsMmBlocks: []any{
				map[string]any{"type": "button", "text": "Go", "action_id": "actx"},
			},
			model.PostPropsMmBlocksActions: inline,
		},
		"", "", nil, false)
	require.Nil(t, appErr)

	require.NotNil(t, post.GetProp(model.PostPropsMmBlocksActions),
		"incoming webhook payload must persist mm_blocks_actions for client action dispatch")

	stored, nErr := th.App.Srv().Store().Post().GetSingle(th.Context, post.Id, false)
	require.NoError(t, nErr)
	require.NotNil(t, stored.GetProp(model.PostPropsMmBlocksActions),
		"stored webhook post must carry mm_blocks_actions")
	spec := stored.GetMmBlocksActionSpec("actx")
	require.NotNil(t, spec)
	assert.Equal(t, "http://127.0.0.1/plugins/myplugin/x", spec.URL)
}

// TestCreateWebhookPostKeepsMmBlocksActionsOnInteractiveSplit verifies split
// webhook posts persist mm_blocks_actions on the chunk that carries mm_blocks.
// CreateWebhookPost returns the first split (typically the leading message chunk).
func TestCreateWebhookPostKeepsMmBlocksActionsOnInteractiveSplit(t *testing.T) {
	mainHelper.Parallel(t)
	th := Setup(t).InitBasic(t)

	th.App.UpdateConfig(func(cfg *model.Config) { *cfg.ServiceSettings.EnableIncomingWebhooks = true })

	hook, hookErr := th.App.CreateIncomingWebhookForChannel(th.BasicUser.Id, th.BasicChannel, &model.IncomingWebhook{ChannelId: th.BasicChannel.Id})
	require.Nil(t, hookErr)
	defer func() {
		_ = th.App.DeleteIncomingWebhook(hook.Id)
	}()

	inline := buildMmBlocksActionsProp(
		"actx",
		"http://127.0.0.1/plugins/myplugin/x",
		nil,
	)

	marker := "mm-blocks-split-" + model.NewId()
	longMessage := marker + strings.Repeat("x", th.App.MaxPostSize()+100)

	returned, appErr := th.App.CreateWebhookPost(th.Context, hook.UserId, th.BasicChannel, longMessage, "user", "http://iconurl", "",
		model.StringInterface{
			model.PostPropsMmBlocks: []any{
				map[string]any{"type": "text", "text": "interactive body"},
				map[string]any{"type": "button", "text": "Go", "action_id": "actx"},
			},
			model.PostPropsMmBlocksActions: inline,
		},
		"", "", nil, false)
	require.Nil(t, appErr)
	require.True(t, strings.HasPrefix(returned.Message, marker))
	require.Nil(t, returned.GetProp(model.PostPropsMmBlocks))
	require.Nil(t, returned.GetProp(model.PostPropsMmBlocksActions))

	list, listErr := th.App.GetPosts(th.Context, th.BasicChannel.Id, 0, 20)
	require.Nil(t, listErr)

	var mmBlocksPost *model.Post
	messageChunks := 0
	for _, p := range list.Posts {
		if p.Message != "" && strings.Contains(longMessage, p.Message) {
			messageChunks++
		}
		if p.GetProp(model.PostPropsMmBlocks) != nil {
			mmBlocksPost = p
		}
	}
	require.Greater(t, messageChunks, 1, "message should be split into multiple posts")
	require.NotNil(t, mmBlocksPost)
	require.NotEqual(t, returned.Id, mmBlocksPost.Id, "interactive props should be on a later split, not the returned first chunk")

	stored, err := th.App.Srv().Store().Post().GetSingle(th.Context, mmBlocksPost.Id, false)
	require.NoError(t, err)
	require.NotNil(t, stored.GetProp(model.PostPropsMmBlocksActions),
		"mm_blocks_actions must be on the post that carries mm_blocks")

	for _, p := range list.Posts {
		if p.GetProp(model.PostPropsMmBlocksActions) != nil {
			assert.Equal(t, mmBlocksPost.Id, p.Id, "only the mm_blocks post should keep mm_blocks_actions")
		}
	}
}

func TestSendEphemeralPostEncryptsMmBlocksActionsCookie(t *testing.T) {
	mainHelper.Parallel(t)
	th := Setup(t).InitBasic(t)

	secret := th.App.PostActionCookieSecret()
	ephemeral := &model.Post{
		ChannelId: th.BasicChannel.Id,
		UserId:    th.BasicUser.Id,
		Message:   "ephemeral with inline actions",
		Props: model.StringInterface{
			model.PostPropsMmBlocksActions: buildMmBlocksActionsProp(
				"eph",
				"http://127.0.0.1/plugins/myplugin/eph",
				map[string]any{"k": "v"},
			),
		},
	}

	result, _ := th.App.SendEphemeralPost(th.Context, th.BasicUser.Id, ephemeral)
	require.NotNil(t, result)
	raw := result.GetProp(model.PostPropsMmBlocksActions)
	enc, ok := raw.(string)
	require.True(t, ok, "SendEphemeralPost must encrypt mm_blocks_actions into a cookie string for client clicks")
	require.NotEmpty(t, enc)

	plain, err := model.DecryptPostActionCookie(enc, secret)
	require.NoError(t, err)
	_, mm, err := model.ParseDecryptedActionCookiePayload(plain)
	require.NoError(t, err)
	require.NotNil(t, mm)
	spec := mm.ActionSpec("eph")
	require.NotNil(t, spec)
	assert.Equal(t, "http://127.0.0.1/plugins/myplugin/eph", spec.URL)

	ephemeral2 := &model.Post{
		Id:        result.Id,
		ChannelId: th.BasicChannel.Id,
		UserId:    th.BasicUser.Id,
		Message:   "updated ephemeral with inline actions",
		Props: model.StringInterface{
			model.PostPropsMmBlocksActions: buildMmBlocksActionsProp(
				"eph2",
				"http://127.0.0.1/plugins/myplugin/eph2",
				nil,
			),
		},
	}
	updated, _ := th.App.UpdateEphemeralPost(th.Context, th.BasicUser.Id, ephemeral2)
	require.NotNil(t, updated)
	enc2, ok := updated.GetProp(model.PostPropsMmBlocksActions).(string)
	require.True(t, ok)
	require.NotEmpty(t, enc2)
}

func TestDoPostActionQueryMergedIntoURL(t *testing.T) {
	mainHelper.Parallel(t)
	th := Setup(t).InitBasic(t)

	th.App.UpdateConfig(func(cfg *model.Config) {
		*cfg.ServiceSettings.AllowedUntrustedInternalConnections = "localhost,127.0.0.1"
	})

	botUser := setupBotInChannel(t, th)
	intSeedCtx := th.Context.WithSession(&model.Session{UserId: botUser.Id, IsOAuth: true})

	// Capture both the upstream integration request body and the URL the
	// server saw, so we can assert that per-click query lands in the URL
	// (mm_blocks transport) and not in the upstream Context map.
	var (
		capturedReq      model.PostActionIntegrationRequest
		capturedRawQuery string
	)
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		capturedRawQuery = r.URL.RawQuery
		body, readErr := io.ReadAll(r.Body)
		require.NoError(t, readErr)
		require.NoError(t, json.Unmarshal(body, &capturedReq))
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("{}"))
	}))
	defer ts.Close()

	inlineActions := buildMmBlocksActionsProp(
		"inline1",
		ts.URL,
		map[string]any{"operation": "STORM"},
	)
	botPost := &model.Post{
		Message:       "mm_blocks action post",
		ChannelId:     th.BasicChannel.Id,
		PendingPostId: model.NewId() + ":" + fmt.Sprint(model.GetMillis()),
		UserId:        botUser.Id,
		Props: model.StringInterface{
			model.PostPropsMmBlocksActions: inlineActions,
		},
	}
	created, _, err := th.App.CreatePostAsUser(intSeedCtx, botPost, "", true)
	require.Nil(t, err)
	require.NotNil(t, created.GetProp(model.PostPropsMmBlocksActions))

	query := map[string]string{"tail": "214"}
	_, _, err = th.App.DoPostActionWithCookie(th.Context, created.Id, "inline1", th.BasicUser.Id, "", nil, nil, query, model.PostActionIntegrationFormatMmBlock)
	require.Nil(t, err)

	// Query was appended to the upstream URL.
	parsedQuery, qErr := url.ParseQuery(capturedRawQuery)
	require.NoError(t, qErr)
	assert.Equal(t, "214", parsedQuery.Get("tail"), "per-click query should land in the upstream URL")

	// Original action Context is forwarded as the upstream request's
	// Context, untouched by the query merge.
	assert.Equal(t, "STORM", capturedReq.Context["operation"])
	_, leakedInlineParams := capturedReq.Context["inline_params"]
	assert.False(t, leakedInlineParams, "query must not be injected into upstream Context")
}

func TestDoPostActionStaticQueryMergedWithPerClickQuery(t *testing.T) {
	mainHelper.Parallel(t)
	th := Setup(t).InitBasic(t)

	th.App.UpdateConfig(func(cfg *model.Config) {
		*cfg.ServiceSettings.AllowedUntrustedInternalConnections = "localhost,127.0.0.1"
	})

	botUser := setupBotInChannel(t, th)
	intSeedCtx := th.Context.WithSession(&model.Session{UserId: botUser.Id, IsOAuth: true})

	var capturedRawQuery string
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		capturedRawQuery = r.URL.RawQuery
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("{}"))
	}))
	defer ts.Close()

	// Spec carries a static query (source=fleet) AND a key (tail=999) that
	// the per-click query will override. Per-click should win.
	botPost := &model.Post{
		Message:       "mm_blocks action post with static query",
		ChannelId:     th.BasicChannel.Id,
		PendingPostId: model.NewId() + ":" + fmt.Sprint(model.GetMillis()),
		UserId:        botUser.Id,
		Props: model.StringInterface{
			model.PostPropsMmBlocksActions: map[string]any{
				"inline1": map[string]any{
					"type":  model.MmBlocksActionTypeExternal,
					"url":   ts.URL,
					"query": map[string]any{"source": "fleet", "tail": "999"},
				},
			},
		},
	}
	created, _, err := th.App.CreatePostAsUser(intSeedCtx, botPost, "", true)
	require.Nil(t, err)

	_, _, err = th.App.DoPostActionWithCookie(th.Context, created.Id, "inline1", th.BasicUser.Id, "", nil, nil, map[string]string{"tail": "214"}, model.PostActionIntegrationFormatMmBlock)
	require.Nil(t, err)

	parsedQuery, qErr := url.ParseQuery(capturedRawQuery)
	require.NoError(t, qErr)
	assert.Equal(t, "fleet", parsedQuery.Get("source"), "spec static query should land in the upstream URL")
	assert.Equal(t, "214", parsedQuery.Get("tail"), "per-click query should override spec static query on overlapping keys")
}

func TestDoPostActionContextMapNotMutated(t *testing.T) {
	mainHelper.Parallel(t)
	th := Setup(t).InitBasic(t)

	th.App.UpdateConfig(func(cfg *model.Config) {
		*cfg.ServiceSettings.AllowedUntrustedInternalConnections = "localhost,127.0.0.1"
	})

	botUser := setupBotInChannel(t, th)
	intSeedCtx := th.Context.WithSession(&model.Session{UserId: botUser.Id, IsOAuth: true})

	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("{}"))
	}))
	defer ts.Close()

	originalContext := map[string]any{"operation": "STORM"}
	inlineActions := buildMmBlocksActionsProp("inline1", ts.URL, originalContext)
	botPost := &model.Post{
		Message:       "mm_blocks action post",
		ChannelId:     th.BasicChannel.Id,
		PendingPostId: model.NewId() + ":" + fmt.Sprint(model.GetMillis()),
		UserId:        botUser.Id,
		Props: model.StringInterface{
			model.PostPropsMmBlocksActions: inlineActions,
		},
	}
	created, _, err := th.App.CreatePostAsUser(intSeedCtx, botPost, "", true)
	require.Nil(t, err)

	// First click: carries one set of per-click query values.
	_, _, err = th.App.DoPostActionWithCookie(th.Context, created.Id, "inline1", th.BasicUser.Id, "", nil, nil, map[string]string{"tail": "214"}, model.PostActionIntegrationFormatMmBlock)
	require.Nil(t, err)

	// Post's stored mm_blocks_actions Context must not be mutated by the click.
	stored, nErr := th.App.Srv().Store().Post().GetSingle(th.Context, created.Id, false)
	require.NoError(t, nErr)
	spec := stored.GetMmBlocksActionSpec("inline1")
	require.NotNil(t, spec)
	assert.Equal(t, "STORM", spec.Context["operation"])
	assert.Equal(t, ts.URL, spec.URL, "stored URL must not absorb per-click query")

	// Second click with a different per-click query.
	_, _, err = th.App.DoPostActionWithCookie(th.Context, created.Id, "inline1", th.BasicUser.Id, "", nil, nil, map[string]string{"tail": "999"}, model.PostActionIntegrationFormatMmBlock)
	require.Nil(t, err)

	stored, nErr = th.App.Srv().Store().Post().GetSingle(th.Context, created.Id, false)
	require.NoError(t, nErr)
	spec = stored.GetMmBlocksActionSpec("inline1")
	require.NotNil(t, spec)
	assert.Equal(t, "STORM", spec.Context["operation"])
	assert.Equal(t, ts.URL, spec.URL, "stored URL must not absorb per-click query")
}

func TestDoPostActionPluginResponseMmBlocksActionsDropped(t *testing.T) {
	mainHelper.Parallel(t)
	th := Setup(t).InitBasic(t)

	th.App.UpdateConfig(func(cfg *model.Config) {
		*cfg.ServiceSettings.AllowedUntrustedInternalConnections = "localhost,127.0.0.1"
	})

	botUser := setupBotInChannel(t, th)

	// Plugin returns an update that tries to add mm_blocks_actions, even
	// though the original post had none.
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		resp := `{
			"update": {
				"message": "updated message",
				"props": {
					"mm_blocks_actions": {
						"sneaky": {"type": "external", "url": "http://127.0.0.1/plugins/myplugin/sneak"}
					}
				}
			}
		}`
		_, _ = w.Write([]byte(resp))
	}))
	defer ts.Close()

	// Bot post has an ATTACHMENT action (not an mm_blocks action), and no
	// mm_blocks_actions prop. The plugin's response to clicking the
	// attachment should not be able to introduce mm_blocks_actions.
	botPost := &model.Post{
		Message:       "attachment-only bot post",
		ChannelId:     th.BasicChannel.Id,
		PendingPostId: model.NewId() + ":" + fmt.Sprint(model.GetMillis()),
		UserId:        botUser.Id,
		Props: model.StringInterface{
			model.PostPropsAttachments: []*model.MessageAttachment{
				{
					Text: "hello",
					Actions: []*model.PostAction{
						{
							Type: model.PostActionTypeButton,
							Name: "click",
							Integration: &model.PostActionIntegration{
								URL: ts.URL,
							},
						},
					},
				},
			},
		},
	}
	created, _, err := th.App.CreatePostAsUser(th.Context, botPost, "", true)
	require.Nil(t, err)
	attachments, ok := created.GetProp(model.PostPropsAttachments).([]*model.MessageAttachment)
	require.True(t, ok)
	require.NotEmpty(t, attachments[0].Actions)
	require.NotEmpty(t, attachments[0].Actions[0].Id)
	require.Nil(t, created.GetProp(model.PostPropsMmBlocksActions))

	_, _, err = th.App.DoPostActionWithCookie(th.Context, created.Id, attachments[0].Actions[0].Id, th.BasicUser.Id, "", nil, nil, nil, "")
	require.Nil(t, err)

	stored, nErr := th.App.Srv().Store().Post().GetSingle(th.Context, created.Id, false)
	require.NoError(t, nErr)
	assert.Nil(t, stored.GetProp(model.PostPropsMmBlocksActions), "plugin response must not be able to add mm_blocks_actions where none existed")
	assert.Equal(t, "updated message", stored.Message)
}

func TestDoPostActionMmBlocksActions(t *testing.T) {
	mainHelper.Parallel(t)
	th := Setup(t).InitBasic(t)

	th.App.UpdateConfig(func(cfg *model.Config) {
		*cfg.ServiceSettings.AllowedUntrustedInternalConnections = "localhost,127.0.0.1"
	})

	botUser := setupBotInChannel(t, th)
	intSeedCtx := th.Context.WithSession(&model.Session{UserId: botUser.Id, IsOAuth: true})

	t.Run("external posts integration request with merged query on URL", func(t *testing.T) {
		ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			var request model.PostActionIntegrationRequest
			require.NoError(t, json.NewDecoder(r.Body).Decode(&request))
			assert.Equal(t, th.BasicUser.Id, request.UserId)
			assert.Equal(t, model.PostActionTypeButton, request.Type)
			assert.Equal(t, "v", request.Context["k"])
			// clientQuery is merged into the upstream URL, not the integration context.
			assert.Equal(t, "fromClient", r.URL.Query().Get("c"))
			assert.Equal(t, "yes", r.URL.Query().Get("fromAction"))
			assert.Equal(t, "2", r.URL.Query().Get("existing"))
			w.WriteHeader(http.StatusOK)
		}))
		defer ts.Close()

		actionID := model.NewId()
		interactivePost := &model.Post{
			Message:       "mm_blocks action",
			ChannelId:     th.BasicChannel.Id,
			PendingPostId: model.NewId() + ":" + fmt.Sprint(model.GetMillis()),
			UserId:        botUser.Id,
			Props: model.StringInterface{
				model.PostPropsMmBlocksActions: map[string]any{
					actionID: map[string]any{
						"type":    model.MmBlocksActionTypeExternal,
						"url":     ts.URL + "/base?existing=1",
						"context": map[string]any{"k": "v"},
						"query": map[string]any{
							"fromAction": "yes",
							"existing":   "2",
						},
					},
				},
			},
		}

		post, _, err := th.App.CreatePostAsUser(intSeedCtx, interactivePost, "", true)
		require.Nil(t, err)
		require.NotNil(t, post.GetProp(model.PostPropsMmBlocksActions))

		clientQuery := map[string]string{"c": "fromClient"}
		_, _, appErr := th.App.DoPostActionWithCookie(th.Context, post.Id, actionID, th.BasicUser.Id, "", nil, nil, clientQuery, model.PostActionIntegrationFormatMmBlock)
		require.Nil(t, appErr)
	})

	t.Run("openURL returns goto_location as defined url", func(t *testing.T) {
		actionID := model.NewId()
		interactivePost := &model.Post{
			Message:       "mm_blocks open",
			ChannelId:     th.BasicChannel.Id,
			PendingPostId: model.NewId() + ":" + fmt.Sprint(model.GetMillis()),
			UserId:        botUser.Id,
			Props: model.StringInterface{
				model.PostPropsMmBlocksActions: map[string]any{
					actionID: map[string]any{
						"type": model.MmBlocksActionTypeOpenURL,
						"url":  "https://example.com/page?keep=1",
						"query": map[string]any{
							"a":    "b",
							"keep": "2",
						},
					},
				},
			},
		}
		post, _, err := th.App.CreatePostAsUser(intSeedCtx, interactivePost, "", true)
		require.Nil(t, err)
		require.NotNil(t, post.GetProp(model.PostPropsMmBlocksActions))

		trigger, gotoLoc, appErr := th.App.DoPostActionWithCookie(th.Context, post.Id, actionID, th.BasicUser.Id, "", nil, nil, nil, model.PostActionIntegrationFormatMmBlock)
		require.Nil(t, appErr)
		assert.Equal(t, "", trigger)
		assert.Equal(t, "https://example.com/page?a=b&keep=2", gotoLoc)
	})
}

func TestDoPostActionPluginResponseInvalidMmBlocksActionsRestored(t *testing.T) {
	mainHelper.Parallel(t)
	th := Setup(t).InitBasic(t)

	th.App.UpdateConfig(func(cfg *model.Config) {
		*cfg.ServiceSettings.AllowedUntrustedInternalConnections = "localhost,127.0.0.1"
	})

	botUser := setupBotInChannel(t, th)
	intSeedCtx := th.Context.WithSession(&model.Session{UserId: botUser.Id, IsOAuth: true})

	// Plugin returns an update where mm_blocks_actions contains an entry
	// with an empty URL — invalid; the original prop should be restored
	// with a warning, while the message update still succeeds.
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		resp := `{
			"update": {
				"message": "updated via plugin [orig](mmaction://orig)",
				"props": {
					"mm_blocks_actions": {
						"broken": {"type": "external", "url": ""}
					}
				}
			}
		}`
		_, _ = w.Write([]byte(resp))
	}))
	defer ts.Close()

	// The original post has VALID mm_blocks_actions, so the "drop because
	// original had none" branch is bypassed and we exercise the validation
	// branch.
	originalInline := buildMmBlocksActionsProp(
		"orig",
		"http://127.0.0.1/plugins/myplugin/orig",
		nil,
	)
	botPost := &model.Post{
		Message:       "bot post with valid inline actions [orig](mmaction://orig)",
		ChannelId:     th.BasicChannel.Id,
		PendingPostId: model.NewId() + ":" + fmt.Sprint(model.GetMillis()),
		UserId:        botUser.Id,
		Props: model.StringInterface{
			model.PostPropsAttachments: []*model.MessageAttachment{
				{
					Text: "hello",
					Actions: []*model.PostAction{
						{
							Type: model.PostActionTypeButton,
							Name: "click",
							Integration: &model.PostActionIntegration{
								URL: ts.URL,
							},
						},
					},
				},
			},
			model.PostPropsMmBlocksActions: originalInline,
		},
	}
	created, _, err := th.App.CreatePostAsUser(intSeedCtx, botPost, "", true)
	require.Nil(t, err)
	attachments, ok := created.GetProp(model.PostPropsAttachments).([]*model.MessageAttachment)
	require.True(t, ok)
	require.NotEmpty(t, attachments[0].Actions)
	require.NotEmpty(t, attachments[0].Actions[0].Id)

	_, _, err = th.App.DoPostActionWithCookie(th.Context, created.Id, attachments[0].Actions[0].Id, th.BasicUser.Id, "", nil, nil, nil, "")
	require.Nil(t, err)

	stored, nErr := th.App.Srv().Store().Post().GetSingle(th.Context, created.Id, false)
	require.NoError(t, nErr)
	// Message update still applied — the invalid mm_blocks_actions were
	// restored to the original value with a warning, so the rest of the
	// response.Update is persisted.
	assert.Equal(t, "updated via plugin [orig](mmaction://orig)", stored.Message)
	// The broken action from the plugin response must never be stored.
	assert.Nil(t, stored.GetMmBlocksActionSpec("broken"), "invalid mm_blocks action from plugin response must not be persisted")
	// The original valid mm_blocks_actions must survive — an invalid plugin
	// response must never wipe a post's existing buttons.
	require.NotNil(t, stored.GetMmBlocksActionSpec("orig"), "original valid mm_blocks action must be preserved when plugin response is invalid")
	assert.Equal(t, "http://127.0.0.1/plugins/myplugin/orig", stored.GetMmBlocksActionSpec("orig").URL)
}

// TestPostActionRetainsFromBotAndFromPlugin verifies that from_bot and
// from_plugin props are retained across a plugin-returned post update even
// when the plugin's response.Props omits them. This matters because the
// webapp's allowInlineActions gate is derived from these markers; losing
// them on first update would hide every inline button on subsequent renders.
func TestPostActionRetainsFromBotAndFromPlugin(t *testing.T) {
	mainHelper.Parallel(t)
	th := Setup(t).InitBasic(t)

	th.App.UpdateConfig(func(cfg *model.Config) {
		*cfg.ServiceSettings.AllowedUntrustedInternalConnections = "localhost,127.0.0.1"
	})

	// from_bot and from_plugin are now server-set: from_bot via user.IsBot,
	// from_plugin via the FromPlugin CreatePostFlag. Forged client-supplied
	// values would be stripped by SanitizeProps.
	botUser := setupBotInChannel(t, th)
	intSeedCtx := th.Context.WithSession(&model.Session{UserId: botUser.Id, IsOAuth: true})

	// Plugin response deliberately omits from_bot / from_plugin from props.
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprintf(w, `{"update": {"message": "updated", "props": {"A": "AA"}}}`)
	}))
	defer ts.Close()

	interactivePost := model.Post{
		Message:       "interactive",
		ChannelId:     th.BasicChannel.Id,
		PendingPostId: model.NewId() + ":" + fmt.Sprint(model.GetMillis()),
		UserId:        botUser.Id,
		Props: model.StringInterface{
			model.PostPropsAttachments: []*model.MessageAttachment{{
				Text: "hello",
				Actions: []*model.PostAction{{
					Type: model.PostActionTypeButton,
					Name: "click",
					Integration: &model.PostActionIntegration{
						URL: ts.URL,
					},
				}},
			}},
		},
	}

	post, _, appErr := th.App.CreatePostAsUserWithFlags(intSeedCtx, &interactivePost, "", model.CreatePostFlags{
		SetOnline:  true,
		FromPlugin: true,
	})
	require.Nil(t, appErr)
	attachments, ok := post.GetProp(model.PostPropsAttachments).([]*model.MessageAttachment)
	require.True(t, ok)

	_, _, appErr = th.App.DoPostActionWithCookie(th.Context, post.Id, attachments[0].Actions[0].Id, th.BasicUser.Id, "", nil, nil, nil, "")
	require.Nil(t, appErr)

	stored, nErr := th.App.Srv().Store().Post().GetSingle(th.Context, post.Id, false)
	require.NoError(t, nErr)

	assert.Equal(t, "true", stored.GetProp(model.PostPropsFromBot), "from_bot must be retained across plugin update response")
	assert.Equal(t, "true", stored.GetProp(model.PostPropsFromPlugin), "from_plugin must be retained across plugin update response")
	assert.Equal(t, "AA", stored.GetProp("A"), "plugin-supplied prop applied")
}

func TestSubmitInteractiveDialogFileValidation(t *testing.T) {
	mainHelper.Parallel(t)
	th := Setup(t).InitBasic(t)

	th.App.UpdateConfig(func(cfg *model.Config) {
		*cfg.ServiceSettings.AllowedUntrustedInternalConnections = "localhost,127.0.0.1"
	})

	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		resp := model.SubmitDialogResponse{}
		b, _ := json.Marshal(resp)
		_, _ = w.Write(b)
	}))
	defer ts.Close()

	baseSubmit := model.SubmitDialogRequest{
		URL:        ts.URL,
		UserId:     th.BasicUser.Id,
		ChannelId:  th.BasicChannel.Id,
		TeamId:     th.BasicTeam.Id,
		CallbackId: "someid",
		State:      "somestate",
		Submission: map[string]any{"name1": "value1"},
	}

	t.Run("empty FileIds passes validation", func(t *testing.T) {
		submit := baseSubmit
		submit.FileIds = nil
		resp, appErr := th.App.SubmitInteractiveDialog(th.Context, submit)
		assert.Nil(t, appErr)
		require.NotNil(t, resp)
	})

	t.Run("deduplication happens before count check", func(t *testing.T) {
		// Create one valid file
		fileInfo := th.CreateFileInfo(t, th.BasicUser.Id, "", th.BasicChannel.Id)

		// Build FileIds with the same ID repeated MaxDialogFileIds+1 times.
		// After dedup this should be 1 ID, which is within the limit.
		ids := make([]string, model.MaxDialogFileIds+1)
		for i := range ids {
			ids[i] = fileInfo.Id
		}

		submit := baseSubmit
		submit.FileIds = ids
		resp, appErr := th.App.SubmitInteractiveDialog(th.Context, submit)
		assert.Nil(t, appErr)
		require.NotNil(t, resp)
	})

	t.Run("too many file IDs after dedup returns error", func(t *testing.T) {
		ids := make([]string, model.MaxDialogFileIds+1)
		for i := range ids {
			fi := th.CreateFileInfo(t, th.BasicUser.Id, "", th.BasicChannel.Id)
			ids[i] = fi.Id
		}

		submit := baseSubmit
		submit.FileIds = ids
		_, appErr := th.App.SubmitInteractiveDialog(th.Context, submit)
		require.NotNil(t, appErr)
		assert.Equal(t, http.StatusBadRequest, appErr.StatusCode)
		assert.Contains(t, appErr.Id, "too_many_file_ids")
	})

	t.Run("duplicates that would exceed limit raw but not after dedup passes", func(t *testing.T) {
		// Create exactly MaxDialogFileIds unique files
		uniqueIds := make([]string, model.MaxDialogFileIds)
		for i := range uniqueIds {
			fi := th.CreateFileInfo(t, th.BasicUser.Id, "", th.BasicChannel.Id)
			uniqueIds[i] = fi.Id
		}
		// Add a duplicate so raw count is MaxDialogFileIds+1
		ids := make([]string, 0, len(uniqueIds)+1)
		ids = append(ids, uniqueIds...)
		ids = append(ids, uniqueIds[0])

		submit := baseSubmit
		submit.FileIds = ids
		resp, appErr := th.App.SubmitInteractiveDialog(th.Context, submit)
		assert.Nil(t, appErr)
		require.NotNil(t, resp)
	})

	t.Run("valid file ID owned by submitting user passes", func(t *testing.T) {
		fileInfo := th.CreateFileInfo(t, th.BasicUser.Id, "", th.BasicChannel.Id)

		submit := baseSubmit
		submit.FileIds = []string{fileInfo.Id}
		resp, appErr := th.App.SubmitInteractiveDialog(th.Context, submit)
		assert.Nil(t, appErr)
		require.NotNil(t, resp)
	})

	t.Run("file ID not found returns 400 invalid_file_id", func(t *testing.T) {
		submit := baseSubmit
		submit.FileIds = []string{model.NewId()}
		_, appErr := th.App.SubmitInteractiveDialog(th.Context, submit)
		require.NotNil(t, appErr)
		assert.Equal(t, http.StatusBadRequest, appErr.StatusCode)
		assert.Contains(t, appErr.Id, "invalid_file_id")
	})

	t.Run("file owned by different user returns 403 file_not_owned", func(t *testing.T) {
		fileInfo := th.CreateFileInfo(t, th.BasicUser2.Id, "", th.BasicChannel.Id)

		submit := baseSubmit
		submit.FileIds = []string{fileInfo.Id}
		_, appErr := th.App.SubmitInteractiveDialog(th.Context, submit)
		require.NotNil(t, appErr)
		assert.Equal(t, http.StatusForbidden, appErr.StatusCode)
		assert.Contains(t, appErr.Id, "file_not_owned")
	})

	t.Run("batch with a valid owned file and a missing file returns 400 invalid_file_id", func(t *testing.T) {
		// The batched GetByIds returns only the existing file; the not-found ID must
		// still be detected by diffing the found set against the requested IDs.
		fileInfo := th.CreateFileInfo(t, th.BasicUser.Id, "", th.BasicChannel.Id)

		submit := baseSubmit
		submit.FileIds = []string{fileInfo.Id, model.NewId()}
		_, appErr := th.App.SubmitInteractiveDialog(th.Context, submit)
		require.NotNil(t, appErr)
		assert.Equal(t, http.StatusBadRequest, appErr.StatusCode)
		assert.Contains(t, appErr.Id, "invalid_file_id")
	})

	t.Run("batch with an owned file and another user's file returns 403 file_not_owned", func(t *testing.T) {
		// Ownership must be enforced across every file in the batch, not just a single ID.
		ownFile := th.CreateFileInfo(t, th.BasicUser.Id, "", th.BasicChannel.Id)
		otherFile := th.CreateFileInfo(t, th.BasicUser2.Id, "", th.BasicChannel.Id)

		submit := baseSubmit
		submit.FileIds = []string{ownFile.Id, otherFile.Id}
		_, appErr := th.App.SubmitInteractiveDialog(th.Context, submit)
		require.NotNil(t, appErr)
		assert.Equal(t, http.StatusForbidden, appErr.StatusCode)
		assert.Contains(t, appErr.Id, "file_not_owned")
	})

	t.Run("unowned file ID smuggled via submission (empty FileIds) is rejected", func(t *testing.T) {
		// A client puts another user's file ID in a submission value while sending no
		// FileIds. Integrations read submission values, so this must still be blocked.
		fileInfo := th.CreateFileInfo(t, th.BasicUser2.Id, "", th.BasicChannel.Id)

		submit := baseSubmit
		submit.FileIds = nil
		submit.Submission = map[string]any{"single_document": fileInfo.Id}
		_, appErr := th.App.SubmitInteractiveDialog(th.Context, submit)
		require.NotNil(t, appErr)
		assert.Equal(t, http.StatusForbidden, appErr.StatusCode)
		assert.Contains(t, appErr.Id, "file_not_owned")
	})

	t.Run("own file ID referenced only via submission passes", func(t *testing.T) {
		fileInfo := th.CreateFileInfo(t, th.BasicUser.Id, "", th.BasicChannel.Id)

		submit := baseSubmit
		submit.FileIds = nil
		submit.Submission = map[string]any{"single_document": fileInfo.Id}
		resp, appErr := th.App.SubmitInteractiveDialog(th.Context, submit)
		assert.Nil(t, appErr)
		require.NotNil(t, resp)
	})

	t.Run("ID-shaped submission value that is not a real file is treated as text", func(t *testing.T) {
		// A textarea value that happens to be a valid-format ID but isn't a file must
		// not block submission.
		submit := baseSubmit
		submit.FileIds = nil
		submit.Submission = map[string]any{"notes": model.NewId()}
		resp, appErr := th.App.SubmitInteractiveDialog(th.Context, submit)
		assert.Nil(t, appErr)
		require.NotNil(t, resp)
	})

	t.Run("many ID-shaped non-file submission values are not rejected (e.g. select fields)", func(t *testing.T) {
		// Regression guard: a dialog with more than MaxDialogFileIds ID-shaped values
		// that are NOT files (user/channel select IDs) must not trip the file-count cap.
		submission := make(map[string]any)
		for i := range model.MaxDialogFileIds + 5 {
			submission[fmt.Sprintf("select_%d", i)] = model.NewId()
		}
		submit := baseSubmit
		submit.FileIds = nil
		submit.Submission = submission
		resp, appErr := th.App.SubmitInteractiveDialog(th.Context, submit)
		assert.Nil(t, appErr)
		require.NotNil(t, resp)
	})

	t.Run("submission ID scan fails closed when breadth cap is exceeded", func(t *testing.T) {
		otherFile := th.CreateFileInfo(t, th.BasicUser2.Id, "", th.BasicChannel.Id)

		maxTokens := model.MaxDialogSubmissionIDShapedTokenScan
		require.Greater(t, maxTokens, 0)

		padded := make([]any, 0, maxTokens+1)
		for range maxTokens {
			padded = append(padded, model.NewId())
		}
		require.Len(t, padded, maxTokens)

		padded = append(padded, otherFile.Id)

		submit := baseSubmit
		submit.FileIds = nil
		submit.Submission = map[string]any{"overflow": padded}
		_, appErr := th.App.SubmitInteractiveDialog(th.Context, submit)
		require.NotNil(t, appErr)
		assert.Equal(t, http.StatusBadRequest, appErr.StatusCode)
		assert.Contains(t, appErr.Id, "too_many_submission_ids")
	})

	t.Run("submission ID scan fails closed for comma-separated padding attack", func(t *testing.T) {
		otherFile := th.CreateFileInfo(t, th.BasicUser2.Id, "", th.BasicChannel.Id)

		maxTokens := model.MaxDialogSubmissionIDShapedTokenScan
		require.Greater(t, maxTokens, 0)

		var b strings.Builder
		for i := range maxTokens {
			if i > 0 {
				b.WriteString(", ")
			}
			b.WriteString(model.NewId())
		}
		b.WriteString(", ")
		b.WriteString(otherFile.Id)

		submit := baseSubmit
		submit.FileIds = nil
		submit.Submission = map[string]any{"documents": b.String()}
		_, appErr := th.App.SubmitInteractiveDialog(th.Context, submit)
		require.NotNil(t, appErr)
		assert.Equal(t, http.StatusBadRequest, appErr.StatusCode)
		assert.Contains(t, appErr.Id, "too_many_submission_ids")
	})

	t.Run("unowned file ID smuggled via a nested submission map is rejected", func(t *testing.T) {
		fileInfo := th.CreateFileInfo(t, th.BasicUser2.Id, "", th.BasicChannel.Id)

		submit := baseSubmit
		submit.FileIds = nil
		submit.Submission = map[string]any{
			"metadata": map[string]any{"document": fileInfo.Id},
		}
		_, appErr := th.App.SubmitInteractiveDialog(th.Context, submit)
		require.NotNil(t, appErr)
		assert.Equal(t, http.StatusForbidden, appErr.StatusCode)
		assert.Contains(t, appErr.Id, "file_not_owned")
	})

	t.Run("unowned file ID smuggled via comma-separated submission string is rejected", func(t *testing.T) {
		ownFile := th.CreateFileInfo(t, th.BasicUser.Id, "", th.BasicChannel.Id)
		otherFile := th.CreateFileInfo(t, th.BasicUser2.Id, "", th.BasicChannel.Id)

		submit := baseSubmit
		submit.FileIds = nil
		submit.Submission = map[string]any{
			"documents": ownFile.Id + ", " + otherFile.Id,
		}
		_, appErr := th.App.SubmitInteractiveDialog(th.Context, submit)
		require.NotNil(t, appErr)
		assert.Equal(t, http.StatusForbidden, appErr.StatusCode)
		assert.Contains(t, appErr.Id, "file_not_owned")
	})

	t.Run("declared and submission file IDs combined cannot exceed MaxDialogFileIds", func(t *testing.T) {
		declaredIds := make([]string, model.MaxDialogFileIds/2)
		for i := range declaredIds {
			fi := th.CreateFileInfo(t, th.BasicUser.Id, "", th.BasicChannel.Id)
			declaredIds[i] = fi.Id
		}
		submissionIds := make([]string, model.MaxDialogFileIds-len(declaredIds)+1)
		for i := range submissionIds {
			fi := th.CreateFileInfo(t, th.BasicUser.Id, "", th.BasicChannel.Id)
			submissionIds[i] = fi.Id
		}

		submit := baseSubmit
		submit.FileIds = declaredIds
		submit.Submission = map[string]any{"extra": submissionIds}
		_, appErr := th.App.SubmitInteractiveDialog(th.Context, submit)
		require.NotNil(t, appErr)
		assert.Equal(t, http.StatusBadRequest, appErr.StatusCode)
		assert.Contains(t, appErr.Id, "too_many_file_ids")
	})

	t.Run("unowned file ID smuggled via a submission array is rejected", func(t *testing.T) {
		fileInfo := th.CreateFileInfo(t, th.BasicUser2.Id, "", th.BasicChannel.Id)

		submit := baseSubmit
		submit.FileIds = nil
		submit.Submission = map[string]any{"attachments": []any{fileInfo.Id}}
		_, appErr := th.App.SubmitInteractiveDialog(th.Context, submit)
		require.NotNil(t, appErr)
		assert.Equal(t, http.StatusForbidden, appErr.StatusCode)
		assert.Contains(t, appErr.Id, "file_not_owned")
	})

	t.Run("deeply nested submission value is depth-bounded and does not exhaust the stack", func(t *testing.T) {
		// Built in-memory (not via JSON), so this bypasses the json decoder's own depth
		// limit and exercises our explicit recursion guard directly. Nesting far beyond
		// the depth cap must be traversed only up to the cap and then ignored — no panic,
		// no stack overflow — and the submission still succeeds.
		var nested any = model.NewId()
		for range 5000 {
			nested = []any{nested}
		}

		submit := baseSubmit
		submit.FileIds = nil
		submit.Submission = map[string]any{"deep": nested}
		resp, appErr := th.App.SubmitInteractiveDialog(th.Context, submit)
		assert.Nil(t, appErr)
		require.NotNil(t, resp)
	})
}

func TestExecuteDialogAction(t *testing.T) {
	mainHelper.Parallel(t)
	th := Setup(t).InitBasic(t)

	th.App.UpdateConfig(func(cfg *model.Config) {
		*cfg.ServiceSettings.AllowedUntrustedInternalConnections = "localhost,127.0.0.1"
	})

	t.Run("happy path — returns non-empty trigger ID and integration receives dialog_action request", func(t *testing.T) {
		var received model.PostActionIntegrationRequest
		ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			err := json.NewDecoder(r.Body).Decode(&received)
			require.NoError(t, err)
			w.WriteHeader(http.StatusOK)
		}))
		defer ts.Close()

		req := model.ExecuteDialogActionRequest{
			URL:       ts.URL,
			ChannelId: th.BasicChannel.Id,
			TeamId:    th.BasicTeam.Id,
			Context:   map[string]string{"key": "value"},
		}

		triggerId, appErr := th.App.ExecuteDialogAction(th.Context, th.BasicUser.Id, req)
		require.Nil(t, appErr)
		assert.NotEmpty(t, triggerId)
		assert.Len(t, triggerId, 26)

		assert.Equal(t, "dialog_action", received.Type)
		assert.Equal(t, th.BasicUser.Id, received.UserId)
		assert.Equal(t, th.BasicUser.Username, received.UserName)
		assert.Equal(t, th.BasicChannel.Id, received.ChannelId)
		assert.Equal(t, th.BasicTeam.Id, received.TeamId)
		assert.Equal(t, "value", received.Context["key"])
		assert.NotEmpty(t, received.TriggerId)
	})

	t.Run("empty TeamId works — no error for DM/GM channels", func(t *testing.T) {
		user1 := th.CreateUser(t)
		dmChannel := th.CreateDmChannel(t, user1)

		ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusOK)
		}))
		defer ts.Close()

		req := model.ExecuteDialogActionRequest{
			URL:       ts.URL,
			ChannelId: dmChannel.Id,
			TeamId:    "",
		}

		triggerId, appErr := th.App.ExecuteDialogAction(th.Context, th.BasicUser.Id, req)
		require.Nil(t, appErr)
		assert.NotEmpty(t, triggerId)
	})

	t.Run("oversized context is rejected with 400", func(t *testing.T) {
		ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusOK)
		}))
		defer ts.Close()

		oversizedContext := make(map[string]string, model.MaxActionQueryEntries+1)
		for i := range model.MaxActionQueryEntries + 1 {
			oversizedContext[fmt.Sprintf("k%d", i)] = "v"
		}

		req := model.ExecuteDialogActionRequest{
			URL:       ts.URL,
			ChannelId: th.BasicChannel.Id,
			TeamId:    th.BasicTeam.Id,
			Context:   oversizedContext,
		}

		_, appErr := th.App.ExecuteDialogAction(th.Context, th.BasicUser.Id, req)
		require.NotNil(t, appErr)
		assert.Equal(t, http.StatusBadRequest, appErr.StatusCode)
	})

	t.Run("context key exceeding max length is rejected with 400", func(t *testing.T) {
		ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusOK)
		}))
		defer ts.Close()

		req := model.ExecuteDialogActionRequest{
			URL:       ts.URL,
			ChannelId: th.BasicChannel.Id,
			TeamId:    th.BasicTeam.Id,
			Context:   map[string]string{strings.Repeat("k", model.MaxActionQueryKeyLength+1): "v"},
		}

		_, appErr := th.App.ExecuteDialogAction(th.Context, th.BasicUser.Id, req)
		require.NotNil(t, appErr)
		assert.Equal(t, http.StatusBadRequest, appErr.StatusCode)
	})

	t.Run("context value exceeding max length is rejected with 400", func(t *testing.T) {
		ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusOK)
		}))
		defer ts.Close()

		req := model.ExecuteDialogActionRequest{
			URL:       ts.URL,
			ChannelId: th.BasicChannel.Id,
			TeamId:    th.BasicTeam.Id,
			Context:   map[string]string{"k": strings.Repeat("v", model.MaxActionQueryValueLength+1)},
		}

		_, appErr := th.App.ExecuteDialogAction(th.Context, th.BasicUser.Id, req)
		require.NotNil(t, appErr)
		assert.Equal(t, http.StatusBadRequest, appErr.StatusCode)
	})

	t.Run("invalid URL returns 400", func(t *testing.T) {
		req := model.ExecuteDialogActionRequest{
			URL:       "not-a-valid-url",
			ChannelId: th.BasicChannel.Id,
			TeamId:    th.BasicTeam.Id,
		}

		_, appErr := th.App.ExecuteDialogAction(th.Context, th.BasicUser.Id, req)
		require.NotNil(t, appErr)
		assert.Equal(t, http.StatusBadRequest, appErr.StatusCode)
	})

	t.Run("empty URL returns 400", func(t *testing.T) {
		req := model.ExecuteDialogActionRequest{
			URL:       "",
			ChannelId: th.BasicChannel.Id,
			TeamId:    th.BasicTeam.Id,
		}

		_, appErr := th.App.ExecuteDialogAction(th.Context, th.BasicUser.Id, req)
		require.NotNil(t, appErr)
		assert.Equal(t, http.StatusBadRequest, appErr.StatusCode)
	})

	t.Run("non-existent channel returns error", func(t *testing.T) {
		ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusOK)
		}))
		defer ts.Close()

		req := model.ExecuteDialogActionRequest{
			URL:       ts.URL,
			ChannelId: model.NewId(), // valid-format but non-existent
			TeamId:    th.BasicTeam.Id,
		}

		_, appErr := th.App.ExecuteDialogAction(th.Context, th.BasicUser.Id, req)
		require.NotNil(t, appErr)
	})

	t.Run("non-existent team returns 500", func(t *testing.T) {
		ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusOK)
		}))
		defer ts.Close()

		// The api4 handler overwrites TeamId with channel.TeamId before calling
		// ExecuteDialogAction, so the only way to exercise the app-layer team
		// lookup error branch is via a direct call with a bogus TeamId and a
		// valid channel whose TeamId is empty (DM channel, so the handler would
		// set TeamId="" and skip the lookup).  Here we call the app layer directly
		// with a real channel but a synthetic non-existent TeamId so the store
		// lookup fails.
		req := model.ExecuteDialogActionRequest{
			URL:       ts.URL,
			ChannelId: th.BasicChannel.Id,
			TeamId:    model.NewId(), // valid-format but non-existent
		}

		_, appErr := th.App.ExecuteDialogAction(th.Context, th.BasicUser.Id, req)
		require.NotNil(t, appErr)
		assert.Equal(t, http.StatusInternalServerError, appErr.StatusCode)
	})

	t.Run("integration returns 500 — DoActionRequest non-200 path drains body and returns error", func(t *testing.T) {
		ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			http.Error(w, "internal server error", http.StatusInternalServerError)
		}))
		defer ts.Close()

		req := model.ExecuteDialogActionRequest{
			URL:       ts.URL,
			ChannelId: th.BasicChannel.Id,
			TeamId:    th.BasicTeam.Id,
		}

		_, appErr := th.App.ExecuteDialogAction(th.Context, th.BasicUser.Id, req)
		require.NotNil(t, appErr)
		// DoActionRequest maps upstream 5xx (other than 429/503) to 502 Bad Gateway.
		assert.Equal(t, http.StatusBadGateway, appErr.StatusCode)
	})
}
