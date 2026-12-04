// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package api4

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/mattermost/mattermost/server/public/model"
)

// spaceTestEnv is a server with Spaces on and three people in the basic team. th.Client is the basic
// user, who creates everything and so manages it. The second user manages what they are a member of
// and nothing else, which is how the default roles work. The outsider is in no team.
type spaceTestEnv struct {
	th       *TestHelper
	owner    *model.Client4
	user2    *model.Client4
	outsider *model.Client4
}

func setupSpaceTest(t *testing.T) *spaceTestEnv {
	t.Helper()

	th := SetupConfig(t, func(cfg *model.Config) {
		cfg.FeatureFlags.Spaces = true
	}).InitBasic(t)

	user2 := th.CreateClient()
	th.LoginBasic2WithClient(t, user2)

	outsiderUser := th.CreateUser(t)
	outsider := th.CreateClient()
	_, _, err := outsider.Login(context.Background(), outsiderUser.Email, outsiderUser.Password)
	require.NoError(t, err)

	return &spaceTestEnv{th: th, owner: th.Client, user2: user2, outsider: outsider}
}

func (e *spaceTestEnv) newSpace(t *testing.T, channelType model.ChannelType) *model.Channel {
	t.Helper()
	return e.newSpaceInTeam(t, e.th.BasicTeam.Id, channelType)
}

func (e *spaceTestEnv) newSpaceInTeam(t *testing.T, teamID string, channelType model.ChannelType) *model.Channel {
	t.Helper()
	return e.newSpaceWithPurpose(t, teamID, channelType, "")
}

func (e *spaceTestEnv) newSpaceWithPurpose(t *testing.T, teamID string, channelType model.ChannelType, purpose string) *model.Channel {
	t.Helper()
	id := model.NewId()
	space, resp, err := e.owner.CreateSpace(context.Background(), teamID, &model.Channel{
		DisplayName: "space_" + id,
		Name:        GenerateTestChannelName(),
		Type:        channelType,
		Purpose:     purpose,
	})
	require.NoError(t, err)
	CheckCreatedStatus(t, resp)
	return space
}

func (e *spaceTestEnv) newChannel(t *testing.T, channelType model.ChannelType) *model.Channel {
	t.Helper()
	return e.th.CreateChannelWithClient(t, e.owner, channelType)
}

// joinUser2 makes the second user a member, and so a manager, of the channel.
func (e *spaceTestEnv) joinUser2(t *testing.T, channel *model.Channel) {
	t.Helper()
	e.th.AddUserToChannel(t, e.th.BasicUser2, channel)
}

func (e *spaceTestEnv) spaceIDOf(t *testing.T, channelID string) string {
	t.Helper()
	channel, appErr := e.th.App.GetChannel(e.th.Context, channelID)
	require.Nil(t, appErr)
	return channel.SpaceId
}

func (e *spaceTestEnv) putInSpace(t *testing.T, space, child *model.Channel) {
	t.Helper()
	results, _, err := e.owner.AddSpaceChildren(context.Background(), space.Id, []string{child.Id})
	require.NoError(t, err)
	require.Len(t, results, 1)
	require.Empty(t, results[0].Error)
}

func TestCreateSpace(t *testing.T) {
	mainHelper.Parallel(t)

	t.Run("flag off", func(t *testing.T) {
		th := Setup(t).InitBasic(t)

		_, resp, err := th.Client.CreateSpace(context.Background(), th.BasicTeam.Id, &model.Channel{
			DisplayName: "Space", Name: GenerateTestChannelName(), Type: model.ChannelTypeOpen,
		})
		require.Error(t, err)
		CheckNotImplementedStatus(t, resp)
		CheckErrorID(t, err, "api.space.feature_disabled.app_error")
	})

	e := setupSpaceTest(t)
	th := e.th

	t.Run("no permission", func(t *testing.T) {
		_, resp, err := e.outsider.CreateSpace(context.Background(), th.BasicTeam.Id, &model.Channel{
			DisplayName: "Space", Name: GenerateTestChannelName(), Type: model.ChannelTypeOpen,
		})
		require.Error(t, err)
		CheckForbiddenStatus(t, resp)

		_, resp, err = e.outsider.CreateSpace(context.Background(), th.BasicTeam.Id, &model.Channel{
			DisplayName: "Space", Name: GenerateTestChannelName(), Type: model.ChannelTypePrivate,
		})
		require.Error(t, err)
		CheckForbiddenStatus(t, resp)
	})

	t.Run("without the create permission of its type", func(t *testing.T) {
		th.RemovePermissionFromRole(t, model.PermissionCreatePrivateChannel.Id, model.TeamUserRoleId)
		defer th.AddPermissionToRole(t, model.PermissionCreatePrivateChannel.Id, model.TeamUserRoleId)

		_, resp, err := e.user2.CreateSpace(context.Background(), th.BasicTeam.Id, &model.Channel{
			DisplayName: "Space", Name: GenerateTestChannelName(), Type: model.ChannelTypePrivate,
		})
		require.Error(t, err)
		CheckForbiddenStatus(t, resp)

		space, resp, err := e.user2.CreateSpace(context.Background(), th.BasicTeam.Id, &model.Channel{
			DisplayName: "Space", Name: GenerateTestChannelName(), Type: model.ChannelTypeOpen,
		})
		require.NoError(t, err)
		CheckCreatedStatus(t, resp)
		assert.Equal(t, model.ChannelTypeOpen, space.Type)
	})

	for _, tc := range []struct {
		name        string
		channelType model.ChannelType
	}{
		{"open", model.ChannelTypeOpen},
		{"private", model.ChannelTypePrivate},
	} {
		t.Run("creates an "+tc.name+" space", func(t *testing.T) {
			otherTeam := th.CreateTeam(t)

			space, resp, err := e.owner.CreateSpace(context.Background(), th.BasicTeam.Id, &model.Channel{
				DisplayName: "My space",
				Name:        GenerateTestChannelName(),
				Purpose:     "what it is for",
				Type:        tc.channelType,
				// The team of the path wins, and a space cannot be inside another one.
				TeamId:  otherTeam.Id,
				SpaceId: model.NewId(),
			})
			require.NoError(t, err)
			CheckCreatedStatus(t, resp)

			assert.Equal(t, th.BasicTeam.Id, space.TeamId)
			assert.Equal(t, tc.channelType, space.Type)
			assert.Equal(t, "what it is for", space.Purpose)
			assert.Empty(t, space.SpaceId)

			isSpace, err := th.App.IsSpaceChannel(th.Context, space.Id)
			require.NoError(t, err)
			assert.True(t, isSpace)

			_, appErr := th.App.GetChannelMember(th.Context, space.Id, th.BasicUser.Id)
			assert.Nil(t, appErr, "the creator is a member")

			spaces, _, err := e.owner.GetSpaces(context.Background(), th.BasicTeam.Id)
			require.NoError(t, err)
			require.True(t, containsSpace(spaces, space.Id))
		})
	}

	t.Run("body attributes outside the contract are not taken", func(t *testing.T) {
		space, _, err := e.owner.CreateSpace(context.Background(), th.BasicTeam.Id, &model.Channel{
			DisplayName:  "Space",
			Name:         GenerateTestChannelName(),
			Type:         model.ChannelTypePrivate,
			Discoverable: true,
		})
		require.NoError(t, err)
		assert.False(t, space.Discoverable)
	})

	t.Run("invalid input", func(t *testing.T) {
		for name, channel := range map[string]*model.Channel{
			"direct type":      {DisplayName: "Space", Name: GenerateTestChannelName(), Type: model.ChannelTypeDirect},
			"no type":          {DisplayName: "Space", Name: GenerateTestChannelName()},
			"no display name":  {Name: GenerateTestChannelName(), Type: model.ChannelTypeOpen},
			"name already set": {DisplayName: "Space", Name: th.BasicChannel.Name, Type: model.ChannelTypeOpen},
		} {
			t.Run(name, func(t *testing.T) {
				_, resp, err := e.owner.CreateSpace(context.Background(), th.BasicTeam.Id, channel)
				require.Error(t, err)
				CheckBadRequestStatus(t, resp)
			})
		}
	})
}

