// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {WebSocketTypes} from 'mattermost-redux/action_types';

import configureStore from 'store';

import {TestHelper} from 'utils/test_helper';

import {makeMapStateToProps} from './index';

describe('components/markdown/index', () => {
    const currentUser = TestHelper.getUserMock({id: 'current_user_id'});
    const team = TestHelper.getTeamMock({id: 'team_id'});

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
            },
        });
    }

    function receiveTyping(store: ReturnType<typeof makeStore>) {
        store.dispatch({
            type: WebSocketTypes.TYPING,
            data: {id: 'other_channel_id', userId: 'other_user_id', now: Date.now()},
        });
    }

    test('uses the browser location and subpath as siteURL, not the configured SiteURL', () => {
        window.basename = '/subpath';
        const store = makeStore();
        const mapStateToProps = makeMapStateToProps();

        expect(mapStateToProps(store.getState(), {message: 'hello'}).siteURL).toBe('http://localhost:8065/subpath');
    });

    test('does not re-read siteURL on later store changes', () => {
        window.basename = '/subpath';
        const store = makeStore();
        const mapStateToProps = makeMapStateToProps();

        const before = mapStateToProps(store.getState(), {message: 'hello'});
        window.basename = '/moved';
        receiveTyping(store);
        const after = mapStateToProps(store.getState(), {message: 'hello'});

        expect(after.siteURL).toBe('http://localhost:8065/subpath');
        expect(after.siteURL).toBe(before.siteURL);
    });
});
