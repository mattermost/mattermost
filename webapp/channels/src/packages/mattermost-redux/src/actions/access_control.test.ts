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

    describe('searchAccessControlPolicies', () => {
        const route = '/access_control_policies/search';
        const policies = [
            {id: 'p1', name: 'Policy 1', type: 'parent'},
            {id: 'p2', name: 'Policy 2', type: 'parent'},
        ];

        it('posts the search params, stores policies, and returns the data', async () => {
            let body: any;
            nock(Client4.getBaseRoute()).
                post(route, (b) => {
                    body = b;
                    return true;
                }).
                reply(200, {policies, total: 2});

            const result: any = await store.dispatch(AccessControlActions.searchAccessControlPolicies('foo', 'parent', 'cursor1', 7));

            expect(result.error).toBeUndefined();
            expect(result.data).toEqual({policies, total: 2});
            expect(body).toMatchObject({term: 'foo', type: 'parent', cursor: {id: 'cursor1'}, limit: 7});
            expect(body.team_id).toBeUndefined();
            expect(Object.keys(store.getState().entities.admin.accessControlPolicies).sort()).toEqual(['p1', 'p2']);
            expect(store.getState().entities.admin.accessControlPolicies.p1).toMatchObject({id: 'p1', name: 'Policy 1'});
        });

        it('dispatches the search-received action with the policies only', async () => {
            nock(Client4.getBaseRoute()).
                post(route).
                query(true).
                reply(200, {policies, total: 2});

            const dispatched: any[] = [];
            const dispatch = (action: any) => {
                dispatched.push(action);
                return action;
            };
            const result: any = await AccessControlActions.searchAccessControlPolicies('', 'parent', '', 10)(dispatch as any, store.getState, undefined);

            expect(dispatched).toEqual([{type: AdminTypes.RECEIVED_ACCESS_CONTROL_POLICIES_SEARCH, data: policies}]);
            expect(result).toEqual({data: {policies, total: 2}});
        });

        it('returns the error, dispatches nothing and stores nothing on a server failure', async () => {
            nock(Client4.getBaseRoute()).
                post(route).
                query(true).
                reply(403, {message: 'forbidden'});

            const dispatched: any[] = [];
            const dispatch = (action: any) => {
                dispatched.push(action);
                return action;
            };
            const result: any = await AccessControlActions.searchAccessControlPolicies('foo', 'parent', '', 10)(dispatch as any, store.getState, undefined);

            expect(result.error).toBeDefined();
            expect(result.data).toBeUndefined();
            expect(dispatched).toEqual([]);
            expect(store.getState().entities.admin.accessControlPolicies).toEqual({});
        });
    });

    describe('searchPermissionPolicies', () => {
        const route = '/access_control_policies/search';
        const policies = [
            {id: 'p1', name: 'Policy 1', type: 'permission'},
            {id: 'p2', name: 'Policy 2', type: 'permission'},
        ];

        it('posts a permission-typed search, stores policies, and returns the data', async () => {
            let body: any;
            nock(Client4.getBaseRoute()).
                post(route, (b) => {
                    body = b;
                    return true;
                }).
                reply(200, {policies, total: 2});

            const result: any = await store.dispatch(AccessControlActions.searchPermissionPolicies('foo', 'cursor1', 7));

            expect(result.error).toBeUndefined();
            expect(result.data).toEqual({policies, total: 2});
            expect(body).toEqual({term: 'foo', type: 'permission', cursor: {id: 'cursor1'}, limit: 7});
            expect(Object.keys(store.getState().entities.admin.accessControlPolicies).sort()).toEqual(['p1', 'p2']);
            expect(store.getState().entities.admin.accessControlPolicies.p1).toMatchObject({id: 'p1', name: 'Policy 1'});
        });

        it('dispatches the search-received action with the policies only', async () => {
            nock(Client4.getBaseRoute()).
                post(route).
                query(true).
                reply(200, {policies, total: 2});

            const dispatched: any[] = [];
            const dispatch = (action: any) => {
                dispatched.push(action);
                return action;
            };
            const result: any = await AccessControlActions.searchPermissionPolicies('', '', 10)(dispatch as any, store.getState, undefined);

            expect(dispatched).toEqual([{type: AdminTypes.RECEIVED_ACCESS_CONTROL_POLICIES_SEARCH, data: policies}]);
            expect(result).toEqual({data: {policies, total: 2}});
        });

        it('returns the error, dispatches nothing and stores nothing on a server failure', async () => {
            nock(Client4.getBaseRoute()).
                post(route).
                query(true).
                reply(403, {message: 'forbidden'});

            const dispatched: any[] = [];
            const dispatch = (action: any) => {
                dispatched.push(action);
                return action;
            };
            const result: any = await AccessControlActions.searchPermissionPolicies('foo', '', 10)(dispatch as any, store.getState, undefined);

            expect(result.error).toBeDefined();
            expect(result.data).toBeUndefined();
            expect(dispatched).toEqual([]);
            expect(store.getState().entities.admin.accessControlPolicies).toEqual({});
        });
    });

    describe('searchTeamAccessControlPolicies', () => {
        const route = '/access_control_policies/search';
        const policies = [
            {id: 'p1', name: 'Policy 1', type: 'parent'},
            {id: 'p2', name: 'Policy 2', type: 'parent'},
        ];

        it('posts the search params with team_id, stores policies, and returns the data', async () => {
            let body: any;
            nock(Client4.getBaseRoute()).
                post(route, (b) => {
                    body = b;
                    return true;
                }).
                reply(200, {policies, total: 2});

            const result: any = await store.dispatch(AccessControlActions.searchTeamAccessControlPolicies('team1', 'foo', 'parent', 'cursor1', 7));

            expect(result.error).toBeUndefined();
            expect(result.data).toEqual({policies, total: 2});
            expect(body).toMatchObject({term: 'foo', type: 'parent', cursor: {id: 'cursor1'}, limit: 7, team_id: 'team1'});
            expect(Object.keys(store.getState().entities.admin.accessControlPolicies).sort()).toEqual(['p1', 'p2']);
            expect(store.getState().entities.admin.accessControlPolicies.p1).toMatchObject({id: 'p1', name: 'Policy 1'});
        });

        it('dispatches the search-received action with the policies only', async () => {
            nock(Client4.getBaseRoute()).
                post(route).
                query(true).
                reply(200, {policies, total: 2});

            const dispatched: any[] = [];
            const dispatch = (action: any) => {
                dispatched.push(action);
                return action;
            };
            const result: any = await AccessControlActions.searchTeamAccessControlPolicies('team1', '', 'parent', '', 10)(dispatch as any, store.getState, undefined);

            expect(dispatched).toEqual([{type: AdminTypes.RECEIVED_ACCESS_CONTROL_POLICIES_SEARCH, data: policies}]);
            expect(result).toEqual({data: {policies, total: 2}});
        });

        it('rejects an empty teamId without calling the server or dispatching', async () => {
            const scope = nock(Client4.getBaseRoute()).
                post(route).
                query(true).
                reply(200, {policies, total: 2});

            const dispatched: any[] = [];
            const dispatch = (action: any) => {
                dispatched.push(action);
                return action;
            };
            const result: any = await AccessControlActions.searchTeamAccessControlPolicies('', 'foo', 'parent', '', 10)(dispatch as any, store.getState, undefined);

            expect(result.data).toBeUndefined();
            expect(result.error).toBeInstanceOf(Error);
            expect(result.error.message).toBe('teamId is required for team-scoped policy search');
            expect(scope.isDone()).toBe(false);
            expect(dispatched).toEqual([]);
            expect(store.getState().entities.admin.accessControlPolicies).toEqual({});
            nock.cleanAll();
        });

        it('returns the error and stores nothing on a server failure', async () => {
            nock(Client4.getBaseRoute()).
                post(route).
                query(true).
                reply(403, {message: 'forbidden'});

            const result: any = await store.dispatch(AccessControlActions.searchTeamAccessControlPolicies('team1', 'foo', 'parent', '', 10));

            expect(result.error).toBeDefined();
            expect(result.data).toBeUndefined();
            expect(store.getState().entities.admin.accessControlPolicies).toEqual({});
        });
    });

    describe('simulatePolicyForUsers', () => {
        const route = '/access_control_policies/cel/simulate_users';
        const params = {
            policy: {id: 'policy1', name: 'Policy 1', type: 'parent'},
            actions: ['membership'],
            users: [{user_id: 'user1'}, {user_id: 'user2'}],
        } as any;

        it('posts the params, stores returned user profiles, and returns the response', async () => {
            let body: any;
            nock(Client4.getBaseRoute()).
                post(route, (b) => {
                    body = b;
                    return true;
                }).
                reply(200, {
                    results: [
                        {user: {id: 'user1', username: 'one'}, decisions: {}},
                        {user: {id: 'user2', username: 'two'}, decisions: {}},
                    ],
                    total: 2,
                });

            const result: any = await store.dispatch(AccessControlActions.simulatePolicyForUsers(params));

            expect(body).toEqual(params);
            expect(result.error).toBeUndefined();
            expect(result.data.total).toBe(2);
            expect(result.data.results).toHaveLength(2);

            const profiles = store.getState().entities.users.profiles;
            expect(profiles.user1).toMatchObject({id: 'user1', username: 'one'});
            expect(profiles.user2).toMatchObject({id: 'user2', username: 'two'});
        });

        it('only stores results that carry a user', async () => {
            nock(Client4.getBaseRoute()).
                post(route).
                reply(200, {
                    results: [
                        {user: {id: 'user1', username: 'one'}},
                        {decisions: {}},
                    ],
                    total: 2,
                });

            const result: any = await store.dispatch(AccessControlActions.simulatePolicyForUsers(params));

            expect(result.data.results).toHaveLength(2);
            expect(Object.keys(store.getState().entities.users.profiles)).toEqual(['user1']);
        });

        it('does not dispatch profiles when results are empty', async () => {
            nock(Client4.getBaseRoute()).
                post(route).
                reply(200, {results: [], total: 0});

            const dispatched: any[] = [];
            const dispatch = (action: any) => {
                dispatched.push(action);
                return action;
            };
            const result: any = await AccessControlActions.simulatePolicyForUsers(params)(dispatch as any, store.getState, undefined);

            expect(result).toEqual({data: {results: [], total: 0}});
            expect(dispatched).toEqual([]);
            expect(store.getState().entities.users.profiles).toEqual({});
        });

        it('tolerates a response without results', async () => {
            nock(Client4.getBaseRoute()).
                post(route).
                reply(200, {total: 0});

            const result: any = await store.dispatch(AccessControlActions.simulatePolicyForUsers(params));

            expect(result.error).toBeUndefined();
            expect(result.data).toEqual({total: 0});
            expect(store.getState().entities.users.profiles).toEqual({});
        });

        it('returns the error and stores nothing on a server failure', async () => {
            nock(Client4.getBaseRoute()).
                post(route).
                reply(403, {message: 'forbidden'});

            const result: any = await store.dispatch(AccessControlActions.simulatePolicyForUsers(params));

            expect(result.error).toBeDefined();
            expect(result.data).toBeUndefined();
            expect(store.getState().entities.users.profiles).toEqual({});
        });
    });

    describe('createAccessControlPolicy', () => {
        const policy = {id: 'policy1', name: 'Policy 1', type: 'parent'} as AccessControlPolicy;

        it('puts the policy, stores it in state, and returns the server data', async () => {
            let body: any;
            nock(Client4.getBaseRoute()).
                put('/access_control_policies', (b) => {
                    body = b;
                    return true;
                }).
                reply(200, {...policy, active: true});

            const result: any = await store.dispatch(AccessControlActions.createAccessControlPolicy(policy));

            expect(body).toEqual(policy);
            expect(result.error).toBeUndefined();
            expect(result.data).toEqual({...policy, active: true});
            expect(store.getState().entities.admin.accessControlPolicies.policy1).toMatchObject({id: 'policy1', name: 'Policy 1', active: true});
        });

        it('dispatches exactly one success action carrying the data', async () => {
            nock(Client4.getBaseRoute()).
                put('/access_control_policies').
                query(true).
                reply(200, policy);

            const dispatched: any[] = [];
            const dispatch = (action: any) => {
                dispatched.push(action);
                return action;
            };
            const result: any = await AccessControlActions.createAccessControlPolicy(policy)(dispatch as any, store.getState, undefined);

            expect(dispatched).toEqual([{type: AdminTypes.CREATE_ACCESS_CONTROL_POLICY_SUCCESS, data: policy}]);
            expect(result).toEqual({data: policy});
        });

        it('passes team_id as a query param when teamId is given', async () => {
            const scope = nock(Client4.getBaseRoute()).
                put('/access_control_policies').
                query({team_id: 'team1'}).
                reply(200, policy);

            const result: any = await store.dispatch(AccessControlActions.createAccessControlPolicy(policy, 'team1'));

            expect(scope.isDone()).toBe(true);
            expect(result.data).toEqual(policy);
        });

        it('returns the error, dispatches nothing and stores nothing on a server failure', async () => {
            nock(Client4.getBaseRoute()).
                put('/access_control_policies').
                query(true).
                reply(403, {message: 'forbidden'});

            const dispatched: any[] = [];
            const dispatch = (action: any) => {
                dispatched.push(action);
                return action;
            };
            const result: any = await AccessControlActions.createAccessControlPolicy(policy)(dispatch as any, store.getState, undefined);

            expect(result.error).toBeDefined();
            expect(result.data).toBeUndefined();
            expect(dispatched).toEqual([]);
            expect(store.getState().entities.admin.accessControlPolicies).toEqual({});
        });
    });

    describe('searchUsersForExpression', () => {
        const route = '/access_control_policies/cel/test';
        const users = [
            {id: 'user1', username: 'one'},
            {id: 'user2', username: 'two'},
        ];

        it('posts the expression params, stores returned profiles, and returns the data', async () => {
            let body: any;
            nock(Client4.getBaseRoute()).
                post(route, (b) => {
                    body = b;
                    return true;
                }).
                reply(200, {users, total: 2});

            const result: any = await store.dispatch(AccessControlActions.searchUsersForExpression('user.attributes.a == "b"', 'foo', 'cursor1', 7, 'chan1', 'team1'));

            expect(body).toEqual({expression: 'user.attributes.a == "b"', term: 'foo', after: 'cursor1', limit: 7, channelId: 'chan1', teamId: 'team1'});
            expect(result.error).toBeUndefined();
            expect(result.data).toEqual({users, total: 2});

            const profiles = store.getState().entities.users.profiles;
            expect(profiles.user1).toMatchObject({id: 'user1', username: 'one'});
            expect(profiles.user2).toMatchObject({id: 'user2', username: 'two'});
        });

        it('omits channelId and teamId from the body when not given', async () => {
            let body: any;
            nock(Client4.getBaseRoute()).
                post(route, (b) => {
                    body = b;
                    return true;
                }).
                reply(200, {users: [], total: 0});

            await store.dispatch(AccessControlActions.searchUsersForExpression('expr', '', '', 10));

            expect(body).toEqual({expression: 'expr', term: '', after: '', limit: 10});
        });

        it('dispatches exactly one received-profiles action with the users', async () => {
            nock(Client4.getBaseRoute()).
                post(route).
                reply(200, {users, total: 2});

            const dispatched: any[] = [];
            const dispatch = (action: any) => {
                dispatched.push(action);
                return action;
            };
            const result: any = await AccessControlActions.searchUsersForExpression('expr', '', '', 10)(dispatch as any, store.getState, undefined);

            expect(dispatched).toEqual([{type: 'RECEIVED_PROFILES', data: users}]);
            expect(result).toEqual({data: {users, total: 2}});
        });

        it('returns the error, dispatches nothing and stores nothing on a server failure', async () => {
            nock(Client4.getBaseRoute()).
                post(route).
                reply(403, {message: 'forbidden'});

            const dispatched: any[] = [];
            const dispatch = (action: any) => {
                dispatched.push(action);
                return action;
            };
            const result: any = await AccessControlActions.searchUsersForExpression('expr', 'foo', '', 10)(dispatch as any, store.getState, undefined);

            expect(result.error).toBeDefined();
            expect(result.data).toBeUndefined();
            expect(dispatched).toEqual([]);
            expect(store.getState().entities.users.profiles).toEqual({});
        });
    });

    describe('validateExpressionAgainstRequester', () => {
        const route = '/access_control_policies/cel/validate_requester';

        it('posts the expression with channelId and teamId and returns the server data', async () => {
            let body: any;
            nock(Client4.getBaseRoute()).
                post(route, (b) => {
                    body = b;
                    return true;
                }).
                reply(200, {requester_matches: true});

            const result: any = await store.dispatch(AccessControlActions.validateExpressionAgainstRequester('user.attributes.a == "b"', 'chan1', 'team1'));

            expect(body).toEqual({expression: 'user.attributes.a == "b"', channelId: 'chan1', teamId: 'team1'});
            expect(result.error).toBeUndefined();
            expect(result.data).toEqual({requester_matches: true});
        });

        it('returns requester_matches false as data, not as an error', async () => {
            nock(Client4.getBaseRoute()).
                post(route).
                reply(200, {requester_matches: false});

            const result: any = await store.dispatch(AccessControlActions.validateExpressionAgainstRequester('expr'));

            expect(result).toEqual({data: {requester_matches: false}});
        });

        it('omits channelId and teamId from the body when not given', async () => {
            let body: any;
            nock(Client4.getBaseRoute()).
                post(route, (b) => {
                    body = b;
                    return true;
                }).
                reply(200, {requester_matches: true});

            await store.dispatch(AccessControlActions.validateExpressionAgainstRequester('expr'));

            expect(body).toEqual({expression: 'expr'});
        });

        it('dispatches nothing on success', async () => {
            nock(Client4.getBaseRoute()).
                post(route).
                reply(200, {requester_matches: true});

            const dispatched: any[] = [];
            const dispatch = (action: any) => {
                dispatched.push(action);
                return action;
            };
            const result: any = await AccessControlActions.validateExpressionAgainstRequester('expr', 'chan1')(dispatch as any, store.getState, undefined);

            expect(dispatched).toEqual([]);
            expect(result).toEqual({data: {requester_matches: true}});
        });

        it('returns the error and no data on a server failure', async () => {
            nock(Client4.getBaseRoute()).
                post(route).
                reply(403, {message: 'forbidden'});

            const dispatched: any[] = [];
            const dispatch = (action: any) => {
                dispatched.push(action);
                return action;
            };
            const result: any = await AccessControlActions.validateExpressionAgainstRequester('expr', 'chan1', 'team1')(dispatch as any, store.getState, undefined);

            expect(result.error).toBeDefined();
            expect(result.error.message).toBe('forbidden');
            expect(result.data).toBeUndefined();
            expect(dispatched).toEqual([]);
        });
    });

    describe('createAccessControlSyncJob', () => {
        const route = '/jobs';

        it('posts the job data and returns the created job as data', async () => {
            let body: any;
            nock(Client4.getBaseRoute()).
                post(route, (b) => {
                    body = b;
                    return true;
                }).
                reply(201, {id: 'job1', type: 'access_control_sync'});

            const result: any = await store.dispatch(AccessControlActions.createAccessControlSyncJob({policy_id: 'policy1', team_id: 'team1'}));

            expect(body).toEqual({type: 'access_control_sync', data: {policy_id: 'policy1', team_id: 'team1'}});
            expect(result.error).toBeUndefined();
            expect(result.data).toEqual({id: 'job1', type: 'access_control_sync'});
        });

        it('dispatches nothing on success', async () => {
            nock(Client4.getBaseRoute()).
                post(route).
                reply(201, {id: 'job1'});

            const dispatched: any[] = [];
            const dispatch = (action: any) => {
                dispatched.push(action);
                return action;
            };
            const result: any = await AccessControlActions.createAccessControlSyncJob({policy_id: 'policy1'})(dispatch as any, store.getState, undefined);

            expect(dispatched).toEqual([]);
            expect(result).toEqual({data: {id: 'job1'}});
        });

        it('returns the error and no data on a server failure', async () => {
            nock(Client4.getBaseRoute()).
                post(route).
                reply(403, {message: 'forbidden'});

            const dispatched: any[] = [];
            const dispatch = (action: any) => {
                dispatched.push(action);
                return action;
            };
            const result: any = await AccessControlActions.createAccessControlSyncJob({policy_id: 'policy1'})(dispatch as any, store.getState, undefined);

            expect(result.error).toBeDefined();
            expect(result.error.message).toBe('forbidden');
            expect(result.data).toBeUndefined();
            expect(dispatched).toEqual([]);
        });
    });

    describe('createAccessControlTeamSyncJob', () => {
        const route = '/jobs';

        it('posts a team sync job with the job data and returns the created job as data', async () => {
            let body: any;
            nock(Client4.getBaseRoute()).
                post(route, (b) => {
                    body = b;
                    return true;
                }).
                reply(201, {id: 'job1', type: 'access_control_team_sync'});

            const result: any = await store.dispatch(AccessControlActions.createAccessControlTeamSyncJob({policy_id: 'policy1'}));

            expect(body).toEqual({type: 'access_control_team_sync', data: {policy_id: 'policy1'}});
            expect(result.error).toBeUndefined();
            expect(result.data).toEqual({id: 'job1', type: 'access_control_team_sync'});
        });

        it('dispatches nothing on success', async () => {
            nock(Client4.getBaseRoute()).
                post(route).
                reply(201, {id: 'job1'});

            const dispatched: any[] = [];
            const dispatch = (action: any) => {
                dispatched.push(action);
                return action;
            };
            const result: any = await AccessControlActions.createAccessControlTeamSyncJob({policy_id: 'policy1'})(dispatch as any, store.getState, undefined);

            expect(dispatched).toEqual([]);
            expect(result).toEqual({data: {id: 'job1'}});
        });

        it('returns the error and no data on a server failure', async () => {
            nock(Client4.getBaseRoute()).
                post(route).
                reply(403, {message: 'forbidden'});

            const dispatched: any[] = [];
            const dispatch = (action: any) => {
                dispatched.push(action);
                return action;
            };
            const result: any = await AccessControlActions.createAccessControlTeamSyncJob({policy_id: 'policy1'})(dispatch as any, store.getState, undefined);

            expect(result.error).toBeDefined();
            expect(result.error.message).toBe('forbidden');
            expect(result.data).toBeUndefined();
            expect(dispatched).toEqual([]);
        });
    });

    describe('getVisualAST', () => {
        const route = '/access_control_policies/cel/visual_ast';
        const ast = {conditions: [{attribute: 'user.attributes.a', operator: '==', value: 'b', value_type: 0}]};

        it('posts the expression with channelId and teamId and returns the AST as data', async () => {
            let body: any;
            nock(Client4.getBaseRoute()).
                post(route, (b) => {
                    body = b;
                    return true;
                }).
                reply(200, ast);

            const result: any = await store.dispatch(AccessControlActions.getVisualAST('user.attributes.a == "b"', 'chan1', 'team1'));

            expect(body).toEqual({expression: 'user.attributes.a == "b"', channelId: 'chan1', teamId: 'team1'});
            expect(result.error).toBeUndefined();
            expect(result.data).toEqual(ast);
        });

        it('omits channelId and teamId from the body when not given', async () => {
            let body: any;
            nock(Client4.getBaseRoute()).
                post(route, (b) => {
                    body = b;
                    return true;
                }).
                reply(200, ast);

            const result: any = await store.dispatch(AccessControlActions.getVisualAST('expr'));

            expect(body).toEqual({expression: 'expr'});
            expect(result).toEqual({data: ast});
        });

        it('dispatches nothing on success', async () => {
            nock(Client4.getBaseRoute()).
                post(route).
                reply(200, ast);

            const dispatched: any[] = [];
            const dispatch = (action: any) => {
                dispatched.push(action);
                return action;
            };
            const result: any = await AccessControlActions.getVisualAST('expr', 'chan1')(dispatch as any, store.getState, undefined);

            expect(dispatched).toEqual([]);
            expect(result).toEqual({data: ast});
        });

        it('returns the error and no data on a server failure', async () => {
            nock(Client4.getBaseRoute()).
                post(route).
                reply(400, {message: 'invalid expression'});

            const result: any = await store.dispatch(AccessControlActions.getVisualAST('bad', 'chan1', 'team1'));

            expect(result.data).toBeUndefined();
            expect(result.error).toBeDefined();
            expect(result.error.message).toBe('invalid expression');
        });
    });

    describe('updateAccessControlPoliciesActive', () => {
        const route = '/access_control_policies/activate';
        const states = [{id: 'policy1', active: true}, {id: 'policy2', active: false}] as any;
        const updated = [{id: 'policy1', active: true}, {id: 'policy2', active: false}];

        it('puts the entries without team_id and returns the updated policies', async () => {
            let body: any;
            nock(Client4.getBaseRoute()).
                put(route, (b) => {
                    body = b;
                    return true;
                }).
                reply(200, updated);

            const result: any = await store.dispatch(AccessControlActions.updateAccessControlPoliciesActive(states));

            expect(body).toEqual({entries: states});
            expect(result.error).toBeUndefined();
            expect(result.data).toEqual(updated);
        });

        it('includes team_id in the body when teamId is given', async () => {
            let body: any;
            nock(Client4.getBaseRoute()).
                put(route, (b) => {
                    body = b;
                    return true;
                }).
                reply(200, updated);

            const result: any = await store.dispatch(AccessControlActions.updateAccessControlPoliciesActive(states, 'team1'));

            expect(body).toEqual({entries: states, team_id: 'team1'});
            expect(result.data).toEqual(updated);
        });

        it('dispatches nothing on success', async () => {
            nock(Client4.getBaseRoute()).
                put(route).
                reply(200, updated);

            const dispatched: any[] = [];
            const dispatch = (action: any) => {
                dispatched.push(action);
                return action;
            };
            const result: any = await AccessControlActions.updateAccessControlPoliciesActive(states)(dispatch as any, store.getState, undefined);

            expect(dispatched).toEqual([]);
            expect(result).toEqual({data: updated});
        });

        it('returns the error and no data on a server failure', async () => {
            nock(Client4.getBaseRoute()).
                put(route).
                reply(403, {message: 'forbidden'});

            const result: any = await store.dispatch(AccessControlActions.updateAccessControlPoliciesActive(states, 'team1'));

            expect(result.data).toBeUndefined();
            expect(result.error).toBeDefined();
            expect(result.error.message).toBe('forbidden');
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