func containsSpace(spaces []*model.SpaceSummary, id string) bool {
	for _, space := range spaces {
		if space.Id == id {
			return true
		}
	}
	return false
}

func findSpace(spaces []*model.SpaceSummary, id string) *model.SpaceSummary {
	for _, space := range spaces {
		if space.Id == id {
			return space
		}
	}
	return nil
}

func TestGetSpaces(t *testing.T) {
	mainHelper.Parallel(t)

	t.Run("flag off", func(t *testing.T) {
		th := Setup(t).InitBasic(t)

		_, resp, err := th.Client.GetSpaces(context.Background(), th.BasicTeam.Id)
		require.Error(t, err)
		CheckNotImplementedStatus(t, resp)
	})

	e := setupSpaceTest(t)
	th := e.th

	t.Run("a user who cannot view the team is refused", func(t *testing.T) {
		_, resp, err := e.outsider.GetSpaces(context.Background(), th.BasicTeam.Id)
		require.Error(t, err)
		CheckForbiddenStatus(t, resp)
	})

	t.Run("an invalid team id", func(t *testing.T) {
		_, resp, err := e.owner.GetSpaces(context.Background(), "junk")
		require.Error(t, err)
		CheckBadRequestStatus(t, resp)
	})

	t.Run("no spaces is an empty list and not null", func(t *testing.T) {
		emptyTeam := th.CreateTeam(t)

		r, err := e.owner.DoAPIGet(context.Background(), "/teams/"+emptyTeam.Id+"/spaces", "")
		require.NoError(t, err)
		defer closeBody(r)
		var raw json.RawMessage
		require.NoError(t, json.NewDecoder(r.Body).Decode(&raw))
		assert.JSONEq(t, "[]", string(raw))
	})

	t.Run("what the user can see", func(t *testing.T) {
		openSpace := e.newSpace(t, model.ChannelTypeOpen)
		privateSpace := e.newSpace(t, model.ChannelTypePrivate)
		memberPrivateSpace := e.newSpace(t, model.ChannelTypePrivate)
		e.joinUser2(t, memberPrivateSpace)
		const labelPurpose = "what the private space is for"
		labelSpace := e.newSpaceWithPurpose(t, th.BasicTeam.Id, model.ChannelTypePrivate, labelPurpose)
		hiddenSpace := e.newSpace(t, model.ChannelTypePrivate)
		otherTeam := th.CreateTeam(t)
		otherTeamSpace := e.newSpaceInTeam(t, otherTeam.Id, model.ChannelTypeOpen)

		// A private space that the second user is not in, referenced by a channel that they are in.
		child := e.newChannel(t, model.ChannelTypeOpen)
		e.joinUser2(t, child)
		e.putInSpace(t, labelSpace, child)

		spaces, resp, err := e.user2.GetSpaces(context.Background(), th.BasicTeam.Id)
		require.NoError(t, err)
		CheckOKStatus(t, resp)

		open := findSpace(spaces, openSpace.Id)
		require.NotNil(t, open)
		assert.False(t, open.IsMember)

		member := findSpace(spaces, memberPrivateSpace.Id)
		require.NotNil(t, member)
		assert.True(t, member.IsMember)

		label := findSpace(spaces, labelSpace.Id)
		require.NotNil(t, label, "a private space that a channel of the user belongs to is listed")
		assert.False(t, label.IsMember)
		assert.Equal(t, "", label.Purpose, "the purpose of a private space the user is not in is redacted")

		assert.Nil(t, findSpace(spaces, privateSpace.Id), "an unreferenced private space is hidden")
		assert.Nil(t, findSpace(spaces, hiddenSpace.Id), "an unreferenced private space is hidden")
		assert.Nil(t, findSpace(spaces, otherTeamSpace.Id), "spaces of other teams are not listed")

		// The owner is a member of everything that they created.
		ownerSpaces, _, err := e.owner.GetSpaces(context.Background(), th.BasicTeam.Id)
		require.NoError(t, err)
		for _, space := range []*model.Channel{openSpace, privateSpace, memberPrivateSpace, labelSpace, hiddenSpace} {
			found := findSpace(ownerSpaces, space.Id)
			require.NotNil(t, found)
			assert.True(t, found.IsMember)
		}
		ownerLabel := findSpace(ownerSpaces, labelSpace.Id)
		require.NotNil(t, ownerLabel)
		assert.Equal(t, labelPurpose, ownerLabel.Purpose, "a member sees the purpose")
	})
}

