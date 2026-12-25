// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {SharedChannelTypes, WebSocketTypes} from 'mattermost-redux/action_types';

import configureStore from 'store';

import {TestHelper} from 'utils/test_helper';

import {makeMapStateToProps} from './index';

describe('components/sidebar/sidebar_channel/sidebar_channel_link/index', () => {
    const currentUser = TestHelper.getUserMock({id: 'current_user_id'});
    const team = TestHelper.getTeamMock({id: 'team_id'});
    const channel = TestHelper.getChannelMock({id: 'channel_id', team_id: team.id});
    const sharedChannel = TestHelper.getChannelMock({id: 'shared_channel_id', team_id: team.id, shared: true});

    function makeStore() {
        return configureStore({
            entities: {
                users: {
                    currentUserId: currentUser.id,
                    profiles: {[currentUser.id]: currentUser},
                },
                teams: {
                    currentTeamId: team.id,
                    teams: {[team.id]: team},
                },
                channels: {
                    channels: {[channel.id]: channel, [sharedChannel.id]: sharedChannel},
                    myMembers: {
                        [channel.id]: TestHelper.getChannelMembershipMock({channel_id: channel.id, user_id: currentUser.id}),
                        [sharedChannel.id]: TestHelper.getChannelMembershipMock({channel_id: sharedChannel.id, user_id: currentUser.id}),
                    },
                },
            },
        });
    }

    function receiveTyping(store: ReturnType<typeof makeStore>) {
        store.dispatch({
            type: WebSocketTypes.TYPING,
            data: {id: 'other_channel_id', userId: 'other_user_id', now: Date.now()},
        });
    }

    test('keeps the same remoteNames across unrelated store changes for a channel that is not shared', () => {
        const store = makeStore();
        const mapStateToProps = makeMapStateToProps();

        const before = mapStateToProps(store.getState(), {channel});
        receiveTyping(store);
        const after = mapStateToProps(store.getState(), {channel});

        expect(after.remoteNames).toEqual([]);
        expect(after.remoteNames).toBe(before.remoteNames);
    });

    test('keeps the same remoteNames across unrelated store changes for a shared channel', () => {
        const store = makeStore();
        store.dispatch({
            type: SharedChannelTypes.RECEIVED_CHANNEL_REMOTES,
            data: {
                channelId: sharedChannel.id,
                remotes: [{name: 'remote1', display_name: 'Remote 1', create_at: 0, last_ping_at: 0, delete_at: 0}],
            },
        });
        const mapStateToProps = makeMapStateToProps();

        const before = mapStateToProps(store.getState(), {channel: sharedChannel});
        receiveTyping(store);
        const after = mapStateToProps(store.getState(), {channel: sharedChannel});

        expect(after.remoteNames).toEqual(['Remote 1']);
        expect(after.remoteNames).toBe(before.remoteNames);
    });
});
