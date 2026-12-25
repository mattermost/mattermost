// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {SharedChannelTypes, WebSocketTypes} from 'mattermost-redux/action_types';

import configureStore from 'store';

import {TestHelper} from 'utils/test_helper';

import {makeMapStateToProps} from './index';

describe('components/user_profile/index', () => {
    const localUser = TestHelper.getUserMock({id: 'local_user_id'});
    const remoteUser = TestHelper.getUserMock({id: 'remote_user_id', remote_id: 'remote_id'});

    function makeStore() {
        return configureStore({
            entities: {
                users: {
                    currentUserId: localUser.id,
                    profiles: {[localUser.id]: localUser, [remoteUser.id]: remoteUser},
                },
            },
        });
    }

    function receiveRemoteInfo(store: ReturnType<typeof makeStore>, displayName: string) {
        store.dispatch({
            type: SharedChannelTypes.RECEIVED_REMOTE_CLUSTER_INFO,
            data: {
                remoteId: 'remote_id',
                remoteInfo: {name: 'remote', display_name: displayName, create_at: 0, last_ping_at: 0, delete_at: 0},
            },
        });
    }

    function receiveTyping(store: ReturnType<typeof makeStore>) {
        store.dispatch({
            type: WebSocketTypes.TYPING,
            data: {id: 'channel_id', userId: 'other_user_id', now: Date.now()},
        });
    }

    test('keeps the same remoteNames across unrelated store changes for a local user', () => {
        const store = makeStore();
        const mapStateToProps = makeMapStateToProps();

        const before = mapStateToProps(store.getState(), {userId: localUser.id});
        receiveTyping(store);
        const after = mapStateToProps(store.getState(), {userId: localUser.id});

        expect(after.remoteNames).toEqual([]);
        expect(after.remoteNames).toBe(before.remoteNames);
    });

    test('keeps the same remoteNames across unrelated store changes for a remote user', () => {
        const store = makeStore();
        receiveRemoteInfo(store, 'Remote org');
        const mapStateToProps = makeMapStateToProps();

        const before = mapStateToProps(store.getState(), {userId: remoteUser.id});
        receiveTyping(store);
        const after = mapStateToProps(store.getState(), {userId: remoteUser.id});

        expect(after.remoteNames).toEqual(['Remote org']);
        expect(after.remoteNames).toBe(before.remoteNames);
    });

    test('updates remoteNames when the remote display name changes', () => {
        const store = makeStore();
        receiveRemoteInfo(store, 'Remote org');
        const mapStateToProps = makeMapStateToProps();

        mapStateToProps(store.getState(), {userId: remoteUser.id});
        receiveRemoteInfo(store, 'Renamed org');

        expect(mapStateToProps(store.getState(), {userId: remoteUser.id}).remoteNames).toEqual(['Renamed org']);
    });
});