func TestAddSpaceChildren(t *testing.T) {
	mainHelper.Parallel(t)

	t.Run("flag off", func(t *testing.T) {
		th := Setup(t).InitBasic(t)

		_, resp, err := th.Client.AddSpaceChildren(context.Background(), th.BasicChannel.Id, []string{th.BasicChannel2.Id})
		require.Error(t, err)
		CheckNotImplementedStatus(t, resp)
	})

	e := setupSpaceTest(t)
	th := e.th
	ctx := context.Background()

	t.Run("the list of channels", func(t *testing.T) {
		space := e.newSpace(t, model.ChannelTypeOpen)

		_, resp, err := e.owner.AddSpaceChildren(ctx, space.Id, []string{})
		require.Error(t, err)
		CheckBadRequestStatus(t, resp)

		_, resp, err = e.owner.AddSpaceChildren(ctx, space.Id, nil)
		require.Error(t, err)
		CheckBadRequestStatus(t, resp)

		ids := make([]string, 201)
		for i := range ids {
			ids[i] = model.NewId()
		}
		_, resp, err = e.owner.AddSpaceChildren(ctx, space.Id, ids)
		require.Error(t, err)
		CheckBadRequestStatus(t, resp)

		// The cap itself is allowed and each channel is judged on its own.
		results, _, err := e.owner.AddSpaceChildren(ctx, space.Id, ids[:200])
		require.NoError(t, err)
		require.Len(t, results, 200)
		for _, result := range results {
			assert.Equal(t, "api.space.child.not_found", result.Error)
		}
	})

	t.Run("the space", func(t *testing.T) {
		child := e.newChannel(t, model.ChannelTypeOpen)

		_, resp, err := e.owner.AddSpaceChildren(ctx, model.NewId(), []string{child.Id})
		require.Error(t, err)
		CheckNotFoundStatus(t, resp)

		_, resp, err = e.owner.AddSpaceChildren(ctx, "junk", []string{child.Id})
		require.Error(t, err)
		CheckBadRequestStatus(t, resp)
	})

	for _, tc := range []struct {
		name              string
		manageSpace       bool
		manageChild       bool
		childType         model.ChannelType
		spaceType         model.ChannelType
		expectedError     string
		expectedForbidden bool
	}{
		{name: "manages both", manageSpace: true, manageChild: true, childType: model.ChannelTypeOpen, spaceType: model.ChannelTypeOpen},
		{name: "manages both, private", manageSpace: true, manageChild: true, childType: model.ChannelTypePrivate, spaceType: model.ChannelTypePrivate},
		{name: "manages the space only, open child", manageSpace: true, childType: model.ChannelTypeOpen, spaceType: model.ChannelTypeOpen, expectedError: "api.space.child.no_permission"},
		{name: "manages the space only, private child", manageSpace: true, childType: model.ChannelTypePrivate, spaceType: model.ChannelTypeOpen, expectedError: "api.space.child.not_found"},
		{name: "manages the child only, open space", manageChild: true, childType: model.ChannelTypeOpen, spaceType: model.ChannelTypeOpen, expectedForbidden: true},
		{name: "manages the child only, private space", manageChild: true, childType: model.ChannelTypeOpen, spaceType: model.ChannelTypePrivate, expectedForbidden: true},
		{name: "manages neither", childType: model.ChannelTypeOpen, spaceType: model.ChannelTypeOpen, expectedForbidden: true},
		{name: "manages neither, private child", childType: model.ChannelTypePrivate, spaceType: model.ChannelTypePrivate, expectedForbidden: true},
	} {
		t.Run("user "+tc.name, func(t *testing.T) {
			space := e.newSpace(t, tc.spaceType)
			child := e.newChannel(t, tc.childType)
			if tc.manageSpace {
				e.joinUser2(t, space)
			}
			if tc.manageChild {
				e.joinUser2(t, child)
			}

			results, resp, err := e.user2.AddSpaceChildren(ctx, space.Id, []string{child.Id})

			if tc.expectedForbidden {
				require.Error(t, err)
				CheckForbiddenStatus(t, resp)
				assert.Empty(t, e.spaceIDOf(t, child.Id))
				return
			}

			require.NoError(t, err)
			CheckOKStatus(t, resp)
			require.Len(t, results, 1)
			assert.Equal(t, child.Id, results[0].ChannelId)
			assert.Equal(t, tc.expectedError, results[0].Error)
			if tc.expectedError == "" {
				assert.Equal(t, space.Id, e.spaceIDOf(t, child.Id))
			} else {
				assert.Empty(t, e.spaceIDOf(t, child.Id))
			}
		})
	}

	t.Run("the system admin manages everything", func(t *testing.T) {
		space := e.newSpace(t, model.ChannelTypePrivate)
		child := e.newChannel(t, model.ChannelTypePrivate)

		results, _, err := th.SystemAdminClient.AddSpaceChildren(ctx, space.Id, []string{child.Id})
		require.NoError(t, err)
		require.Len(t, results, 1)
		assert.Empty(t, results[0].Error)
		assert.Equal(t, space.Id, e.spaceIDOf(t, child.Id))
	})

	t.Run("results follow the order of the request and each channel is judged on its own", func(t *testing.T) {
		space := e.newSpace(t, model.ChannelTypeOpen)
		otherSpace := e.newSpace(t, model.ChannelTypeOpen)
		otherTeam := th.CreateTeam(t)

		ok1 := e.newChannel(t, model.ChannelTypeOpen)
		ok2 := e.newChannel(t, model.ChannelTypePrivate)
		inOtherSpace := e.newChannel(t, model.ChannelTypeOpen)
		e.putInSpace(t, otherSpace, inOtherSpace)
		alreadyHere := e.newChannel(t, model.ChannelTypeOpen)
		e.putInSpace(t, space, alreadyHere)
		crossTeam := th.CreateChannelWithClientAndTeam(t, e.owner, model.ChannelTypeOpen, otherTeam.Id)
		archived := e.newChannel(t, model.ChannelTypeOpen)
		_, err := e.owner.DeleteChannel(ctx, archived.Id)
		require.NoError(t, err)
		anotherSpace := e.newSpace(t, model.ChannelTypeOpen)
		direct, _, err := e.owner.CreateDirectChannel(ctx, th.BasicUser.Id, th.BasicUser2.Id)
		require.NoError(t, err)
		missing := model.NewId()

		ids := []string{ok1.Id, missing, inOtherSpace.Id, ok2.Id, crossTeam.Id, space.Id, anotherSpace.Id, alreadyHere.Id, "junk", archived.Id, direct.Id, ok1.Id}
		results, resp, err := e.owner.AddSpaceChildren(ctx, space.Id, ids)
		require.NoError(t, err)
		CheckOKStatus(t, resp)
		require.Len(t, results, len(ids))

		expected := []string{
			"",
			"api.space.child.not_found",
			"api.space.child_in_other_space",
			"",
			"app.space.validate_child.different_team.app_error",
			"app.space.validate_child.same_channel.app_error",
			"app.space.validate_child.child_is_space.app_error",
			"",
			"api.space.child.not_found",
			"app.space.validate_child.child_archived.app_error",
			"api.space.child.no_permission",
			"",
		}
		for i, id := range ids {
			assert.Equal(t, id, results[i].ChannelId)
			assert.Equal(t, expected[i], results[i].Error, "channel %d", i)
		}

		assert.Equal(t, space.Id, e.spaceIDOf(t, ok1.Id))
		assert.Equal(t, space.Id, e.spaceIDOf(t, ok2.Id))
		assert.Equal(t, otherSpace.Id, e.spaceIDOf(t, inOtherSpace.Id), "a channel of another space is not moved")
		assert.Empty(t, e.spaceIDOf(t, crossTeam.Id))
		assert.Empty(t, e.spaceIDOf(t, anotherSpace.Id))
		assert.Empty(t, e.spaceIDOf(t, space.Id))
		assert.Empty(t, e.spaceIDOf(t, archived.Id))
	})

	t.Run("a channel that is not a space cannot take children", func(t *testing.T) {
		notASpace := e.newChannel(t, model.ChannelTypeOpen)
		child := e.newChannel(t, model.ChannelTypeOpen)

		results, _, err := e.owner.AddSpaceChildren(ctx, notASpace.Id, []string{child.Id})
		require.NoError(t, err)
		require.Len(t, results, 1)
		assert.Equal(t, "app.space.validate_child.not_a_space.app_error", results[0].Error)
		assert.Empty(t, e.spaceIDOf(t, child.Id))
	})

	t.Run("an archived space cannot take children", func(t *testing.T) {
		space := e.newSpace(t, model.ChannelTypeOpen)
		child := e.newChannel(t, model.ChannelTypeOpen)
		_, err := e.owner.DeleteChannel(ctx, space.Id)
		require.NoError(t, err)

		results, _, err := e.owner.AddSpaceChildren(ctx, space.Id, []string{child.Id})
		require.NoError(t, err)
		require.Len(t, results, 1)
		assert.Equal(t, "app.space.validate_child.space_archived.app_error", results[0].Error)
	})

	t.Run("a private channel the user cannot read looks like a channel that does not exist", func(t *testing.T) {
		space := e.newSpace(t, model.ChannelTypeOpen)
		e.joinUser2(t, space)
		hidden := e.newChannel(t, model.ChannelTypePrivate)
		inOtherSpace := e.newChannel(t, model.ChannelTypePrivate)
		e.putInSpace(t, e.newSpace(t, model.ChannelTypeOpen), inOtherSpace)

		results, _, err := e.user2.AddSpaceChildren(ctx, space.Id, []string{hidden.Id, inOtherSpace.Id, model.NewId()})
		require.NoError(t, err)
		require.Len(t, results, 3)
		for _, result := range results {
			assert.Equal(t, "api.space.child.not_found", result.Error)
		}
	})
}

