// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {WebSocketTypes} from 'mattermost-redux/action_types';

import configureStore from 'store';

import {TestHelper} from 'utils/test_helper';

import {makeMapStateToProps} from './index';
import type {OwnProps} from './index';

describe('components/sidebar/sidebar_channel/sidebar_channel_menu/index', () => {
    const currentUser = TestHelper.getUserMock({id: 'current_user_id'});
    const team = TestHelper.getTeamMock({id: 'team_id', name: 'team-name'});
    const channel = TestHelper.getChannelMock({id: 'channel_id', team_id: team.id, name: 'channel-name'});

    const ownProps: OwnProps = {
        channel,
        channelLink: '/team-name/channels/channel-name',
        isUnread: false,
        onMenuToggle: jest.fn(),
    };

    const originalBasename = window.basename;

    afterEach(() => {
        window.basename = originalBasename;
    });

    function makeStore() {
        return configureStore({
            entities: {
                general: {
                    config: {SiteURL: 'https://configured.example.com'},
                },
                users: {
                    currentUserId: currentUser.id,
                    profiles: {[currentUser.id]: currentUser},
                },
                teams: {
                    currentTeamId: team.id,
                    teams: {[team.id]: team},
                },
                channels: {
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

    test('builds channelLink from the browser location and subpath, not the configured SiteURL', () => {
        window.basename = '/subpath';
        const store = makeStore();
        const mapStateToProps = makeMapStateToProps();

        expect(mapStateToProps(store.getState(), ownProps).channelLink).toBe('http://localhost:8065/subpath/team-name/channels/channel-name');
    });

    test('does not rebuild channelLink on unrelated store changes, but does when the link changes', () => {
        window.basename = '/subpath';
        const store = makeStore();
        const mapStateToProps = makeMapStateToProps();

        const before = mapStateToProps(store.getState(), ownProps);
        window.basename = '/moved';
        receiveTyping(store);
        const after = mapStateToProps(store.getState(), ownProps);

        expect(after.channelLink).toBe(before.channelLink);

        const renamed = mapStateToProps(store.getState(), {...ownProps, channelLink: '/team-name/channels/renamed'});

        expect(renamed.channelLink).toBe('http://localhost:8065/moved/team-name/channels/renamed');
    });

    test('keeps a separate channelLink for each menu instance', () => {
        window.basename = '/subpath';
        const store = makeStore();
        const firstMapStateToProps = makeMapStateToProps();
        const secondMapStateToProps = makeMapStateToProps();
        const otherOwnProps = {...ownProps, channelLink: '/team-name/channels/other-channel'};

        firstMapStateToProps(store.getState(), ownProps);
        secondMapStateToProps(store.getState(), otherOwnProps);
        window.basename = '/moved';
        receiveTyping(store);

        expect(firstMapStateToProps(store.getState(), ownProps).channelLink).toBe('http://localhost:8065/subpath/team-name/channels/channel-name');
        expect(secondMapStateToProps(store.getState(), otherOwnProps).channelLink).toBe('http://localhost:8065/subpath/team-name/channels/other-channel');
    });
});
