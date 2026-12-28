// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {Channel} from '@mattermost/types/channels';

import {SharedChannelTypes, WebSocketTypes} from 'mattermost-redux/action_types';

import configureStore from 'store';

import {TestHelper} from 'utils/test_helper';

import {makeMapStateToProps} from './index';

describe('components/channel_header/index', () => {
    const currentUser = TestHelper.getUserMock({id: 'current_user_id'});
    const team = TestHelper.getTeamMock({id: 'team_id'});

    function makeStore(channel: Channel) {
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
                    currentChannelId: channel.id,
                    channels: {[channel.id]: channel},
                    myMembers: {
                        [channel.id]: TestHelper.getChannelMembershipMock({channel_id: channel.id, user_id: currentUser.id}),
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
        const store = makeStore(TestHelper.getChannelMock({id: 'channel_id', team_id: team.id}));
        const mapStateToProps = makeMapStateToProps();

        const before = mapStateToProps(store.getState());
        receiveTyping(store);
        const after = mapStateToProps(store.getState());

        expect(after.remoteNames).toEqual([]);
        expect(after.remoteNames).toBe(before.remoteNames);
    });

    test('keeps the same remoteNames across unrelated store changes for a shared channel', () => {
        const channel = TestHelper.getChannelMock({id: 'channel_id', team_id: team.id, shared: true});
        const store = makeStore(channel);
        store.dispatch({
            type: SharedChannelTypes.RECEIVED_CHANNEL_REMOTES,
            data: {
                channelId: channel.id,
                remotes: [{name: 'remote1', display_name: 'Remote 1', create_at: 0, last_ping_at: 0, delete_at: 0}],
            },
        });
        const mapStateToProps = makeMapStateToProps();

        const before = mapStateToProps(store.getState());
        receiveTyping(store);
        const after = mapStateToProps(store.getState());

        expect(after.remoteNames).toEqual(['Remote 1']);
        expect(after.remoteNames).toBe(before.remoteNames);
    });
});