func TestRemoveSpaceChild(t *testing.T) {
	mainHelper.Parallel(t)

	t.Run("flag off", func(t *testing.T) {
		th := Setup(t).InitBasic(t)

		resp, err := th.Client.RemoveSpaceChild(context.Background(), th.BasicChannel.Id, th.BasicChannel2.Id)
		require.Error(t, err)
		CheckNotImplementedStatus(t, resp)
	})

	e := setupSpaceTest(t)
	th := e.th
	ctx := context.Background()

	for _, tc := range []struct {
		name        string
		manageSpace bool
		manageChild bool
		childType   model.ChannelType
		spaceType   model.ChannelType
		status      int
		errorID     string
	}{
		{name: "manages both", manageSpace: true, manageChild: true, childType: model.ChannelTypeOpen, spaceType: model.ChannelTypeOpen, status: http.StatusOK},
		{name: "manages the space only", manageSpace: true, childType: model.ChannelTypeOpen, spaceType: model.ChannelTypeOpen, status: http.StatusOK},
		{name: "manages the space only, private child it cannot read", manageSpace: true, childType: model.ChannelTypePrivate, spaceType: model.ChannelTypePrivate, status: http.StatusOK},
		{name: "manages the child only", manageChild: true, childType: model.ChannelTypeOpen, spaceType: model.ChannelTypePrivate, status: http.StatusOK},
		{name: "manages the child only, private", manageChild: true, childType: model.ChannelTypePrivate, spaceType: model.ChannelTypeOpen, status: http.StatusOK},
		{name: "manages neither", childType: model.ChannelTypeOpen, spaceType: model.ChannelTypeOpen, status: http.StatusForbidden, errorID: "api.space.child.remove_no_permission"},
		{name: "manages neither, private child it cannot read", childType: model.ChannelTypePrivate, spaceType: model.ChannelTypeOpen, status: http.StatusNotFound, errorID: "api.space.child.not_found"},
	} {
		t.Run("user "+tc.name, func(t *testing.T) {
			space := e.newSpace(t, tc.spaceType)
			child := e.newChannel(t, tc.childType)
			e.putInSpace(t, space, child)
			if tc.manageSpace {
				e.joinUser2(t, space)
			}
			if tc.manageChild {
				e.joinUser2(t, child)
			}

			resp, err := e.user2.RemoveSpaceChild(ctx, space.Id, child.Id)

			require.Equal(t, tc.status, resp.StatusCode)
			if tc.status == http.StatusOK {
				require.NoError(t, err)
				assert.Empty(t, e.spaceIDOf(t, child.Id))
			} else {
				CheckErrorID(t, err, tc.errorID)
				assert.Equal(t, space.Id, e.spaceIDOf(t, child.Id))
			}
		})
	}

	t.Run("answers with the status", func(t *testing.T) {
		space := e.newSpace(t, model.ChannelTypeOpen)
		child := e.newChannel(t, model.ChannelTypeOpen)
		e.putInSpace(t, space, child)

		r, err := e.owner.DoAPIDelete(ctx, "/channels/"+space.Id+"/space/children/"+child.Id)
		require.NoError(t, err)
		defer closeBody(r)
		assert.Equal(t, http.StatusOK, r.StatusCode)
		body := model.MapFromJSON(r.Body)
		assert.Equal(t, model.StatusOk, body[model.STATUS])
	})

	t.Run("a channel that is not in the space", func(t *testing.T) {
		space := e.newSpace(t, model.ChannelTypeOpen)
		otherSpace := e.newSpace(t, model.ChannelTypeOpen)
		inOther := e.newChannel(t, model.ChannelTypeOpen)
		e.putInSpace(t, otherSpace, inOther)
		loose := e.newChannel(t, model.ChannelTypeOpen)

		for _, child := range []*model.Channel{inOther, loose} {
			resp, err := e.owner.RemoveSpaceChild(ctx, space.Id, child.Id)
			require.Error(t, err)
			CheckNotFoundStatus(t, resp)
			CheckErrorID(t, err, "api.space.child.not_found")
		}
		assert.Equal(t, otherSpace.Id, e.spaceIDOf(t, inOther.Id), "the other space keeps its child")
	})

	t.Run("missing channels and bad ids", func(t *testing.T) {
		space := e.newSpace(t, model.ChannelTypeOpen)

		resp, err := e.owner.RemoveSpaceChild(ctx, space.Id, model.NewId())
		require.Error(t, err)
		CheckNotFoundStatus(t, resp)

		resp, err = e.owner.RemoveSpaceChild(ctx, model.NewId(), th.BasicChannel.Id)
		require.Error(t, err)
		CheckNotFoundStatus(t, resp)

		resp, err = e.owner.RemoveSpaceChild(ctx, space.Id, "junk")
		require.Error(t, err)
		CheckBadRequestStatus(t, resp)
	})

	t.Run("a space that has been archived still lets go of its children", func(t *testing.T) {
		space := e.newSpace(t, model.ChannelTypeOpen)
		child := e.newChannel(t, model.ChannelTypeOpen)
		e.putInSpace(t, space, child)
		_, err := e.owner.DeleteChannel(ctx, space.Id)
		require.NoError(t, err)

		_, err = e.owner.RemoveSpaceChild(ctx, space.Id, child.Id)
		require.NoError(t, err)
		assert.Empty(t, e.spaceIDOf(t, child.Id))
	})
}

