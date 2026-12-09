// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package email

import (
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/mattermost/mattermost/server/public/model"
)

func TestTeamAndChannelsInviteWording(t *testing.T) {
	th := Setup(t)

	channelA := &model.Channel{Id: model.NewId(), DisplayName: "Town"}
	channelB := &model.Channel{Id: model.NewId(), DisplayName: "Ops"}
	spaceA := &model.Channel{Id: model.NewId(), DisplayName: "Design"}
	spaceB := &model.Channel{Id: model.NewId(), DisplayName: "Sales"}
	spaceIDs := map[string]bool{spaceA.Id: true, spaceB.Id: true}

	tests := []struct {
		name         string
		channels     []*model.Channel
		spaceLookup  func() (map[string]bool, error)
		wantContains string
		wantNot      string
	}{
		{"one channel", []*model.Channel{channelA}, func() (map[string]bool, error) { return spaceIDs, nil }, "the Town Channel", "Space"},
		{"one space", []*model.Channel{spaceA}, func() (map[string]bool, error) { return spaceIDs, nil }, "the Design Space", "Channel"},
		{"several channels", []*model.Channel{channelA, channelB}, func() (map[string]bool, error) { return spaceIDs, nil }, "2 channels", "space"},
		{"several spaces", []*model.Channel{spaceA, spaceB}, func() (map[string]bool, error) { return spaceIDs, nil }, "2 spaces", "channels"},
		{"spaces and channels", []*model.Channel{spaceA, channelA}, func() (map[string]bool, error) { return spaceIDs, nil }, "2 channels and spaces", ""},
		{"no way to tell spaces apart", []*model.Channel{spaceA}, nil, "the Design Channel", "Space"},
		{"a failed lookup words them as channels", []*model.Channel{spaceA}, func() (map[string]bool, error) { return nil, errors.New("boom") }, "the Design Channel", "Space"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			th.service.spaceChannelIDs = tc.spaceLookup

			subject, title := th.service.teamAndChannelsInviteWording(InviteEmailData{
				Team:       &model.Team{DisplayName: "Engineering"},
				Channels:   tc.channels,
				SenderName: "Sam",
			})

			assert.Contains(t, subject, tc.wantContains)
			assert.Contains(t, title, tc.wantContains)
			assert.Contains(t, title, "Sam invited you to join")
			assert.Contains(t, title, "Engineering")
			if tc.wantNot != "" {
				assert.NotContains(t, title, tc.wantNot)
				assert.NotContains(t, subject, tc.wantNot)
			}
		})
	}
}

func TestGenerateHyperlinkForChannelsLinksSpacesToTheSpacesRoute(t *testing.T) {
	th := Setup(t)

	team, err := th.store.Team().Save(&model.Team{DisplayName: "Eng", Name: "eng" + model.NewId()[:8], Email: "success+" + model.NewId() + "@simulator.amazonses.com", Type: model.TeamOpen})
	require.NoError(t, err)

	channel, err := th.store.Channel().Save(th.Context, &model.Channel{TeamId: team.Id, DisplayName: "Town", Name: "town-" + model.NewId()[:8], Type: model.ChannelTypeOpen}, -1)
	require.NoError(t, err)
	space, err := th.store.Channel().Save(th.Context, &model.Channel{TeamId: team.Id, DisplayName: "Design", Name: "design-" + model.NewId()[:8], Type: model.ChannelTypeOpen}, -1)
	require.NoError(t, err)

	message := "see ~" + channel.Name + " and ~" + space.Name
	landingURL := "http://localhost:8065/landing#/" + team.Name

	tests := []struct {
		name        string
		spaceLookup func() (map[string]bool, error)
		wantChannel string
		wantSpace   string
	}{
		{
			name:        "a space is linked to the spaces route",
			spaceLookup: func() (map[string]bool, error) { return map[string]bool{space.Id: true}, nil },
			wantChannel: landingURL + "/channels/" + channel.Name,
			wantSpace:   landingURL + "/spaces/" + space.Name,
		},
		{
			name:        "without a lookup everything is a channel",
			spaceLookup: nil,
			wantChannel: landingURL + "/channels/" + channel.Name,
			wantSpace:   landingURL + "/channels/" + space.Name,
		},
		{
			name:        "a failed lookup falls back to channels",
			spaceLookup: func() (map[string]bool, error) { return nil, errors.New("boom") },
			wantChannel: landingURL + "/channels/" + channel.Name,
			wantSpace:   landingURL + "/channels/" + space.Name,
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			th.service.spaceChannelIDs = tc.spaceLookup

			result, err := th.service.GenerateHyperlinkForChannels(message, team.Name, landingURL)
			require.NoError(t, err)
			assert.Contains(t, result, "<a href='"+tc.wantChannel+"'>~"+channel.Name+"</a>")
			assert.Contains(t, result, "<a href='"+tc.wantSpace+"'>~"+space.Name+"</a>")
		})
	}
}
