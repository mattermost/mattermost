// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import nock from 'nock';

import type {AccessControlPolicy} from '@mattermost/types/access_control';

import {AdminTypes} from 'mattermost-redux/action_types';
import * as AccessControlActions from 'mattermost-redux/actions/access_control';
import {Client4} from 'mattermost-redux/client';

import TestHelper from '../../test/test_helper';
import configureStore from '../../test/test_store';

describe('Actions.AccessControl', () => {
    let store = configureStore();

    beforeAll(() => {
        TestHelper.initBasic(Client4);
    });

    beforeEach(() => {
        store = configureStore();
    });

    afterAll(() => {
        TestHelper.tearDown();
    });

    describe('searchAccessControlPolicyChannels', () => {
        const channels = [
            {id: 'chan1', name: 'one', team_id: 'team1'},
            {id: 'chan2', name: 'two', team_id: 'team1'},
        ];
        const route = '/access_control_policies/policy1/resources/channels/search';

        it('posts term and opts, stores channel ids under the policy, and returns the data', async () => {
            let body: any;
            nock(Client4.getBaseRoute()).
                post(route, (b) => {
                    body = b;
                    return true;
                }).
                reply(200, {channels, total_count: 2});

            const result: any = await store.dispatch(AccessControlActions.searchAccessControlPolicyChannels('policy1', 'foo', {per_page: 5} as any));

            expect(body).toEqual({term: 'foo', per_page: 5});
            expect(result.error).toBeUndefined();
            expect(result.data).toEqual({channels, total_count: 2});

            const state = store.getState();
            expect(state.entities.admin.channelsForAccessControlPolicy.policy1).toEqual(['chan1', 'chan2']);
            expect(state.entities.channels.channels.chan1).toMatchObject({id: 'chan1', name: 'one'});
            expect(state.entities.channels.channels.chan2).toMatchObject({id: 'chan2', name: 'two'});
        });

        it('passes team_id as a query param when teamId is given', async () => {
            const scope = nock(Client4.getBaseRoute()).
                post(route).
                query({team_id: 'team1'}).
                reply(200, {channels: [channels[0]], total_count: 1});

            const result: any = await store.dispatch(AccessControlActions.searchAccessControlPolicyChannels('policy1', '', {} as any, 'team1'));

            expect(scope.isDone()).toBe(true);
            expect(result.data.total_count).toBe(1);
            expect(store.getState().entities.admin.channelsForAccessControlPolicy.policy1).toEqual(['chan1']);
        });

        it('stores an empty list for the policy when no channels match', async () => {
            nock(Client4.getBaseRoute()).
                post(route).
                reply(200, {channels: [], total_count: 0});

            const result: any = await store.dispatch(AccessControlActions.searchAccessControlPolicyChannels('policy1', 'zzz', {} as any));

            expect(result.error).toBeUndefined();
            expect(result.data).toEqual({channels: [], total_count: 0});
            expect(store.getState().entities.admin.channelsForAccessControlPolicy.policy1).toEqual([]);
        });

        it('returns the error and leaves state untouched on a server failure', async () => {
            nock(Client4.getBaseRoute()).
                post(route).
                reply(403, {message: 'forbidden'});

            const result: any = await store.dispatch(AccessControlActions.searchAccessControlPolicyChannels('policy1', 'foo', {} as any));

            expect(result.error).toBeDefined();
            expect(result.data).toBeUndefined();
            const state = store.getState();
            expect(state.entities.admin.channelsForAccessControlPolicy.policy1).toBeUndefined();
            expect(state.entities.channels.channels.chan1).toBeUndefined();
        });
    });

    describe('deleteAccessControlPolicy', () => {
        const policy = {id: 'policy1', name: 'Policy 1', type: 'team'} as AccessControlPolicy;

        const seedPolicy = () => {
            store.dispatch({type: AdminTypes.RECEIVED_ACCESS_CONTROL_POLICY, data: policy});
        };

        it('removes the policy from state and reports success on a 200 OK body', async () => {
            seedPolicy();
            expect(store.getState().entities.admin.accessControlPolicies.policy1).toBeDefined();

            nock(Client4.getBaseRoute()).
                delete('/access_control_policies/policy1').
                query(true).
                reply(200, {status: 'OK'});

            const result: any = await store.dispatch(AccessControlActions.deleteAccessControlPolicy('policy1'));

            expect(result.error).toBeUndefined();
            expect(store.getState().entities.admin.accessControlPolicies.policy1).toBeUndefined();
        });

        it('returns an error and keeps the policy on a server failure', async () => {
            seedPolicy();

            nock(Client4.getBaseRoute()).
                delete('/access_control_policies/policy1').
                query(true).
                reply(403, {message: 'forbidden'});

            const result: any = await store.dispatch(AccessControlActions.deleteAccessControlPolicy('policy1'));

            expect(result.error).toBeDefined();
            expect(store.getState().entities.admin.accessControlPolicies.policy1).toBeDefined();
        });
    });
});