func TestPatchChannelSpaceId(t *testing.T) {
	mainHelper.Parallel(t)

	t.Run("flag off", func(t *testing.T) {
		th := Setup(t).InitBasic(t)

		_, resp, err := th.Client.PatchChannel(context.Background(), th.BasicChannel.Id, &model.ChannelPatch{SpaceId: new(model.NewId())})
		require.Error(t, err)
		CheckNotImplementedStatus(t, resp)

		// A patch that leaves the space as it is does not need the flag.
		_, _, err = th.Client.PatchChannel(context.Background(), th.BasicChannel.Id, &model.ChannelPatch{SpaceId: new(""), Purpose: new("still works")})
		require.NoError(t, err)
	})

	e := setupSpaceTest(t)
	th := e.th
	ctx := context.Background()

	for _, tc := range []struct {
		name        string
		manageSpace bool
		manageChild bool
		childType   model.ChannelType
		spaceType   model.ChannelType
		allowed     bool
	}{
		{name: "manages both", manageSpace: true, manageChild: true, childType: model.ChannelTypeOpen, spaceType: model.ChannelTypeOpen, allowed: true},
		{name: "manages both, private", manageSpace: true, manageChild: true, childType: model.ChannelTypePrivate, spaceType: model.ChannelTypePrivate, allowed: true},
		{name: "manages the space only", manageSpace: true, childType: model.ChannelTypeOpen, spaceType: model.ChannelTypeOpen},
		{name: "manages the child only", manageChild: true, childType: model.ChannelTypeOpen, spaceType: model.ChannelTypeOpen},
		{name: "manages neither", childType: model.ChannelTypeOpen, spaceType: model.ChannelTypeOpen},
	} {
		t.Run("add: user "+tc.name, func(t *testing.T) {
			space := e.newSpace(t, tc.spaceType)
			child := e.newChannel(t, tc.childType)
			if tc.manageSpace {
				e.joinUser2(t, space)
			}
			if tc.manageChild {
				e.joinUser2(t, child)
			}

			patched, resp, err := e.user2.PatchChannel(ctx, child.Id, &model.ChannelPatch{SpaceId: &space.Id})
			if !tc.allowed {
				require.Error(t, err)
				CheckForbiddenStatus(t, resp)
				assert.Empty(t, e.spaceIDOf(t, child.Id))
				return
			}
			require.NoError(t, err)
			assert.Equal(t, space.Id, patched.SpaceId)
			assert.Equal(t, space.Id, e.spaceIDOf(t, child.Id))
		})
	}

	for _, tc := range []struct {
		name        string
		manageSpace bool
		manageChild bool
		childType   model.ChannelType
		status      int
	}{
		{name: "manages both", manageSpace: true, manageChild: true, childType: model.ChannelTypeOpen, status: http.StatusOK},
		{name: "manages the space only", manageSpace: true, childType: model.ChannelTypeOpen, status: http.StatusOK},
		{name: "manages the child only", manageChild: true, childType: model.ChannelTypeOpen, status: http.StatusOK},
		{name: "manages the child only, private", manageChild: true, childType: model.ChannelTypePrivate, status: http.StatusOK},
		{name: "manages neither", childType: model.ChannelTypeOpen, status: http.StatusForbidden},
		{name: "manages neither, private child it cannot read", childType: model.ChannelTypePrivate, status: http.StatusNotFound},
	} {
		t.Run("remove: user "+tc.name, func(t *testing.T) {
			space := e.newSpace(t, model.ChannelTypeOpen)
			child := e.newChannel(t, tc.childType)
			e.putInSpace(t, space, child)
			if tc.manageSpace {
				e.joinUser2(t, space)
			}
			if tc.manageChild {
				e.joinUser2(t, child)
			}

			_, resp, err := e.user2.PatchChannel(ctx, child.Id, &model.ChannelPatch{SpaceId: new("")})
			require.Equal(t, tc.status, resp.StatusCode)
			if tc.status == http.StatusOK {
				require.NoError(t, err)
				assert.Empty(t, e.spaceIDOf(t, child.Id))
			} else {
				require.Error(t, err)
				assert.Equal(t, space.Id, e.spaceIDOf(t, child.Id))
			}
		})
	}

	for _, tc := range []struct {
		name           string
		manageOldSpace bool
		manageNewSpace bool
		manageChild    bool
		allowed        bool
	}{
		{name: "manages the child and the new space", manageNewSpace: true, manageChild: true, allowed: true},
		{name: "manages everything", manageOldSpace: true, manageNewSpace: true, manageChild: true, allowed: true},
		{name: "manages the child and the old space only", manageOldSpace: true, manageChild: true},
		{name: "manages the new space and the old space only", manageOldSpace: true, manageNewSpace: true},
		{name: "manages the child only", manageChild: true},
	} {
		t.Run("move: user "+tc.name, func(t *testing.T) {
			oldSpace := e.newSpace(t, model.ChannelTypeOpen)
			newSpace := e.newSpace(t, model.ChannelTypeOpen)
			child := e.newChannel(t, model.ChannelTypeOpen)
			e.putInSpace(t, oldSpace, child)
			if tc.manageOldSpace {
				e.joinUser2(t, oldSpace)
			}
			if tc.manageNewSpace {
				e.joinUser2(t, newSpace)
			}
			if tc.manageChild {
				e.joinUser2(t, child)
			}

			_, resp, err := e.user2.PatchChannel(ctx, child.Id, &model.ChannelPatch{SpaceId: &newSpace.Id})
			if tc.allowed {
				require.NoError(t, err)
				assert.Equal(t, newSpace.Id, e.spaceIDOf(t, child.Id))
			} else {
				require.Error(t, err)
				CheckForbiddenStatus(t, resp)
				assert.Equal(t, oldSpace.Id, e.spaceIDOf(t, child.Id))
			}
		})
	}

	t.Run("rejects what a space cannot hold", func(t *testing.T) {
		space := e.newSpace(t, model.ChannelTypeOpen)
		notASpace := e.newChannel(t, model.ChannelTypeOpen)
		child := e.newChannel(t, model.ChannelTypeOpen)
		otherTeam := th.CreateTeam(t)
		crossTeamSpace := e.newSpaceInTeam(t, otherTeam.Id, model.ChannelTypeOpen)
		otherSpace := e.newSpace(t, model.ChannelTypeOpen)

		for name, tc := range map[string]struct {
			channelID string
			spaceID   string
			errorID   string
		}{
			"a channel that is not a space":  {child.Id, notASpace.Id, "app.space.validate_child.not_a_space.app_error"},
			"a space of another team":        {child.Id, crossTeamSpace.Id, "app.space.validate_child.different_team.app_error"},
			"a space that does not exist":    {child.Id, model.NewId(), "app.space.validate_child.not_a_space.app_error"},
			"a space put into itself":        {space.Id, space.Id, "app.space.validate_child.same_channel.app_error"},
			"a space put into another space": {otherSpace.Id, space.Id, "app.space.validate_child.child_is_space.app_error"},
			"a channel put into itself":      {child.Id, child.Id, "app.space.validate_child.not_a_space.app_error"},
			"an id that is not an id at all": {child.Id, "junk", "app.space.validate_child.not_a_space.app_error"},
		} {
			t.Run(name, func(t *testing.T) {
				_, resp, err := e.owner.PatchChannel(ctx, tc.channelID, &model.ChannelPatch{SpaceId: &tc.spaceID})
				require.Error(t, err)
				CheckBadRequestStatus(t, resp)
				CheckErrorID(t, err, tc.errorID)
			})
		}
		assert.Empty(t, e.spaceIDOf(t, child.Id))
		assert.Empty(t, e.spaceIDOf(t, space.Id))
		assert.Empty(t, e.spaceIDOf(t, otherSpace.Id))
	})

	t.Run("space_id on its own that names the current space changes nothing and is accepted", func(t *testing.T) {
		space := e.newSpace(t, model.ChannelTypeOpen)
		child := e.newChannel(t, model.ChannelTypeOpen)
		e.putInSpace(t, space, child)
		before, appErr := th.App.GetChannel(th.Context, child.Id)
		require.Nil(t, appErr)

		patched, resp, err := e.owner.PatchChannel(ctx, child.Id, &model.ChannelPatch{SpaceId: &space.Id})
		require.NoError(t, err)
		CheckOKStatus(t, resp)
		assert.Equal(t, child.Id, patched.Id)
		assert.Equal(t, space.Id, patched.SpaceId)

		after, appErr := th.App.GetChannel(th.Context, child.Id)
		require.Nil(t, appErr)
		assert.Equal(t, before.UpdateAt, after.UpdateAt, "nothing was written")

		loose := e.newChannel(t, model.ChannelTypeOpen)
		patched, resp, err = e.owner.PatchChannel(ctx, loose.Id, &model.ChannelPatch{SpaceId: new("")})
		require.NoError(t, err)
		CheckOKStatus(t, resp)
		assert.Empty(t, patched.SpaceId)
	})

	t.Run("space_id on its own that names the current space still needs permission to patch the channel", func(t *testing.T) {
		space := e.newSpace(t, model.ChannelTypeOpen)
		child := e.newChannel(t, model.ChannelTypeOpen)
		e.putInSpace(t, space, child)

		_, resp, err := e.user2.PatchChannel(ctx, child.Id, &model.ChannelPatch{SpaceId: &space.Id})
		require.Error(t, err)
		CheckForbiddenStatus(t, resp)

		e.joinUser2(t, child)
		_, resp, err = e.user2.PatchChannel(ctx, child.Id, &model.ChannelPatch{SpaceId: &space.Id})
		require.NoError(t, err)
		CheckOKStatus(t, resp)
	})

	t.Run("a patch without space_id and without anything else is still a patch without changes", func(t *testing.T) {
		_, resp, err := e.owner.PatchChannel(ctx, e.newChannel(t, model.ChannelTypeOpen).Id, &model.ChannelPatch{})
		require.Error(t, err)
		CheckBadRequestStatus(t, resp)
	})

	t.Run("group constrained members are removed even when the change of space fails", func(t *testing.T) {
		th.App.Srv().SetLicense(model.NewTestLicenseSKU(model.LicenseShortSkuEnterprise))
		defer func() {
			require.Nil(t, th.App.Srv().RemoveLicense())
		}()

		group := th.CreateGroup(t)
		groupUser := th.CreateUser(t)
		th.LinkUserToTeam(t, groupUser, th.BasicTeam)
		_, appErr := th.App.UpsertGroupMember(group.Id, groupUser.Id)
		require.Nil(t, appErr)

		channel := e.newChannel(t, model.ChannelTypePrivate)
		e.joinUser2(t, channel)

		autoAdd := true
		_, resp, err := th.SystemAdminClient.LinkGroupSyncable(ctx, group.Id, channel.Id, model.GroupSyncableTypeChannel, &model.GroupSyncablePatch{AutoAdd: &autoAdd})
		require.NoError(t, err)
		CheckCreatedStatus(t, resp)

		// A space of another team passes the permission checks and is refused only when the space is
		// written, after the rest of the patch is committed.
		crossTeamSpace := e.newSpaceInTeam(t, th.CreateTeam(t).Id, model.ChannelTypeOpen)

		_, resp, err = th.SystemAdminClient.PatchChannel(ctx, channel.Id, &model.ChannelPatch{GroupConstrained: new(true), SpaceId: &crossTeamSpace.Id})
		require.Error(t, err)
		CheckBadRequestStatus(t, resp)
		CheckErrorID(t, err, "app.space.validate_child.different_team.app_error")

		stored, appErr := th.App.GetChannel(th.Context, channel.Id)
		require.Nil(t, appErr)
		require.NotNil(t, stored.GroupConstrained)
		require.True(t, *stored.GroupConstrained, "the group constraint was committed")
		assert.Empty(t, stored.SpaceId)

		require.Eventually(t, func() bool {
			_, memberResp, memberErr := th.SystemAdminClient.GetChannelMember(ctx, channel.Id, th.BasicUser2.Id, "")
			return memberErr != nil && memberResp.StatusCode == http.StatusNotFound
		}, 5*time.Second, 100*time.Millisecond, "the member who is in none of the groups is removed")
	})

	t.Run("space_id next to other changes", func(t *testing.T) {
		space := e.newSpace(t, model.ChannelTypeOpen)
		child := e.newChannel(t, model.ChannelTypeOpen)
		e.joinUser2(t, child)

		// The properties are allowed and the space is not: nothing is written.
		_, _, err := e.user2.PatchChannel(ctx, child.Id, &model.ChannelPatch{SpaceId: &space.Id, Purpose: new("new purpose")})
		require.Error(t, err)
		stored, appErr := th.App.GetChannel(th.Context, child.Id)
		require.Nil(t, appErr)
		assert.Empty(t, stored.SpaceId)
		assert.NotEqual(t, "new purpose", stored.Purpose)

		patched, _, err := e.owner.PatchChannel(ctx, child.Id, &model.ChannelPatch{SpaceId: &space.Id, Purpose: new("new purpose")})
		require.NoError(t, err)
		assert.Equal(t, space.Id, patched.SpaceId)
		assert.Equal(t, "new purpose", patched.Purpose)
	})

	t.Run("a patch that does not mention space_id leaves it alone", func(t *testing.T) {
		space := e.newSpace(t, model.ChannelTypeOpen)
		child := e.newChannel(t, model.ChannelTypeOpen)
		e.putInSpace(t, space, child)

		patched, _, err := e.owner.PatchChannel(ctx, child.Id, &model.ChannelPatch{Purpose: new("changed")})
		require.NoError(t, err)
		assert.Equal(t, space.Id, patched.SpaceId)
	})
}

