// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package app

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/v8/channels/app/platform"
)

// BenchmarkChannelMentionsBroadcastHook measures the hub-side cost of delivering one posted
// event with three channel mentions to 1,000 connections: 10 users with 100 sessions each,
// all members of the mentioned channels.
func BenchmarkChannelMentionsBroadcastHook(b *testing.B) {
	th := Setup(b).InitBasic(b)

	const users, connsPerUser = 10, 100
	channelMentions := map[string]any{}
	channels := make([]*model.Channel, 0, 3)
	for range 3 {
		channel := th.CreateChannel(b, th.BasicTeam)
		channels = append(channels, channel)
		channelMentions[channel.Name] = map[string]any{"id": channel.Id, "display_name": channel.DisplayName}
	}

	conns := make([]*platform.WebConn, 0, users*connsPerUser)
	for range users {
		user := th.CreateUser(b)
		th.LinkUserToTeam(b, user, th.BasicTeam)
		for _, channel := range channels {
			th.AddUserToChannel(b, user, channel)
		}
		for range connsPerUser {
			wc := &platform.WebConn{Platform: th.Server.Platform(), Suite: th.App, UserId: user.Id}
			wc.SetSession(&model.Session{Id: model.NewId(), UserId: user.Id, Roles: model.SystemUserRoleId})
			conns = append(conns, wc)
		}
	}

	postJSON, err := th.BasicPost.ToJSON()
	require.NoError(b, err)
	event := model.NewWebSocketEvent(model.WebsocketEventPosted, "", th.BasicChannel.Id, "", nil, "")
	event.Add("post", postJSON)
	event = event.PrecomputeJSON()

	hook := &channelMentionsBroadcastHook{}
	args := map[string]any{"channel_mentions": channelMentions}

	for _, bc := range []struct {
		name     string
		newCache func() *platform.BroadcastHookCache
	}{
		{name: "per connection", newCache: func() *platform.BroadcastHookCache { return nil }},
		{name: "shared per broadcast", newCache: platform.NewBroadcastHookCache},
	} {
		b.Run(bc.name, func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				cache := bc.newCache()
				for _, wc := range conns {
					msg := platform.MakeHookedWebSocketEventWithCache(event, cache)
					if err := hook.Process(msg, wc, args); err != nil {
						b.Fatal(err)
					}
				}
			}
		})
	}
}
