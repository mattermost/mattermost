// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {TeamTypes, WebSocketTypes} from 'mattermost-redux/action_types';

import configureStore from 'store';

import {TestHelper} from 'utils/test_helper';

import {makeMapStateToProps} from './index';

describe('components/dot_menu/index', () => {
    const currentUser = TestHelper.getUserMock({id: 'current_user_id'});
    const team = TestHelper.getTeamMock({id: 'team_id', name: 'team-name'});
    const channel = TestHelper.getChannelMock({id: 'channel_id', team_id: team.id});
    const post = TestHelper.getPostMock({id: 'post_id', channel_id: channel.id, user_id: currentUser.id});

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
                },
                posts: {
                    posts: {[post.id]: post},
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

    test('builds teamUrl from the browser location and subpath, not the configured SiteURL', () => {
        window.basename = '/subpath';
        const store = makeStore();
        const mapStateToProps = makeMapStateToProps();

        expect(mapStateToProps(store.getState(), {post}).teamUrl).toBe('http://localhost:8065/subpath/team-name');
    });

    test('does not rebuild teamUrl on unrelated store changes, but does when the team name changes', () => {
        window.basename = '/subpath';
        const store = makeStore();
        const mapStateToProps = makeMapStateToProps();

        const before = mapStateToProps(store.getState(), {post});
        window.basename = '/moved';
        receiveTyping(store);
        const after = mapStateToProps(store.getState(), {post});

        expect(after.teamUrl).toBe(before.teamUrl);

        store.dispatch({type: TeamTypes.RECEIVED_TEAM, data: {...team, name: 'renamed-team'}});

        expect(mapStateToProps(store.getState(), {post}).teamUrl).toBe('http://localhost:8065/moved/renamed-team');
    });
});