func TestUpdateChannelDoesNotChangeSpace(t *testing.T) {
	mainHelper.Parallel(t)

	e := setupSpaceTest(t)
	ctx := context.Background()

	space := e.newSpace(t, model.ChannelTypeOpen)
	otherSpace := e.newSpace(t, model.ChannelTypeOpen)
	member := e.newChannel(t, model.ChannelTypeOpen)
	e.putInSpace(t, space, member)
	loose := e.newChannel(t, model.ChannelTypeOpen)

	for name, tc := range map[string]struct {
		channel *model.Channel
		sent    string
		want    string
	}{
		"set":    {loose, space.Id, ""},
		"change": {member, otherSpace.Id, space.Id},
		"clear":  {member, "", space.Id},
		"keep":   {member, space.Id, space.Id},
	} {
		t.Run(name, func(t *testing.T) {
			update := tc.channel.DeepCopy()
			update.SpaceId = tc.sent
			update.Header = "header " + name

			updated, _, err := e.owner.UpdateChannel(ctx, update)
			require.NoError(t, err)
			assert.Equal(t, tc.want, updated.SpaceId)
			assert.Equal(t, tc.want, e.spaceIDOf(t, tc.channel.Id))
			assert.Equal(t, "header "+name, updated.Header)
		})
	}
}

