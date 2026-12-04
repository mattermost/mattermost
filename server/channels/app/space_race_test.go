// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package app

import (
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/mattermost/mattermost/server/public/model"
)

// A request reads a channel, checks it, and writes it later. These tests make the channel move to
// another space in between, by writing it directly, and check that the write is not applied.
func TestSpaceChildChangesAreConditionalOnTheSpaceTheyWereSeenIn(t *testing.T) {
	mainHelper.Parallel(t)

	th := Setup(t).InitBasic(t)
	enableSpaces(th)

	newSpace := func(t *testing.T) *model.Channel {
		t.Helper()
		id := model.NewId()
		space, appErr := th.App.CreateSpace(th.Context, &model.Channel{
			DisplayName: "Space " + id,
			Name:        "space-" + id,
			Type:        model.ChannelTypeOpen,
			TeamId:      th.BasicTeam.Id,
		}, th.BasicUser.Id)
		require.NoError(t, appErr)
		return space
	}
	spaceOf := func(t *testing.T, channelID string) string {
		t.Helper()
		channel, appErr := th.App.GetChannel(th.Context, channelID)
		require.Nil(t, appErr)
		return channel.SpaceId
	}
	moveBehindTheirBack := func(t *testing.T, channelID, from, to string) {
		t.Helper()
		changed, err := th.App.Srv().Store().Channel().SetSpaceIdIfCurrent([]string{channelID}, from, to)
		require.NoError(t, err)
		require.Equal(t, []string{channelID}, changed)
	}

	t.Run("adding children skips the ones put in another space meanwhile", func(t *testing.T) {
		space := newSpace(t)
		other := newSpace(t)
		free := th.CreateChannel(t, th.BasicTeam)
		taken := th.CreateChannel(t, th.BasicTeam)
		moveBehindTheirBack(t, taken.Id, "", other.Id)

		changed, err := th.App.SetChannelsSpace(th.Context, space.Id, []string{free.Id, taken.Id})
		require.NoError(t, err)

		assert.Equal(t, []string{free.Id}, changed)
		assert.Equal(t, space.Id, spaceOf(t, free.Id))
		assert.Equal(t, other.Id, spaceOf(t, taken.Id), "the channel that was moved first stays where it is")
	})

	t.Run("removing a child that moved to another space meanwhile removes nothing", func(t *testing.T) {
		space := newSpace(t)
		other := newSpace(t)
		child := th.CreateChannel(t, th.BasicTeam)
		moveBehindTheirBack(t, child.Id, "", space.Id)
		moveBehindTheirBack(t, child.Id, space.Id, other.Id)

		removed, err := th.App.RemoveChannelFromSpace(th.Context, child.Id, space.Id)
		require.NoError(t, err)

		assert.False(t, removed)
		assert.Equal(t, other.Id, spaceOf(t, child.Id))
	})

	tests := []struct {
		name string
		// seenIn is the space the request saw the channel in, and movedTo the space it is in by the time
		// it writes.
		seenIn, movedTo bool
		newSpace        func(space, other *model.Channel) string
		wantOK          bool
	}{
		{"removing from the space it was seen in", true, false, func(_, _ *model.Channel) string { return "" }, true},
		{"moving from the space it was seen in", true, false, func(_, other *model.Channel) string { return other.Id }, true},
		{"removing after it was moved elsewhere", true, true, func(_, _ *model.Channel) string { return "" }, false},
		{"moving after it was moved elsewhere", true, true, func(_, other *model.Channel) string { return other.Id }, false},
		{"adding after it was put in a space", false, true, func(space, _ *model.Channel) string { return space.Id }, false},
		{"adding when it is still in none", false, false, func(space, _ *model.Channel) string { return space.Id }, true},
	}
	for _, tc := range tests {
		t.Run("changing the space of a channel: "+tc.name, func(t *testing.T) {
			space := newSpace(t)
			other := newSpace(t)
			third := newSpace(t)
			channel := th.CreateChannel(t, th.BasicTeam)

			if tc.seenIn {
				moveBehindTheirBack(t, channel.Id, "", space.Id)
			}
			seen, appErr := th.App.GetChannel(th.Context, channel.Id)
			require.Nil(t, appErr)
			if tc.movedTo {
				from := seen.SpaceId
				moveBehindTheirBack(t, channel.Id, from, third.Id)
			}

			newSpaceID := tc.newSpace(space, other)
			err := th.App.ChangeChannelSpace(th.Context, seen, newSpaceID)

			if tc.wantOK {
				require.NoError(t, err)
				assert.Equal(t, newSpaceID, spaceOf(t, channel.Id))
				return
			}
			require.Error(t, err)
			appErr = model.AsAppError(err)
			assert.Equal(t, "app.space.child_changed.app_error", appErr.Id)
			assert.Equal(t, http.StatusConflict, appErr.StatusCode)
			assert.Equal(t, third.Id, spaceOf(t, channel.Id), "the move that won the race is kept")
		})
	}
}