func TestCreateChannelWithSpaceId(t *testing.T) {
	mainHelper.Parallel(t)

	t.Run("flag off", func(t *testing.T) {
		th := Setup(t).InitBasic(t)

		_, resp, err := th.Client.CreateChannel(context.Background(), &model.Channel{
			DisplayName: "Channel", Name: GenerateTestChannelName(), Type: model.ChannelTypeOpen, TeamId: th.BasicTeam.Id, SpaceId: model.NewId(),
		})
		require.Error(t, err)
		CheckNotImplementedStatus(t, resp)
	})

	e := setupSpaceTest(t)
	th := e.th
	ctx := context.Background()

	newChannel := func(teamID string, channelType model.ChannelType, spaceID string) *model.Channel {
		return &model.Channel{
			DisplayName: "Channel", Name: GenerateTestChannelName(), Type: channelType, TeamId: teamID, SpaceId: spaceID,
		}
	}

	for _, tc := range []struct {
		name        string
		manageSpace bool
		channelType model.ChannelType
		spaceType   model.ChannelType
		allowed     bool
	}{
		{name: "manages the open space, open channel", manageSpace: true, channelType: model.ChannelTypeOpen, spaceType: model.ChannelTypeOpen, allowed: true},
		{name: "manages the open space, private channel", manageSpace: true, channelType: model.ChannelTypePrivate, spaceType: model.ChannelTypeOpen, allowed: true},
		{name: "manages the private space, open channel", manageSpace: true, channelType: model.ChannelTypeOpen, spaceType: model.ChannelTypePrivate, allowed: true},
		{name: "does not manage the open space", channelType: model.ChannelTypeOpen, spaceType: model.ChannelTypeOpen},
		{name: "does not manage the private space", channelType: model.ChannelTypeOpen, spaceType: model.ChannelTypePrivate},
	} {
		t.Run("user "+tc.name, func(t *testing.T) {
			space := e.newSpace(t, tc.spaceType)
			if tc.manageSpace {
				e.joinUser2(t, space)
			}

			created, resp, err := e.user2.CreateChannel(ctx, newChannel(th.BasicTeam.Id, tc.channelType, space.Id))
			if !tc.allowed {
				require.Error(t, err)
				CheckForbiddenStatus(t, resp)
				return
			}
			require.NoError(t, err)
			CheckCreatedStatus(t, resp)
			assert.Equal(t, space.Id, created.SpaceId)
			assert.Equal(t, space.Id, e.spaceIDOf(t, created.Id), "the channel is created already attached")
		})
	}

	t.Run("rejects what a space cannot hold", func(t *testing.T) {
		notASpace := e.newChannel(t, model.ChannelTypeOpen)
		otherTeam := th.CreateTeam(t)
		crossTeamSpace := e.newSpaceInTeam(t, otherTeam.Id, model.ChannelTypeOpen)

		for name, tc := range map[string]struct {
			spaceID string
			errorID string
		}{
			"a channel that is not a space": {notASpace.Id, "app.space.validate_child.not_a_space.app_error"},
			"a space of another team":       {crossTeamSpace.Id, "app.space.validate_child.different_team.app_error"},
			"a space that does not exist":   {model.NewId(), "app.space.validate_child.not_a_space.app_error"},
		} {
			t.Run(name, func(t *testing.T) {
				_, resp, err := e.owner.CreateChannel(ctx, newChannel(th.BasicTeam.Id, model.ChannelTypeOpen, tc.spaceID))
				require.Error(t, err)
				CheckBadRequestStatus(t, resp)
				CheckErrorID(t, err, tc.errorID)
			})
		}
	})

	t.Run("a channel without a space is as before", func(t *testing.T) {
		created, _, err := e.owner.CreateChannel(ctx, newChannel(th.BasicTeam.Id, model.ChannelTypeOpen, ""))
		require.NoError(t, err)
		assert.Empty(t, created.SpaceId)
	})
}

func TestSpaceChildResultsAreStable(t *testing.T) {
	mainHelper.Parallel(t)

	e := setupSpaceTest(t)
	space := e.newSpace(t, model.ChannelTypeOpen)
	child := e.newChannel(t, model.ChannelTypeOpen)

	missingID := model.NewId()

	r, err := e.owner.DoAPIPostJSON(context.Background(), "/channels/"+space.Id+"/space/children", map[string][]string{"channel_ids": {child.Id, missingID}})
	require.NoError(t, err)
	defer closeBody(r)

	var raw []map[string]any
	require.NoError(t, json.NewDecoder(r.Body).Decode(&raw))
	require.Len(t, raw, 2)
	assert.Equal(t, map[string]any{"channel_id": child.Id}, raw[0], "the error is left out for a channel that was added")
	assert.Equal(t, map[string]any{"channel_id": missingID, "error": "api.space.child.not_found"}, raw[1], fmt.Sprint(raw[1]))
}
